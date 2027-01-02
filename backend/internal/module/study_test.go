package module

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-kit/bootstrap"
)

// TestEducationFiles 保护教育附件的浏览器路径和对象路径，不影响底座普通文件。
func TestEducationFiles(t *testing.T) {
	server := kratoshttp.NewServer()
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	educationFiles{}.RegisterHTTP(server)
	for _, key := range []string{"edu-roster/docs/1.csv", "edu-questions/docs/2.xlsx", "edu-homework-7/images/3.jpg"} {
		if !educationFile(key) || !educationFile("/data/"+key) {
			t.Fatalf("未识别教育文件 %s", key)
		}
		resp := httptest.NewRecorder()
		server.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/data/"+key, nil))
		if resp.Code != http.StatusNotFound {
			t.Fatalf("教育附件不允许直接访问 %s", key)
		}
	}
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/data/avatar/images/3.jpg", nil))
	if resp.Code != http.StatusOK {
		t.Fatal("普通头像不应受教育附件影响")
	}
}

// studyTransport 传递生成的 gRPC 方法名和请求元数据。
type studyTransport struct {
	grpc.Transport
	operation string
}

// Operation 返回测试中的当前方法。
func (tr *studyTransport) Operation() string { return tr.operation }

// TestStudyMiddleware 验证底座路由中间件与教育默认中间件同时生效，gRPC 也执行身份校验。
func TestStudyMiddleware(t *testing.T) {
	host := &bootstrap.Context{}
	chain := NewHTTPMiddleware(host, nil, nil, nil, nil, nil, nil, nil, nil)
	server := kratoshttp.NewServer(kratoshttp.Middleware(chain...))
	var routed int
	server.Use("/*", func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			routed++
			return next(ctx, req)
		}
	})
	educationFiles{}.RegisterHTTP(server)
	server.Route("/").GET("/public", func(ctx kratoshttp.Context) error {
		kratoshttp.SetOperation(ctx, "/base.v1.PublicService/Read")
		handler := ctx.Middleware(func(context.Context, any) (any, error) { return nil, nil })
		_, err := handler(ctx, nil)
		return err
	})
	appv1.RegisterStudentModeSessionServiceHTTPServer(server, &appv1.UnimplementedStudentModeSessionServiceServer{})
	for url, status := range map[string]int{"/public": http.StatusOK, "/api/v1/app/student/mode": http.StatusUnauthorized} {
		resp := httptest.NewRecorder()
		server.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, url, nil))
		if resp.Code != status {
			t.Fatalf("%s 返回 %d，应为 %d", url, resp.Code, status)
		}
	}
	if routed != 1 {
		t.Fatal("底座路由中间件应仅接收到放行的公开请求")
	}
	tr := &studyTransport{}
	ctx := transport.NewServerContext(t.Context(), tr)
	grpcChain := NewGRPCMiddleware(host, nil, nil, nil, nil, nil, nil, nil, nil)
	handler := middleware.Chain(grpcChain...)(func(context.Context, any) (any, error) {
		t.Fatal("未授权请求不应到达业务")
		return nil, nil
	})
	tr.operation = appv1.StudentModeSessionService_GetStudyMode_FullMethodName
	_, err := handler(ctx, &appv1.GetStudyModeRequest{})
	if !errors.IsUnauthorized(err) {
		t.Fatalf("未登录不应读取学习状态 %v", err)
	}
	tr.operation = basev1.FileService_DownloadFile_FullMethodName
	_, err = handler(ctx, &basev1.DownloadFileRequest{Path: "/data/edu-roster/docs/1.csv"})
	if !errors.IsForbidden(err) {
		t.Fatalf("底座下载不应绕过教育业务授权 %v", err)
	}
}

// TestStudyOperations 用生成的 gRPC 方法名交叉验证 HTTP 白名单及设备范围。
func TestStudyOperations(t *testing.T) {
	for _, tc := range []struct {
		operation      string
		school, family bool
	}{
		{appv1.StudentModeSessionService_GetStudyMode_FullMethodName, true, true},
		{appv1.StudentModeSessionService_EndStudyMode_FullMethodName, true, true},
		{appv1.AnswerAttemptService_StartAttempt_FullMethodName, true, true},
		{appv1.AnswerItemService_SaveResponse_FullMethodName, true, true},
		{appv1.AnswerAttemptService_SubmitAttempt_FullMethodName, true, true},
		{appv1.AnswerAttemptService_GetAttemptFeedback_FullMethodName, false, true},
		{appv1.AnswerItemService_ExplainItem_FullMethodName, false, true},
		{appv1.PracticePlanService_CreatePracticePlan_FullMethodName, false, true},
		{appv1.ReviewPlanService_ListDueReviews_FullMethodName, false, true},
		{appv1.ReportMasteryService_GetToday_FullMethodName, false, true},
		{appv1.ReportClassSummaryService_GetTeacherDesk_FullMethodName, false, false},
		{appv1.ReportClassSummaryService_GetTeacherReport_FullMethodName, false, false},
		{basev1.AiToolService_ListAiShortcut_FullMethodName, false, false},
		{basev1.AiMessageService_SendAiMessage_FullMethodName, false, false},
		{appv1.StudentModeSessionService_OpenStudyMode_FullMethodName, false, false},
		{appv1.AnswerAttachmentService_SubmitHomeworkPhotos_FullMethodName, false, false},
		{appv1.PracticePlanService_UpdatePracticePlan_FullMethodName, false, false},
		{appv1.PracticeSessionService_PrintPractice_FullMethodName, false, false},
		{appv1.StudentProfileService_GetChild_FullMethodName, false, false},
		{basev1.FileService_UploadFile_FullMethodName, false, false},
		{"/manager.app.v1.AnswerItemService/Unknown", false, false},
	} {
		if allowedStudyOperation(commonv1.StudyScope_STUDY_SCOPE_SCHOOL_TASK, tc.operation) != tc.school ||
			allowedStudyOperation(commonv1.StudyScope_STUDY_SCOPE_FAMILY_CHILD, tc.operation) != tc.family ||
			allowedStudyOperation(commonv1.StudyScope_STUDY_SCOPE_UNSPECIFIED, tc.operation) {
			t.Errorf("学生设备授权范围错误 %s", tc.operation)
		}
	}
}
