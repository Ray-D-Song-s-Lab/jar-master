//go:build linux

package mysqlbackuputil

import (
	"os/exec"
)

func execLookPathImpl(name string) (string, error) {
	return exec.LookPath(name)
}

func execOutputImpl(name string, args []string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}
