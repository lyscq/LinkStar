package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// LogClearMode 日志清除方式：manual 只在页面点按钮时清，auto 按保留周期自动清旧日志。
type LogClearMode string

const (
	LogClearManual LogClearMode = "manual"
	LogClearAuto   LogClearMode = "auto"
)

// LogClearPeriod 自动清除的保留周期，对应页面上的 1周 / 半月 / 月 / 年。
type LogClearPeriod string

const (
	LogClearWeek      LogClearPeriod = "week"
	LogClearHalfMonth LogClearPeriod = "halfMonth"
	LogClearMonth     LogClearPeriod = "month"
	LogClearYear      LogClearPeriod = "year"
)

// LogClearConfig 日志清除设置，落盘在 config/logClearConfig.json。
type LogClearConfig struct {
	Mode      LogClearMode   `json:"mode"`
	Period    LogClearPeriod `json:"period"`
	UpdatedAt string         `json:"updatedAt,omitempty"`
}

// 这几个变量做成可改的而不是 const，纯粹为了让测试能把配置和数据放到临时目录。
// 生产运行时它们就是下面这几个默认值。
var (
	logClearConfigPath = "config/logClearConfig.json"
	logRetentionRoot   = defaultLogPath
	retentionInterval  = 10 * time.Minute
)

var (
	logClearMu  sync.RWMutex
	logClearCfg = LogClearConfig{Mode: LogClearManual, Period: LogClearWeek}
)

func defaultLogClearConfig() LogClearConfig {
	return LogClearConfig{Mode: LogClearManual, Period: LogClearWeek}
}

// normalize 兼容老配置：缺字段按默认补，不因为升级就改变用户预期。
func (c *LogClearConfig) normalize() {
	if c.Mode == "" {
		c.Mode = LogClearManual
	}
	if c.Period == "" {
		c.Period = LogClearWeek
	}
}

func (c LogClearConfig) valid() bool {
	switch c.Mode {
	case LogClearManual, LogClearAuto:
	default:
		return false
	}
	switch c.Period {
	case LogClearWeek, LogClearHalfMonth, LogClearMonth, LogClearYear:
	default:
		return false
	}
	return true
}

// ReadLogClearConfig 返回当前日志清除设置的快照。
func ReadLogClearConfig() LogClearConfig {
	logClearMu.RLock()
	defer logClearMu.RUnlock()
	return logClearCfg
}

// InitLogRetention 载入配置并启动自动清理。
// 启动先跑一次，避免设备重启后旧日志还留着等第一个 10 分钟。
func InitLogRetention() {
	cfg, err := loadLogClearConfig()
	if err != nil {
		// 文件不存在是首次运行；格式坏了也不要让日志功能起不来
		if !os.IsNotExist(err) {
			logrus.Warnf("读取日志清除配置失败，使用默认设置：%v", err)
		}
	} else {
		logClearMu.Lock()
		logClearCfg = cfg
		logClearMu.Unlock()
	}

	go func() {
		CleanExpiredLogs()
		ticker := time.NewTicker(retentionInterval)
		defer ticker.Stop()
		for range ticker.C {
			CleanExpiredLogs()
		}
	}()
}

func loadLogClearConfig() (LogClearConfig, error) {
	data, err := os.ReadFile(logClearConfigPath)
	if err != nil {
		return defaultLogClearConfig(), err
	}
	var cfg LogClearConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultLogClearConfig(), fmt.Errorf("解析日志清除配置失败: %w", err)
	}
	cfg.normalize()
	if !cfg.valid() {
		return defaultLogClearConfig(), fmt.Errorf("日志清除配置里的模式或周期不合法")
	}
	return cfg, nil
}

// SaveLogClearConfig 校验并写回设置，成功后立即更新内存里的快照。
func SaveLogClearConfig(cfg LogClearConfig) error {
	cfg.normalize()
	if !cfg.valid() {
		return fmt.Errorf("清除方式只能是 manual 或 auto，周期只能是 week / halfMonth / month / year")
	}
	cfg.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := os.MkdirAll(filepath.Dir(logClearConfigPath), 0755); err != nil {
		return fmt.Errorf("创建日志清除配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化日志清除配置失败: %w", err)
	}
	if err := os.WriteFile(logClearConfigPath, data, 0644); err != nil {
		return fmt.Errorf("写入日志清除配置失败: %w", err)
	}
	logClearMu.Lock()
	logClearCfg = cfg
	logClearMu.Unlock()
	return nil
}

// CleanExpiredLogs 自动模式下删掉早于保留周期的日期目录。
// 只删严格匹配 YYYY-MM-DD 的目录，今天的目录永远不动——写入 hook 正持有它的句柄。
func CleanExpiredLogs() {
	cfg := ReadLogClearConfig()
	if cfg.Mode != LogClearAuto {
		return
	}
	now := time.Now()
	cutoff := retentionCutoff(cfg.Period, now)
	if cutoff.IsZero() {
		return
	}
	today := now.Format("2006-01-02")

	entries, err := os.ReadDir(logRetentionRoot)
	if err != nil {
		// 还没写过日志，不是错误
		return
	}
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if len(name) != 10 || name == today {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", name, time.Local)
		if err != nil || day.After(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(logRetentionRoot, name)); err != nil {
			logrus.Warnf("自动清除旧日志失败 %s: %v", name, err)
			continue
		}
		removed++
	}
	if removed > 0 {
		logrus.Infof("自动清除运行日志：保留最近 %s，已删除 %d 天的目录", cfg.Period, removed)
	}
}

func retentionCutoff(period LogClearPeriod, now time.Time) time.Time {
	switch period {
	case LogClearWeek:
		return now.AddDate(0, 0, -7)
	case LogClearHalfMonth:
		return now.AddDate(0, 0, -15)
	case LogClearMonth:
		return now.AddDate(0, -1, 0)
	case LogClearYear:
		return now.AddDate(-1, 0, 0)
	}
	return time.Time{}
}
