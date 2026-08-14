package appservice

import (
	"errors"
	"fmt"
	"jarmaster-go/component/jreinstall"
	"jarmaster-go/db/project"
	"jarmaster-go/depoly"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/fileutil"
	"os"
	"path/filepath"
	"time"
)

type ProjectResult struct {
	Installed bool
	Status    string
}

// InstallProject performs the same service registration used by the console.
func InstallProject(projectID string) (ProjectResult, error) {
	entity, err := loadProject(projectID)
	if err != nil {
		return ProjectResult{}, err
	}
	if _, err := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome); err != nil {
		return ProjectResult{}, err
	}
	if err := ensureProjectPackage(entity); err != nil {
		return ProjectResult{}, err
	}
	// WAR agent preparation intentionally remains in the HTTP upload/install
	// workflow for now; headless start is defined for Jar projects only.
	if entity.DepolyType != "" {
		return ProjectResult{}, errors.New("无头启动当前仅支持 Jar 项目")
	}
	depoly.NewDepolyService().Install(entity)
	return ProjectResult{Installed: true, Status: depoly.NewDepolyService().GetStatus(entity.ServiceName)}, nil
}

// StartProject starts a configured Jar project, first registering the OS
// service when it does not yet exist.  The status poll gives both HTTP and CLI
// an honest result even though the legacy platform adapters do not return OS
// command errors.
func StartProject(projectID string, progress Progress) (ProjectResult, error) {
	entity, err := loadProject(projectID)
	if err != nil {
		return ProjectResult{}, err
	}
	if entity.DepolyType != "" {
		return ProjectResult{}, errors.New("无头启动当前仅支持 Jar 项目")
	}
	if _, err := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome); err != nil {
		return ProjectResult{}, err
	}
	if err := ensureProjectPackage(entity); err != nil {
		return ProjectResult{}, err
	}
	service := depoly.NewDepolyService()
	installed := false
	if service.GetStatus(entity.ServiceName) == depoly.UnInstall {
		if progress != nil {
			progress("服务未安装，正在注册服务...")
		}
		service.Install(entity)
		installed = true
	}
	if progress != nil {
		progress("正在启动服务...")
	}
	service.Start(entity)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status := service.GetStatus(entity.ServiceName)
		if status == depoly.Running {
			entity.LastDepolyDate = commonutil.GetDateFormatToSecond()
			project.Update(*entity)
			return ProjectResult{Installed: installed, Status: status}, nil
		}
		if status == depoly.Stopped {
			time.Sleep(time.Second)
			continue
		}
		time.Sleep(time.Second)
	}
	return ProjectResult{Installed: installed, Status: service.GetStatus(entity.ServiceName)}, fmt.Errorf("服务 %s 在 30 秒内未进入运行状态", entity.ServiceName)
}

func loadProject(projectID string) (*project.Project, error) {
	if projectID == "" {
		return nil, errors.New("projectID 不能为空")
	}
	entity, err := project.SelectOne(projectID)
	if err != nil || entity == nil {
		return nil, errors.New("项目不存在")
	}
	return entity, nil
}

func ensureProjectPackage(entity *project.Project) error {
	jar := filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
	if info, err := os.Stat(jar); err != nil || info.IsDir() {
		return fmt.Errorf("Jar 包不存在: %s", jar)
	}
	if err := fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "deploylog")); err != nil {
		return fmt.Errorf("创建部署日志目录失败: %w", err)
	}
	return nil
}
