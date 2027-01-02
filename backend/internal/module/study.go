package module

import (
	"context"
	"maps"
	"net/http"
	"path"
	"strings"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	basev1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/base/v1"
	systemappv1 "github.com/liujitcn/kratos-admin/backend/api/gen/go/system/app/v1"
	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-core/resource/i18n"
	"github.com/liujitcn/kratos-core/server"
	"github.com/liujitcn/kratos-core/server/middleware/ratelimit"
	appv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/app/v1"
	commonv1 "github.com/liujitcn/kratos-edu/backend/api/gen/go/manager/common/v1"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/assessment"
	"github.com/liujitcn/kratos-edu/backend/internal/biz/manager/relations"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-edu/backend/internal/data/gen/models"
	configv1 "github.com/liujitcn/kratos-kit/api/gen/go/config/v1"
	"github.com/liujitcn/kratos-kit/auth"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authzEngine "github.com/liujitcn/kratos-kit/auth/authz/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/bootstrap"
	"github.com/liujitcn/kratos-kit/cache"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	"google.golang.org/grpc"
)

// educationFiles 阻止本地对象存储公开教育附件。
type educationFiles struct{}

// RegisterGRPC 静态文件不注册 gRPC 服务。
func (educationFiles) RegisterGRPC(grpc.ServiceRegistrar) {}

// RegisterHTTP 禁止绕过业务授权直接访问教育文件和目录。
func (educationFiles) RegisterHTTP(srv *kratoshttp.Server) {
	next := srv.Handler
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.ToLower(path.Clean(strings.ReplaceAll(r.URL.Path, "\\", "/")))
		if key == "/data" || strings.HasPrefix(key, "/data/") && educationFile(key) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RegisterMCP 静态文件不注册 MCP 服务。
func (educationFiles) RegisterMCP(*mcp.Server) {}

// NewHTTPMiddleware 在 Core 身份认证、授权与校验之后检查设备，保留 Admin 路由中间件。
func NewHTTPMiddleware(
	ctx *bootstrap.Context,
	authenticator engine.Authenticator,
	authorizer authzEngine.Engine,
	userToken *authdata.UserToken,
	jwtCfg *configv1.Authentication_Jwt,
	cache cache.Cache,
	catalog *i18n.I18n,
	rateLimitResolver ratelimit.PolicyResolver,
	store *data.Data,
) server.HTTPMiddlewares {
	chain := server.NewHTTPMiddleware(ctx, authenticator, authorizer, userToken, jwtCfg, cache, catalog, rateLimitResolver)
	return append(chain, studyGuard(store))
}

// NewGRPCMiddleware 保证 gRPC 调用遵循与 HTTP 一致的设备限制。
func NewGRPCMiddleware(
	ctx *bootstrap.Context,
	authenticator engine.Authenticator,
	authorizer authzEngine.Engine,
	userToken *authdata.UserToken,
	jwtCfg *configv1.Authentication_Jwt,
	cache cache.Cache,
	catalog *i18n.I18n,
	rateLimitResolver ratelimit.PolicyResolver,
	store *data.Data,
) server.GRPCMiddlewares {
	chain := server.NewGRPCMiddleware(ctx, authenticator, authorizer, userToken, jwtCfg, cache, catalog, rateLimitResolver)
	return append(chain, studyGuard(store))
}

// studyGuard 校验学生设备、共享菜单、收件人和私有附件范围，按客户端筛选助手入口。
func studyGuard(store *data.Data) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			if download, ok := req.(*basev1.DownloadFileRequest); ok && educationFile(download.Path) {
				return nil, errorsx.PermissionDenied("请通过已授权的教育业务查看附件")
			}
			operation := tr.Operation()
			education := strings.HasPrefix(operation, "/manager.app.v1.") || strings.HasPrefix(operation, "/manager.admin.v1.")
			actor, err := auth.FromContext(ctx)
			if err != nil || actor.UserId <= 0 {
				if education {
					return nil, errorsx.Unauthenticated("请重新登录")
				}
				return next(ctx, req)
			}
			scope := educationContext(ctx)
			q := store.Query(scope)
			var mode *models.StudentModeSession
			mode, err = relations.Mode(scope, q, actor.TenantId, actor.UserId)
			if err != nil {
				return nil, err
			}
			if operation == systemappv1.OperationBaseMenuServiceListBaseMenu {
				if mode != nil {
					return &systemappv1.ListBaseMenuResponse{}, nil
				}
				// 移动端公共菜单按版本共享缓存，不能把个人创建者过滤后的空树写入缓存。
				return next(scope, req)
			}
			if mode != nil && !allowedStudyOperation(commonv1.StudyScope(mode.Scope), operation) {
				return nil, errorsx.PermissionDenied("当前设备处于学生模式，请先结束学习并重新登录")
			}
			if education {
				return next(scope, req)
			}
			if operation == basev1.OperationAiToolServiceListAiShortcut {
				var result any
				result, err = next(ctx, req)
				if err != nil {
					return nil, err
				}
				if list, ok := result.(*basev1.ListAiShortcutResponse); ok {
					filterEducationShortcuts(list, tr.RequestHeader().Get("source-client"))
				}
				return result, nil
			}
			// 底座收件箱按当前用户的投递记录授权，系统代发的消息正文与收件人创建者不同。
			switch operation {
			case basev1.OperationNotificationServicePageNotification, basev1.OperationNotificationServiceGetNotification,
				basev1.OperationNotificationServiceListNotificationCategories, basev1.OperationNotificationServiceGetNotificationSummary,
				basev1.OperationNotificationServiceMarkNotificationRead, basev1.OperationNotificationServiceMarkNotificationUnread,
				basev1.OperationNotificationServiceMarkAllNotificationRead, basev1.OperationNotificationServiceArchiveNotification,
				basev1.OperationNotificationServiceRestoreNotification, basev1.OperationNotificationServiceDeleteNotification:
				return next(scope, req)
			}
			var files []*basev1.UploadFileInfo
			switch upload := req.(type) {
			case *basev1.UploadFileRequest:
				files = []*basev1.UploadFileInfo{upload.GetFile()}
			case *basev1.MultiUploadFileRequest:
				files = upload.Files
			}
			for _, file := range files {
				if !educationFile(file.GetPath()) {
					continue
				}
				if file.AccessMode == basev1.BaseFileAccessMode_BASE_FILE_ACCESS_MODE_PUBLIC {
					return nil, errorsx.PermissionDenied("教育附件必须使用私有方式上传")
				}
				if !strings.HasPrefix(file.Path, "edu-") || path.Clean(file.Path) != file.Path || strings.Contains(file.Path, "\\") {
					return nil, errorsx.InvalidArgument("教育文件目录不合法")
				}
				dir, _, _ := strings.Cut(file.Path, "/")
				switch {
				case dir == "edu-roster", dir == "edu-questions":
				case strings.HasPrefix(dir, "edu-homework-"):
					err = assessment.AuthorizePhotoUpload(scope, q, actor.TenantId, actor.UserId, file)
					if err != nil {
						return nil, err
					}
				default:
					return nil, errorsx.InvalidArgument("教育文件目录不合法")
				}
			}
			return next(ctx, req)
		}
	}
}

// educationContext 允许按教育关系跨创建者查询，保留学校、角色和设备会话。
func educationContext(ctx context.Context) context.Context {
	claims, _ := engine.AuthClaimsFromContext(ctx)
	shared := maps.Clone(*claims)
	shared[authdata.ClaimFieldDataScope] = int32(1)
	return engine.ContextWithAuthClaims(ctx, &shared)
}

// allowedStudyOperation 校内设备只允许续答单个任务，家庭设备可使用已授权的学习与复习功能。
func allowedStudyOperation(scope commonv1.StudyScope, operation string) bool {
	if scope != commonv1.StudyScope_STUDY_SCOPE_FAMILY_CHILD && scope != commonv1.StudyScope_STUDY_SCOPE_SCHOOL_TASK {
		return false
	}
	switch operation {
	case appv1.OperationStudentModeSessionServiceGetStudyMode, appv1.OperationStudentModeSessionServiceEndStudyMode,
		appv1.OperationAnswerAttemptServiceStartAttempt, appv1.OperationAnswerAttemptServiceSubmitAttempt,
		appv1.OperationAnswerItemServiceSaveResponse:
		return true
	case appv1.OperationAnswerAttemptServiceGetAttemptFeedback, appv1.OperationAnswerItemServiceExplainItem,
		appv1.OperationSubjectInfoServiceGetStudyCatalog, appv1.OperationQuestionItemServiceListPracticeChoices,
		appv1.OperationPracticePlanServiceCreatePracticePlan, appv1.OperationPracticePlanServicePagePracticePlans,
		appv1.OperationPracticeSessionServiceGetPracticeSession, appv1.OperationPracticeSessionServiceRecordPracticeResult,
		appv1.OperationReviewMistakeServicePageMistakes, appv1.OperationReviewMistakeServiceGetMistake,
		appv1.OperationReviewMistakeServiceSetMistakeCause, appv1.OperationReviewPlanServiceListDueReviews,
		appv1.OperationHomeworkRecipientServicePageChildHomework, appv1.OperationHomeworkRecipientServiceGetChildHomework,
		appv1.OperationExamCandidateServicePageChildExams, appv1.OperationExamCandidateServiceGetExamFeedback,
		appv1.OperationReportMasteryServiceGetToday:
		return scope == commonv1.StudyScope_STUDY_SCOPE_FAMILY_CHILD
	}
	return false
}

// educationFile 同时识别底座浏览器访问路径和对象存储中的相对路径。
func educationFile(value string) bool {
	key := strings.ToLower(path.Clean("/" + strings.ReplaceAll(value, "\\", "/")))
	key = strings.TrimPrefix(key, "/data/")
	key = strings.TrimPrefix(key, "/")
	return key == "edu" || strings.HasPrefix(key, "edu/") || strings.HasPrefix(key, "edu-")
}
