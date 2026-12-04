package cert_api

import (
	"mime"
	"net/http"

	"linkstar/middleware"
	"linkstar/modules/cert"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
)

// CertDownloadRequest 证书下载参数，走 query 串：?id=1&kind=cert|key
type CertDownloadRequest struct {
	ID   uint   `form:"id" binding:"required"`
	Kind string `form:"kind" binding:"required"`
}

// CertDownloadView 下载已签发证书的证书链或私钥 PEM。
//
// 与列表接口不同，这里确实把 PEM 内容放进了响应——这是用户主动的证书/密钥备份导出。
// 三道约束保证它不会被当成任意文件读取通道：
//  1. 挂在 protected 路由组，必须登录；
//  2. 路径只由服务端按证书 ID 定位（见 cert.BuildDownload），不接受调用方传路径；
//  3. kind 只允许 cert / key，内容校验确实是 PEM，且限制 1 MiB。
func (CertApi) CertDownloadView(c *gin.Context) {
	cr := middleware.GetBindRequest[CertDownloadRequest](c)

	kind := cert.DownloadKind(cr.Kind)
	if kind != cert.DownloadCert && kind != cert.DownloadKey {
		res.FailWithMsg("kind 只能是 cert 或 key", c)
		return
	}

	data, filename, err := cert.BuildDownload(cr.ID, kind)
	if err != nil {
		res.FailWithMsg(err.Error(), c)
		return
	}

	// Content-Disposition 用 mime.FormatMediaType 正确编码中文文件名，
	// attachment 强制浏览器下载而不是内联渲染私钥文本。
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	c.Header("Content-Type", "application/x-pem-file; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/x-pem-file; charset=utf-8", data)
}
