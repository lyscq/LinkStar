package system_api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"linkstar/middleware"

	"github.com/gin-gonic/gin"
)

func newBackupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	app := SystemApi{}
	r.GET("/list", app.BackupListView)
	r.POST("/create", app.BackupCreateView)
	r.GET("/download", middleware.BindQueryMiddleware[BackupDownloadRequest], app.BackupDownloadView)
	r.POST("/restore", app.BackupRestoreView)
	r.DELETE("/", middleware.BindQueryMiddleware[BackupDeleteRequest], app.BackupDeleteView)
	return r
}

type testEnvelope struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
	Msg  string          `json:"msg"`
}

func TestBackupCreateListDownloadDelete(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("config", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("config/authConfig.json", []byte(`{"initialized":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	r := newBackupRouter()

	// 创建
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/create", nil))
	var env testEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Code != 0 {
		t.Fatalf("创建失败: %s", w.Body.String())
	}
	var created struct {
		Name string `json:"name"`
	}
	json.Unmarshal(env.Data, &created)
	if created.Name == "" {
		t.Fatal("创建接口没返回文件名")
	}

	// 列表
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/list", nil))
	if !strings.Contains(w2.Body.String(), created.Name) {
		t.Errorf("列表里没有新备份: %s", w2.Body.String())
	}

	// 下载：必须是 zip 文件流且带附件头
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/download?name="+created.Name, nil))
	if w3.Code != http.StatusOK {
		t.Fatalf("下载 HTTP = %d", w3.Code)
	}
	if !bytes.HasPrefix(w3.Body.Bytes(), []byte("PK\x03\x04")) {
		t.Errorf("下载响应不是 zip: %q", w3.Body.String()[:min(len(w3.Body.String()), 40)])
	}
	cd := w3.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, created.Name) {
		t.Errorf("Content-Disposition 不对: %q", cd)
	}
	if w3.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("备份下载必须 no-store: %q", w3.Header().Get("Cache-Control"))
	}

	// 删除
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, httptest.NewRequest(http.MethodDelete, "/?name="+created.Name, nil))
	if !strings.Contains(w4.Body.String(), `"code":0`) {
		t.Errorf("删除失败: %s", w4.Body.String())
	}
	if _, err := os.Stat(filepath.Join("data", "beifen", created.Name)); !os.IsNotExist(err) {
		t.Error("备份文件没被删掉")
	}
}

func TestBackupDownloadRejectsBadName(t *testing.T) {
	t.Chdir(t.TempDir())
	r := newBackupRouter()

	// 文件名白名单必须挡住路径穿越，否则下载接口就成了任意文件读取
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/download?name=../config/authConfig.json", nil))
	if strings.Contains(w.Body.String(), `"code":0`) {
		t.Errorf("非法文件名竟然成功了: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "不合法") {
		t.Errorf("没给出拒绝原因: %s", w.Body.String())
	}
}

func TestBackupRestoreUpload(t *testing.T) {
	t.Chdir(t.TempDir())
	r := newBackupRouter()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entry, err := zw.Create("config/notifyConfig.json")
	if err != nil {
		t.Fatal(err)
	}
	entry.Write([]byte(`{"message":"restored"}`))
	mf, _ := zw.Create("manifest.json")
	mf.Write([]byte(`{"app":"LinkStar"}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(buf.Bytes())
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/restore", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatalf("还原失败: %s", w.Body.String())
	}
	got, err := os.ReadFile("config/notifyConfig.json")
	if err != nil || string(got) != `{"message":"restored"}` {
		t.Fatalf("还原后文件内容不对: %q, %v", string(got), err)
	}
	if _, err := os.Stat("manifest.json"); !os.IsNotExist(err) {
		t.Error("manifest.json 不应落盘")
	}
}
