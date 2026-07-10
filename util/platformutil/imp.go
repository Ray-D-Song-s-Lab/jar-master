package platformutil

import (
	"os"
	"runtime"
	"strings"
	"sync"
)

// 平台常量（对应 Java 中的 DepolyPlatform）
const (
	UnDefined      = "UnDefined"
	Windows        = "Windows"
	LinuxRedHat    = "LinuxRedHat"
	LinuxCentOS    = "LinuxCentOS"
	LinuxOpenEuler = "LinuxOpenEuler"
	LinuxEuler     = "LinuxEuler"
	LinuxFedora    = "LinuxFedora"
	LinuxKylin     = "LinuxKylin"
	LinuxUOS       = "LinuxUOS"
	LinuxAnolis    = "LinuxAnolis"
	LinuxUbuntu    = "LinuxUbuntu"
	LinuxDebian    = "LinuxDebian"
	LinuxArch      = "LinuxArch"
)

var (
	platformName string
	once         sync.Once
)

// GetDepolyPlatform 返回当前部署平台的标识字符串（懒加载并缓存）
func GetDepolyPlatform() string {
	once.Do(func() {
		platformName = detectPlatform()
	})
	return platformName
}

// detectPlatform 探测具体 Linux 发行版，或识别 Windows
func detectPlatform() string {
	goos := runtime.GOOS
	if goos == "windows" {
		return Windows
	}
	if goos != "linux" {
		return UnDefined
	}

	// 先尝试 /etc/system-release
	data, err := os.ReadFile("/etc/system-release")
	if err == nil {
		result := strings.TrimSpace(string(data))
		if result != "" {
			switch {
			case strings.HasPrefix(result, "Red Hat"):
				return LinuxRedHat
			case strings.HasPrefix(result, "CentOS"):
				return LinuxCentOS
			case strings.HasPrefix(result, "openEuler"):
				return LinuxOpenEuler
			case strings.Contains(result, "EulerOS"):
				return LinuxEuler
			case strings.HasPrefix(result, "Fedora"):
				return LinuxFedora
			case strings.HasPrefix(result, "Kylin"):
				return LinuxKylin
			case strings.HasPrefix(result, "UOS") || strings.HasPrefix(result, "UnionTech"):
				return LinuxUOS
			case strings.HasPrefix(result, "Anolis"):
				return LinuxAnolis
			}
		}
	}

	// 再尝试 /etc/issue
	data, err = os.ReadFile("/etc/issue")
	if err == nil {
		result := strings.TrimSpace(string(data))
		if result != "" {
			switch {
			case strings.HasPrefix(result, "Ubuntu"):
				return LinuxUbuntu
			case strings.HasPrefix(result, "Debian"):
				return LinuxDebian
			case strings.HasPrefix(result, "Arch"):
				return LinuxArch
			}
		}
	}
	return UnDefined
}
