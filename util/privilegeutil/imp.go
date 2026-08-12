package privilegeutil

import (
	"errors"
	"os"
	"runtime"
)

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
	return errors.New("jarmaster 在 Linux 上必须以 root 用户运行，请执行: sudo ./jarmaster-linux-arm64 install && sudo systemctl enable --now jarmaster")
}

// NeedsServicePrivilege reports whether a command changes a system service and
// therefore must run with elevated operating-system privileges.
func NeedsServicePrivilege(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "install", "uninstall", "start", "stop", "restart":
		return true
	default:
		return false
	}
}
