//go:build linux

package proxy

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func platformPrivilegeState() PrivilegeStatus {
	return PrivilegeStatus{Supported: true, Message: "当前进程没有 CAP_NET_BIND_SERVICE，无法监听 80/443 等特权端口"}
}

func platformAcquirePrivilege() (PrivilegeStatus, error) {
	exe, err := os.Executable()
	if err != nil {
		return PrivilegeStatus{}, fmt.Errorf("获取程序路径失败: %w", err)
	}

	var out []byte
	switch {
	case commandExists("pkexec"):
		out, err = exec.Command("pkexec", "setcap", "cap_net_bind_service=+ep", exe).CombinedOutput()
	case commandExists("sudo"):
		// -n 不能交互，避免后台请求卡在密码提示上
		out, err = exec.Command("sudo", "-n", "setcap", "cap_net_bind_service=+ep", exe).CombinedOutput()
	default:
		return PrivilegeStatus{Supported: true}, fmt.Errorf(
			"系统没有 pkexec 或 sudo，请手动执行：sudo setcap cap_net_bind_service=+ep %q", exe)
	}
	if err != nil {
		return PrivilegeStatus{Supported: true}, fmt.Errorf(
			"设置端口权限失败：%s；可手动执行 sudo setcap cap_net_bind_service=+ep %q",
			strings.TrimSpace(string(out)), exe)
	}

	if err := restartSelf(); err != nil {
		return PrivilegeStatus{Supported: true}, err
	}
	return PrivilegeStatus{
		Supported:   true,
		NeedRestart: true,
		Message:     "已设置 cap_net_bind_service，LinkStar 即将重启",
	}, nil
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
