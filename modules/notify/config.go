package notify

import (
	"os"
	"path"
	"time"

	"linkstar/utils/utilsFile"

	"github.com/sirupsen/logrus"
)

// ConfigPath 通知模块配置文件路径
const ConfigPath = "config/notifyConfig.json"

// DefaultMessage 默认消息模板。字段与 webhook 的 #{key} 一致，
// 三种渠道共用同一份正文，改一处三边都变。
const DefaultMessage = "【LinkStar】服务 #{service_name} 地址已更新\n公网地址：#{address}\n协议：#{protocol}　内网端口：#{internal_port}\n时间：#{updated_at}"

// ReadConfig 读取通知配置，文件不存在或为空时创建默认配置
func ReadConfig() (Config, error) {
	if fi, err := os.Stat(ConfigPath); os.IsNotExist(err) || (fi != nil && fi.Size() == 0) {
		return createConfig()
	}
	cfg, err := utilsFile.ReadJsonFile[Config](ConfigPath)
	if err != nil {
		logrus.Error("Notify Config 读取失败：", err)
		return cfg, err
	}
	normalize(&cfg)
	return cfg, nil
}

// normalize 给老配置补默认值，避免空端口等导致邮件发不出去
func normalize(cfg *Config) {
	if cfg.Message == "" {
		cfg.Message = DefaultMessage
	}
	if cfg.Email.SMTPPort <= 0 {
		cfg.Email.SMTPPort = 465
	}
}

func createConfig() (Config, error) {
	now := time.Now()
	cfg := Config{
		Message:   DefaultMessage,
		CreatedAt: now,
		UpdatedAt: now,
	}
	normalize(&cfg)
	if err := os.MkdirAll(path.Dir(ConfigPath), 0755); err != nil {
		logrus.Error("创建 notify config 目录失败：", err)
		return cfg, err
	}
	if err := utilsFile.WriteJsonFile(ConfigPath, cfg); err != nil {
		logrus.Error("Notify Config 写入失败：", err)
		return cfg, err
	}
	return cfg, nil
}

// SaveConfig 把通知配置写入磁盘（自带更新时间戳）
func SaveConfig(cfg Config) error {
	cfg.UpdatedAt = time.Now()
	if err := utilsFile.WriteJsonFile(ConfigPath, cfg); err != nil {
		logrus.Error("Notify Config 写入失败：", err)
		return err
	}
	return nil
}
