package notify

import (
	"fmt"

	"linkstar/core"

	"github.com/sirupsen/logrus"
)

// InitNotify 初始化通知模块配置，并注册退出时持久化
func InitNotify() error {
	cfg, err := ReadConfig()
	if err != nil {
		return fmt.Errorf("读取通知配置失败: %w", err)
	}
	Runtime.mu.Lock()
	Runtime.Config = cfg
	Runtime.mu.Unlock()

	core.OnShutdown(func() {
		Runtime.mu.RLock()
		snapshot := Runtime.Config
		Runtime.mu.RUnlock()
		if err := SaveConfig(snapshot); err != nil {
			logrus.Error("保存通知配置失败：", err)
		}
	})
	return nil
}
