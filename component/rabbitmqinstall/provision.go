package rabbitmqinstall

import (
	"jarmaster-go/util/configutil"
	"net"
	"net/http"
	"time"
)

// This file talks to the management HTTP API directly instead of reusing
// util/rabbitmqutil: that package already imports this one (for
// IsDelayedPluginEnabled), so depending on it here would create a cycle.

const (
	managementWait    = 60 * time.Second
	managementTimeout = 5 * time.Second
)

// provisionUser makes sure the configured account can reach the management
// API. On a first install the account already exists because rabbitmq.conf set
// default_user. Existing instances must already have the configured admin
// account; old accounts are not migrated.
//
// Failures are reported but never abort the install: the broker itself is up,
// and the RabbitMQ page shows a dedicated "management unreachable" panel with
// recovery instructions.
func provisionUser(i *installer, cfg configutil.RabbitMQConfig) {
	user := cfg.UserOrDefault()
	password := cfg.PasswordOrDefault()
	port := cfg.ManagementPortOrDefault()

	if !waitForManagementPort(i, port) {
		i.progress("管理端口 %s 未就绪，跳过账号校验，可稍后在页面上重试连接", port)
		return
	}

	base := "http://" + net.JoinHostPort("127.0.0.1", port)
	if pingManagement(base, user, password) {
		i.progress("管理接口账号 %s 可用", user)
		return
	}

	i.progress("警告: 管理接口无法使用账号 %s 登录；已有实例不会迁移旧账号，请确认 admin 密码后重试", user)
}

func waitForManagementPort(i *installer, port string) bool {
	deadline := time.Now().Add(managementWait)
	attempt := 0
	for time.Now().Before(deadline) {
		attempt++
		if isTCPPortOpen("127.0.0.1", port) {
			return true
		}
		if attempt == 1 {
			i.progress("等待 RabbitMQ 管理端口 %s 就绪...", port)
		}
		time.Sleep(3 * time.Second)
	}
	return false
}

func pingManagement(base, user, password string) bool {
	req, err := http.NewRequest(http.MethodGet, base+"/api/whoami", nil)
	if err != nil {
		return false
	}
	req.SetBasicAuth(user, password)
	client := &http.Client{Timeout: managementTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
