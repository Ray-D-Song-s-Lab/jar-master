//go:build windows

package chrootdb

import (
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const windowsServiceTimeout = 90 * time.Second

func openWindowsService(name string) (*mgr.Mgr, *mgr.Service, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil, fmt.Errorf("PostgreSQL Windows 服务名不能为空")
	}
	manager, err := mgr.Connect()
	if err != nil {
		return nil, nil, fmt.Errorf("连接 Windows 服务管理器失败: %w", err)
	}
	service, err := manager.OpenService(name)
	if err != nil {
		_ = manager.Disconnect()
		return nil, nil, fmt.Errorf("打开 Windows 服务 %s 失败: %w", name, err)
	}
	return manager, service, nil
}

func (k Kind) ServiceActive() bool {
	if k.Name != Postgres.Name {
		return false
	}
	manager, service, err := openWindowsService(k.EffectiveServiceName())
	if err != nil {
		return false
	}
	defer manager.Disconnect()
	defer service.Close()
	status, err := service.Query()
	return err == nil && status.State == svc.Running
}

func (k Kind) ControlService(action string) (string, error) {
	if k.Name != Postgres.Name {
		return "", fmt.Errorf("仅 PostgreSQL 支持 Windows 原生服务控制")
	}
	if action != "start" && action != "stop" && action != "restart" {
		return "", fmt.Errorf("不支持的操作: %s", action)
	}
	manager, service, err := openWindowsService(k.EffectiveServiceName())
	if err != nil {
		return "", err
	}
	defer manager.Disconnect()
	defer service.Close()

	if action == "restart" {
		if err := controlWindowsService(service, svc.Stop, svc.Stopped); err != nil {
			return "", fmt.Errorf("PostgreSQL 服务停止失败: %w", err)
		}
		if err := startWindowsService(service); err != nil {
			return "", fmt.Errorf("PostgreSQL 服务启动失败: %w", err)
		}
		return "Windows PostgreSQL 服务已重启", nil
	}
	if action == "stop" {
		if err := controlWindowsService(service, svc.Stop, svc.Stopped); err != nil {
			return "", fmt.Errorf("PostgreSQL 服务停止失败: %w", err)
		}
		return "Windows PostgreSQL 服务已停止", nil
	}
	if err := startWindowsService(service); err != nil {
		return "", fmt.Errorf("PostgreSQL 服务启动失败: %w", err)
	}
	return "Windows PostgreSQL 服务已启动", nil
}

// StartServiceNoWait starts the configured PostgreSQL Windows service without
// waiting for the SCM state to become Running. A physical PITR can keep the
// pg_ctl service wrapper in StartPending while PostgreSQL is replaying WAL;
// the restore engine performs the stronger database-level readiness check.
func (k Kind) StartServiceNoWait() (string, error) {
	if k.Name != Postgres.Name {
		return "", fmt.Errorf("仅 PostgreSQL 支持 Windows 原生服务控制")
	}
	manager, service, err := openWindowsService(k.EffectiveServiceName())
	if err != nil {
		return "", err
	}
	defer manager.Disconnect()
	defer service.Close()

	status, err := service.Query()
	if err != nil {
		return "", err
	}
	if status.State == svc.Running || status.State == svc.StartPending {
		return "Windows PostgreSQL 服务启动请求已提交", nil
	}
	if err := service.Start(); err != nil {
		status, queryErr := service.Query()
		if queryErr == nil && (status.State == svc.Running || status.State == svc.StartPending) {
			return "Windows PostgreSQL 服务启动请求已提交", nil
		}
		return "", err
	}
	return "Windows PostgreSQL 服务启动请求已提交", nil
}

func controlWindowsService(service *mgr.Service, command svc.Cmd, desired svc.State) error {
	status, err := service.Query()
	if err != nil {
		return err
	}
	if status.State == desired {
		return nil
	}
	if _, err := service.Control(command); err != nil && status.State != svc.StopPending {
		return err
	}
	return waitWindowsService(service, desired)
}

func startWindowsService(service *mgr.Service) error {
	status, err := service.Query()
	if err != nil {
		return err
	}
	if status.State == svc.Running {
		return nil
	}
	if err := service.Start(); err != nil {
		return err
	}
	return waitWindowsService(service, svc.Running)
}

func waitWindowsService(service *mgr.Service, desired svc.State) error {
	deadline := time.Now().Add(windowsServiceTimeout)
	for time.Now().Before(deadline) {
		status, err := service.Query()
		if err == nil && status.State == desired {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("等待 Windows 服务达到状态 %v 超时", desired)
}
