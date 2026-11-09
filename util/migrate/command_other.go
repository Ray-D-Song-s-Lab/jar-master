//go:build !linux

package migrate

import "errors"

func Run([]string) error { return errors.New("迁移命令仅支持 Linux") }
