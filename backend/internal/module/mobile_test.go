package module

import (
	"net/http"
	"net/http/httptest"
	"testing"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

// TestMobileWeb 验证仅移动端入口可请求同源相机，仅家长端可读取本地上传对象。
func TestMobileWeb(t *testing.T) {
	server := kratoshttp.NewServer()
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	MobileWeb{}.RegisterHTTP(server)
	for _, url := range []string{"/admin", "/api/v1/base/file", "/taro-app/app.js", "/data/avatar", "/taro-app", "/taro-app/", "/taro-app/index.html", "/uni-app", "/uni-app/"} {
		resp := httptest.NewRecorder()
		resp.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		resp.Header().Set("Content-Security-Policy", "script-src 'self'; connect-src 'self' https: wss:; object-src 'none'")
		server.Handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, url, nil))
		camera := "camera=()"
		connect := "connect-src 'self'"
		switch url {
		case "/taro-app", "/taro-app/", "/taro-app/index.html":
			connect += " blob:"
			fallthrough
		case "/uni-app", "/uni-app/":
			camera = "camera=(self)"
		}
		if got := resp.Result().Header.Get("Permissions-Policy"); got != camera+", microphone=(), geolocation=()" {
			t.Errorf("%s 相机权限异常 %s", url, got)
		}
		if got := resp.Result().Header.Get("Content-Security-Policy"); got != "script-src 'self'; "+connect+" https: wss:; object-src 'none'" {
			t.Errorf("%s 上传策略异常 %s", url, got)
		}
	}
}
