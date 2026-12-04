package cert

import (
	"fmt"
	"os"
	"strings"
)

// DownloadKind 下载类型：证书链 / 私钥
type DownloadKind string

const (
	DownloadCert DownloadKind = "cert"
	DownloadKey  DownloadKind = "key"
)

// maxDownloadSize 单个 PEM 文件的读取上限（1 MiB）。
// 正常证书链 + 私钥远远小于这个值，限制住是为了不让下载接口变成任意文件读取通道。
const maxDownloadSize = 1 << 20

// BuildDownload 读取某张证书实际生效的证书链或私钥 PEM。
// 返回 (文件内容, 建议文件名, 错误)。
//
// 路径只由服务端保存的证书 ID + 配置定位，不接受调用方传来的路径——
// 即使 source=path 也是取配置里已存好的路径，不给路径穿越留口子。
// 内容再做一次 PEM 头校验，避免接口被当成读取本机任意文本文件的通道。
func BuildDownload(id uint, kind DownloadKind) ([]byte, string, error) {
	cr, ok := Runtime.Find(id)
	if !ok {
		return nil, "", fmt.Errorf("证书不存在")
	}

	certPath, keyPath := effectivePaths(cr)
	target, suffix := certPath, "fullchain.pem"
	if kind == DownloadKey {
		target, suffix = keyPath, "privkey.pem"
	}
	if strings.TrimSpace(target) == "" {
		return nil, "", fmt.Errorf("该证书未配置 %s 路径", suffix)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return nil, "", fmt.Errorf("读取 PEM 文件失败：%w", err)
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("PEM 文件为空，证书可能尚未签发成功")
	}
	if len(data) > maxDownloadSize {
		return nil, "", fmt.Errorf("PEM 文件过大（超过 1 MiB）")
	}
	if !isPEMKind(data, kind) {
		return nil, "", fmt.Errorf("文件内容不是有效的 PEM %s", suffix)
	}

	name := safeDownloadName(cr.Name)
	if name == "" {
		name = fmt.Sprintf("cert-%d", id)
	}
	return data, name + "-" + suffix, nil
}

// isPEMKind 粗校验文件内容确实是对应类型的 PEM。
// 私钥兼容 PKCS#1（RSA PRIVATE KEY）、PKCS#8（PRIVATE KEY）与 EC PRIVATE KEY。
func isPEMKind(data []byte, kind DownloadKind) bool {
	s := string(data)
	if kind == DownloadKey {
		return strings.Contains(s, "PRIVATE KEY-----")
	}
	return strings.Contains(s, "-----BEGIN CERTIFICATE-----")
}

// safeDownloadName 把证书备注名洗成可作文件名的字符串，
// 去掉路径分隔符与控制字符，防止下载文件名被用来做路径穿越或响应头注入。
func safeDownloadName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r >= 0x4e00 && r <= 0x9fff, // 常用汉字
			r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "._")
}
