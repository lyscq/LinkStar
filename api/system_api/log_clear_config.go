package system_api

import (
	"linkstar/core"
	"linkstar/middleware"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
)

// LogClearConfigRequest 清除设置请求体。用 string 接收再交给 core 校验，
// 这样非法值能给出中文提示，而不是 gin 的英文绑定错误。
type LogClearConfigRequest struct {
	Mode   string `json:"mode"`
	Period string `json:"period"`
}

// LogClearConfigView 读取日志清除方式（手动 / 自动）与自动保留周期。
func (SystemApi) LogClearConfigView(c *gin.Context) {
	res.OkWithData(core.ReadLogClearConfig(), c)
}

// LogClearConfigUpdateView 保存清除设置。切成自动时立刻清一遍过期日志，
// 用户点完保存就能在日期下拉框里看到效果，不用等下一个 10 分钟。
func (SystemApi) LogClearConfigUpdateView(c *gin.Context) {
	cr := middleware.GetBindRequest[LogClearConfigRequest](c)
	cfg := core.LogClearConfig{
		Mode:   core.LogClearMode(cr.Mode),
		Period: core.LogClearPeriod(cr.Period),
	}
	if err := core.SaveLogClearConfig(cfg); err != nil {
		res.FailWithMsg(err.Error(), c)
		return
	}
	if cfg.Mode == core.LogClearAuto {
		core.CleanExpiredLogs()
	}
	res.OkWithData(core.ReadLogClearConfig(), c)
}
