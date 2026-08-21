package postgresbackuputil

import (
	"fmt"
	"net"
	"strings"

	"jarmaster-go/util/dbutil"
)

type BackupMode string

const (
	ModeAuto     BackupMode = "auto"
	ModePhysical BackupMode = "physical"
)

func IsLocalTarget(target dbutil.Target) bool {
	host := strings.TrimSpace(target.Host)
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func ResolveMode(requested string) (BackupMode, error) {
	_, err := NormalizeMode(requested)
	if err != nil {
		return "", err
	}
	return ModePhysical, nil
}

func NormalizeMode(requested string) (BackupMode, error) {
	mode := BackupMode(strings.TrimSpace(requested))
	if mode == "" {
		mode = ModeAuto
	}
	if mode != ModeAuto && mode != ModePhysical {
		return "", fmt.Errorf("PostgreSQL 备份模式必须是 auto 或 physical，logical 暂不支持")
	}
	return mode, nil
}

func IsRemoteTarget(target dbutil.Target) bool {
	return !IsLocalTarget(target)
}
