//go:build !linux && !windows

package redisinstall

import (
	"errors"
	"strings"
)

func registerAndStart(log *strings.Builder) (string, error) {
	return "", errors.New("当前系统不支持自动安装 Redis")
}
