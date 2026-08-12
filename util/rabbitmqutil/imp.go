package rabbitmqutil

import (
	"jarmanage-go/component/rabbitmqinstall"
	"jarmanage-go/util/cmdutil"
	"jarmanage-go/util/configutil"
	"net"
	"strings"
	"time"
)

// CheckConnect probes AMQP port (TCP).
func CheckConnect() bool {
	cfg := configutil.GetRabbitMQConfig()
	host := cfg.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port == "" {
		port = "5672"
	}
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// IsDelayedPluginEnabled checks whether the delayed message plugin is enabled.
func IsDelayedPluginEnabled() bool {
	if !rabbitmqinstall.IsInstalled() {
		return false
	}
	bin := rabbitmqinstall.PluginsBin()
	if bin == "" {
		return false
	}
	out := cmdutil.ExecuteCommandWithEnv(rabbitmqinstall.CommandEnv(), bin, "is_enabled", rabbitmqinstall.DelayedPluginID())
	normalized := strings.ToLower(out)
	return strings.Contains(normalized, "[e") || strings.Contains(normalized, " is enabled")
}

func pluginEnv() []string {
	return rabbitmqinstall.CommandEnv()
}
