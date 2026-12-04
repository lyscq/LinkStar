package notify

import "sync"

// NotifyRuntime 保存通知模块的运行期配置
type NotifyRuntime struct {
	mu     sync.RWMutex
	Config Config
}

// Runtime 通知模块全局运行时
var Runtime = &NotifyRuntime{}

// Snapshot 返回配置的拷贝，可安全脱离锁使用
func (r *NotifyRuntime) Snapshot() Config {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Config
}

// Update 在写锁内更新配置并持久化
func (r *NotifyRuntime) Update(cfg Config) error {
	r.mu.Lock()
	r.Config = cfg
	r.mu.Unlock()
	return SaveConfig(cfg)
}
