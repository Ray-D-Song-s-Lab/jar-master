package cli

import (
	"errors"
	"fmt"
	"github.com/kardianos/service"
	"io/fs"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/backupservice"
	"jarmaster-go/util/installlayout"
	"path"
	"path/filepath"
	"runtime"
)

func BackupServices(root, action, engine, source string) error {
	if engine == "" {
		engine = "all"
	}
	engines := []string{engine}
	if engine == "all" {
		engines = []string{"mysql", "postgres"}
	}
	installing := action == "install" || action == "upgrade"
	// Check both units before starting either one. A previous installation
	// can leave stopped backup services pointing at its old run directory.
	// An explicit upgrade can re-register workers after a completed migration.
	if action == "install" && installlayout.Root() != "" {
		for _, e := range engines {
			if !backupjobs.ValidEngine(e) {
				return fmt.Errorf("invalid engine")
			}
			if err := installlayout.CheckService("jarmaster-backup-"+e, filepath.Join(root, "run", "backup-worker"), root); err != nil {
				return err
			}
		}
	}
	if source == "" && installing {
		var err error
		source, err = embeddedBackupSource(root)
		if err != nil {
			return err
		}
	}
	if err := backupjobs.Init(); err != nil {
		return err
	}
	for _, e := range engines {
		if installing {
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

var embeddedWorkerFS fs.FS
var embeddedWorkerRoot string

// SetEmbeddedBackupWorker receives the main executable's FS. Keeping go:embed
// in main prevents the worker from recursively embedding its own executable.
func SetEmbeddedBackupWorker(resources fs.FS, root string) {
	embeddedWorkerFS, embeddedWorkerRoot = resources, root
}
func embeddedBackupSource(root string) (string, error) {
	if embeddedWorkerFS == nil {
		return "", fmt.Errorf("未内嵌 backup-worker，请使用 task build 构建 JarMaster")
	}
	name := "backup-worker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	payload := path.Join(embeddedWorkerRoot, "backup-worker", runtime.GOOS+"-"+runtime.GOARCH, name)
	data, err := fs.ReadFile(embeddedWorkerFS, payload)
	if err != nil {
		return "", fmt.Errorf("缺少 %s/%s 内嵌 backup-worker，请使用对应平台的构建任务: %w", runtime.GOOS, runtime.GOARCH, err)
	}
	return backupservice.StageExecutable(root, data)
}
