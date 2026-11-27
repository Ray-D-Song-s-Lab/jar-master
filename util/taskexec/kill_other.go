//go:build !linux && !windows

package taskexec

import "os/exec"

func Kill(cmd *exec.Cmd) error { return cmd.Process.Kill() }
