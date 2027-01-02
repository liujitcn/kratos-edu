package module

import (
	"net/http"
	"strings"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/liujitcn/kratos-kit/transport/mcp"
	"google.golang.org/grpc"
)

// MobileWeb 为移动端入口提供扫码和照片上传所需的浏览器权限。
type MobileWeb struct{}

// RegisterGRPC 网页策略不注册 gRPC 服务。
func (MobileWeb) RegisterGRPC(grpc.ServiceRegistrar) {}

// RegisterHTTP 在底座设置安全响应头后，仅调整两端入口文档所需的权限。
func (MobileWeb) RegisterHTTP(srv *kratoshttp.Server) {
	next := srv.Handler
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/taro-app", "/taro-app/", "/taro-app/index.html":
			// Taro H5 上传前通过 XMLHttpRequest 读取相册返回的本地对象。
			const csp = "Content-Security-Policy"
			w.Header().Set(csp, strings.Replace(w.Header().Get(csp), "connect-src 'self'", "connect-src 'self' blob:", 1))
			fallthrough
		case "/uni-app", "/uni-app/", "/uni-app/index.html":
			const policy = "Permissions-Policy"
			w.Header().Set(policy, strings.Replace(w.Header().Get(policy), "camera=()", "camera=(self)", 1))
		}
		next.ServeHTTP(w, r)
	})
}

// RegisterMCP 网页策略不注册 MCP 服务。
func (MobileWeb) RegisterMCP(*mcp.Server) {}
