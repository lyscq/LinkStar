package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestBuildReplacer(t *testing.T) {
	r := buildReplacer(map[string]string{"service_name": "网站", "address": "1.2.3.4:8080"})
	got := r.Replace("#{service_name} @ #{address} / #{missing}")
	want := "网站 @ 1.2.3.4:8080 / #{missing}"
	if got != want {
		t.Errorf("replacer = %q, want %q", got, want)
	}
}

func TestRenderMessage(t *testing.T) {
	cfg := Config{Message: "服务 #{service_name} -> #{address}"}
	fields := map[string]string{"service_name": "nas", "address": "10.0.0.1:1234"}
	if got := renderMessage(cfg, fields); got != "服务 nas -> 10.0.0.1:1234" {
		t.Errorf("renderMessage = %q", got)
	}
	if got := renderMessage(Config{}, fields); !strings.Contains(got, "nas") {
		t.Errorf("空模板应使用默认消息且含字段: %q", got)
	}
}

func TestSplitRecipients(t *testing.T) {
	in := "a@example.com; b@example.com,c@example.com\n; a@example.com ;  "
	got := splitRecipients(in)
	want := []string{"a@example.com", "b@example.com", "c@example.com"}
	if len(got) != len(want) {
		t.Fatalf("splitRecipients = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSignDingTalkURL(t *testing.T) {
	webhook := "https://oapi.dingtalk.com/robot/send?access_token=abc"
	signed, err := signDingTalkURL(webhook, "SEC123")
	if err != nil {
		t.Fatalf("signDingTalkURL: %v", err)
	}
	u, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("parse signed url: %v", err)
	}
	if u.Query().Get("access_token") != "abc" {
		t.Errorf("原有 query 丢了: %s", signed)
	}
	if u.Query().Get("timestamp") == "" || u.Query().Get("sign") == "" {
		t.Errorf("签名参数不全: %s", signed)
	}
	// 两次签名应不同（时间戳毫秒级），且 sign 是 base64
	if signed2, _ := signDingTalkURL(webhook, "SEC123"); signed2 == signed {
		t.Log("两次签名相同（同一毫秒内，可接受）")
	}
}

func TestCheckRobotResp(t *testing.T) {
	if err := checkRobotResp("钉钉", `{"errcode":0,"errmsg":"ok"}`); err != nil {
		t.Errorf("errcode=0 应成功: %v", err)
	}
	if err := checkRobotResp("钉钉", `{"errcode":310000,"errmsg":"sign not match"}`); err == nil {
		t.Error("errcode!=0 应报错")
	}
	if err := checkRobotResp("钉钉", `plain text ok`); err != nil {
		t.Errorf("非 JSON 响应按成功处理: %v", err)
	}
}

func TestSendWeCom(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &gotBody)
		if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("Content-Type = %q", ct)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	if err := sendWeCom(srv.URL, "hello"); err != nil {
		t.Fatalf("sendWeCom: %v", err)
	}
	mt, ok := gotBody["msgtype"].(string)
	if !ok || mt != "text" {
		t.Errorf("msgtype = %v", gotBody["msgtype"])
	}
	text, ok := gotBody["text"].(map[string]any)
	if !ok || text["content"] != "hello" {
		t.Errorf("text = %v", gotBody["text"])
	}
}

func TestSendWeComError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":93000,"errmsg":"invalid webhook url"}`))
	}))
	defer srv.Close()

	err := sendWeCom(srv.URL, "hello")
	if err == nil || !strings.Contains(err.Error(), "93000") {
		t.Errorf("应返回 errcode 错误: %v", err)
	}
}

func TestSendResultIsolation(t *testing.T) {
	// 只有企业微信启用且 webhook 有效，钉钉/邮件关闭，
	// Send 应只产生一条企业微信结果，且不受其它渠道影响。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	old := Runtime.Config
	Runtime.Config = Config{
		Message:   "#{service_name}",
		WeCom:     WeComConfig{Enabled: true, Webhook: srv.URL},
		DingTalk:  DingTalkConfig{Enabled: false},
		Email:     EmailConfig{Enabled: false},
	}
	t.Cleanup(func() { Runtime.Config = old })

	results := Send(map[string]string{"service_name": "test"})
	if len(results) != 1 {
		t.Fatalf("结果数 = %d, want 1: %+v", len(results), results)
	}
	if results[0].Channel != ChannelWeCom || !results[0].OK {
		t.Errorf("结果 = %+v", results[0])
	}
}
