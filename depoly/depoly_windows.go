//go:build windows

package depoly

import (
	_ "embed"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"jarmaster-go/component/jreinstall"
	"jarmaster-go/db/config"
	"jarmaster-go/db/project"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/converutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/procutil"
	"jarmaster-go/util/stringutil"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

//go:generate javac --release 8 -cp ../resources/waragent/waragent.jar -d java java/JarMasterWarLauncher.java
//go:embed java/JarMasterWarLauncher.class
var warLauncher []byte

// winServiceXML WinSW 服务包装器 XML 结构（对应 deploy.xml）
type winServiceXML struct {
	XMLName     xml.Name   `xml:"service"`
	ID          string     `xml:"id"`
	Name        string     `xml:"name"`
	Description string     `xml:"description"`
	Executable  string     `xml:"executable"`
	Arguments   string     `xml:"arguments"`
	StartMode   string     `xml:"startmode"`
	WorkingDir  string     `xml:"workingdirectory"`
	LogPath     string     `xml:"logpath"`
	Log         *winLogXML `xml:"log"`
	JarFilePath string     `xml:"jarFilePath"`
	Port        string     `xml:"port"`
	Depend      []string   `xml:"depend,omitempty"`
}

// winLogXML 日志配置 XML 结构
type winLogXML struct {
	Mode          string `xml:"mode,attr"`
	SizeThreshold string `xml:"sizeThreshold,omitempty"`
	KeepFiles     string `xml:"keepFiles,omitempty"`
}

// WindowsDepolyService Windows 系统部署服务实现（对应 Java WindowsDepolyService）
type WindowsDepolyService struct{}

// Install 安装服务：保存配置并注册为 Windows 服务
func (s *WindowsDepolyService) Install(entity *project.Project) {
	logutil.Info("WindowsDepolyService Install start: %s", entity.ServiceName)
	// 保存本次使用的运行时路径，兼容已有配置表。
	cfg, err := config.SelectOne("JAVA_HOME")
	javaExecutable, resolveErr := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome)
	if resolveErr != nil {
		logutil.Error("无法解析 Java 运行时: %v", resolveErr)
		return
	}
	javaHomePath := filepath.Dir(filepath.Dir(javaExecutable))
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

	// 复制 deploy.exe 和 deploy.xml 到部署目录
	exePath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".exe")
	xmlPath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".xml")

	if _, err := os.Stat(exePath); os.IsNotExist(err) {
		_ = fileutil.CopyFile(filepath.Join("run/resources", "windows", "deploy.exe"), exePath)
	}
	_ = fileutil.CopyFile(filepath.Join("run/resources", "windows", "deploy.xml"), xmlPath)

	// 修改 XML 配置
	if err := s.saveConfig(entity); err != nil {
		logutil.Error("保存 Windows 服务配置失败: %v", err)
		return
	}

	// 执行安装命令
	cmdutil.ExecuteWindowCommandWithPath(entity.ServiceName+".exe install", entity.JarPackagePath)
	logutil.Info("WindowsDepolyService Install done: %s", entity.ServiceName)
}

// UnInstall 卸载 Windows 服务
func (s *WindowsDepolyService) UnInstall(entity *project.Project) {
	logutil.Info("WindowsDepolyService UnInstall: %s", entity.ServiceName)
	cmdutil.ExecuteWindowCommandWithPath(entity.ServiceName+".exe uninstall", entity.JarPackagePath)
}

// Start 启动 Windows 服务
func (s *WindowsDepolyService) Start(entity *project.Project) {
	logutil.Info("WindowsDepolyService Start: %s", entity.ServiceName)
	cmdutil.ExecuteWindowCommandWithPath(entity.ServiceName+".exe start", entity.JarPackagePath)
}

// Stop 停止 Windows 服务
func (s *WindowsDepolyService) Stop(entity *project.Project) {
	logutil.Info("WindowsDepolyService Stop: %s", entity.ServiceName)
	cmdutil.ExecuteWindowCommandWithPath(entity.ServiceName+".exe stop", entity.JarPackagePath)
}

// GetStatus 获取 Windows 服务运行状态（通过 sc query）
func (s *WindowsDepolyService) GetStatus(serviceName string) string {
	status := UnInstall
	resultFilePath := cmdutil.ExecuteWindowCommandStoreFile("sc query " + serviceName)
	defer os.Remove(resultFilePath)

	content, err := fileutil.ReadFileWithEncoding(resultFilePath, "GBK")
	if err != nil {
		return status
	}

	lines := strings.Split(content, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToUpper(trimmed), "STATE") {
			colonIdx := strings.Index(trimmed, ":")
			if colonIdx >= 0 && colonIdx+4 <= len(trimmed) {
				stateCode := strings.TrimSpace(trimmed[colonIdx+1 : colonIdx+4])
				switch stateCode {
				case "1":
					status = Stopped
				case "2":
					status = Startting
				case "3":
					status = Stopping
				case "4":
					status = Running
				}
			}
		}
	}
	return status
}

// GetMemoryBytes 获取 Windows 服务及其子进程占用的物理内存（字节）
func (s *WindowsDepolyService) GetMemoryBytes(serviceName string, snap *procutil.Snapshot) uint64 {
	return s.GetResourceUsage(serviceName, snap).MemoryBytes
}

// GetResourceUsage 获取 Windows 服务及其子进程树的内存与累计 CPU 时间
func (s *WindowsDepolyService) GetResourceUsage(serviceName string, snap *procutil.Snapshot) procutil.ProcUsage {
	if serviceName == "" {
		return procutil.ProcUsage{}
	}
	manager, err := mgr.Connect()
	if err != nil {
		return procutil.ProcUsage{}
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		return procutil.ProcUsage{}
	}
	defer service.Close()
	current, err := service.Query()
	if err != nil || current.State != svc.Running || current.ProcessId == 0 {
		return procutil.ProcUsage{}
	}
	return snap.TreeUsage(int32(current.ProcessId))
}

// saveConfig 修改 WinSW XML 配置文件（对应 Java saveConfig）
func (s *WindowsDepolyService) saveConfig(entity *project.Project) error {
	xmlPath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".xml")

	// 读取并解析 XML 模板
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		return fmt.Errorf("读取服务 XML %s: %w", xmlPath, err)
	}

	var svcXML winServiceXML
	if err := xml.Unmarshal(data, &svcXML); err != nil {
		return fmt.Errorf("解析服务 XML %s: %w", xmlPath, err)
	}

	// 设置基本信息
	svcXML.ID = entity.ServiceName
	svcXML.Name = entity.ServiceName
	svcXML.Description = entity.ProjectName
	svcXML.StartMode = "Automatic"

	// 设置可执行文件路径
	javaExecutable, resolveErr := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome)
	if resolveErr != nil {
		return resolveErr
	}
	svcXML.Executable = javaExecutable

	// 构建启动参数
	absJarPath, err := filepath.Abs(entity.JarPackagePath)
	if err != nil {
		return err
	}
	var argsBuilder strings.Builder

	if !stringutil.IsEmpty(entity.DepolyBeforeParam) {
		argsBuilder.WriteString(" " + entity.DepolyBeforeParam + " ")
	}
	if entity.DepolyType == "war" {
		// Java 8/17 can replace the WAR agent's separator with '?' when
		// the Windows code page cannot represent it. Pass UTF-8 as ASCII.
		if err := os.WriteFile(filepath.Join(absJarPath, "JarMasterWarLauncher.class"), warLauncher, 0644); err != nil {
			return fmt.Errorf("写入 Windows WAR 启动类: %w", err)
		}
		param := strings.TrimSpace(entity.DepolyAfterParam)
		if len(param) >= 2 && param[0] == '"' && param[len(param)-1] == '"' {
			param = param[1 : len(param)-1]
		}
		classpath := windows.EscapeArg(".;" + entity.ServiceName + ".jar")
		argsBuilder.WriteString(" -cp " + classpath + " JarMasterWarLauncher " +
			base64.StdEncoding.EncodeToString([]byte(param)))
	} else {
		argsBuilder.WriteString(" -jar " + entity.ServiceName + ".jar")
		if !stringutil.IsEmpty(entity.DepolyAfterParam) {
			argsBuilder.WriteString(" " + entity.DepolyAfterParam + " ")
		}
	}
	if !stringutil.IsEmpty(entity.DepolyPort) {
		argsBuilder.WriteString("  --server.port=" + entity.DepolyPort)
	}
	svcXML.Arguments = strings.TrimSpace(argsBuilder.String())
	svcXML.WorkingDir = absJarPath

	// 设置依赖服务
	if !stringutil.IsEmpty(entity.DependService) {
		serviceList := strings.Split(entity.DependService, "|")
		svcXML.Depend = make([]string, 0, len(serviceList))
		for _, svc := range serviceList {
			svc = strings.TrimSpace(svc)
			if svc != "" {
				svcXML.Depend = append(svcXML.Depend, svc)
			}
		}
	} else {
		svcXML.Depend = nil
	}

	// 设置 jar 文件路径和端口
	svcXML.JarFilePath = filepath.Join(absJarPath, entity.ServiceName+".jar")
	svcXML.Port = entity.DepolyPort

	// 设置日志路径
	svcXML.LogPath = filepath.Join(absJarPath, "deploylog")

	// 设置日志滚动策略
	logFileRoll := convertutil.Convert2Boolean(configutil.GetConfigValue("logFileRoll"))
	logFileRollSize := convertutil.Convert2Int(configutil.GetConfigValue("logFileRollSize"))
	logFileKeepFiles := convertutil.Convert2String(configutil.GetConfigValue("logFilekeepFiles"))

	svcXML.Log = &winLogXML{}
	if logFileRoll {
		svcXML.Log.Mode = "roll-by-size"
		svcXML.Log.SizeThreshold = convertutil.Convert2String(logFileRollSize * 1024)
		svcXML.Log.KeepFiles = logFileKeepFiles
	} else {
		svcXML.Log.Mode = "reset"
	}

	// 写出 XML（UTF-8 编码，格式化）
	output, err := xml.MarshalIndent(svcXML, "", "  ")
	if err != nil {
		return err
	}

	// 添加 XML 声明
	xmlContent := xml.Header + string(output)
	return fileutil.WriteFileManageWithEncoding(xmlPath, xmlContent, "UTF-8")
}

// 确保 WindowsDepolyService 实现了 DepolyService 接口
var _ DepolyService = (*WindowsDepolyService)(nil)

// NewDepolyService 创建 Windows 部署服务实例（对应 Java DepolyServiceFactory）
func NewDepolyService() DepolyService {
	return &WindowsDepolyService{}
}
