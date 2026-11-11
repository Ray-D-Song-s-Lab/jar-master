package nativeservice

import (
	"errors"
	"fmt"

	db "jarmaster-go/db/nativeservice"
	"jarmaster-go/util/maintenance"
)

// Recover replays the durable step before accepting requests for these services.
func (m *Manager) Recover() error {
	services, err := m.store.List()
	if err != nil {
		return err
	}
	for _, service := range services {
		if !service.Last.Pending() {
			continue
		}
		release, err := maintenance.Job()
		if err != nil {
			return err
		}
		unlock, err := m.lock(service.ID)
		if err != nil {
			logFailure(service.ID, err)
			release()
			continue
		}
		m.run(service.ID, true)
		unlock()
		release()
	}
	return nil
}

func (m *Manager) run(id string, resume bool) {
	service, err := m.get(id)
	if err != nil {
		logFailure(id, err)
		return
	}
	op := service.Last
	if !op.Pending() {
		return
	}
	if op.Phase == "queued" && resume {
		m.finish(service, errors.New("操作在执行前中断，请重新提交"))
		return
	}
	if op.Action == "deploy" || op.Action == "rollback" {
		m.deploy(service, resume)
		return
	}
	if err := m.progress(&service, "changing", "正在操作系统服务"); err != nil {
		logFailure(id, err)
		return
	}
	m.finish(service, m.control(service))
}

func (m *Manager) progress(service *db.Service, phase, message string) error {
	service.Last.Phase, service.Last.Message, service.Last.NeedsRecovery = phase, message, false
	return m.store.Save(*service)
}

func (m *Manager) finish(service db.Service, err error) {
	op := service.Last
	op.Phase, op.Finished, op.Target, op.NeedsRecovery = "succeeded", now(), nil, false
	if err != nil {
		op.Phase, op.Message = "failed", err.Error()
	}
	if op.Action == "deploy" || op.Action == "rollback" {
		service.Deployment = op
	}
	if err := m.store.Save(service); err != nil {
		logFailure(service.ID, err)
		return
	}
	m.prune(service)
}

func (m *Manager) recoveryError(service db.Service, err error) {
	op := service.Last
	op.NeedsRecovery = true
	op.Message = err.Error()
	if saveErr := m.store.Save(service); saveErr != nil {
		logFailure(service.ID, errors.Join(err, saveErr))
	}
}

func (m *Manager) deploy(service db.Service, resume bool) {
	id, op := service.ID, service.Last
	switch op.Phase {
	case "committed":
		if service.Active == nil {
			m.recoveryError(service, errors.New("已提交的部署缺少当前版本"))
			return
		}
		if err := m.platform.enable(id, service.Active.Config.Autostart); err != nil {
			m.recoveryError(service, fmt.Errorf("版本已切换，设置开机启动失败: %w", err))
			return
		}
		if resume && service.Active.Config.Autostart {
			if err := m.resumeAutostart(service); err != nil {
				m.recoveryError(service, fmt.Errorf("版本已切换，恢复开机启动失败: %w", err))
				return
			}
		}
		op.Message = "部署成功"
		m.finish(service, nil)
	case "changing", "rollback":
		m.restore(service)
	case "queued":
		if op.Target == nil {
			m.finish(service, errors.New("没有要部署的版本"))
			return
		}
		if err := m.verifyVersion(id, op.Target.Version); err != nil {
			m.finish(service, err)
			return
		}
		status, err := m.platform.status(id)
		if err != nil {
			m.finish(service, err)
			return
		}
		if status.Installed && (service.Active == nil || status.State == "starting" || status.State == "stopping") {
			m.finish(service, errors.New("无法确认当前服务状态，请检查系统服务后重试"))
			return
		}
		op.WasInstalled, op.WasRunning, op.WasEnabled = status.Installed, status.State == "running", status.Enabled
		if err := m.progress(&service, "changing", "正在切换版本"); err != nil {
			logFailure(id, err)
			return
		}
		if err := m.activate(service); err != nil {
			op.Cause = err.Error()
			m.restore(service)
			return
		}
		if service.Active != nil && service.Active.Version != op.Target.Version {
			service.PreviousVersion = service.Active.Version
		}
		service.Active = op.Target
		if err := m.progress(&service, "committed", "正在保存开机启动设置"); err != nil {
			// The database determines whether the switch committed. Do not
			// undo a candidate whose commit might already be durable.
			logFailure(id, err)
			return
		}
		m.deploy(service, false)
	default:
		m.recoveryError(service, errors.New("无法识别上一次部署的进度"))
	}
}

func (m *Manager) resumeAutostart(service db.Service) error {
	status, err := m.platform.status(service.ID)
	if err != nil || status.State == "running" {
		return err
	}
	if status.State != "starting" {
		if err := checkFreePort(service.Active.Config.Health); err != nil {
			return err
		}
		if err := m.platform.start(service.ID); err != nil {
			return err
		}
	}
	_, err = m.ready(service.ID, service.Active.Config.Health)
	return err
}

func (m *Manager) activate(service db.Service) error {
	id, op := service.ID, service.Last
	if op.WasInstalled {
		if err := m.platform.enable(id, false); err != nil {
			return fmt.Errorf("暂停开机启动失败: %w", err)
		}
		if err := m.platform.stop(id); err != nil {
			return fmt.Errorf("停止旧版本失败: %w", err)
		}
	}
	if err := checkFreePort(op.Target.Config.Health); err != nil {
		return err
	}
	if err := m.platform.apply(id, *op.Target); err != nil {
		return fmt.Errorf("配置新版本失败: %w", err)
	}
	if err := m.platform.start(id); err != nil {
		return fmt.Errorf("启动新版本失败: %w", err)
	}
	if err := m.progress(&service, "changing", "正在检查服务启动结果"); err != nil {
		return err
	}
	health, err := m.ready(id, op.Target.Config.Health)
	op.Health = health
	return err
}

func (m *Manager) restore(service db.Service) {
	id, op := service.ID, service.Last
	if op.Cause == "" {
		op.Cause = "版本切换中断"
	}
	if err := m.progress(&service, "rollback", "正在恢复原服务"); err != nil {
		logFailure(id, err)
		return
	}
	if err := m.restoreRuntime(service); err != nil {
		m.recoveryError(service, fmt.Errorf("%s；恢复原服务失败: %w", op.Cause, err))
		return
	}
	if !op.WasInstalled {
		m.finish(service, fmt.Errorf("%s；服务保持未安装", op.Cause))
		return
	}
	m.finish(service, fmt.Errorf("%s；已恢复原版本及运行状态", op.Cause))
}

func (m *Manager) restoreRuntime(service db.Service) error {
	id, op := service.ID, service.Last
	if !op.WasInstalled {
		return m.platform.remove(id)
	}
	if service.Active == nil {
		return errors.New("缺少原版本配置")
	}
	if err := m.platform.stop(id); err != nil {
		return err
	}
	if err := m.platform.apply(id, *service.Active); err != nil {
		return err
	}
	if op.WasRunning {
		if err := checkFreePort(service.Active.Config.Health); err != nil {
			return err
		}
		if err := m.platform.start(id); err != nil {
			return err
		}
		if _, err := m.ready(id, service.Active.Config.Health); err != nil {
			return err
		}
	}
	return m.platform.enable(id, op.WasEnabled)
}

func (m *Manager) control(service db.Service) error {
	id, op := service.ID, service.Last
	if op.Action == "uninstall" {
		op.Message = "已卸载，版本和数据已保留"
		return m.platform.remove(id)
	}
	status, err := m.platform.status(id)
	if err != nil {
		return err
	}
	if !status.Installed || service.Active == nil {
		return errors.New("请先部署并安装服务")
	}
	if op.Action == "stop" || op.Action == "restart" {
		if err := m.platform.stop(id); err != nil {
			return err
		}
		if op.Action == "stop" {
			op.Message = "服务已停止"
			return nil
		}
	}
	if op.Action == "start" && status.State == "running" {
		op.Message = "服务已在运行"
		return nil
	}
	if err := checkFreePort(service.Active.Config.Health); err != nil {
		return err
	}
	if err := m.platform.start(id); err != nil {
		return err
	}
	op.Health, err = m.ready(id, service.Active.Config.Health)
	op.Message = "服务已启动"
	return err
}
