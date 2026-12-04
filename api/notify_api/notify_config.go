package notify_api

import (
	"strings"

	"linkstar/middleware"
	"linkstar/modules/notify"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
)

// NotifySaveRequest 通知设置报文。
// secret / password 留空表示沿用旧值——视图接口不回明文，所以前端拿不到原值，
// 只能用这个约定避免"改个开关就把密码清空"。
type NotifySaveRequest struct {
	WeCom struct {
		Enabled bool   `json:"enabled"`
		Webhook string `json:"webhook"`
	} `json:"wecom"`
	DingTalk struct {
		Enabled bool   `json:"enabled"`
		Webhook string `json:"webhook"`
		Secret  string `json:"secret"`
	} `json:"dingtalk"`
	Email struct {
		Enabled  bool   `json:"enabled"`
		SMTPHost string `json:"smtpHost"`
		SMTPPort int    `json:"smtpPort"`
		Username string `json:"username"`
		Password string `json:"password"`
		From     string `json:"from"`
		To       string `json:"to"`
		UseTLS   bool   `json:"useTLS"`
	} `json:"email"`
	Message string `json:"message"`
}

// NotifyConfigView 返回通知设置（密钥字段只回是否配置）
func (NotifyApi) NotifyConfigView(c *gin.Context) {
	res.OkWithData(notify.Runtime.Snapshot().View(), c)
}

// NotifySaveView 保存通知设置
func (NotifyApi) NotifySaveView(c *gin.Context) {
	cr := middleware.GetBindRequest[NotifySaveRequest](c)

	old := notify.Runtime.Snapshot()
	next := notify.Config{
		CreatedAt: old.CreatedAt,
		Message:   cr.Message,
		WeCom: notify.WeComConfig{
			Enabled: cr.WeCom.Enabled,
			Webhook: strings.TrimSpace(cr.WeCom.Webhook),
		},
		DingTalk: notify.DingTalkConfig{
			Enabled: cr.DingTalk.Enabled,
			Webhook: strings.TrimSpace(cr.DingTalk.Webhook),
			Secret:  strings.TrimSpace(cr.DingTalk.Secret),
		},
		Email: notify.EmailConfig{
			Enabled:  cr.Email.Enabled,
			SMTPHost: strings.TrimSpace(cr.Email.SMTPHost),
			SMTPPort: cr.Email.SMTPPort,
			Username: strings.TrimSpace(cr.Email.Username),
			Password: cr.Email.Password, // 密码不做 TrimSpace，避免误改含空格的口令
			From:     strings.TrimSpace(cr.Email.From),
			To:       strings.TrimSpace(cr.Email.To),
			UseTLS:   cr.Email.UseTLS,
		},
	}
	// 留空沿用旧值
	if next.DingTalk.Secret == "" {
		next.DingTalk.Secret = old.DingTalk.Secret
	}
	if next.Email.Password == "" {
		next.Email.Password = old.Email.Password
	}
	if next.Email.SMTPPort <= 0 {
		next.Email.SMTPPort = 465
	}
	if strings.TrimSpace(next.Message) == "" {
		next.Message = notify.DefaultMessage
	}

	if err := notify.Runtime.Update(next); err != nil {
		res.FailWithMsg("保存通知设置失败："+err.Error(), c)
		return
	}
	res.OkWithData(next.View(), c)
}

// NotifyTestRequest 测试发送：指定渠道
type NotifyTestRequest struct {
	Channel notify.Channel `json:"channel" binding:"required"`
}

// testFields 测试消息用的假数据，走和真实通知一样的占位符渲染
var testFields = map[string]string{
	"service_name":  "测试服务",
	"device_name":   "LinkStar",
	"address":       "1.2.3.4:8080",
	"external_ip":   "1.2.3.4",
	"external_port": "8080",
	"ipAddr":        "1.2.3.4:8080",
	"internal_port": "8080",
	"phase":         "运行中",
	"port":          "8080",
	"protocol":      "tcp",
	"service_key":   "test",
	"target_ip":     "192.168.1.10",
	"updated_at":    "测试时间",
}

// NotifyTestView 向单个渠道发送一条测试通知。
// 即使渠道未启用也能测，方便用户配好之后先验证再开开关。
func (NotifyApi) NotifyTestView(c *gin.Context) {
	cr := middleware.GetBindRequest[NotifyTestRequest](c)
	result := notify.SendTest(cr.Channel, testFields)
	if !result.OK {
		res.FailWithMsg(result.Error, c)
		return
	}
	res.OkWithMsg("测试通知已发送", c)
}
