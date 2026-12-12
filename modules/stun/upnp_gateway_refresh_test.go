package stun

import (
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"linkstar/modules/stun/model"

	"github.com/huin/goupnp/dcps/internetgateway2"
)

// 构造一个带 IGDv2 client 的假网关，控制 URL 指向 location。
// 测试里真正的 AddPortMapping 会被换成闭包，不走 SOAP。
func fakeGatewayWithV2(t *testing.T, location string) *model.UpnpGateway {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	c := &internetgateway2.WANIPConnection1{}
	c.Location = u
	return &model.UpnpGateway{V2: []*internetgateway2.WANIPConnection1{c}}
}

func TestGatewayUnreachableErr(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"connection refused", errors.New(`goupnp: error performing SOAP HTTP request: Post "http://192.168.50.1:15156/ctl/IPConn": dial tcp 192.168.50.1:15156: connect: connection refused`), true},
		{"i/o timeout", errors.New("Post http://192.168.50.1:15156/ctl/IPConn: i/o timeout"), true},
		{"no such host", errors.New("dial tcp: lookup router.lan: no such host"), true},
		{"soap http request", errors.New("goupnp: error performing SOAP HTTP request: EOF"), true},
		{"UPnP 业务错误 718 不重发现", errors.New("添加端口映射失败 [IGDv2]: goupnp: SOAP fault 718 Conflict"), false},
		{"UPnP 业务错误 724 不重发现", errors.New("添加端口映射失败 [IGDv2]: SOAP fault 724"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gatewayUnreachableErr(tc.err); got != tc.want {
				t.Errorf("gatewayUnreachableErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// 网关失联时 withGatewayRetry 应触发重新发现，并用新网关重试成功。
func TestWithGatewayRetry_RediscoverAndRetry(t *testing.T) {
	oldGw := currentGateway()
	oldDiscover := discoverGatewayFunc
	oldSelect := selectGatewayFunc
	oldRefresh := lastRefresh
	t.Cleanup(func() {
		setUpnpGateway(oldGw)
		discoverGatewayFunc = oldDiscover
		selectGatewayFunc = oldSelect
		gatewayRefreshMu.Lock()
		lastRefresh = oldRefresh
		gatewayRefreshMu.Unlock()
	})
	// 假网关已经设好 DefaultGateway，选择函数什么都不做即可（避免真实网卡探测）
	selectGatewayFunc = func(gw *model.UpnpGateway) {}

	stale := fakeGatewayWithV2(t, "http://192.168.50.1:15156/ctl/IPConn")
	stale.DefaultGateway = "IGDv2"
	fresh := fakeGatewayWithV2(t, "http://192.168.50.1:18080/ctl/IPConn")
	fresh.DefaultGateway = "IGDv2"
	setUpnpGateway(stale)

	// 单测不碰真实出口网卡检测：假网关已设好 DefaultGateway，选择函数保持原样即可
	discoverCalls := 0
	discoverGatewayFunc = func() *model.UpnpGateway {
		discoverCalls++
		return fresh
	}

	attempts := 0
	err := withGatewayRetry(func(gw *model.UpnpGateway) error {
		attempts++
		if gw == stale {
			return errors.New(`Post "http://192.168.50.1:15156/ctl/IPConn": connect: connection refused`)
		}
		// 新网关（控制 URL 端口变了）重试应成功
		if gw == fresh {
			return nil
		}
		return fmt.Errorf("unexpected gateway: %p", gw)
	})
	if err != nil {
		t.Fatalf("withGatewayRetry 应自愈成功，得到: %v", err)
	}
	if attempts != 2 {
		t.Errorf("应执行 2 次（旧网关失败 + 新网关重试），实际 %d", attempts)
	}
	if discoverCalls != 1 {
		t.Errorf("应重新发现 1 次网关，实际 %d", discoverCalls)
	}
	if currentGateway() != fresh {
		t.Error("全局网关应被替换为重新发现的新网关")
	}
}

// 非网关类错误（UPnP 业务错误）不应触发重新发现。
func TestWithGatewayRetry_SkipsBusinessError(t *testing.T) {
	oldDiscover := discoverGatewayFunc
	oldGw := currentGateway()
	t.Cleanup(func() {
		discoverGatewayFunc = oldDiscover
		setUpnpGateway(oldGw)
	})

	discoverCalls := 0
	discoverGatewayFunc = func() *model.UpnpGateway {
		discoverCalls++
		return nil
	}
	bizErr := errors.New("SOAP fault 718 Conflict: 端口已被占用")
	err := withGatewayRetry(func(gw *model.UpnpGateway) error { return bizErr })
	if !errors.Is(err, bizErr) {
		t.Errorf("业务错误应原样返回，得到: %v", err)
	}
	if discoverCalls != 0 {
		t.Errorf("业务错误不应触发网关重新发现，实际调用 %d 次", discoverCalls)
	}
}

// 重新发现有冷却：短时间内不重复发 SSDP；force=true 可绕过。
func TestRefreshUpnpGatewayCooldown(t *testing.T) {
	oldDiscover := discoverGatewayFunc
	oldRefresh := lastRefresh
	oldCooldown := refreshCooldown
	t.Cleanup(func() {
		discoverGatewayFunc = oldDiscover
		refreshCooldown = oldCooldown
		gatewayRefreshMu.Lock()
		lastRefresh = oldRefresh
		gatewayRefreshMu.Unlock()
	})
	refreshCooldown = 5 * time.Minute

	discoverCalls := 0
	discoverGatewayFunc = func() *model.UpnpGateway {
		discoverCalls++
		return nil // 发现不到网关，不应替换
	}
	gatewayRefreshMu.Lock()
	lastRefresh = time.Time{} // 清零，允许首次发现
	gatewayRefreshMu.Unlock()

	if !refreshUpnpGateway(false) {
		t.Fatal("首次重发现应执行")
	}
	if discoverCalls != 1 {
		t.Errorf("首次应发现 1 次，实际 %d", discoverCalls)
	}
	if refreshUpnpGateway(false) {
		t.Error("冷却期内不应再次发现")
	}
	if discoverCalls != 1 {
		t.Errorf("冷却期内发现次数不应增加，实际 %d", discoverCalls)
	}
	if !refreshUpnpGateway(true) {
		t.Error("force=true 应绕过冷却执行发现")
	}
	if discoverCalls != 2 {
		t.Errorf("force 后应累计发现 2 次，实际 %d", discoverCalls)
	}
}
