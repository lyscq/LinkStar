package routers

import (
	"linkstar/api"
	"linkstar/api/system_api"
	"linkstar/middleware"

	"github.com/gin-gonic/gin"
)

func SystemRouters(g *gin.RouterGroup) {
	var app = api.App.SystemApi

	// 公开：获取版本号
	g.GET("version", app.GetVersion)
}

func SystemRoutersProtected(g *gin.RouterGroup) {
	var app = api.App.SystemApi

	// 运行日志：日志里有内网地址、域名、后端错误，不能公开
	g.GET("system/log/days", app.LogDaysView)
	g.GET("system/log", app.LogListView)
	// 清空全部日志是不可恢复的破坏性操作，必须登录
	g.POST("system/log/clear", app.LogClearView)
	g.GET("system/log/clear-config", app.LogClearConfigView)
	g.PUT(
		"system/log/clear-config",
		middleware.BindJsonMiddleware[system_api.LogClearConfigRequest],
		app.LogClearConfigUpdateView,
	)

	// 备份与还原：备份含明文凭证、私钥等敏感数据，必须登录。
	// 上传还原走 multipart，由 handler 自己解析，不挂 JSON 绑定中间件。
	g.GET("system/backup/list", app.BackupListView)
	g.POST("system/backup/create", app.BackupCreateView)
	g.GET(
		"system/backup/download",
		middleware.BindQueryMiddleware[system_api.BackupDownloadRequest],
		app.BackupDownloadView,
	)
	g.POST("system/backup/restore", app.BackupRestoreView)
	g.DELETE(
		"system/backup",
		middleware.BindQueryMiddleware[system_api.BackupDeleteRequest],
		app.BackupDeleteView,
	)

	// 一键更新：换二进制、重启进程，必须登录
	g.GET("system/update", app.UpdateStatusView)
	g.POST("system/update/check", app.UpdateCheckView)
	g.POST("system/update/install", app.UpdateInstallView)
	g.POST("system/update/upload", app.UpdateUploadView)
	g.PUT(
		"system/update/config",
		middleware.BindJsonMiddleware[system_api.UpdateConfigRequest],
		app.UpdateConfigView,
	)
}
