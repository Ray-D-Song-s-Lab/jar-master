package backupservice

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/kardianos/service"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/privatefile"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func Config(root, engine, executable string) *service.Config {
	return &service.Config{Name: "jarmaster-backup-" + engine, DisplayName: "JarMaster " + engine + " backup", Description: "Independent database backup scheduler and worker", Executable: executable, WorkingDirectory: root, Arguments: []string{"--root", root, "--engine", engine}, Option: service.KeyValue{"Restart": "on-failure", "OnFailure": "restart", "OnFailureDelayDuration": "5s", "DelayedAutoStart": true, "SystemdScript": linuxUnit}}
}

const linuxUnit = `[Unit]
Description={{.Description}}
After=network.target local-fs.target
RequiresMountsFor={{.WorkingDirectory|cmd}}

[Service]
Type=simple
ExecStart={{.Path|cmdEscape}}{{range .Arguments}} {{.|cmd}}{{end}}
WorkingDirectory={{.WorkingDirectory|cmdEscape}}
User=root
Restart=on-failure
RestartSec=5
KillMode=control-group
TimeoutStopSec=90

[Install]
WantedBy=multi-user.target
`

type controller struct{}

func (*controller) Start(service.Service) error { return nil }
func (*controller) Stop(service.Service) error  { return nil }
func Control(root, engine, action, source string) error {
	if !backupjobs.ValidEngine(engine) {
		return fmt.Errorf("invalid engine")
	}
	if action == "install" || action == "upgrade" {
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		dest, err := StageExecutable(root, data)
		if err != nil {
			return err
		}
		old, err := service.New(&controller{}, Config(root, engine, dest))
		if err != nil {
			return err
		}
		status, statusErr := old.Status()
		if statusErr != nil && !errors.Is(statusErr, service.ErrNotInstalled) {
			return statusErr
		}
		if statusErr == nil {
			if action == "install" {
				if status == service.StatusStopped {
					return old.Start()
				}
				return nil
			}
			// Upgrade only at an idle boundary. Persistently draining prevents new claims.
			if err = backupjobs.SetDraining(engine, true); err != nil {
				return err
			}
			defer backupjobs.SetDraining(engine, false)
			for {
				tasks, e := backupjobs.Tasks(engine, true)
				if e != nil {
					return e
				}
				busy := false
				for _, t := range tasks {
					if t.Status == "running" || t.Status == "finalizing" {
						busy = true
					}
				}
				currentStatus, _ := old.Status()
				if currentStatus != service.StatusRunning || !busy {
					break
				}
				time.Sleep(time.Second)
			}
			if status == service.StatusRunning {
				if err = old.Stop(); err != nil {
					return err
				}
			}
			if err = old.Uninstall(); err != nil {
				return err
			}
		}
		if err = old.Install(); err != nil {
			return err
		}
		return old.Start()
	}
	s, err := service.New(&controller{}, Config(root, engine, ""))
	if err != nil {
		return err
	}
	if action == "uninstall" {
		if st, e := s.Status(); e == nil && st != service.StatusStopped {
			if err = s.Stop(); err != nil {
				return err
			}
		}
		return s.Uninstall()
	}
	if action == "status" {
		st, err := s.Status()
		fmt.Printf("%s: %v\n", engine, st)
		return err
	}
	return service.Control(s, action)
}

func Status(name string) (service.Status, error) {
	s, err := service.New(&controller{}, &service.Config{Name: name})
	if err != nil {
		return service.StatusUnknown, err
	}
	return s.Status()
}

// StageExecutable publishes a worker without replacing any running executable.
func StageExecutable(root string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("内嵌备份程序为空，请重新构建 JarMaster")
	}
	sum := sha256.Sum256(data)
	digest := fmt.Sprintf("%x", sum)
	name := "backup-worker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dest := filepath.Join(root, "run", "backup-worker", "releases", digest[:16], name)
	existing, err := os.ReadFile(dest)
	if err == nil {
		if sha256.Sum256(existing) != sum {
			return "", fmt.Errorf("备份程序校验失败: %s", dest)
		}
		return dest, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if err = privatefile.Write(dest, data); err != nil {
		return "", err
	}
	if err = os.Chmod(dest, 0700); err != nil {
		return "", err
	}
	return dest, nil
}
