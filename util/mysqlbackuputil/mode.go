package mysqlbackuputil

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
	ModeLogical  BackupMode = "logical"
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

func ResolveMode(platform string, target dbutil.Target, requested string) (BackupMode, error) {
	mode := BackupMode(strings.TrimSpace(requested))
	if mode == "" {
		mode = ModeAuto
	}
	if mode != ModeAuto && mode != ModePhysical && mode != ModeLogical {
		return "", fmt.Errorf("MySQL 备份模式必须是 auto、physical 或 logical")
	}
	if platform == "windows" {
		if mode == ModePhysical {
			return "", fmt.Errorf("Windows 仅支持 logical 备份模式")
		}
		return ModeLogical, nil
	}
	if mode == ModeAuto {
		if IsLocalTarget(target) {
			return ModePhysical, nil
		}
		return ModeLogical, nil
	}
	if mode == ModePhysical && !IsLocalTarget(target) {
		return "", fmt.Errorf("physical 备份只支持本机 MySQL，请切换到 logical 模式")
	}
	return mode, nil
}
