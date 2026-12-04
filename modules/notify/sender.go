package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// httpClient 发通知用的客户端，超时 10 秒——通知失败不该长时间拖住调用方。
var httpClient = &http.Client{Timeout: 10 * time.Second}

// buildReplacer 构造 #{key} -> value 的替换器，和 webhook 保持一致
func buildReplacer(fields map[string]string) *strings.Replacer {
	pairs := make([]string, 0, len(fields)*2)
	for k, v := range fields {
		pairs = append(pairs, "#{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...)
}

// renderMessage 渲染消息正文：用配置模板，空则用默认
func renderMessage(cfg Config, fields map[string]string) string {
	tpl := cfg.Message
	if strings.TrimSpace(tpl) == "" {
		tpl = DefaultMessage
	}
	return buildReplacer(fields).Replace(tpl)
}

// Send 按配置把消息发到所有已启用且配置完整的渠道。
// 各渠道互不牵连：某个失败只记日志，不影响其它渠道，也不向上抛错——
// 通知是附加能力，绝不能因为通知发不出去就把 STUN 主流程带崩。
// 返回每个渠道的结果，供测试发送接口逐条反馈给前端。
func Send(fields map[string]string) []Result {
	cfg := Runtime.Snapshot()
	var results []Result

	if cfg.WeCom.Enabled && strings.TrimSpace(cfg.WeCom.Webhook) != "" {
		if err := sendWeCom(cfg.WeCom.Webhook, renderMessage(cfg, fields)); err != nil {
			results = append(results, Result{Channel: ChannelWeCom, OK: false, Error: err.Error()})
		} else {
			results = append(results, Result{Channel: ChannelWeCom, OK: true})
		}
	}

	if cfg.DingTalk.Enabled && strings.TrimSpace(cfg.DingTalk.Webhook) != "" {
		if err := sendDingTalk(cfg.DingTalk.Webhook, cfg.DingTalk.Secret, renderMessage(cfg, fields)); err != nil {
			results = append(results, Result{Channel: ChannelDingTalk, OK: false, Error: err.Error()})
		} else {
			results = append(results, Result{Channel: ChannelDingTalk, OK: true})
		}
	}

	if cfg.Email.Enabled {
		if err := sendEmail(cfg.Email, renderMessage(cfg, fields)); err != nil {
			results = append(results, Result{Channel: ChannelEmail, OK: false, Error: err.Error()})
		} else {
			results = append(results, Result{Channel: ChannelEmail, OK: true})
		}
	}

	return results
}

// Result 单个渠道的发送结果
type Result struct {
	Channel Channel `json:"channel"`
	OK      bool    `json:"ok"`
	Error   string  `json:"error,omitempty"`
}

// SendTest 只向指定渠道发一条测试消息，用于前端「发送测试」按钮。
// 不检查 Enabled——用户还没启用时也要能测配置对不对。
func SendTest(channel Channel, fields map[string]string) Result {
	cfg := Runtime.Snapshot()
	msg := renderMessage(cfg, fields)

	var err error
	switch channel {
	case ChannelWeCom:
		err = sendWeCom(cfg.WeCom.Webhook, msg)
	case ChannelDingTalk:
		err = sendDingTalk(cfg.DingTalk.Webhook, cfg.DingTalk.Secret, msg)
	case ChannelEmail:
		err = sendEmail(cfg.Email, msg)
	default:
		err = fmt.Errorf("未知通知渠道: %s", channel)
	}
	if err != nil {
		return Result{Channel: channel, OK: false, Error: err.Error()}
	}
	return Result{Channel: channel, OK: true}
}

// sendWeCom 企业微信群机器人：POST {"msgtype":"text","text":{"content":...}}
// 成功判定：HTTP 2xx 且返回 errcode == 0。
func sendWeCom(webhook, content string) error {
	webhook = strings.TrimSpace(webhook)
	if webhook == "" {
		return fmt.Errorf("企业微信 webhook 未配置")
	}
	body, _ := json.Marshal(map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": content},
	})
	respBody, err := postJSON(webhook, body)
	if err != nil {
		return fmt.Errorf("企业微信请求失败: %w", err)
	}
	return checkRobotResp("企业微信", respBody)
}

// sendDingTalk 钉钉群机器人：POST {"msgtype":"text","text":{"content":...}}
// 配了 secret 则按钉钉加签规范在 URL 上追加 timestamp & sign。
// 成功判定：HTTP 2xx 且返回 errcode == 0。
func sendDingTalk(webhook, secret, content string) error {
	webhook = strings.TrimSpace(webhook)
	if webhook == "" {
		return fmt.Errorf("钉钉 webhook 未配置")
	}
	if s := strings.TrimSpace(secret); s != "" {
		var err error
		webhook, err = signDingTalkURL(webhook, s)
		if err != nil {
			return err
		}
	}
	body, _ := json.Marshal(map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": content},
	})
	respBody, err := postJSON(webhook, body)
	if err != nil {
		return fmt.Errorf("钉钉请求失败: %w", err)
	}
	return checkRobotResp("钉钉", respBody)
}

// signDingTalkURL 按钉钉加签规范生成签名并追加到 URL：
// stringToSign = timestamp + "\n" + secret；sign = Base64(HMAC-SHA256(secret, stringToSign))
func signDingTalkURL(webhook, secret string) (string, error) {
	u, err := url.Parse(webhook)
	if err != nil {
		return "", fmt.Errorf("钉钉 webhook 地址无效: %w", err)
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	stringToSign := ts + "\n" + secret
	h := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(h, stringToSign)
	sign := base64.StdEncoding.EncodeToString(h.Sum(nil))

	q := u.Query()
	q.Set("timestamp", ts)
	q.Set("sign", sign)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// postJSON 发一个 JSON POST，返回响应体
func postJSON(url string, body []byte) (string, error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return string(data), fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return string(data), nil
}

// checkRobotResp 企业微信 / 钉钉都返回 {"errcode":0,"errmsg":"ok"}，统一判定
func checkRobotResp(name, respBody string) error {
	var r struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal([]byte(respBody), &r); err != nil {
		// 有些网关回纯文本，无法解析就当成功（HTTP 已经 2xx）
		return nil
	}
	if r.ErrCode != 0 {
		return fmt.Errorf("%s返回错误 errcode=%d: %s", name, r.ErrCode, r.ErrMsg)
	}
	return nil
}

// sendEmail 用 net/smtp 发邮件。
// useTLS=true 走 SSL/TLS（465）；false 时端口 587 先 STARTTLS，其余走明文。
// 用户名密码为空时不认证（本地 relay 场景）。
func sendEmail(cfg EmailConfig, content string) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return fmt.Errorf("SMTP 服务器未配置")
	}
	port := cfg.SMTPPort
	if port <= 0 {
		port = 465
	}
	addr := fmt.Sprintf("%s:%d", host, port)

	from := strings.TrimSpace(cfg.From)
	if from == "" {
		from = cfg.Username
	}
	if from == "" {
		return fmt.Errorf("发件人未配置")
	}
	toList := splitRecipients(cfg.To)
	if len(toList) == 0 {
		return fmt.Errorf("收件人未配置")
	}

	var auth smtp.Auth
	if cfg.Username != "" && cfg.Password != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, host)
	}

	subject := mime.QEncoding.Encode("utf-8", "LinkStar 服务地址通知")
	mail := buildMail(from, toList, subject, content)

	if cfg.UseTLS {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return fmt.Errorf("SMTP TLS 连接失败: %w", err)
		}
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return fmt.Errorf("SMTP 客户端创建失败: %w", err)
		}
		defer client.Close()
		return deliverMail(client, auth, from, toList, mail)
	}

	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("SMTP 连接失败: %w", err)
	}
	defer client.Close()
	// 587 端口先升级加密；PlainAuth 要求加密通道，否则会被 smtp 包拒绝。
	if port == 587 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("SMTP STARTTLS 失败: %w", err)
			}
		}
	}
	return deliverMail(client, auth, from, toList, mail)
}

// deliverMail 完成 SMTP 会话：认证 → MAIL FROM → RCPT TO → DATA
func deliverMail(client *smtp.Client, auth smtp.Auth, from string, to []string, mail []byte) error {
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP 认证失败: %w", err)
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(mail); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

// splitRecipients 解析收件人，支持分号 / 逗号 / 换行分隔，去重去空
func splitRecipients(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == ',' || r == '\n' || r == '\r'
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// buildMail 组装一封带 UTF-8 头的纯文本邮件
func buildMail(from string, to []string, subject, content string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	// 正文里的 \n 统一成 CRLF，符合 RFC 5322
	b.WriteString(strings.ReplaceAll(content, "\r\n", "\n"))
	b.WriteString("\r\n")
	return b.Bytes()
}
