package module

import (
	"context"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	admin "github.com/liujitcn/kratos-edu/backend/internal/server/manager/admin/v1"
	app "github.com/liujitcn/kratos-edu/backend/internal/server/manager/app/v1"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// TestEducationHTTPRoutes 逐条匹配正式路由，防止路径参数抢先匹配同层的固定路径。
func TestEducationHTTPRoutes(t *testing.T) {
	var operation string
	server := kratoshttp.NewServer(kratoshttp.Middleware(func(middleware.Handler) middleware.Handler {
		return func(ctx context.Context, _ any) (any, error) {
			tr, _ := transport.FromServerContext(ctx)
			operation = tr.Operation()
			return nil, context.Canceled
		}
	}))
	admin.Services{}.RegisterHTTP(server)
	app.Services{}.RegisterHTTP(server)
	param := regexp.MustCompile(`\{[^}]+\}`)
	for _, side := range []string{"admin", "app"} {
		pkg := protoreflect.FullName("manager." + side + ".v1")
		protoregistry.GlobalFiles.RangeFilesByPackage(pkg, func(file protoreflect.FileDescriptor) bool {
			for i := range file.Services().Len() {
				service := file.Services().Get(i)
				for j := range service.Methods().Len() {
					method := service.Methods().Get(j)
					rule := proto.GetExtension(method.Options(), annotations.E_Http).(*annotations.HttpRule).ProtoReflect()
					pattern := rule.WhichOneof(rule.Descriptor().Oneofs().ByName("pattern"))
					url := param.ReplaceAllString(rule.Get(pattern).String(), "1")
					req := httptest.NewRequest(strings.ToUpper(string(pattern.Name())), url, strings.NewReader("{}"))
					req.Header.Set("Content-Type", "application/json")
					resp := httptest.NewRecorder()
					operation = ""
					server.ServeHTTP(resp, req)
					want := "/" + string(service.FullName()) + "/" + string(method.Name())
					if operation != want {
						t.Errorf("%s %s 应匹配 %s，实际为 %s，HTTP %d", req.Method, url, want, operation, resp.Code)
					}
				}
			}
			return true
		})
	}
}
