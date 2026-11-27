package taskexec

import (
	"os/exec"
	"syscall"
	"time"
)

func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		go func() {
			time.Sleep(45 * time.Second)
			if cmd.Process.Signal(syscall.Signal(0)) == nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
		}()
		return err
	}
	cmd.WaitDelay = 50 * time.Second
}
func ProtectWorker() error { return nil }
