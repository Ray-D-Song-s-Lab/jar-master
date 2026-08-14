package rabbitmqinstall

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const brokerReadyWait = 60 * time.Second

func CommandEnv() []string {
	home := ServerHome()
	erl := erlangHome()
	path := os.Getenv("PATH")
	if runtime.GOOS == "windows" {
		path = filepath.Join(home, "sbin") + ";" + filepath.Join(erl, "bin") + ";" + path
	} else {
		path = filepath.Join(home, "sbin") + ":" + filepath.Join(erl, "bin") + ":" + path
	}
	env := []string{
		"RABBITMQ_HOME=" + home,
		"RABBITMQ_CONFIG_FILE=" + strings.TrimSuffix(confPath(), ".conf"),
		"PATH=" + path,
	}
	if runtime.GOOS == "windows" {
		dataDir := filepath.Join(InstallPath(), "data")
		if abs, err := filepath.Abs(dataDir); err == nil {
			env = append(env, "RABBITMQ_BASE="+abs)
		}
	} else {
		// jarmaster runs as root on Linux, but systemd can expose HOME as
		// "/" or leave it unset. RabbitMQ's Elixir CLI and Erlang cookie
		// lookup both require root's actual home directory.
		env = append(env, "HOME=/root")
		if _, err := os.Stat(erl); err == nil {
			env = append(env, "ERLANG_HOME="+erl)
		}
		dataDir := filepath.Join(InstallPath(), "data")
		if abs, err := filepath.Abs(dataDir); err == nil {
			env = append(env, "RABBITMQ_MNESIA_BASE="+abs)
		}
		env = append(env, "RABBITMQ_NODENAME=rabbit@localhost")
	}
	return env
}

func isTCPPortOpen(host, port string) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func writeEnabledPlugins(i *installer) error {
	home := ServerHome()
	if home == "" {
		return fmt.Errorf("未找到 RabbitMQ 安装目录")
	}
	plugins := []string{
		"rabbitmq_management",
		"rabbitmq_management_agent",
		DelayedPluginID(),
	}
	content := fmt.Sprintf("[%s].\n", strings.Join(plugins, ","))
	target := enabledPluginsPath(home)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("创建 enabled_plugins 目录失败: %w", err)
	}
	if err := os.WriteFile(target, []byte(content), 0644); err != nil {
		return fmt.Errorf("写入 enabled_plugins 失败: %w", err)
	}
	i.progress("已写入 enabled_plugins: %s", strings.Join(plugins, ", "))
	return nil
}

func enabledPluginsPath(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(InstallPath(), "data", "enabled_plugins")
	}
	return filepath.Join(home, "etc", "rabbitmq", "enabled_plugins")
}

func waitForBrokerReady(i *installer, port string) error {
	if port == "" {
		port = "5672"
	}
	i.progress("等待 RabbitMQ AMQP 端口 %s 就绪，最多 %s...", port, brokerReadyWait.Round(time.Second))
	deadline := time.Now().Add(brokerReadyWait)
	waitStarted := time.Now()
	attempt := 0
	for time.Now().Before(deadline) {
		attempt++
		if isTCPPortOpen("127.0.0.1", port) {
			i.progress("AMQP 端口 %s 已就绪（第 %d 次探测）", port, attempt)
			i.trace("端口等待总耗时=%s", time.Since(waitStarted).Round(time.Millisecond))
			return nil
		}
		if attempt == 1 || attempt%10 == 0 {
			i.progress("仍在等待 AMQP 端口 %s...（第 %d 次探测）", port, attempt)
			i.traceDiag()
		}
		time.Sleep(3 * time.Second)
	}
	i.traceDiag()
	return fmt.Errorf("RabbitMQ AMQP 端口 %s 未在预期时间内就绪", port)
}

func verifyDelayedPlugin(i *installer) error {
	home := ServerHome()
	if home == "" {
		return fmt.Errorf("未找到 RabbitMQ 安装目录")
	}
	target := enabledPluginsPath(home)
	data, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("读取 enabled_plugins 失败: %w", err)
	}
	content := strings.TrimSpace(string(data))
	if !strings.Contains(content, DelayedPluginID()) {
		return fmt.Errorf("enabled_plugins 未包含 %s: %s", DelayedPluginID(), content)
	}
	i.progress("延时消息插件已启用（enabled_plugins: %s）", content)
	return nil
}
