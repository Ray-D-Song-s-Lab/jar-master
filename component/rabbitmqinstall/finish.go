package rabbitmqinstall

import (
	"fmt"
	"jarmaster-go/util/configutil"
	"net"
	"os"
	"strings"
	"time"
)

// FinishResult holds post-install verification state.
type FinishResult struct {
	Host                 string
	Port                 string
	Available            bool
	DelayedPluginEnabled bool
}

// FinishInstall saves connection settings and verifies broker availability.
func FinishInstall(cfg configutil.RabbitMQConfig) (FinishResult, error) {
	host := "127.0.0.1"
	port := cfg.Port
	if port == "" {
		port = "5672"
	}
	// The installer provisions the management plugin and the account from the
	// same configuration, so a fresh install can be managed without extra input.
	if err := configutil.UpdateRabbitMQConnection(host, port, cfg.ManagementPortOrDefault(),
		cfg.UserOrDefault(), cfg.PasswordOrDefault(), cfg.VHostOrDefault()); err != nil {
		return FinishResult{}, fmt.Errorf("保存配置失败: %w", err)
	}
	result := FinishResult{
		Host:                 host,
		Port:                 port,
		Available:            checkAMQPConnect(host, port),
		DelayedPluginEnabled: isDelayedPluginInConfig(),
	}
	if !result.Available {
		return result, fmt.Errorf("安装完成但 AMQP 连接失败")
	}
	if !result.DelayedPluginEnabled {
		return result, fmt.Errorf("安装完成但延时插件未在 enabled_plugins 中启用")
	}
	return result, nil
}

func isDelayedPluginInConfig() bool {
	return IsDelayedPluginEnabled()
}

// IsDelayedPluginEnabled reports whether delayed plugin is listed in enabled_plugins.
func IsDelayedPluginEnabled() bool {
	home := ServerHome()
	if home == "" {
		return false
	}
	data, err := os.ReadFile(enabledPluginsPath(home))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), DelayedPluginID())
}

func checkAMQPConnect(host, port string) bool {
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "5672"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
