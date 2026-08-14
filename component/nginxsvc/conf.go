package nginxsvc

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// mainConfName is the only file an external install exposes: such a tree has no
// conf.d the operator agreed on, so the main file is edited directly.
const mainConfName = "nginx.conf"

// confNamePattern keeps the name inside the configuration directory and makes
// sure nginx will actually include it.
var confNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+\.conf$`)

// ConfFile describes one editable configuration file.
type ConfFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// ValidateConfName rejects names that would escape the configuration directory
// or that nginx would not include.
func ValidateConfName(name string) error {
	if !confNamePattern.MatchString(name) {
		return fmt.Errorf("配置文件名只能包含字母、数字、下划线、点和连字符，并以 .conf 结尾")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("非法的配置文件名")
	}
	return nil
}

// ConfPath resolves a configuration file name inside the active layout.
func ConfPath(layout Layout, name string) (string, error) {
	if layout.Mode == ModeNone {
		return "", fmt.Errorf("未检测到可管理的 Nginx 实例")
	}
	if err := ValidateConfName(name); err != nil {
		return "", err
	}
	if layout.ConfMode == ConfModeSingle && name != mainConfName {
		return "", fmt.Errorf("外部 Nginx 只能编辑 %s", mainConfName)
	}
	return filepath.Join(layout.ConfDir, name), nil
}

// Editable reports whether the layout supports adding and removing files. An
// external install only exposes its existing main configuration.
func Editable(layout Layout) bool {
	return layout.Mode != ModeNone && layout.ConfMode == ConfModeDir
}

// ConfFiles lists the configuration files of the active layout, newest name
// order first so the list is stable between refreshes.
func ConfFiles(layout Layout) ([]ConfFile, error) {
	if layout.Mode == ModeNone {
		return nil, fmt.Errorf("未检测到可管理的 Nginx 实例")
	}
	if layout.ConfMode == ConfModeSingle {
		info, err := os.Stat(filepath.Join(layout.ConfDir, mainConfName))
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", mainConfName, err)
		}
		return []ConfFile{describe(info)}, nil
	}

	entries, err := os.ReadDir(layout.ConfDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []ConfFile{}, nil
		}
		return nil, fmt.Errorf("读取配置目录失败: %w", err)
	}
	files := make([]ConfFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || ValidateConfName(entry.Name()) != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, describe(info))
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func describe(info os.FileInfo) ConfFile {
	return ConfFile{
		Name:     info.Name(),
		Size:     info.Size(),
		Modified: info.ModTime().Format(time.DateTime),
	}
}
