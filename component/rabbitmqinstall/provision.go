package rabbitmqinstall

import (
	"bytes"
	"encoding/json"
	"fmt"
	"jarmaster-go/util/configutil"
	"net"
	"net/http"
	"net/url"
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
// default_user, but reinstalling over an existing mnesia database keeps the old
// users, so the account is created through the API using guest as a fallback.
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

	if user == "guest" {
		i.progress("警告: 管理接口拒绝了账号 %s，请检查 rabbitmq.conf 中的凭据", user)
		return
	}

	i.progress("账号 %s 尚不存在，尝试用 guest 创建", user)
	if !pingManagement(base, "guest", "guest") {
		i.progress("警告: 账号 %s 与 guest 均无法登录管理接口，请手工执行 rabbitmqctl add_user 后重试", user)
		return
	}
	if err := createUser(base, user, password, cfg.VHostOrDefault()); err != nil {
		i.progress("警告: 创建管理账号失败: %v", err)
		return
	}
	if !pingManagement(base, user, password) {
		i.progress("警告: 账号 %s 已创建但仍无法登录管理接口", user)
		return
	}
	i.progress("已创建管理账号 %s 并授予虚拟主机 %s 的全部权限", user, cfg.VHostOrDefault())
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

func managementRequest(method, urlStr, user, password string, body any) (int, error) {
	var payload *bytes.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		payload = bytes.NewReader(encoded)
	} else {
		payload = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, urlStr, payload)
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(user, password)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: managementTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func pingManagement(base, user, password string) bool {
	status, err := managementRequest(http.MethodGet, base+"/api/whoami", user, password, nil)
	return err == nil && status >= 200 && status < 300
}

func createUser(base, user, password, vhost string) error {
	status, err := managementRequest(http.MethodPut, base+"/api/users/"+url.PathEscape(user),
		"guest", "guest", map[string]any{"password": password, "tags": "administrator"})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("创建用户返回 %d", status)
	}

	permissions := base + "/api/permissions/" + url.PathEscape(vhost) + "/" + url.PathEscape(user)
	status, err = managementRequest(http.MethodPut, permissions, "guest", "guest",
		map[string]any{"configure": ".*", "write": ".*", "read": ".*"})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("授权返回 %d", status)
	}
	return nil
}
