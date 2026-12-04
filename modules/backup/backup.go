// Package backup 负责把 LinkStar 的全部设置数据打包成备份，并提供还原。
//
// 设计要点：
//   - 备份范围用动态遍历而非硬编码文件清单，将来新增配置模块会自动纳入；
//   - 备份产物放在 data/beifen/，下载/删除时用严格文件名白名单，杜绝任意文件读取；
//   - 还原时逐项校验路径白名单、拒绝 ../ 穿越与符号链接，采用临时文件 + Rename 原子覆盖；
//   - 只做文件读写，不 import 任何业务模块，保持叶子包、无循环依赖。
package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	// BackupDir 备份存放目录（相对进程工作目录）
	BackupDir = "data/beifen"
	// FilePrefix 备份文件名前缀
	FilePrefix = "linkstar-backup-"
	// FileExt 备份文件扩展名
	FileExt = ".zip"
)

// manifestName 备份包内清单，记录生成时间与文件列表，还原时跳过、不落盘
const manifestName = "manifest.json"

const (
	maxRestoreTotal = 200 << 20 // 单个备份包上限 200 MiB
	maxRestoreFile  = 50 << 20  // 包内单个文件上限 50 MiB
)

// backupRoots 备份范围：全部设置数据。
// logs/ 是运行时数据且可能很大，按项目文档不纳入备份；
// data/beifen 自身排除，避免备份套备份。
var backupRoots = []string{
	"config",
	"data/cert",
	"data/icon",
	"data/wallpaper",
}

// nameRe 备份文件名白名单：linkstar-backup-20060102-150405[-N].zip
// 严格格式是为了让下载/删除接口无法被用来访问备份目录之外的文件。
var nameRe = regexp.MustCompile(`^linkstar-backup-\d{8}-\d{6}(?:-\d+)?\.zip$`)

// Info 备份文件元信息，供前端列表展示
type Info struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time string `json:"time"`
}

// manifest 备份包内清单
type manifest struct {
	App       string   `json:"app"`
	CreatedAt string   `json:"createdAt"`
	Files     []string `json:"files"`
}

// Create 创建一份备份，返回备份文件名。
func Create() (string, error) {
	if err := os.MkdirAll(BackupDir, 0755); err != nil {
		return "", fmt.Errorf("创建备份目录失败: %w", err)
	}
	name := nextName()
	tmp := filepath.Join(BackupDir, "."+name+".tmp")
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("创建备份文件失败: %w", err)
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(tmp) // 成功 Rename 后 tmp 已不存在，Remove 无害
	}()

	zw := zip.NewWriter(f)
	files := make([]string, 0, 32)
	for _, root := range backupRoots {
		err := filepath.WalkDir(filepath.FromSlash(root), func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if os.IsNotExist(walkErr) {
					return nil // 目录还没生成过，跳过
				}
				return walkErr
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel := filepath.ToSlash(p)
			h := &zip.FileHeader{
				Name:     rel,
				Method:   zip.Deflate,
				Modified: info.ModTime(),
			}
			h.SetMode(info.Mode().Perm())
			w, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			src, err := os.Open(p)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(w, src)
			src.Close()
			if copyErr != nil {
				return copyErr
			}
			files = append(files, rel)
			return nil
		})
		if err != nil {
			_ = zw.Close()
			return "", fmt.Errorf("遍历 %s 失败: %w", root, err)
		}
	}
	sort.Strings(files)

	// 写入清单：还原时用它判断备份是否属于本系统（缺失也不致命）
	mf, err := zw.Create(manifestName)
	if err != nil {
		_ = zw.Close()
		return "", err
	}
	mb, _ := json.MarshalIndent(manifest{
		App:       "LinkStar",
		CreatedAt: time.Now().Format(time.RFC3339),
		Files:     files,
	}, "", "  ")
	if _, err := mf.Write(mb); err != nil {
		_ = zw.Close()
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	final := filepath.Join(BackupDir, name)
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	logrus.Infof("备份创建成功: %s (%d 个文件)", name, len(files))
	return name, nil
}

// nextName 生成不重名的备份文件名
func nextName() string {
	base := time.Now().Format(FilePrefix + "20060102-150405")
	name := base + FileExt
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(BackupDir, name)); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d%s", base, i, FileExt)
	}
}

// List 列出已有备份，按文件名倒序（新的在前）
func List() ([]Info, error) {
	items := make([]Info, 0)
	entries, err := os.ReadDir(BackupDir)
	if os.IsNotExist(err) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !nameRe.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, Info{
			Name: e.Name(),
			Size: info.Size(),
			Time: info.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name > items[j].Name })
	return items, nil
}

// SafePath 校验备份文件名并返回本机路径。只接受本模块生成的格式，杜绝任意文件读取。
func SafePath(name string) (string, error) {
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("备份文件名不合法")
	}
	p := filepath.Join(BackupDir, name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("备份文件不存在")
	}
	return p, nil
}

// Delete 删除一份备份
func Delete(name string) error {
	p, err := SafePath(name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Restore 从 zip 流还原设置数据，返回还原的文件数。
func Restore(r io.Reader) (int, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxRestoreTotal+1))
	if err != nil {
		return 0, fmt.Errorf("读取备份数据失败: %w", err)
	}
	if int64(len(data)) > maxRestoreTotal {
		return 0, fmt.Errorf("备份文件超过 %d MiB", maxRestoreTotal>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, fmt.Errorf("备份文件不是有效的 zip: %w", err)
	}

	type item struct {
		name string
		data []byte
		mode os.FileMode
	}
	items := make([]item, 0, len(zr.File))
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if name == manifestName {
			continue
		}
		if !safeRestorePath(name) {
			return 0, fmt.Errorf("备份包含非法路径，已拒绝还原: %s", name)
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return 0, fmt.Errorf("备份包含符号链接，已拒绝还原: %s", name)
		}
		if f.UncompressedSize64 > maxRestoreFile {
			return 0, fmt.Errorf("备份内文件过大: %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			return 0, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxRestoreFile+1))
		rc.Close()
		if err != nil {
			return 0, err
		}
		if int64(len(b)) > maxRestoreFile {
			return 0, fmt.Errorf("备份内文件过大: %s", name)
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0644
		}
		items = append(items, item{name: name, data: b, mode: mode})
	}
	if len(items) == 0 {
		return 0, fmt.Errorf("备份里没有可还原的设置数据")
	}

	// 全部校验通过后才开始落盘，避免半途发现非法路径导致改了一半
	for _, it := range items {
		if err := atomicWrite(filepath.FromSlash(it.name), it.data, it.mode); err != nil {
			return 0, fmt.Errorf("还原 %s 失败: %w", it.name, err)
		}
	}
	logrus.Infof("设置还原完成，共 %d 个文件", len(items))
	return len(items), nil
}

// safeRestorePath 只允许还原到备份范围内的普通相对路径。
func safeRestorePath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	cleaned := path.Clean(name)
	if cleaned != name || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return false
	}
	for _, root := range backupRoots {
		if strings.HasPrefix(name, root+"/") {
			return true
		}
	}
	return false
}

// atomicWrite 先写同目录临时文件再 Rename，避免中途失败把原配置写坏
func atomicWrite(rel string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(rel)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".restore-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// Windows 上 Rename 不能覆盖已存在的目标，先删再改名
		_ = os.Remove(rel)
	}
	return os.Rename(tmpName, rel)
}
