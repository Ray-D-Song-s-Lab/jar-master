//go:build !linux

package chrootbundle

import "fmt"

// RunInstall is unavailable off Linux: the bundles ship a Debian rootfs that is
// started through chroot and systemd.
func (b Bundle) RunInstall(args func(script string) []string, extraEnv []string, onProgress func(string)) error {
	return fmt.Errorf("当前系统不支持自动安装 %s（%s），仅支持 linux-amd64", b.Label, TargetName())
}
