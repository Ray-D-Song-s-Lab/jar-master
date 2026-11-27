package cli

import (
	"errors"
	"fmt"
	"github.com/kardianos/service"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/backupservice"
	"os"
	"path/filepath"
	"runtime"
)

func BackupServices(root, action, engine, source string) error {
	if engine == "" {
		engine = "all"
	}
	if source == "" && (action == "install" || action == "upgrade") {
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		candidates := []string{filepath.Join(root, "backup-worker-"+runtime.GOOS+"-"+runtime.GOARCH+suffix), filepath.Join(root, "backup-worker"+suffix)}
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				source = p
				break
			}
		}
		if source == "" {
			return fmt.Errorf("独立备份程序缺失，请将 backup-worker-%s-%s%s 与 JarMaster 一起安装", runtime.GOOS, runtime.GOARCH, suffix)
		}
	}
	if err := backupjobs.Init(); err != nil {
		return err
	}
	engines := []string{engine}
	if engine == "all" {
		engines = []string{"mysql", "postgres"}
	}
	for _, e := range engines {
		if action == "install" || action == "upgrade" {
			_, workerErr := backupservice.Status("jarmaster-backup-" + e)
			if errors.Is(workerErr, service.ErrNotInstalled) {
				if status, err := backupservice.Status("jarmaster"); err == nil && status == service.StatusRunning {
					return fmt.Errorf("首次迁移到独立备份服务前，请先停止 JarMaster，避免旧调度器与新 worker 并发")
				}
			}
		}

		if action == "resume" {
			if err := backupjobs.SetDraining(e, false); err != nil {
				return err
			}
			continue
		}
		err := backupservice.Control(root, e, action, source)
		if action == "uninstall" && errors.Is(err, service.ErrNotInstalled) {
			continue
		}
		if err != nil {
			return fmt.Errorf("backup service %s: %w", e, err)
		}
	}
	return nil
}
