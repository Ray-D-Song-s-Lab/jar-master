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

var localInterfaceAddrs = net.InterfaceAddrs

func IsLocalTarget(target dbutil.Target) bool {
	host := strings.TrimSpace(target.Host)
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := localInterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		var localIP net.IP
		switch value := addr.(type) {
		case *net.IPNet:
			localIP = value.IP
		case *net.IPAddr:
			localIP = value.IP
		}
		if localIP != nil && localIP.Equal(ip) {
			return true
		}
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
