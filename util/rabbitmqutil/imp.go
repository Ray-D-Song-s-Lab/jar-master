package rabbitmqutil

import (
	"jarmaster-go/component/rabbitmqinstall"
	"jarmaster-go/util/configutil"
	"net"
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
	return rabbitmqinstall.IsDelayedPluginEnabled()
}
