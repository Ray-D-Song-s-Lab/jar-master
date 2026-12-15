//go:build !windows

package depoly

import (
	"jarmaster-go/component/jreinstall"
	"jarmaster-go/db/config"
	"jarmaster-go/db/project"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/procutil"
	"jarmaster-go/util/stringutil"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// LinuxDepolyService Linux 系统部署服务实现（对应 Java LinuxDepolyService）
type LinuxDepolyService struct{}

// Install 安装服务：保存 JAVA_HOME 配置并生成 systemd 服务文件
func (s *LinuxDepolyService) Install(entity *project.Project) {
	logutil.Info("LinuxDepolyService Install start: %s", entity.ServiceName)
	// 保存本次使用的运行时路径，供旧的部署模板读取。
	cfg, err := config.SelectOne("JAVA_HOME")
	javaHomePath, resolveErr := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome)
	if resolveErr != nil {
		logutil.Error("无法解析 Java 运行时: %v", resolveErr)
		return
	}
	javaHomePath = filepath.Dir(filepath.Dir(javaHomePath))
	if err != nil || cfg == nil {
		newCfg := config.Config{
			ConfigID:    "JAVA_HOME",
			ConfigValue: javaHomePath,
		}
		config.Insert(newCfg)
	} else {
		cfg.ConfigValue = javaHomePath
		config.Update(*cfg)
	}
	s.saveConfig(entity)
	logutil.Info("LinuxDepolyService Install done: %s", entity.ServiceName)
}

// UnInstall 卸载服务：停止、禁用并删除 systemd 服务文件
func (s *LinuxDepolyService) UnInstall(entity *project.Project) {
	logutil.Info("LinuxDepolyService UnInstall start: %s", entity.ServiceName)
	cmdutil.ExecuteLinuxCommand("systemctl reset-failed")
	cmdutil.ExecuteLinuxCommand("systemctl disable " + entity.ServiceName + ".service")

	// 删除 .sh 部署脚本
	depolyFilePath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".sh")
	_ = os.Remove(depolyFilePath)

	// 删除 start.sh
	depolyStartFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+"start.sh")
	_ = os.Remove(depolyStartFilePath)

	// 删除 stop.sh
	depolyStopFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+"stop.sh")
	_ = os.Remove(depolyStopFilePath)

	// 删除 .service 文件
	depolyServiceFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+".service")
	_ = os.Remove(depolyServiceFilePath)

	cmdutil.ExecuteLinuxCommand("systemctl daemon-reload")
	logutil.Info("LinuxDepolyService UnInstall done: %s", entity.ServiceName)
}

// Start 启动服务
func (s *LinuxDepolyService) Start(entity *project.Project) {
	logutil.Info("LinuxDepolyService Start: %s", entity.ServiceName)
	cmdutil.ExecuteLinuxCommand("chmod u+x " + filepath.Join(entity.JarPackagePath, entity.ServiceName+".sh"))
	cmdutil.ExecuteLinuxCommand("systemctl reset-failed")
	cmdutil.ExecuteLinuxCommand("systemctl start " + entity.ServiceName + ".service")
}

// Stop 停止服务
func (s *LinuxDepolyService) Stop(entity *project.Project) {
	logutil.Info("LinuxDepolyService Stop: %s", entity.ServiceName)
	cmdutil.ExecuteLinuxCommand("systemctl stop " + entity.ServiceName + ".service")
}

// GetStatus 获取服务运行状态
func (s *LinuxDepolyService) GetStatus(serviceName string) string {
	status := UnInstall
	resultFilePath := cmdutil.ExecuteLinuxCommandWithStore("systemctl status " + serviceName + ".service")
	defer os.Remove(resultFilePath)

	content, err := fileutil.ReadFileWithEncodingKeepLine(resultFilePath, "UTF-8")
	if err != nil {
		return status
	}

	lines := strings.Split(content, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Active") {
			if strings.Contains(trimmed, "activating") {
				status = Startting
			} else if strings.Contains(trimmed, "deactivating") {
				status = Stopping
			} else if strings.Contains(trimmed, "active (exited)") {
				status = Running
			} else if strings.Contains(trimmed, "inactive (dead)") {
				status = Stopped
			} else if strings.Contains(trimmed, "active (running)") {
				status = Running
			} else if strings.Contains(trimmed, "failed") {
				status = Stopped
			}
		}
	}
	return status
}

// GetMemoryBytes 获取 Linux systemd 服务当前占用的物理内存（字节）
func (s *LinuxDepolyService) GetMemoryBytes(serviceName string, snap *procutil.Snapshot) uint64 {
	return s.GetResourceUsage(serviceName, snap).MemoryBytes
}

// GetResourceUsage 获取 Linux systemd 服务当前进程树的内存与累计 CPU 时间
func (s *LinuxDepolyService) GetResourceUsage(serviceName string, snap *procutil.Snapshot) procutil.ProcUsage {
	if serviceName == "" {
		return procutil.ProcUsage{}
	}
	out, err := exec.Command("systemctl", "show", "--", serviceName+".service").Output()
	if err != nil {
		return procutil.ProcUsage{}
	}
	var mainPID int32
	var controlGroup string
	for _, line := range strings.Split(string(out), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "MainPID":
			if pid, parseErr := strconv.ParseInt(strings.TrimSpace(value), 10, 32); parseErr == nil && pid > 0 {
				mainPID = int32(pid)
			}
		case "ControlGroup":
			controlGroup = strings.TrimSpace(value)
		}
	}
	if pids := procutil.CgroupPIDs(controlGroup); len(pids) > 0 {
		return snap.SumUsage(pids)
	}
	if mainPID > 0 {
		return snap.TreeUsage(mainPID)
	}
	return procutil.ProcUsage{}
}

// saveConfig 生成所有部署文件并启用服务（对应 Java saveConfig）
func (s *LinuxDepolyService) saveConfig(entity *project.Project) {
	s.initDepolyFile(entity)
	s.initDepolyStartFile(entity)
	s.initDepolyStopFile(entity)
	s.initDepolyServiceFile(entity)

	cmdutil.ExecuteLinuxCommand("systemctl reset-failed")
	cmdutil.ExecuteLinuxCommand("systemctl enable " + entity.ServiceName + ".service")
}

// initDepolyFile 从模板生成 .sh 部署脚本（对应 Java initDepolyFile）
func (s *LinuxDepolyService) initDepolyFile(entity *project.Project) {
	cfg, err := config.SelectOne("JAVA_HOME")
	javaHome := ""
	if err == nil && cfg != nil {
		javaHome = cfg.ConfigValue
	}
	javaExecutable, resolveErr := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome)
	if resolveErr != nil {
		logutil.Error("无法解析 Java 运行时: %v", resolveErr)
		return
	}

	depolyFilePath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".sh")
	_ = os.Remove(depolyFilePath)
	_ = fileutil.CopyFile(filepath.Join("run/resources", "linux", "deploy.sh"), depolyFilePath)

	fileContent, err := fileutil.ReadFileWithEncodingKeepLine(depolyFilePath, "UTF-8")
	if err != nil {
		logutil.Error("initDepolyFile read error: %v, path: %s", err, depolyFilePath)
		return
	}

	absJarPath, _ := filepath.Abs(entity.JarPackagePath)

	fileContent = strings.ReplaceAll(fileContent, "[JAVA_HOME]", javaHome)
	fileContent = strings.ReplaceAll(fileContent, "[JAVA_EXECUTABLE]", javaExecutable)
	fileContent = strings.ReplaceAll(fileContent, "[serviceName]", entity.ServiceName)
	fileContent = strings.ReplaceAll(fileContent, "[jarPackagePath]", absJarPath)
	fileContent = strings.ReplaceAll(fileContent, "[depolyBeforeParam]", entity.DepolyBeforeParam)
	fileContent = strings.ReplaceAll(fileContent, "[depolyAfterParam]", entity.DepolyAfterParam)

	if !stringutil.IsEmpty(entity.DepolyPort) {
		fileContent = strings.ReplaceAll(fileContent, "[depolyPort]", "--server.port="+entity.DepolyPort)
	} else {
		fileContent = strings.ReplaceAll(fileContent, "[depolyPort]", "")
	}

	_ = fileutil.WriteFileManage(depolyFilePath, fileContent)
}

// initDepolyStartFile 从模板生成 systemd 启动脚本（对应 Java initDepolyStartFile）
func (s *LinuxDepolyService) initDepolyStartFile(entity *project.Project) {
	depolyStartFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+"start.sh")
	_ = os.Remove(depolyStartFilePath)
	_ = fileutil.CopyFile(filepath.Join("run/resources", "linux", "deploystart.sh"), depolyStartFilePath)

	fileContent, err := fileutil.ReadFileWithEncodingKeepLine(depolyStartFilePath, "UTF-8")
	if err != nil {
		logutil.Error("initDepolyStartFile read error: %v, path: %s", err, depolyStartFilePath)
		return
	}

	absJarPath, _ := filepath.Abs(entity.JarPackagePath)

	fileContent = strings.ReplaceAll(fileContent, "[serviceName]", entity.ServiceName)
	fileContent = strings.ReplaceAll(fileContent, "[jarPackagePath]", absJarPath)

	_ = fileutil.WriteFileManage(depolyStartFilePath, fileContent)
}

// initDepolyStopFile 从模板生成 systemd 停止脚本（对应 Java initDepolyStopFile）
func (s *LinuxDepolyService) initDepolyStopFile(entity *project.Project) {
	depolyStopFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+"stop.sh")
	_ = os.Remove(depolyStopFilePath)
	_ = fileutil.CopyFile(filepath.Join("run/resources", "linux", "deploystop.sh"), depolyStopFilePath)

	fileContent, err := fileutil.ReadFileWithEncodingKeepLine(depolyStopFilePath, "UTF-8")
	if err != nil {
		return
	}

	absJarPath, _ := filepath.Abs(entity.JarPackagePath)

	fileContent = strings.ReplaceAll(fileContent, "[serviceName]", entity.ServiceName)
	fileContent = strings.ReplaceAll(fileContent, "[jarPackagePath]", absJarPath)

	_ = fileutil.WriteFileManage(depolyStopFilePath, fileContent)
}

// initDepolyServiceFile 从模板生成 systemd .service 单元文件（对应 Java initDepolyServiceFile）
func (s *LinuxDepolyService) initDepolyServiceFile(entity *project.Project) {
	depolyServiceFilePath := filepath.Join("/etc/systemd/system", entity.ServiceName+".service")
	_ = os.Remove(depolyServiceFilePath)
	_ = fileutil.CopyFile(filepath.Join("run/resources", "linux", "deploy.service"), depolyServiceFilePath)

	fileContent, err := fileutil.ReadFileWithEncodingKeepLine(depolyServiceFilePath, "UTF-8")
	if err != nil {
		return
	}

	fileContent = strings.ReplaceAll(fileContent, "[serviceName]", entity.ServiceName)

	// 处理依赖服务
	if installlayout.Root() != "" {
		jarPath, _ := filepath.Abs(entity.JarPackagePath)
		javaPath, err := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome)
		if err == nil {
			fileContent = strings.Replace(fileContent, "After=network.target", "After=network.target\nRequiresMountsFor="+systemdPath(jarPath)+" "+systemdPath(javaPath), 1)
		}
	}
	if !stringutil.IsEmpty(entity.DependService) {
		serviceList := strings.Split(entity.DependService, "|")
		var depolyAfter string
		for _, svc := range serviceList {
			svc = strings.TrimSpace(svc)
			if svc != "" {
				depolyAfter += "After=" + svc + ".service\n"
			}
		}
		fileContent = strings.ReplaceAll(fileContent, "[depolyAfter]", depolyAfter)
	} else {
		fileContent = strings.ReplaceAll(fileContent, "[depolyAfter]", "")
	}

	// NeedWatch == "2" 时，将 PrivateTmp 设为 false
	if entity.NeedWatch == "2" {
		fileContent = strings.ReplaceAll(fileContent, "PrivateTmp=true", "PrivateTmp=false")
	}

	_ = fileutil.WriteFileManage(depolyServiceFilePath, fileContent)

	fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "deploylog"))
}

func systemdPath(path string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "%", "%%", "\n", "\\n", "\r", "\\r").Replace(path) + "\""
}

// 确保 LinuxDepolyService 实现了 DepolyService 接口
var _ DepolyService = (*LinuxDepolyService)(nil)

// NewDepolyService 创建 Linux 部署服务实例（对应 Java DepolyServiceFactory）
func NewDepolyService() DepolyService {
	return &LinuxDepolyService{}
}
