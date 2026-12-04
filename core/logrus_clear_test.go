package core

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

// TestMyhookClear 验证清除日志的三件事：旧内容没了、当天文件重建好、
// 之后还能继续写。用临时目录，不碰真实的 logs/。
func TestMyhookClear(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	hook := &Myhook{logPath: dir}
	// clear() 会重新打开文件；Windows 上句柄没关，TempDir 的清理删不掉文件。
	// 后注册的 Cleanup 先执行，正好在 RemoveAll 之前把句柄关掉。
	t.Cleanup(func() {
		if hook.file != nil {
			_ = hook.file.Close()
		}
		if hook.errFile != nil {
			_ = hook.errFile.Close()
		}
	})

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	logger.AddHook(hook)

	logger.Info("清除前的日志")

	day := time.Now().Format("2006-01-02")
	infoPath := filepath.Join(dir, day, "info.log")
	before, err := os.ReadFile(infoPath)
	if err != nil || !strings.Contains(string(before), "清除前的日志") {
		t.Fatalf("清除前没写进去: %v, %q", err, before)
	}

	if err := hook.clear(); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(infoPath)
	if err != nil {
		t.Fatalf("清除后当天文件没重建: %v", err)
	}
	if strings.Contains(string(after), "清除前的日志") {
		t.Errorf("旧日志还在: %q", after)
	}

	logger.Info("清除后的日志")
	written, err := os.ReadFile(infoPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), "清除后的日志") {
		t.Errorf("清除后写不进去了: %q", written)
	}
}
