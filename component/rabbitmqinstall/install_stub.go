//go:build !linux && !windows

package rabbitmqinstall

import (
	"errors"
)

func registerAndStart(i *installer) (string, error) {
	return "", errors.New("当前系统不支持自动安装 RabbitMQ")
}
