//go:build windows

package cli

import (
	"errors"
	"fmt"

	"github.com/kardianos/service"
)

// StopBeforeUninstall stops a running JarMaster service before its Windows
// service registration is deleted. Windows otherwise marks a running service
// for deletion and may keep it visible in the service manager until it stops.
func StopBeforeUninstall(s service.Service) error {
	status, err := s.Status()
	if err != nil {
		// Let service.Control report the standard "not installed" error below.
		if errors.Is(err, service.ErrNotInstalled) {
			return nil
		}
		return fmt.Errorf("查询 JarMaster 服务状态失败: %w", err)
	}
	if status != service.StatusRunning {
		return nil
	}
	if err := s.Stop(); err != nil {
		return fmt.Errorf("停止 JarMaster 服务失败: %w", err)
	}
	return nil
}
