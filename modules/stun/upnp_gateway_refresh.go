package stun

import (
	"net/url"
	"strings"
	"sync"
	"time"

	"linkstar/modules/stun/model"

	"github.com/sirupsen/logrus"
)

// UPnP 网关 client 内部固化了 SSDP 发现时的控制 URL（形如
// http://192.168.50.1:15156/ctl/IPConn）。路由器重启或 UPnP 服务重开后，
// 这个端口会变，旧 client 就一直 connection refused。原代码只在"出口网卡变化"
// 时重新发现，网关自身抖动无法自愈，于是建洞/重建反复失败、无限重启。
//
// 这里在每次 UPnP 调用遇到"看起来像网关失联"的错误时重新发现网关并重试一次。
// 重新发现很慢（SSDP 广播 + 多个 DCP 的 HTTP 探测），所以做两级保护：
//   - gatewayMu：串行化发现，避免多个隧道服务同时触发一堆重复 SSDP；
//   - 冷却窗口：距离上次成功发现不足 refreshCooldown 时不再重发现，
//     防止一次持续故障把发现风暴打满局域网。
var (
	gatewayRefreshMu sync.Mutex
	lastRefresh      time.Time // 受 gatewayRefreshMu 保护

	refreshCooldown = 30 * time.Second

	// discoverGatewayFunc / selectGatewayFunc 指向真实实现。做成变量是为了单测
	// 能替换成假实现（真发现要发组播、依赖路由器），运行时不会被改动。
	discoverGatewayFunc = DiscoverUPnPGateway
	selectGatewayFunc   = SelectDefaultGateway
)

// gatewayUnreachableErr 判断错误是否"网关失联/控制 URL 失效"一类，值得重新发现网关。
// 只匹配网络/传输层症状；UPnP 协议层业务错误（如 718 端口冲突、724 不支持）
// 重发现网关也救不了，不触发。
func gatewayUnreachableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection refused", // 截图里的症状：控制端口没人监听了
		"connect: connection reset",
		"no such host",
		"i/o timeout",
		"connection timed out",
		"network is unreachable",
		"host is unreachable",
		"soap http request", // goupnp 把 POST 失败统一包成这句
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// refreshUpnpGateway 重新发现 UPnP 网关并替换缓存。
// 返回是否真正执行了发现（冷却期内返回 false）。
// 只有发现到可用网关（DefaultGateway 非空）才替换，避免把好网关换成空壳
// 导致所有隧道一起失去映射能力。
func refreshUpnpGateway(force bool) bool {
	gatewayRefreshMu.Lock()
	defer gatewayRefreshMu.Unlock()

	if !force && !lastRefresh.IsZero() && time.Since(lastRefresh) < refreshCooldown {
		return false
	}
	lastRefresh = time.Now()

	gw := discoverGatewayFunc()
	if gw == nil || gw.DefaultGateway == "" {
		logrus.Warn("重新发现 UPnP 网关：未找到可用网关，保留旧网关")
		return true // 执行了发现，但没换
	}
	selectGatewayFunc(gw)
	Runtime.UpnpGateway = gw
	logrus.Infof("UPnP 网关已重新发现并切换: %s (%s)", gw.DefaultGateway, gwLocation(gw))
	return true
}

// gwLocation 取出当前默认网关的控制 URL，仅用于日志。取不到返回空串。
func gwLocation(gw *model.UpnpGateway) string {
	if gw == nil {
		return ""
	}
	var loc *url.URL
	switch {
	case gw.DefaultV2 != nil:
		loc = gw.DefaultV2.Location
	case gw.DefaultV1 != nil:
		loc = gw.DefaultV1.Location
	case gw.DefaultV2ppp != nil:
		loc = gw.DefaultV2ppp.Location
	case gw.DefaultV1ppp != nil:
		loc = gw.DefaultV1ppp.Location
	}
	if loc == nil {
		return ""
	}
	return loc.String()
}

// currentGateway 并发安全地读取当前网关指针。重发现 goroutine 会替换它，
// 这里必须加锁，否则 go test -race 会报指针读写的 data race。
func currentGateway() *model.UpnpGateway {
	gatewayRefreshMu.Lock()
	defer gatewayRefreshMu.Unlock()
	return Runtime.UpnpGateway
}

// setUpnpGateway 并发安全地替换全局网关（初始化 / 出口网卡变化时调用）。
func setUpnpGateway(gw *model.UpnpGateway) {
	gatewayRefreshMu.Lock()
	defer gatewayRefreshMu.Unlock()
	Runtime.UpnpGateway = gw
}

// withGatewayRetry 执行一次 UPnP 操作；若因网关失联失败，重新发现网关后重试一次。
// 多个隧道服务共用同一个全局网关，重新发现由 gatewayRefreshMu 串行化并带冷却。
func withGatewayRetry(op func(*model.UpnpGateway) error) error {
	err := op(currentGateway())
	if err == nil || !gatewayUnreachableErr(err) {
		return err
	}
	logrus.Warnf("UPnP 网关疑似失联（%v），重新发现后重试一次", err)
	refreshUpnpGateway(false)
	// 冷却期内可能没真的重发现，但重试本身很便宜；用新网关再试一次
	return op(currentGateway())
}
