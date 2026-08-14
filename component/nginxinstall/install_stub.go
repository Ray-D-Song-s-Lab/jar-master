//go:build !windows

package nginxinstall

import "fmt"

// The nginx.org package ships nginx.exe and is registered through WinSW, so
// none of it applies off Windows; Linux uses component/chrootnginx.

func registerAndStart(prefix string, emit func(string, ...any)) (string, error) {
	return "", fmt.Errorf("当前系统不支持自动安装 Nginx（%s）", TargetName())
}

// ServiceActive reports whether the Windows service is running.
func ServiceActive() bool { return false }

// ControlService runs one of start/stop/restart/reload against the install.
func ControlService(action string) (string, error) {
	return "", fmt.Errorf("仅 Windows 支持管理该 Nginx 服务")
}

// TestConfig runs "nginx -t" against the install.
func TestConfig() (string, error) {
	return "", fmt.Errorf("仅 Windows 支持检查该 Nginx 配置")
}
