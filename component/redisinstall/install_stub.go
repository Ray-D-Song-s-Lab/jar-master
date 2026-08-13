//go:build !windows

package redisinstall

import (
	"errors"
	"strings"
)

// registerAndStart is Windows-only: Linux installs Redis from the chroot bundle
// handled by component/chrootredis, and no other platform is supported.
func registerAndStart(log *strings.Builder) (string, error) {
	return "", errors.New("当前系统不支持自动安装 Redis")
}
