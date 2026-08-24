//go:build !windows

package postgresbackuputil

import (
	"errors"
	"jarmaster-go/util/dbutil"
)

func automaticRestoreCapability(target dbutil.Target) RestoreCapability {
	return RestoreCapability{Reason: "当前平台不是 Windows 原生 PostgreSQL 服务环境"}
}

func validateAutomaticRestoreSource(string, dbutil.Target) error {
	return errors.New("当前平台不支持 Windows PostgreSQL 自动恢复")
}
