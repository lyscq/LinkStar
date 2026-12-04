package notify_api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"linkstar/middleware"
	"linkstar/modules/notify"

	"github.com/gin-gonic/gin"
)

// 走一遍 PUT notify/config（绑定中间件 + handler），返回 code 和视图
func putNotifyConfig(t *testing.T, body NotifySaveRequest) (int, notify.ConfigView) {
	t.Helper()
	raw, _ := json.Marshal(body)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.PUT("/c", middleware.BindJsonMiddleware[NotifySaveRequest], NotifyApi{}.NotifySaveView)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/c", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)

	var resp struct {
		Code int               `json:"code"`
		Data notify.ConfigView `json:"data"`
		Msg  string            `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是 JSON: %s", rec.Body.String())
	}
	return resp.Code, resp.Data
}

func TestNotifyConfigViewHidesSecrets(t *testing.T) {
	old := notify.Runtime.Config
	notify.Runtime.Config = notify.Config{
		DingTalk: notify.DingTalkConfig{Enabled: true, Webhook: "https://x", Secret: "SECRET123"},
		Email:    notify.EmailConfig{Enabled: true, Password: "PASS123", SMTPPort: 465},
		Message:  "hello #{service_name}",
	}
	t.Cleanup(func() { notify.Runtime.Config = old })

	v := notify.Runtime.Config.View()
	if v.DingTalk.HasSecret != true || v.Email.HasPass != true {
		t.Errorf("hasSecret / hasPass 标记不对: %+v", v)
	}
	// 明文绝不能出现在视图里
	b, _ := json.Marshal(v)
	if bytes.Contains(b, []byte("SECRET123")) || bytes.Contains(b, []byte("PASS123")) {
		t.Errorf("视图泄露了密钥明文: %s", b)
	}
}

// 每个写配置的测试都换到临时目录，并先建好 config/（SaveConfig 不会自动建目录）
func chdirWithConfigDir(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("config", 0755); err != nil {
		t.Fatalf("建 config 目录失败: %v", err)
	}
}

func TestNotifySaveKeepsSecretWhenBlank(t *testing.T) {
	chdirWithConfigDir(t)
	old := notify.Runtime.Config
	notify.Runtime.Config = notify.Config{
		DingTalk: notify.DingTalkConfig{Secret: "OLDSECRET"},
		Email:    notify.EmailConfig{Password: "OLDPASS"},
	}
	t.Cleanup(func() { notify.Runtime.Config = old })

	body := NotifySaveRequest{}
	body.DingTalk.Enabled = true
	body.DingTalk.Webhook = "https://new"
	body.DingTalk.Secret = "" // 留空 = 沿用
	body.Email.Enabled = true
	body.Email.Password = "" // 留空 = 沿用
	body.Email.SMTPPort = 587

	code, _ := putNotifyConfig(t, body)
	if code != 0 {
		t.Fatalf("保存失败 code=%d", code)
	}
	got := notify.Runtime.Snapshot()
	if got.DingTalk.Secret != "OLDSECRET" {
		t.Errorf("钉钉 secret 被清空了: %q", got.DingTalk.Secret)
	}
	if got.Email.Password != "OLDPASS" {
		t.Errorf("邮箱密码被清空了: %q", got.Email.Password)
	}
	if got.DingTalk.Webhook != "https://new" {
		t.Errorf("webhook 没更新: %q", got.DingTalk.Webhook)
	}
}

func TestNotifySaveDefaults(t *testing.T) {
	chdirWithConfigDir(t)
	old := notify.Runtime.Config
	notify.Runtime.Config = notify.Config{}
	t.Cleanup(func() { notify.Runtime.Config = old })

	body := NotifySaveRequest{} // 全空
	code, _ := putNotifyConfig(t, body)
	if code != 0 {
		t.Fatalf("保存失败 code=%d", code)
	}
	got := notify.Runtime.Snapshot()
	if got.Email.SMTPPort != 465 {
		t.Errorf("默认端口 = %d, want 465", got.Email.SMTPPort)
	}
	if got.Message != notify.DefaultMessage {
		t.Errorf("默认消息模板没补上: %q", got.Message)
	}
}
