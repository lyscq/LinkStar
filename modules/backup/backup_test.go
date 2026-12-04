package backup

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// buildZip 构造一个内存中的 zip，供还原安全测试使用
func buildZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCreateAndRestoreRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())

	want := map[string]string{
		"config/authConfig.json":       `{"initialized":true}`,
		"config/notifyConfig.json":     `{"message":"hi"}`,
		"data/cert/1/fullchain.pem":    "CERT",
		"data/cert/1/privkey.pem":      "KEY",
		"data/icon/123.svg":            "<svg/>",
		"data/wallpaper/456.jpg":       "IMG",
	}
	for p, content := range want {
		writeTestFile(t, p, content)
	}
	// logs 不该被备份
	writeTestFile(t, "logs/2026-12-04/info.log", "runtime log")

	name, err := Create()
	if err != nil {
		t.Fatalf("Create 失败: %v", err)
	}
	if !nameRe.MatchString(name) {
		t.Fatalf("备份文件名不合法: %q", name)
	}

	// 校验压缩包内容：刚好是 6 个设置文件 + 一份清单，不含日志
	zf, err := os.Open(filepath.Join(BackupDir, name))
	if err != nil {
		t.Fatal(err)
	}
	info, _ := zf.Stat()
	zr, err := zip.NewReader(zf, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(b)
	}
	zf.Close()
	if len(got) != len(want)+1 {
		t.Errorf("打包文件数不对: got %d, want %d", len(got), len(want)+1)
	}
	if _, ok := got[manifestName]; !ok {
		t.Error("缺少 manifest.json")
	}
	if _, ok := got["logs/2026-12-04/info.log"]; ok {
		t.Error("logs 不应被备份")
	}
	for p, content := range want {
		if got[p] != content {
			t.Errorf("备份内容 %s 不对: got %q", p, got[p])
		}
	}

	// 先把备份读进内存，再破坏原文件（备份本身也在 data/ 下，一起删掉才模拟真实还原）
	packed, err := os.ReadFile(filepath.Join(BackupDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll("config"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll("data"); err != nil {
		t.Fatal(err)
	}
	n, err := Restore(bytes.NewReader(packed))
	if err != nil {
		t.Fatalf("Restore 失败: %v", err)
	}
	if n != len(want) {
		t.Errorf("还原文件数不对: got %d, want %d", n, len(want))
	}
	for p, content := range want {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("还原后缺少 %s: %v", p, err)
			continue
		}
		if string(b) != content {
			t.Errorf("还原后 %s 内容不对: got %q", p, string(b))
		}
	}
}

func TestSafeRestorePath(t *testing.T) {
	cases := map[string]bool{
		"config/authConfig.json":    true,
		"data/cert/1/fullchain.pem": true,
		"data/icon/123.svg":         true,
		"data/wallpaper/456.jpg":    true,
		"config/../data/cert/x":     false, // 规范化后与原名不一致
		"../config/authConfig.json": false, // 穿越出工作目录
		"/config/authConfig.json":   false, // 绝对路径
		"config\\..\\evil":          false, // 反斜杠穿越
		"logs/2026-12-04/info.log":  false, // 不在备份范围
		"data/beifen/evil.zip":      false, // 备份目录自身
		"config":                    false, // 不是文件
		"":                          false,
	}
	for name, want := range cases {
		if got := safeRestorePath(name); got != want {
			t.Errorf("safeRestorePath(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestRestoreRejectsTraversal(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "config/authConfig.json", "original")

	evil := buildZip(t, map[string]string{
		"config/../../evil.txt":     "hacked",
		"config/authConfig.json":    "overwritten",
		manifestName:                `{"app":"LinkStar"}`,
	})
	if _, err := Restore(bytes.NewReader(evil)); err == nil {
		t.Fatal("含 ../ 穿越的备份应被拒绝")
	}
	// 校验失败时不应写入任何文件
	b, err := os.ReadFile("config/authConfig.json")
	if err != nil || string(b) != "original" {
		t.Fatalf("校验失败时不应改动原文件: %q, %v", string(b), err)
	}
	if _, err := os.Stat("evil.txt"); !os.IsNotExist(err) {
		t.Error("不应写出穿越路径的文件")
	}
}

func TestRestoreRejectsNonZip(t *testing.T) {
	if _, err := Restore(bytes.NewBufferString("not a zip")); err == nil {
		t.Fatal("非 zip 数据应被拒绝")
	}
}

func TestSafePathAndList(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := SafePath("../config/authConfig.json"); err == nil {
		t.Error("非法文件名应被拒绝")
	}
	if _, err := SafePath("linkstar-backup-20260101-000000.zip"); err == nil {
		t.Error("不存在的备份应被拒绝")
	}

	name, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	got, err := SafePath(name)
	if err != nil || got == "" {
		t.Fatalf("SafePath 失败: %q, %v", got, err)
	}
	items, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != name {
		t.Fatalf("List 结果不对: %+v", items)
	}

	// 备份目录里的杂项文件不应出现在列表
	writeTestFile(t, filepath.Join(BackupDir, "notes.txt"), "junk")
	items, _ = List()
	if len(items) != 1 {
		t.Errorf("List 应只返回合法备份，got %d", len(items))
	}

	if err := Delete(name); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}
	items, _ = List()
	if len(items) != 0 {
		t.Errorf("Delete 后列表应为空，got %d", len(items))
	}
}
