//go:build windows

package proxy

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func platformPrivilegeState() PrivilegeStatus {
	return PrivilegeStatus{Supported: true, Message: "当前不是管理员，无法监听 80/443 等特权端口"}
}

func platformAcquirePrivilege() (PrivilegeStatus, error) {
	exe, err := os.Executable()
	if err != nil {
		return PrivilegeStatus{}, fmt.Errorf("获取程序路径失败: %w", err)
	}

	// 用 PowerShell 的 -Verb RunAs 弹 UAC，比直接调 ShellExecuteW 少一层指针转换，
	// 而且系统里一定有 PowerShell。用户点「是」之后新进程以管理员权限起来。
	script := fmt.Sprintf("Start-Process -FilePath %s -Verb RunAs", psQuote(exe))
	if args := strings.Join(quoteWindowsArgs(os.Args[1:]), " "); args != "" {
		script += " -ArgumentList " + psQuote(args)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return PrivilegeStatus{Supported: true}, fmt.Errorf(
			"请求管理员权限失败：%s；也可以右键 linkstar-cli.exe 选「以管理员身份运行」",
			strings.TrimSpace(string(out)))
	}

	return PrivilegeStatus{
		Supported:   true,
		NeedRestart: true,
		Message:     "已请求管理员权限，LinkStar 即将重启；请在弹窗中确认",
	}, nil
}

func psQuote(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}

func quoteWindowsArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"") {
			out = append(out, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
		} else {
			out = append(out, a)
		}
	}
	return out
}
