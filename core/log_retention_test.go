package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupRetentionTest(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	oldPath, oldRoot, oldCfg := logClearConfigPath, logRetentionRoot, logClearCfg
	logClearConfigPath = filepath.Join(dir, "config", "logClearConfig.json")
	logRetentionRoot = filepath.Join(dir, "logs")
	logClearCfg = defaultLogClearConfig()
	t.Cleanup(func() {
		logClearConfigPath = oldPath
		logRetentionRoot = oldRoot
		logClearCfg = oldCfg
	})
}

func makeLogDay(t *testing.T, day string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(logRetentionRoot, day), 0755); err != nil {
		t.Fatalf("创建日志日期目录失败: %v", err)
	}
}

func hasLogDay(t *testing.T, day string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(logRetentionRoot, day))
	return err == nil
}

func TestRetentionCutoff(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name   string
		period LogClearPeriod
		want   string
	}{
		{name: "一周", period: LogClearWeek, want: "2026-11-27"},
		{name: "半月", period: LogClearHalfMonth, want: "2026-11-19"},
		{name: "一个月", period: LogClearMonth, want: "2026-11-04"},
		{name: "一年", period: LogClearYear, want: "2025-12-04"},
		{name: "未知周期不裁剪", period: LogClearPeriod("bad"), want: "0001-01-01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retentionCutoff(tc.period, now).Format("2006-01-02"); got != tc.want {
				t.Fatalf("截止日期 = %s，期望 %s", got, tc.want)
			}
		})
	}
}

func TestCleanExpiredLogs(t *testing.T) {
	day := func(daysAgo int) string {
		return time.Now().AddDate(0, 0, -daysAgo).Format("2006-01-02")
	}

	cases := []struct {
		name       string
		mode       LogClearMode
		period     LogClearPeriod
		daysAgo    []int
		shouldKeep map[int]bool
	}{
		{
			name:       "手动模式什么都不删",
			mode:       LogClearManual,
			period:     LogClearWeek,
			daysAgo:    []int{0, 8, 40},
			shouldKeep: map[int]bool{0: true, 8: true, 40: true},
		},
		{
			name:       "自动一周只删七天前",
			mode:       LogClearAuto,
			period:     LogClearWeek,
			daysAgo:    []int{0, 2, 8, 40},
			shouldKeep: map[int]bool{0: true, 2: true},
		},
		{
			name:       "自动一个月保留十天",
			mode:       LogClearAuto,
			period:     LogClearMonth,
			daysAgo:    []int{0, 10, 40},
			shouldKeep: map[int]bool{0: true, 10: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupRetentionTest(t)
			if err := os.MkdirAll(logRetentionRoot, 0755); err != nil {
				t.Fatalf("创建日志根目录失败: %v", err)
			}
			for _, n := range tc.daysAgo {
				makeLogDay(t, day(n))
			}
			// 形状不对的目录不能碰，避免误删用户放在 logs 下的其他东西
			makeLogDay(t, "2026-1-2")

			if err := SaveLogClearConfig(LogClearConfig{Mode: tc.mode, Period: tc.period}); err != nil {
				t.Fatalf("保存配置失败: %v", err)
			}
			CleanExpiredLogs()

			for _, n := range tc.daysAgo {
				got := hasLogDay(t, day(n))
				if want := tc.shouldKeep[n]; got != want {
					t.Errorf("%d 天前的日志存在=%v，期望 %v", n, got, want)
				}
			}
			if !hasLogDay(t, "2026-1-2") {
				t.Error("非日期格式的目录被误删")
			}
		})
	}
}

func TestLoadLogClearConfigCompatibility(t *testing.T) {
	cases := []struct {
		name       string
		content    string
		wantMode   LogClearMode
		wantPeriod LogClearPeriod
		wantErr    bool
	}{
		{name: "老配置缺字段补默认", content: `{}`, wantMode: LogClearManual, wantPeriod: LogClearWeek},
		{name: "只填模式补默认周期", content: `{"mode":"auto"}`, wantMode: LogClearAuto, wantPeriod: LogClearWeek},
		{name: "完整配置原样读回", content: `{"mode":"auto","period":"month"}`, wantMode: LogClearAuto, wantPeriod: LogClearMonth},
		{name: "非法模式报错", content: `{"mode":"oops"}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupRetentionTest(t)
			if err := os.MkdirAll(filepath.Dir(logClearConfigPath), 0755); err != nil {
				t.Fatalf("创建配置目录失败: %v", err)
			}
			if err := os.WriteFile(logClearConfigPath, []byte(tc.content), 0644); err != nil {
				t.Fatalf("写配置失败: %v", err)
			}
			cfg, err := loadLogClearConfig()
			if (err != nil) != tc.wantErr {
				t.Fatalf("读取配置 err=%v，期望报错=%v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if cfg.Mode != tc.wantMode || cfg.Period != tc.wantPeriod {
				t.Fatalf("配置 = %+v，期望 mode=%s period=%s", cfg, tc.wantMode, tc.wantPeriod)
			}
		})
	}
}
