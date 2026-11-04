package privilegeutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// RecommendedLinuxInstallDir is the absolute directory Linux installs should use.
const RecommendedLinuxInstallDir = "/opt/jarmaster"

// IsLinux reports whether the current OS is Linux.
func IsLinux() bool {
	return runtime.GOOS == "linux"
}

// IsRoot reports whether the process has root privileges.
func IsRoot() bool {
	return os.Geteuid() == 0
}

// RequireLinuxRoot returns an error when jarmaster is not running as root on Linux.
func RequireLinuxRoot() error {
	if !IsLinux() || IsRoot() {
		return nil
	}
	return errors.New("jarmaster 在 Linux 上必须以 root 用户运行，请执行: sudo ./jarmaster-linux-arm64 init")
}

// NeedsServicePrivilege reports whether a command changes a system service and
// therefore must run with elevated operating-system privileges.
func NeedsServicePrivilege(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "init", "install", "uninstall", "start", "stop", "restart":
		return true
	default:
		return false
	}
}

// LinuxInstallDirWarning returns a prompt when the executable is not in
// /opt/jarmaster. Non-Linux systems and correctly placed binaries return "".
func LinuxInstallDirWarning() string {
	if !IsLinux() {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return linuxInstallDirWarningFor(exe)
}

func linuxInstallDirWarningFor(exe string) string {
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Clean(filepath.Dir(exe))
	if dir == RecommendedLinuxInstallDir {
		return ""
	}
	name := filepath.Base(exe)
	return fmt.Sprintf("提示：请将可执行文件放到 /opt/jarmaster 下，例如：sudo install -d -m 755 /opt/jarmaster && sudo install -m 755 %s /opt/jarmaster/%s && cd /opt/jarmaster && sudo ./%s init", exe, name, name)
}
