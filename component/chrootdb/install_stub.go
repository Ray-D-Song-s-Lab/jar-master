//go:build !linux

package chrootdb

import "fmt"

// Install is unavailable off Linux: the bundles ship a Debian rootfs that is
// started through chroot and systemd.
func (k Kind) Install(options InstallOptions, onProgress func(string)) (Result, error) {
	return Result{}, fmt.Errorf("当前系统不支持自动安装 %s（%s），仅支持 linux-amd64", k.Label, TargetName())
}
