//go:build !windows && !linux

package proxy

import (
	"fmt"
	"os"
)

func platformPrivilegeState() PrivilegeStatus {
	return PrivilegeStatus{Supported: false, Message: "当前系统需要 root 才能监听 1024 以下端口"}
}

func platformAcquirePrivilege() (PrivilegeStatus, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = "linkstar"
	}
	return PrivilegeStatus{Supported: false}, fmt.Errorf(
		"请用 sudo 启动 LinkStar 才能监听 80/443：sudo %q", exe)
}
