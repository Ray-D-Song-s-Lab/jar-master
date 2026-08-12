package rabbitmqinstall

import (
	"fmt"
	"jarmanage-go/util/cmdutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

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
		// jarmanage runs as root on Linux, but systemd can expose HOME as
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
		if hostname, err := os.Hostname(); err == nil {
			env = append(env, "RABBITMQ_NODENAME=rabbit@"+strings.Split(hostname, ".")[0])
		}
	}
	return env
}

func ctlBin() string {
	home := ServerHome()
	name := "rabbitmqctl"
	if runtime.GOOS == "windows" {
		name = "rabbitmqctl.bat"
	}
	return filepath.Join(home, "sbin", name)
}

func runWithEnv(bin string, args ...string) string {
	return cmdutil.ExecuteCommandWithEnv(CommandEnv(), bin, args...)
}

func runWithEnvTimeout(timeout time.Duration, bin string, args ...string) string {
	return cmdutil.ExecuteCommandWithEnvTimeout(timeout, CommandEnv(), bin, args...)
}

func summarizeProbeOutput(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return "命令未输出内容"
	}
	summary := strings.TrimSpace(lines[0])
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "epmd reports:") {
			return summary + "；" + line
		}
	}
	return summary
}

func isPluginEnabledOutput(output string) bool {
	normalized := strings.ToLower(output)
	return strings.Contains(normalized, "[e") || strings.Contains(normalized, " is enabled")
}

func enableDelayedPlugin(i *installer) error {
	home := ServerHome()
	if home == "" {
		return fmt.Errorf("未找到 RabbitMQ 安装目录")
	}
	i.progress("等待 RabbitMQ 启动，最多等待 2 分钟...")
	var last string
	started := false
	for attempt := 1; attempt <= 36; attempt++ {
		i.progress("启动探测 %d/36：执行 rabbitmqctl await_startup（单次最多 20 秒）", attempt)
		last = runWithEnvTimeout(20*time.Second, ctlBin(), "await_startup", "--timeout", "5")
		lower := strings.ToLower(last)
		if strings.Contains(last, "Error") || strings.Contains(lower, "error") || strings.Contains(lower, "timed out") {
			detail := summarizeProbeOutput(last)
			i.progress("启动探测 %d/36 未就绪：%s", attempt, detail)
			time.Sleep(2 * time.Second)
			continue
		}
		started = true
		i.progress("RabbitMQ 已启动（第 %d 次探测）", attempt)
		break
	}
	if !started {
		return fmt.Errorf("RabbitMQ 未能在预期时间内启动: %s", strings.TrimSpace(last))
	}
	if output := strings.TrimSpace(last); output != "" {
		i.progress("启动探测输出: %s", output)
	}

	pluginsBin := PluginsBin()
	i.progress("启用延时消息插件: %s", DelayedPluginID())
	out := runWithEnvTimeout(2*time.Minute, pluginsBin, "enable", DelayedPluginID())
	if output := strings.TrimSpace(out); output != "" {
		i.progress("插件启用命令输出: %s", output)
	}
	if strings.Contains(strings.ToLower(out), "error") && !strings.Contains(out, "already enabled") {
		return fmt.Errorf("启用延时插件失败: %s", strings.TrimSpace(out))
	}
	i.progress("重启 RabbitMQ 应用以加载插件...")
	restartOut := runWithEnvTimeout(2*time.Minute, ctlBin(), "stop_app")
	if output := strings.TrimSpace(restartOut); output != "" {
		i.progress("stop_app 输出: %s", output)
	}
	restartOut = runWithEnvTimeout(2*time.Minute, ctlBin(), "start_app")
	if output := strings.TrimSpace(restartOut); output != "" {
		i.progress("start_app 输出: %s", output)
	}
	time.Sleep(2 * time.Second)
	i.progress("验证延时消息插件状态...")
	verify := runWithEnvTimeout(30*time.Second, pluginsBin, "is_enabled", DelayedPluginID())
	if output := strings.TrimSpace(verify); output != "" {
		i.progress("插件状态输出: %s", output)
	}
	if !isPluginEnabledOutput(verify) {
		return fmt.Errorf("延时插件未成功启用: %s", strings.TrimSpace(verify))
	}
	i.progress("延时消息插件已启用")
	return nil
}
