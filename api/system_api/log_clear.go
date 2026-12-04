package system_api

import (
	"linkstar/core"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// LogClearView 清空全部运行日志（所有日期的 info.log / err.log）。
// 这是破坏性操作，路由挂在 protected 组里，必须登录。
func (SystemApi) LogClearView(c *gin.Context) {
	if err := core.ClearLogs(); err != nil {
		res.FailWithMsg("清除日志失败："+err.Error(), c)
		return
	}

	// 必须在 ClearLogs 之后写：这条留痕落在新文件里，
	// 用户刷新页面就能看到，确认清除确实生效了。
	logrus.Info("运行日志已清空")
	res.OkWithMsg("已清除全部日志", c)
}
