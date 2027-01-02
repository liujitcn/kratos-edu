package module

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/liujitcn/kratos-admin/backend"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	"github.com/liujitcn/kratos-admin/backend/pkg/agent"
	"github.com/liujitcn/kratos-core/errorsx"
	adminv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	appserver "github.com/liujitcn/kratos-edu/backend/internal/server/manager/app/v1"
	"github.com/liujitcn/kratos-kit/auth"
	kitutils "github.com/liujitcn/kratos-kit/utils"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// RegisterAgentTools 按底座终端登记只读查询，管理端和教师端使用相同的班级汇总投影。
func (modules ProjectModules) RegisterAgentTools(host backend.AdminModules, store *data.Data) error {
	for _, item := range modules {
		services, ok := item.(*appserver.Services)
		if !ok {
			continue
		}
		teacher := appv1.RedactedReportClassSummaryServiceServer(services.ReportClassSummary)
		family := appv1.RedactedFamilyGroupServiceServer(services.FamilyGroup)
		learning := appv1.RedactedReportMasteryServiceServer(services.ReportMastery)
		catalog := appv1.RedactedSubjectInfoServiceServer(services.SubjectInfo)
		tools, err := educationTools(store, teacher, family, learning, catalog)
		if err != nil {
			return err
		}
		for _, terminal := range []string{"admin", "app"} {
			err = host.RegisterAgentTools(terminal, tools[terminal]...)
			if err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("未装配教育应用服务")
}

// educationTools 按 RPC 白名单构造工具，不注册生成器提供的写入、导出或单人明细工具。
func educationTools(
	store *data.Data,
	teacher appv1.ReportClassSummaryServiceServer,
	family appv1.FamilyGroupServiceServer,
	learning appv1.ReportMasteryServiceServer,
	catalog appv1.SubjectInfoServiceServer,
) (map[string][]agent.Tool, error) {
	// 教师和管理端共用收窄后的请求，避免通过 ai_weekly 再次发起模型调用。
	const desk = "查询本人任教班级、任教学科和当前待办，未交包含逾期。空班级列表表示没有任教范围。"
	const report = "按任教班级查询作业、考试、知识点和趋势。日期按 UTC，正确率为万分比，缺少分母时不推算。"
	const subjects = "用本校启用的学科目录核对 subject_id 和名称，不能根据编号猜测学科或任教权限。"
	subjectNames := func(ctx context.Context, req *appv1.GetStudyCatalogRequest) (map[string]any, error) {
		result, err := catalog.GetStudyCatalog(ctx, req)
		if err != nil {
			return nil, err
		}
		names := make(map[string]string, len(result.Subjects))
		for _, subject := range result.Subjects {
			names[strconv.FormatInt(subject.Id, 10)] = subject.Name
		}
		return map[string]any{"subjects": names}, nil
	}
	factories := map[string][]func() (agent.Tool, error){
		"admin": {
			educationQuery(store, adminv1.OperationReportClassSummaryServiceGetTeachingDesk, desk, teacher.GetTeacherDesk),
			educationQuery(store, adminv1.OperationReportClassSummaryServiceGetClassReport, report, teacher.GetTeacherReport),
			educationQuery(store, adminv1.OperationSubjectInfoServiceGetTeachingCatalog, subjects, subjectNames),
		},
		"app": {
			educationQuery(store, appv1.OperationReportClassSummaryServiceGetTeacherDesk, desk, teacher.GetTeacherDesk),
			educationQuery(store, appv1.OperationReportClassSummaryServiceGetTeacherReport, report, teacher.GetTeacherReport),
			educationQuery(store, appv1.OperationFamilyGroupServiceGetCurrentFamily, "查询当前监护人可见的孩子编号、年级和家庭时区，多个孩子时先确认对象。", func(ctx context.Context, req *appv1.GetCurrentFamilyRequest) (map[string]any, error) {
				current, err := family.GetCurrentFamily(ctx, req)
				if err != nil {
					return nil, err
				}
				group := current.GetFamily()
				children := make([]map[string]any, 0, len(group.GetChildren()))
				for index, child := range group.GetChildren() {
					children = append(children, map[string]any{"position": index + 1, "id": strconv.FormatInt(child.Id, 10), "grade_name": child.GradeName})
				}
				return map[string]any{"timezone": group.GetTimezone(), "children": children}, nil
			}),
			educationQuery(store, appv1.OperationReportMasteryServiceGetToday, "按家庭当地日期查询孩子的练习、作业、考试和复习任务，仅按 completed 判断完成状态。", func(ctx context.Context, req *appv1.GetTodayRequest) (map[string]any, error) {
				today, err := learning.GetToday(ctx, req)
				if err != nil {
					return nil, err
				}
				items := make([]map[string]any, 0, len(today.Items))
				for _, item := range today.Items {
					// 复习任务的标题含原题，只提供安排学习所需的字段。
					items = append(items, map[string]any{
						"kind": item.Kind, "subject_id": strconv.FormatInt(item.SubjectId, 10),
						"due_at": item.DueAt, "completed": item.Completed,
					})
				}
				return map[string]any{"items": items}, nil
			}),
			educationQuery(store, appv1.OperationReportMasteryServiceGetChildReport, "查询已授权孩子在家庭时区内的可见学情、知识点和趋势，正确率为万分比。", learning.GetChildReport),
			educationQuery(store, appv1.OperationSubjectInfoServiceGetStudyCatalog, subjects, subjectNames),
		},
	}
	tools := make(map[string][]agent.Tool)
	for terminal, queries := range factories {
		for _, create := range queries {
			value, err := create()
			if err != nil {
				return nil, err
			}
			tools[terminal] = append(tools[terminal], value)
		}
	}
	return tools, nil
}

// educationQuery 在底座鉴权及参数校验后恢复教育共享关系的查询上下文，并重新检查学生模式。
func educationQuery[Req proto.Message, Resp any](store *data.Data, operation, description string, query func(context.Context, Req) (Resp, error)) func() (agent.Tool, error) {
	return func() (agent.Tool, error) {
		return agent.InferTool(kitutils.ToolNameFromRPCPath(operation), description, func(ctx context.Context, req Req) (Resp, error) {
			var zero Resp
			actor, err := auth.FromContext(ctx)
			if err != nil || actor.UserId <= 0 || actor.TenantId <= 0 {
				return zero, errorsx.Unauthenticated("请重新登录")
			}
			ctx = educationContext(ctx)
			var mode *models.StudentModeSession
			mode, err = relations.Mode(ctx, store.Query(ctx), actor.TenantId, actor.UserId)
			if err != nil {
				return zero, err
			}
			if mode != nil {
				return zero, assessment.Denied()
			}
			return query(ctx, req)
		}, utils.WithMarshalOutput(func(_ context.Context, output any) (string, error) {
			// 显式返回零计数和空集合，保留可选比率的缺省语义和 int64 的精度。
			var raw []byte
			var err error
			if message, ok := output.(proto.Message); ok {
				raw, err = (protojson.MarshalOptions{UseProtoNames: true, UseEnumNumbers: true, EmitDefaultValues: true}).Marshal(message)
			} else {
				raw, err = json.Marshal(output)
			}
			return string(raw), err
		}))
	}
}

// filterEducationShortcuts 仅按客户端整理已授权的快捷提问，权限仍由底座和业务查询分别核验。
func filterEducationShortcuts(list *basev1.ListAiShortcutResponse, client string) {
	var hide string
	switch client {
	case "uni-h5", "uni-weapp":
		hide = "managed:edu_parent_"
	case "taro-h5", "taro-weapp":
		hide = "managed:edu_teacher_"
	default:
		return
	}
	list.Shortcuts = slices.DeleteFunc(list.Shortcuts, func(item *basev1.AiShortcut) bool {
		return strings.HasPrefix(item.Key, hide)
	})
}
