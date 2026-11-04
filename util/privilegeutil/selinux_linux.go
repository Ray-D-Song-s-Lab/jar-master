//go:build linux

package privilegeutil

import (
	"fmt"
	"jarmaster-go/util/installlayout"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ValidateServiceInstallPath blocks system-service registration from locations
// SELinux normally labels as user home content. systemd cannot execute these
// files while SELinux is Enforcing.
func ValidateServiceInstallPath() error {
	if root := installlayout.Root(); root != "" {
		if err := installlayout.CheckService("jarmaster", root); err != nil {
			return err
		}
		return installlayout.Prepare(root)
	}
	if !isSELinuxEnforcing() {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法检查 JarMaster 可执行文件路径: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	context, contextErr := selinuxContext(exe)
	if isUserHomePath(exe) || (contextErr == nil && isRestrictedSELinuxContext(context)) {
		label := strings.TrimSpace(context)
		if label == "" {
			label = "无法读取"
		}
		return fmt.Errorf("SELinux 当前为 Enforcing，无法将位于 %s 的 JarMaster 注册为 systemd 服务（安全标签：%s）。请将程序移动到 /opt/jarmaster 后重试，例如：sudo install -d -m 755 /opt/jarmaster && sudo install -m 755 %s /opt/jarmaster/jarmaster-linux-amd64 && cd /opt/jarmaster && sudo ./jarmaster-linux-amd64 init", exe, label, exe)
	}
	return nil
}

func isSELinuxEnforcing() bool {
	output, err := exec.Command("getenforce").Output()
	return err == nil && strings.EqualFold(strings.TrimSpace(string(output)), "enforcing")
}

func selinuxContext(path string) (string, error) {
	output, err := exec.Command("ls", "-Zd", path).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func isUserHomePath(path string) bool {
	clean := filepath.Clean(path)
	return clean == "/root" || strings.HasPrefix(clean, "/root/") || clean == "/home" || strings.HasPrefix(clean, "/home/")
}

func isRestrictedSELinuxContext(context string) bool {
	fields := strings.Fields(context)
	if len(fields) == 0 {
		return false
	}
	parts := strings.Split(fields[0], ":")
	return len(parts) >= 3 && strings.HasSuffix(parts[2], "_home_t")
}
