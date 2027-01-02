package module

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/go-kratos/kratos/v3/errors"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	coredata "github.com/liujitcn/kratos-core/data"
	"github.com/liujitcn/kratos-core/resource/biz"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/openapi"
	"github.com/liujitcn/kratos-edu/backend/migration"
	"github.com/liujitcn/kratos-kit/auth"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/utils"
)

// assistantFixture 用包含隐私字段的业务响应验证工具的输出边界。
type assistantFixture struct {
	appv1.UnimplementedReportClassSummaryServiceServer
	appv1.UnimplementedFamilyGroupServiceServer
	appv1.UnimplementedReportMasteryServiceServer
	appv1.UnimplementedSubjectInfoServiceServer
}

// GetCurrentFamily 返回两名同年级孩子，编号超过 JavaScript 安全整数。
func (assistantFixture) GetCurrentFamily(ctx context.Context, _ *appv1.GetCurrentFamilyRequest) (*appv1.GetCurrentFamilyResponse, error) {
	actor, err := auth.FromContext(ctx)
	if err != nil || actor.UserId != 3 || actor.TenantId != 7 || actor.RoleCode != "parent" || actor.DataScope != 1 {
		return nil, errors.Forbidden("SCOPE", "身份或共享范围异常")
	}
	return &appv1.GetCurrentFamilyResponse{Result: &appv1.GetCurrentFamilyResponse_Family{Family: &appv1.FamilySummary{
		OwnerName: "私人账号", Timezone: "Asia/Shanghai", Children: []*appv1.ChildSummary{
			{Id: 9007199254740993, DisplayName: "私人称呼", GradeName: "一年级"},
			{Id: 9007199254740994, GradeName: "一年级"},
		},
	}}}, nil
}

// GetToday 返回含题干的复习条目。
func (assistantFixture) GetToday(_ context.Context, req *appv1.GetTodayRequest) (*appv1.GetTodayResponse, error) {
	if req.StudentId != 9007199254740993 {
		return nil, errors.Forbidden("SCOPE", "孩子编号错误")
	}
	return &appv1.GetTodayResponse{Items: []*appv1.TodayItem{{Title: "私人题干", Kind: 4, SubjectId: 5, ClassroomId: 42}}}, nil
}

// GetTeacherDesk 返回没有任教班级的工作台。
func (assistantFixture) GetTeacherDesk(context.Context, *appv1.GetTeacherDeskRequest) (*appv1.GetTeacherDeskResponse, error) {
	return &appv1.GetTeacherDeskResponse{}, nil
}

// GetStudyCatalog 同时返回学科与教材，工具只应发布学科名称映射。
func (assistantFixture) GetStudyCatalog(context.Context, *appv1.GetStudyCatalogRequest) (*appv1.GetStudyCatalogResponse, error) {
	return &appv1.GetStudyCatalogResponse{
		Subjects:  []*appv1.CatalogSubject{{Id: 5, Name: "数学"}},
		Textbooks: []*appv1.Textbook{{Name: "私人教材"}},
	}, nil
}

// TestEducationTools 校验实际可执行工具、权限菜单、启动预置与 OpenAPI 的映射一致。
func TestEducationTools(t *testing.T) {
	fixture := assistantFixture{}
	tools, err := educationTools(&data.Data{}, fixture, fixture, fixture, fixture)
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string][]string{
		"admin": {
			adminv1.OperationReportClassSummaryServiceGetTeachingDesk,
			adminv1.OperationReportClassSummaryServiceGetClassReport,
			adminv1.OperationSubjectInfoServiceGetTeachingCatalog,
		},
		"app": {
			appv1.OperationReportClassSummaryServiceGetTeacherDesk,
			appv1.OperationReportClassSummaryServiceGetTeacherReport,
			appv1.OperationFamilyGroupServiceGetCurrentFamily,
			appv1.OperationReportMasteryServiceGetToday,
			appv1.OperationReportMasteryServiceGetChildReport,
			appv1.OperationSubjectInfoServiceGetStudyCatalog,
		},
	}
	var document []byte
	document, err = fs.ReadFile(openapi.Assets(), "openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var records []*coredata.APIRecord
	records, err = biz.NewBaseAPICase(nil).OpenAPIDataToBaseAPI(document)
	if err != nil {
		t.Fatal(err)
	}
	apis := make(map[string]*coredata.APIRecord, len(records))
	for _, record := range records {
		apis[record.Operation] = record
	}
	for terminal, operations := range allowed {
		if len(tools[terminal]) != len(operations) {
			t.Fatalf("%s 工具数量不符", terminal)
		}
		registered := make(map[string]bool)
		for _, value := range tools[terminal] {
			var info *schema.ToolInfo
			info, err = value.Info(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			registered[info.Name] = true
		}
		for _, op := range operations {
			record := apis[op]
			if record == nil || record.Method != "GET" || !registered[record.ToolName] {
				t.Fatalf("%s 工具与接口不符 %s", terminal, op)
			}
		}
	}
	for _, dialect := range []string{"mysql", "postgres"} {
		dir := "v0.0.1/" + dialect + "/"
		var content []byte
		content, err = fs.ReadFile(migration.Assets(), dir+"default_data.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		seed := string(content)
		content, err = fs.ReadFile(migration.Assets(), dir+"default_data_update.up.sql")
		if err != nil {
			t.Fatal(err)
		}
		update := string(content)
		for _, operations := range allowed {
			for _, op := range operations {
				record := apis[op]
				if !strings.Contains(seed, `"`+op+`"`) ||
					!strings.Contains(seed, "'"+op+"', 'GET', '"+record.Path+"'") ||
					!strings.Contains(update, "'"+op+"'") || !strings.Contains(update, "'"+record.ToolName+"'") {
					t.Errorf("%s 菜单、工具或提示词缺失 %s", dialect, op)
				}
			}
		}
	}
}

// TestEducationToolOutput 按实际执行器校验身份、编号精度、脱敏和零值语义。
func TestEducationToolOutput(t *testing.T) {
	fixture := assistantFixture{}
	tools, err := educationTools(&data.Data{}, fixture, fixture, fixture, fixture)
	if err != nil {
		t.Fatal(err)
	}
	actor := &authdata.UserTokenPayload{UserId: 3, TenantId: 7, DataScope: 4, RoleCode: "parent"}
	ctx := engine.ContextWithAuthClaims(t.Context(), actor.MakeAuthClaims())
	inputs := map[string]struct {
		args string
		want []string
	}{
		utils.ToolNameFromRPCPath(appv1.OperationSubjectInfoServiceGetStudyCatalog):       {"{}", []string{`"5":"数学"`}},
		utils.ToolNameFromRPCPath(appv1.OperationFamilyGroupServiceGetCurrentFamily):      {"{}", []string{`"id":"9007199254740993"`, `"position":2`, "Asia/Shanghai", "一年级"}},
		utils.ToolNameFromRPCPath(appv1.OperationReportMasteryServiceGetToday):            {`{"student_id":9007199254740993}`, []string{`"kind":4`, `"completed":false`}},
		utils.ToolNameFromRPCPath(appv1.OperationReportClassSummaryServiceGetTeacherDesk): {"{}", []string{`"classes":[]`, `"missing_count":0`}},
	}
	for _, value := range tools["app"] {
		var info *schema.ToolInfo
		info, err = value.Info(ctx)
		if err != nil {
			t.Fatal(err)
		}
		tc, ok := inputs[info.Name]
		if !ok {
			continue
		}
		delete(inputs, info.Name)
		query := value.(tool.InvokableTool)
		_, err = query.InvokableRun(t.Context(), tc.args)
		if err == nil {
			t.Fatalf("未登录可以访问 %s", info.Name)
		}
		var raw string
		raw, err = query.InvokableRun(ctx, tc.args)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range tc.want {
			if !strings.Contains(raw, field) {
				t.Fatalf("缺少 %s，响应 %s", field, raw)
			}
		}
		for _, field := range []string{"私人", "classroom_id", "display_name", "owner_name", "title"} {
			if strings.Contains(raw, field) {
				t.Fatalf("出现不需要的字段 %s", field)
			}
		}
	}
	if len(inputs) != 0 {
		t.Fatalf("未运行全部用例 %v", inputs)
	}
	actor, err = auth.FromContext(ctx)
	if err != nil || actor.DataScope != 4 {
		t.Fatal("不应改变会话原有权限")
	}
}

// TestFilterEducationShortcuts 保留已授权的自定义提问，两个应用只隐藏对方的教育入口。
func TestFilterEducationShortcuts(t *testing.T) {
	for client, first := range map[string]string{"uni-h5": "teacher", "uni-weapp": "teacher", "taro-h5": "parent", "taro-weapp": "parent", "": "teacher"} {
		list := &basev1.ListAiShortcutResponse{Shortcuts: []*basev1.AiShortcut{{Key: "managed:edu_teacher_desk"}, {Key: "managed:edu_parent_today"}, {Key: "managed:custom"}}}
		filterEducationShortcuts(list, client)
		count := 2
		if client == "" {
			count = 3
		}
		if len(list.Shortcuts) != count || !strings.HasPrefix(list.Shortcuts[0].Key, "managed:edu_"+first+"_") || list.Shortcuts[count-1].Key != "managed:custom" {
			t.Errorf("客户端 %q 入口异常 %v", client, list)
		}
	}
}
