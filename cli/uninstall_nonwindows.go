//go:build !windows

package cli

import "github.com/kardianos/service"

// StopBeforeUninstall is only needed for the Windows service manager.
func StopBeforeUninstall(s service.Service) error {
	return nil
}
