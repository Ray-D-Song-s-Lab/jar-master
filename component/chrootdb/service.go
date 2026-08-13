package chrootdb

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ServiceActions lists the systemd verbs the API exposes.
var ServiceActions = []string{"start", "stop", "restart"}

// ServiceActive reports whether the systemd unit of the component is running.
func (k Kind) ServiceActive() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	output, _ := exec.Command("systemctl", "is-active", k.ServiceName+".service").Output()
	return strings.TrimSpace(string(output)) == "active"
}

// ControlService runs one of ServiceActions against the component's unit.
func (k Kind) ControlService(action string) (string, error) {
	if runtime.GOOS != "linux" {
		return "", fmt.Errorf("仅 Linux 支持管理 %s 服务", k.Label)
	}
	if !isServiceAction(action) {
		return "", fmt.Errorf("不支持的操作: %s", action)
	}
	output, err := exec.Command("systemctl", action, k.ServiceName+".service").CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("%s 服务%s失败: %s", k.Label, actionLabel(action), text)
	}
	return text, nil
}

func isServiceAction(action string) bool {
	for _, candidate := range ServiceActions {
		if candidate == action {
			return true
		}
	}
	return false
}

func actionLabel(action string) string {
	switch action {
	case "start":
		return "启动"
	case "stop":
		return "停止"
	case "restart":
		return "重启"
	}
	return action
}
