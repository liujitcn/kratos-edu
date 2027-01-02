//go:build cgo

package module

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	systemappv1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/system/app/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kit/auth"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/authn/engine/jwt"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/bootstrap"
	"github.com/liujitcn/kratos-kit/cache"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	"google.golang.org/grpc/metadata"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestStudySessionScope 验证成人菜单和收件箱范围，学生设备不能访问成人助手、菜单、通知或上传附件。
func TestStudySessionScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	pool, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	records := []any{
		&models.FamilyGroup{ID: 1, TenantID: 1, Status: 1, OwnerID: 1},
		&models.FamilyMember{ID: 1, TenantID: 1, FamilyID: 1, UserID: 2, Status: 1, ActiveSlot: 1},
		&models.FamilyGuardian{ID: 1, TenantID: 1, FamilyID: 1, StudentID: 1, MemberID: 1, GuardianID: 2, ActiveSlot: 1},
		&models.StudentProfile{ID: 1, TenantID: 1, FamilyID: 1, Status: 1},
		&models.StudentModeSession{ID: 1, TenantID: 1, ActorID: 2, DeviceSessionRef: "phone", Scope: 1, LearnerKind: 1, LearnerID: 1, ActiveSlot: 1, ExpiresAt: time.Now().Add(time.Hour)},
	}
	err = db.AutoMigrate(records...)
	if err != nil {
		t.Fatal(err)
	}
	var store *data.Data
	store, err = data.NewData(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	if err != nil {
		t.Fatal(err)
	}
	var memory cache.Cache
	var cleanup func()
	memory, cleanup, err = cache.NewCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	previous := sdk.Runtime.GetCache()
	sdk.Runtime.SetCache(memory)
	t.Cleanup(func() { sdk.Runtime.SetCache(previous); cleanup() })
	var authenticator engine.Authenticator
	authenticator, err = jwt.NewAuthenticator(jwt.WithSigningMethod("HS256"), jwt.WithKey([]byte("01234567890123456789012345678901")))
	if err != nil {
		t.Fatal(err)
	}
	manager := authdata.NewUserToken(memory, authenticator, "uat_", "urt_", time.Hour, 24*time.Hour)
	user := &authdata.UserTokenPayload{UserId: 2, TenantId: 1, UserName: "测试家长", TenantCode: kitgorm.DefaultTenantCode, DataScope: 4}
	var token string
	token, _, err = manager.GenerateTokenForSession(user, "phone")
	if err != nil {
		t.Fatal(err)
	}
	tr := &studyTransport{}
	ctx := transport.NewServerContext(t.Context(), tr)
	ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer "+token))
	ctx = engine.ContextWithAuthClaims(ctx, user.MakeAuthClaims())
	chain := NewGRPCMiddleware(&bootstrap.Context{}, nil, nil, nil, nil, nil, nil, nil, store)
	handler := middleware.Chain(chain...)(func(ctx context.Context, _ any) (any, error) {
		var actor *authdata.UserTokenPayload
		actor, err = auth.FromContext(ctx)
		if err != nil {
			return nil, err
		}
		if actor.UserId != user.UserId || actor.TenantId != user.TenantId {
			t.Fatal("不可修改登录用户与租户")
		}
		return actor.DataScope, nil
	})
	tr.operation = appv1.StudentModeSessionService_GetStudyMode_FullMethodName
	var result any
	result, err = handler(ctx, &appv1.GetStudyModeRequest{})
	if err != nil || result != int32(1) {
		t.Fatalf("教育关系应支持跨创建人 %v %v", result, err)
	}
	tr.operation = systemappv1.OperationBaseMenuServiceListBaseMenu
	result, err = handler(ctx, &systemappv1.ListBaseMenuRequest{})
	if err != nil || result != int32(1) {
		t.Fatalf("公共菜单不得按登录用户创建者过滤 %v %v", result, err)
	}
	tr.operation = basev1.OperationNotificationServicePageNotification
	result, err = handler(ctx, &basev1.PageNotificationRequest{})
	if err != nil || result != int32(1) {
		t.Fatalf("收件箱应能关联系统代发的正文 %v %v", result, err)
	}
	tr.operation = basev1.FileService_UploadFile_FullMethodName
	upload := &basev1.UploadFileRequest{File: &basev1.UploadFileInfo{Path: "edu-roster/docs/2026/12/29"}}
	result, err = handler(ctx, upload)
	if err != nil || result != user.DataScope {
		t.Fatalf("底座应保留原权限 %v %v", result, err)
	}
	upload.File.AccessMode = basev1.BaseFileAccessMode_BASE_FILE_ACCESS_MODE_PUBLIC
	_, err = handler(ctx, upload)
	if !errors.IsForbidden(err) {
		t.Fatalf("名册不允许公开上传 %v", err)
	}
	upload.File.AccessMode = basev1.BaseFileAccessMode_BASE_FILE_ACCESS_MODE_AUTHORIZED
	for _, key := range []string{"/data/edu-homework-1/images/2026/12/29", "edu-homework-1\\images\\2026\\12\\29", "edu-homework-1//images/2026/12/29"} {
		upload.File.Path = key
		_, err = handler(ctx, upload)
		if !errors.IsBadRequest(err) {
			t.Fatalf("非标准目录应拒绝 %s %v", key, err)
		}
	}
	for _, record := range records {
		err = db.Create(record).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	upload.File.Path = "avatar/images/2026/12/29"
	_, err = handler(ctx, upload)
	if !errors.IsForbidden(err) {
		t.Fatalf("学生设备不能使用成人上传权限 %v", err)
	}
	tr.operation = basev1.OperationAiToolServiceListAiShortcut
	_, err = handler(ctx, &basev1.ListAiShortcutRequest{})
	if !errors.IsForbidden(err) {
		t.Fatalf("学生设备不能查看助手入口 %v", err)
	}
	var query tool.BaseTool
	query, err = educationQuery(store, appv1.OperationReportMasteryServiceGetToday, "查询今日任务", assistantFixture{}.GetToday)()
	if err != nil {
		t.Fatal(err)
	}
	_, err = query.(tool.InvokableTool).InvokableRun(ctx, `{"student_id":9007199254740993}`)
	if err == nil {
		t.Fatal("进入学生模式后，已有对话也不能继续调用家长工具")
	}
	tr.operation = systemappv1.OperationBaseMenuServiceListBaseMenu
	result, err = handler(ctx, &systemappv1.ListBaseMenuRequest{})
	menu, ok := result.(*systemappv1.ListBaseMenuResponse)
	if err != nil || !ok || len(menu.GetItems()) != 0 {
		t.Fatalf("学生设备刷新时应得到空菜单 %v %v", result, err)
	}
	tr.operation = basev1.OperationNotificationServicePageNotification
	_, err = handler(ctx, &basev1.PageNotificationRequest{})
	if !errors.IsForbidden(err) {
		t.Fatalf("学生设备不能读取成人消息 %v", err)
	}
	tr.operation = appv1.StudentModeSessionService_GetStudyMode_FullMethodName
	result, err = handler(ctx, &appv1.GetStudyModeRequest{})
	if err != nil || result != int32(1) {
		t.Fatalf("学生设备应能读取当前状态 %v %v", result, err)
	}
}
