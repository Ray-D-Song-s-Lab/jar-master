//go:build linux

package privilegeutil

import (
	"fmt"
	"os"
	"os/exec"
)

// RelaunchElevatedForServiceCommand reruns service-changing commands through
// sudo when the current Linux process is not root. sudo owns password prompting;
// JarMaster never reads or stores the user's password.
func RelaunchElevatedForServiceCommand(args []string) (bool, error) {
	if !NeedsServicePrivilege(args) || IsRoot() {
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("无法获取 JarMaster 可执行文件路径: %w", err)
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return false, fmt.Errorf("此命令需要 root 权限，但未找到 sudo；请使用 root 用户执行: %w", err)
	}
	commandArgs := append([]string{"--", exe}, args...)
	cmd := exec.Command(sudo, commandArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("sudo 执行 JarMaster 失败: %w", err)
	}
	return true, nil
}
