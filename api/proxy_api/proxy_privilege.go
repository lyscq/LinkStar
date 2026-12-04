package proxy_api

import (
	"linkstar/modules/proxy"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
)

// ProxyPrivilegeView 获取绑定 80/443 等特权端口所需的系统权限。
//
// 这是一个动作接口，没有请求体：Windows 弹 UAC、Linux 走 pkexec/sudo setcap。
// 权限是系统给的，改配置没用，所以这里不碰 proxyConfig.json。
func (ProxyApi) ProxyPrivilegeView(c *gin.Context) {
	st, err := proxy.AcquirePrivilege()
	if err != nil {
		res.FailWithMsg(err.Error(), c)
		return
	}
	res.Ok(st, st.Message, c)
}
