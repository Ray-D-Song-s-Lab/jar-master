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

// RequireLinuxRoot returns an error when jarmanage is not running as root on Linux.
func RequireLinuxRoot() error {
	if !IsLinux() || IsRoot() {
		return nil
	}
	return errors.New("jarmanage 在 Linux 上必须以 root 用户运行，请执行: sudo ./jarmanage-linux-arm64 install && sudo systemctl enable --now jarmanage")
}
