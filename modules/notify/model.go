package notify

import (
	"strings"
	"time"
)

// Config 通知设置：三种渠道各自独立开关，消息内容共用一份模板。
//
// 这里存的是「用户配置的凭证」，不是运行态。发通知时按 ID/字段拼消息，
// 密码/密钥只在内存与本地 config/notifyConfig.json 之间流转，不出现在任何列表接口里。
type Config struct {
	WeCom    WeComConfig    `json:"wecom"`
	DingTalk DingTalkConfig `json:"dingtalk"`
	Email    EmailConfig    `json:"email"`

	// Message 消息正文模板，支持 #{key} 占位符（字段与 webhook 相同）。
	// 为空时用 defaultMessage。
	Message string `json:"message"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// WeComConfig 企业微信群机器人。webhook 为完整的机器人 URL（含 ?key=）。
type WeComConfig struct {
	Enabled bool   `json:"enabled"`
	Webhook string `json:"webhook"`
}

// DingTalkConfig 钉钉群机器人。secret 可选，填了则按加签方式计算签名。
type DingTalkConfig struct {
	Enabled bool   `json:"enabled"`
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
}

// EmailConfig SMTP 邮件。To 支持多个收件人，用英文分号或逗号分隔。
type EmailConfig struct {
	Enabled  bool   `json:"enabled"`
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"` // 默认 465（SSL）；587 用 STARTTLS
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
	UseTLS   bool   `json:"useTLS"` // true=SSL/TLS(465)，false=明文/STARTTLS
}

// Channel 通知渠道标识，用于测试发送时指定渠道
type Channel string

const (
	ChannelWeCom    Channel = "wecom"
	ChannelDingTalk Channel = "dingtalk"
	ChannelEmail    Channel = "email"
)

// ChannelView 对前端展示的渠道配置视图：密钥字段只回「是否配置」，不回明文。
type ChannelView struct {
	Enabled bool `json:"enabled"`
}

type WeComView struct {
	Enabled bool   `json:"enabled"`
	Webhook string `json:"webhook"`
}

type DingTalkView struct {
	Enabled   bool   `json:"enabled"`
	Webhook   string `json:"webhook"`
	HasSecret bool   `json:"hasSecret"`
}

type EmailView struct {
	Enabled  bool   `json:"enabled"`
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"`
	Username string `json:"username"`
	From     string `json:"from"`
	To       string `json:"to"`
	UseTLS   bool   `json:"useTLS"`
	HasPass  bool   `json:"hasPass"`
}

// ConfigView 通知设置视图。密码与钉钉 secret 按「留空表示沿用原值」处理，
// 所以这里只回布尔标记，绝不回明文。
type ConfigView struct {
	WeCom    WeComView    `json:"wecom"`
	DingTalk DingTalkView `json:"dingtalk"`
	Email    EmailView    `json:"email"`
	Message  string       `json:"message"`
}

func (c Config) View() ConfigView {
	return ConfigView{
		WeCom: WeComView{
			Enabled: c.WeCom.Enabled,
			Webhook: c.WeCom.Webhook,
		},
		DingTalk: DingTalkView{
			Enabled:   c.DingTalk.Enabled,
			Webhook:   c.DingTalk.Webhook,
			HasSecret: strings.TrimSpace(c.DingTalk.Secret) != "",
		},
		Email: EmailView{
			Enabled:  c.Email.Enabled,
			SMTPHost: c.Email.SMTPHost,
			SMTPPort: c.Email.SMTPPort,
			Username: c.Email.Username,
			From:     c.Email.From,
			To:       c.Email.To,
			UseTLS:   c.Email.UseTLS,
			HasPass:  strings.TrimSpace(c.Email.Password) != "",
		},
		Message: c.Message,
	}
}
