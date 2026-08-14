package rabbitmqutil

import (
	"jarmaster-go/component/chrootrabbitmq"
	"jarmaster-go/component/rabbitmqinstall"
	"jarmaster-go/util/configutil"
	"net"
	"runtime"
	"time"
)

// CheckConnect probes AMQP port (TCP).
func CheckConnect() bool {
	cfg := configutil.GetRabbitMQConfig()
	addr := net.JoinHostPort(cfg.HostOrDefault(), cfg.PortOrDefault())
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// IsDelayedPluginEnabled checks whether the delayed message plugin is enabled.
func IsDelayedPluginEnabled() bool {
	if runtime.GOOS == "linux" {
		return chrootrabbitmq.DelayedPluginEnabled(configutil.GetRabbitMQConfig().ConfPath)
	}
	return rabbitmqinstall.IsDelayedPluginEnabled()
}
