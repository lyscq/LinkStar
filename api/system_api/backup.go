package system_api

import (
	"io"
	"mime"
	"net/http"
	"os"

	"linkstar/middleware"
	"linkstar/modules/backup"
	"linkstar/utils/res"

	"github.com/gin-gonic/gin"
)

// maxRestoreUpload 上传还原包的上限，和 backup 模块的解压上限保持一致
const maxRestoreUpload = 200 << 20

// BackupDownloadRequest 下载/删除备份时用 query 传文件名
type BackupDownloadRequest struct {
	Name string `form:"name" binding:"required"`
}

// BackupDeleteRequest 删除备份的请求，与下载共用校验规则
type BackupDeleteRequest struct {
	Name string `form:"name" binding:"required"`
}

// BackupListView 列出 data/beifen/ 下已有的备份
func (s *SystemApi) BackupListView(c *gin.Context) {
	list, err := backup.List()
	if err != nil {
		res.FailWithError(err, c)
		return
	}
	res.OkWithData(list, c)
}

// BackupCreateView 创建一份包含全部设置数据的备份
func (s *SystemApi) BackupCreateView(c *gin.Context) {
	name, err := backup.Create()
	if err != nil {
		res.FailWithMsg("备份失败："+err.Error(), c)
		return
	}
	res.OkWithData(gin.H{"name": name}, c)
}

// BackupDownloadView 下载指定备份文件（zip 文件流，不走 JSON 信封）
func (s *SystemApi) BackupDownloadView(c *gin.Context) {
	req := middleware.GetBindRequest[BackupDownloadRequest](c)
	p, err := backup.SafePath(req.Name)
	if err != nil {
		res.FailWithMsg(err.Error(), c)
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		res.FailWithMsg("读取备份失败", c)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": req.Name}))
	c.Header("Content-Type", "application/zip")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/zip", data)
}

// BackupRestoreView 上传备份包并还原设置数据。
// multipart 不走 BindJsonMiddleware，由 handler 自己解析文件流。
func (s *SystemApi) BackupRestoreView(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		res.FailWithMsg("请选择备份文件", c)
		return
	}
	if fh.Size > maxRestoreUpload {
		res.FailWithMsg("备份文件超过 200 MiB", c)
		return
	}
	f, err := fh.Open()
	if err != nil {
		res.FailWithMsg("打开备份文件失败", c)
		return
	}
	defer f.Close()

	n, err := backup.Restore(io.LimitReader(f, maxRestoreUpload+1))
	if err != nil {
		res.FailWithMsg("还原失败："+err.Error(), c)
		return
	}
	// 各模块 Runtime 只在启动时读盘，还原后需重启才会完全生效
	res.OkWithData(gin.H{"files": n}, c)
}

// BackupDeleteView 删除一份已有备份
func (s *SystemApi) BackupDeleteView(c *gin.Context) {
	req := middleware.GetBindRequest[BackupDeleteRequest](c)
	if err := backup.Delete(req.Name); err != nil {
		res.FailWithMsg(err.Error(), c)
		return
	}
	res.OkWithMsg("备份已删除", c)
}
