package cert_api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"linkstar/middleware"
	"linkstar/modules/cert"
	"linkstar/modules/cert/model"

	"github.com/gin-gonic/gin"
)

// 搭一条和真实路由同构的 handler 链：query 绑定 + 下载 handler。
// 鉴权在更外层的中间件里，这里只测 handler 自身的行为。
func newDownloadRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(
		"/download",
		middleware.BindQueryMiddleware[CertDownloadRequest],
		CertApi{}.CertDownloadView,
	)
	return r
}

func setupAPICert(t *testing.T, id uint) {
	t.Helper()
	t.Chdir(t.TempDir())

	cr := model.Certificate{
		ID:      id,
		Name:    "家里 NAS",
		Source:  model.SourceSelfSigned,
		Enabled: true,
		Domains: []string{"nas.home.lan"},
	}
	if err := cert.GenerateSelfSigned(cr); err != nil {
		t.Fatalf("生成自签证书失败: %v", err)
	}
	old := cert.Runtime.Config
	cert.Runtime.Config.Certificates = []model.Certificate{cr}
	t.Cleanup(func() { cert.Runtime.Config = old })
}

func TestCertDownloadViewCertAndKey(t *testing.T) {
	setupAPICert(t, 9921)
	r := newDownloadRouter()

	// 证书链
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/download?id=9921&kind=cert", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("下载证书 HTTP = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "-----BEGIN CERTIFICATE-----") {
		t.Errorf("响应体不含证书 PEM: %q", w.Body.String()[:min(len(w.Body.String()), 80)])
	}
	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "fullchain.pem") {
		t.Errorf("Content-Disposition 不是带文件名的附件下载: %q", cd)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("私钥类响应必须 no-store: %q", w.Header().Get("Cache-Control"))
	}

	// 私钥
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/download?id=9921&kind=key", nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("下载私钥 HTTP = %d, body = %s", w2.Code, w2.Body.String())
	}
	if !strings.Contains(w2.Body.String(), "PRIVATE KEY-----") {
		t.Errorf("响应体不含私钥 PEM: %q", w2.Body.String()[:min(len(w2.Body.String()), 80)])
	}
	if !strings.Contains(w2.Header().Get("Content-Disposition"), "privkey.pem") {
		t.Errorf("私钥下载文件名不对: %q", w2.Header().Get("Content-Disposition"))
	}
}

func TestCertDownloadViewBadKind(t *testing.T) {
	setupAPICert(t, 9922)
	r := newDownloadRouter()

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/download?id=9922&kind=account", nil))
	if !strings.Contains(w.Body.String(), "kind 只能是 cert 或 key") {
		t.Errorf("非法 kind 没被拒: %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "PRIVATE KEY") {
		t.Error("非法 kind 竟然返回了私钥内容")
	}
}

func TestCertDownloadViewMissingCert(t *testing.T) {
	setupAPICert(t, 9923)
	r := newDownloadRouter()

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/download?id=7777&kind=cert", nil))
	if !strings.Contains(w.Body.String(), "证书不存在") {
		t.Errorf("不存在的证书没被拒: %s", w.Body.String())
	}
}
