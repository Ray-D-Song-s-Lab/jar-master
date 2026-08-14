package chrootbundle

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// DefaultServiceActions lists the systemd verbs every component exposes.
var DefaultServiceActions = []string{"start", "stop", "restart"}

// Actions returns the verbs ControlService accepts for this component.
func (b Bundle) Actions() []string {
	if len(b.ServiceActions) > 0 {
		return b.ServiceActions
	}
	return DefaultServiceActions
}

// ServiceActive reports whether the systemd unit of the component is running.
func (b Bundle) ServiceActive() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	output, _ := exec.Command("systemctl", "is-active", b.ServiceName+".service").Output()
	return strings.TrimSpace(string(output)) == "active"
}

// ControlService runs one of Actions against the component's unit.
func (b Bundle) ControlService(action string) (string, error) {
	if runtime.GOOS != "linux" {
		return "", fmt.Errorf("仅 Linux 支持管理 %s 服务", b.Label)
	}
	if !b.isServiceAction(action) {
		return "", fmt.Errorf("不支持的操作: %s", action)
	}
	output, err := exec.Command("systemctl", action, b.ServiceName+".service").CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("%s 服务%s失败: %s", b.Label, ActionLabel(action), text)
	}
	return text, nil
}

func (b Bundle) isServiceAction(action string) bool {
	for _, candidate := range b.Actions() {
		if candidate == action {
			return true
		}
	}
	return false
}

// ActionLabel translates a systemd verb for user facing messages.
func ActionLabel(action string) string {
	switch action {
	case "start":
		return "启动"
	case "stop":
		return "停止"
	case "restart":
		return "重启"
	case "reload":
		return "重载"
	}
	return action
}
