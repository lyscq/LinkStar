package proxy

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// PrivilegeStatus 当前进程绑定 1024 以下端口的权限状态。
//
// Supported 表示这个平台有没有自动获取权限的办法；
// Acquired 是实际探测结果，不是配置里的意愿。
type PrivilegeStatus struct {
	Supported   bool   `json:"supported"`
	Acquired    bool   `json:"acquired"`
	NeedRestart bool   `json:"needRestart"`
	Message     string `json:"message"`
}

// PrivilegeState 返回当前是否已经具备特权端口权限。
func PrivilegeState() PrivilegeStatus {
	if probePrivilegedBind() {
		return PrivilegeStatus{Supported: true, Acquired: true, Message: "当前进程已能监听 1024 以下端口"}
	}
	return platformPrivilegeState()
}

// AcquirePrivilege 尝试获取绑定特权端口所需的系统权限。
//
// 权限是操作系统给的，配置文件改不了它，所以这里不做配置落盘；
// 需要重启才能生效时由这里安排旧进程退出，新进程由平台实现拉起。
func AcquirePrivilege() (PrivilegeStatus, error) {
	if probePrivilegedBind() {
		return PrivilegeStatus{Supported: true, Acquired: true, Message: "当前进程已能监听 1024 以下端口"}, nil
	}

	st, err := platformAcquirePrivilege()
	if err != nil {
		return st, err
	}
	logrus.Infof("[proxy] 获取特权端口权限：%s", st.Message)
	if st.NeedRestart {
		// 给 HTTP 响应留一点时间写回去，再让旧进程退出。
		go func() {
			time.Sleep(400 * time.Millisecond)
			os.Exit(0)
		}()
	}
	return st, nil
}

// probePrivilegedBind 用真正的 bind 判断权限，而不是猜用户是不是管理员。
// 容器里 root、Windows 管理员、Linux setcap 都能通过同一个探测。
func probePrivilegedBind() bool {
	// 挑 1021~1023：仍然受特权端口限制，又比 1~3 更少被系统服务占用
	for _, port := range []int{1023, 1022, 1021} {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			_ = ln.Close()
			return true
		}
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "permission denied") ||
			strings.Contains(msg, "forbidden by its access permissions") ||
			strings.Contains(msg, "access is denied") ||
			strings.Contains(msg, "操作不允许") {
			continue
		}
		// 端口被占用之类的非权限错误说明不了权限，换下一个再试
	}
	return false
}

// restartSelf 用当前可执行文件和参数再起一个进程，stdio 继承。
func restartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("重启 LinkStar 失败: %w", err)
	}
	return nil
}
