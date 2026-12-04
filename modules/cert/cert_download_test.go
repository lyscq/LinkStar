package cert

import (
	"os"
	"strings"
	"testing"

	"linkstar/modules/cert/model"
)

// 准备一张真的签过、PEM 已落盘的自签证书，返回可用的证书 ID。
func setupDownloadedCert(t *testing.T, id uint, name string) {
	t.Helper()
	t.Chdir(t.TempDir())

	cr := model.Certificate{
		ID:      id,
		Name:    name,
		Source:  model.SourceSelfSigned,
		Enabled: true,
		Domains: []string{"nas.home.lan"},
	}
	if err := GenerateSelfSigned(cr); err != nil {
		t.Fatalf("生成自签证书失败: %v", err)
	}
	// BuildDownload 走 Runtime.Find，需要把这张证书放进快照
	old := Runtime.Config
	Runtime.Config.Certificates = []model.Certificate{cr}
	t.Cleanup(func() { Runtime.Config = old })
}

func TestBuildDownloadCertAndKey(t *testing.T) {
	setupDownloadedCert(t, 9911, "家里 NAS")

	certData, certName, err := BuildDownload(9911, DownloadCert)
	if err != nil {
		t.Fatalf("下载证书链失败: %v", err)
	}
	if !strings.Contains(string(certData), "-----BEGIN CERTIFICATE-----") {
		t.Errorf("证书链内容没有 PEM 证书头: %q", certData[:min(len(certData), 80)])
	}
	if certName != "家里_NAS-fullchain.pem" {
		t.Errorf("证书下载文件名不对: %q", certName)
	}

	keyData, keyName, err := BuildDownload(9911, DownloadKey)
	if err != nil {
		t.Fatalf("下载私钥失败: %v", err)
	}
	if !strings.Contains(string(keyData), "PRIVATE KEY-----") {
		t.Errorf("私钥内容没有 PEM 私钥头: %q", keyData[:min(len(keyData), 80)])
	}
	if keyName != "家里_NAS-privkey.pem" {
		t.Errorf("私钥下载文件名不对: %q", keyName)
	}

	if string(certData) == string(keyData) {
		t.Error("证书链和私钥内容相同，拿错了文件")
	}
}

func TestBuildDownloadMissingCert(t *testing.T) {
	setupDownloadedCert(t, 9912, "测试")

	if _, _, err := BuildDownload(9999, DownloadCert); err == nil {
		t.Error("不存在的证书应该报错")
	}
}

func TestBuildDownloadRejectsNonPEM(t *testing.T) {
	setupDownloadedCert(t, 9913, "测试")

	// 把私钥文件内容改成普通文本，必须被拒，防止接口被当任意文件读取通道
	_, keyPath := managedPaths(9913)
	if err := os.WriteFile(keyPath, []byte("this is not a pem file"), 0600); err != nil {
		t.Fatalf("覆盖私钥文件失败: %v", err)
	}
	if _, _, err := BuildDownload(9913, DownloadKey); err == nil {
		t.Error("非 PEM 内容应该被拒绝下载")
	}
}

func TestSafeDownloadName(t *testing.T) {
	cases := map[string]string{
		"家里 NAS":       "家里_NAS",
		"a/b\\c:d":     "a_b_c_d",
		"..":           "",
		"*.example.com": "example.com",
	}
	for in, want := range cases {
		if got := safeDownloadName(in); got != want {
			t.Errorf("safeDownloadName(%q) = %q, want %q", in, got, want)
		}
	}
}
