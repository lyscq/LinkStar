package routers

import (
	"linkstar/api"
	"linkstar/api/notify_api"
	"linkstar/middleware"

	"github.com/gin-gonic/gin"
)

func NotifyRouters(g *gin.RouterGroup) {
	var app = api.App.NotifyApi

	g.GET(
		"notify/config",
		app.NotifyConfigView,
	)
	g.PUT(
		"notify/config",
		middleware.BindJsonMiddleware[notify_api.NotifySaveRequest],
		app.NotifySaveView,
	)
	g.POST(
		"notify/test",
		middleware.BindJsonMiddleware[notify_api.NotifyTestRequest],
		app.NotifyTestView,
	)
}
