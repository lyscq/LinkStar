package stun

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"linkstar/modules/stun/model"

	"github.com/pion/stun"
)

// TestRunReturnsAfterCancel 停掉一个打洞服务，Run 要马上返回。
//
// 原来 Run 最后是死等 errCh：保活 goroutine 收到取消后安静地 return nil，
// 什么也不往 errCh 里放；Accept 循环卡在 Accept 上，监听器要等 Run 返回后
// 的 defer 才关 —— 互相等，Run 永远不返回。调度器等 12 秒放弃，旧的监听器、
// STUN 连接一直挂着。网卡一变要把所有服务重启一遍时，每个服务都要白等这 12 秒。
func TestRunReturnsAfterCancel(t *testing.T) {
	stunAddr := startFakeSTUNServer(t)

	oldOutbound, oldService, oldLocalIP := currentOutboundIface.Load(), Runtime.STUNService, Runtime.Network.LocalIP
	t.Cleanup(func() {
		currentOutboundIface.Store(oldOutbound)
		Runtime.STUNService, Runtime.Network.LocalIP = oldService, oldLocalIP
	})
	currentOutboundIface.Store(&OutboundIface{Name: "lo", LocalIP: "127.0.0.1"})
	Runtime.STUNService = &STUNService{BestSTUNServer: stunAddr}
	Runtime.Network.LocalIP = "127.0.0.1"

	ctx, cancel := context.WithCancel(context.Background())
	alive := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- NewSTUNRunner().Run(ctx, STUNRequest{
			ServiceName: "test", TargetIP: "127.0.0.1", InternalPort: 9, Protocol: "tcp",
		}, func(s STUNState) {
			if s.State == STUNAlive {
				select {
				case alive <- struct{}{}:
				default:
				}
			}
		})
	}()

	select {
	case <-alive:
	case err := <-done:
		t.Fatalf("还没打通就返回了: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("5 秒内没打通")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("取消后 2 秒 Run 还没返回")
	}
}

// TestAliveRepeatsOnKeepalive 每轮保活成功都要再报一次 STUNAlive。
//
// 入口重定向 / MC SRV / Webhook 只挂在 STUNAlive 上，且各自带失败冷却。
// 如果 alive 只在建洞时报一次，那么同步一旦失败，5 分钟冷却过后没有任何
// 心跳再触发重试，端口已经漂了、域名还指旧地址，外面一直打不开。
// 这个测试把保活周期调短，确认 alive 会被反复上报。
func TestAliveRepeatsOnKeepalive(t *testing.T) {
	stunAddr := startFakeSTUNServer(t)

	oldOutbound, oldService, oldLocalIP, oldInterval :=
		currentOutboundIface.Load(), Runtime.STUNService, Runtime.Network.LocalIP, healthCheckInterval
	t.Cleanup(func() {
		currentOutboundIface.Store(oldOutbound)
		Runtime.STUNService, Runtime.Network.LocalIP, healthCheckInterval =
			oldService, oldLocalIP, oldInterval
	})
	currentOutboundIface.Store(&OutboundIface{Name: "lo", LocalIP: "127.0.0.1"})
	Runtime.STUNService = &STUNService{BestSTUNServer: stunAddr}
	Runtime.Network.LocalIP = "127.0.0.1"
	healthCheckInterval = 40 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var aliveCount atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- NewSTUNRunner().Run(ctx, STUNRequest{
			ServiceName: "test", TargetIP: "127.0.0.1", InternalPort: 9, Protocol: "tcp",
		}, func(s STUNState) {
			if s.State == STUNAlive {
				aliveCount.Add(1)
			}
		})
	}()

	// 等到建洞那一次 alive 之后，再观察一段时间确认保活又报了多次
	deadline := time.Now().Add(5 * time.Second)
	for aliveCount.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if aliveCount.Load() < 1 {
		t.Fatal("建洞后没有上报 STUNAlive")
	}

	time.Sleep(200 * time.Millisecond)
	got := aliveCount.Load()
	if got < 2 {
		t.Fatalf("保活没有重复上报 STUNAlive：期望 >=2，实际 %d", got)
	}
}

// TestUPnPInitialFailureNotFatal 初始建洞时 UPnP 映射失败不应判死整个隧道。
//
// 路由器 UPnP 服务重启后控制 URL 失效，AddPortMapping 会失败。旧代码在此
// 直接 return err，scheduler 见洞曾活过就按 1min 退避无限重启（刷到 701 次）。
// 现在降级为 warn + 继续建洞，靠保活循环的重建自愈。这里用一个未初始化
// 的网关让 AddPortMapping 必然失败，确认 Run 仍能拿到 STUNAlive、不返回错误。
func TestUPnPInitialFailureNotFatal(t *testing.T) {
	stunAddr := startFakeSTUNServer(t)

	oldOutbound, oldService, oldLocalIP, oldGw :=
		currentOutboundIface.Load(), Runtime.STUNService, Runtime.Network.LocalIP, currentGateway()
	t.Cleanup(func() {
		currentOutboundIface.Store(oldOutbound)
		Runtime.STUNService, Runtime.Network.LocalIP = oldService, oldLocalIP
		setUpnpGateway(oldGw)
	})
	currentOutboundIface.Store(&OutboundIface{Name: "lo", LocalIP: "127.0.0.1"})
	Runtime.STUNService = &STUNService{BestSTUNServer: stunAddr}
	Runtime.Network.LocalIP = "127.0.0.1"
	// 空网关 → AddPortMapping 立刻失败；且错误不是网络类，不会触发重发现风暴
	setUpnpGateway(&model.UpnpGateway{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	alive := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- NewSTUNRunner().Run(ctx, STUNRequest{
			ServiceName: "test", TargetIP: "127.0.0.1", InternalPort: 9,
			Protocol: "tcp", UseUPnP: true,
		}, func(s STUNState) {
			if s.State == STUNAlive {
				select {
				case alive <- struct{}{}:
				default:
				}
			}
		})
	}()

	select {
	case <-alive:
		// UPnP 失败后隧道仍打通，符合预期
	case err := <-done:
		t.Fatalf("UPnP 初始映射失败不应判死隧道，但 Run 返回了: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("5 秒内没有打通隧道")
	}
}

// startFakeSTUNServer 本机起一个 STUN over TCP，把看到的对端地址原样回过去
func startFakeSTUNServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				buf := make([]byte, 1024)
				for {
					n, err := conn.Read(buf)
					if err != nil {
						return
					}
					req := &stun.Message{Raw: append([]byte(nil), buf[:n]...)}
					if req.Decode() != nil {
						return
					}
					peer := conn.RemoteAddr().(*net.TCPAddr)
					resp := stun.MustBuild(
						stun.NewTransactionIDSetter(req.TransactionID),
						stun.BindingSuccess,
						&stun.XORMappedAddress{IP: peer.IP, Port: peer.Port},
					)
					if _, err := conn.Write(resp.Raw); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}
