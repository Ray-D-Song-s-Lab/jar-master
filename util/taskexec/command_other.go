//go:build !linux && !windows

package taskexec

import "os/exec"

func configure(cmd *exec.Cmd) {}
func ProtectWorker() error    { return nil }
