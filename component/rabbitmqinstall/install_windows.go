//go:build windows

package rabbitmqinstall

import (
	"encoding/xml"
	"fmt"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/fileutil"
	"os"
	"path/filepath"
	"strings"
)

type winRabbitMQServiceXML struct {
	XMLName     xml.Name  `xml:"service"`
	ID          string    `xml:"id"`
	Name        string    `xml:"name"`
	Description string    `xml:"description"`
	Executable  string    `xml:"executable"`
	Arguments   string    `xml:"arguments"`
	StartMode   string    `xml:"startmode"`
	WorkingDir  string    `xml:"workingdirectory"`
	LogPath     string    `xml:"logpath"`
	Log         winLogXML `xml:"log"`
	Env         []winEnv  `xml:"env"`
}

type winLogXML struct {
	Mode string `xml:"mode,attr"`
}

type winEnv struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

func registerAndStart(i *installer) (string, error) {
	installDir := InstallPath()
	home, err := filepath.Abs(ServerHome())
	if err != nil || ServerHome() == "" {
		return "", fmt.Errorf("未找到 RabbitMQ 安装目录")
	}

	serverBin := filepath.Join(home, "sbin", "rabbitmq-server.bat")
	exePath := filepath.Join(installDir, ServiceName+".exe")
	xmlPath := filepath.Join(installDir, ServiceName+".xml")
	logDir := filepath.Join(installDir, "logs")
	_ = fileutil.InitFolderPath(logDir)

	if _, err := os.Stat(exePath); os.IsNotExist(err) {
		src := filepath.Join("run", "resources", "windows", "deploy.exe")
		if _, err := os.Stat(src); os.IsNotExist(err) {
			src = filepath.Join("resources", "windows", "deploy.exe")
		}
		if err := fileutil.CopyFile(src, exePath); err != nil {
			return "", err
		}
	}

	// WinSW records these verbatim in the service definition, so they must be
	// absolute; a relative value would resolve against the service host's
	// working directory rather than the install tree.
	dataDir, err := filepath.Abs(filepath.Join(installDir, "data"))
	if err != nil {
		return "", err
	}
	_ = fileutil.InitFolderPath(dataDir)
	erlangDir, err := filepath.Abs(erlangHome())
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(erlangDir, "bin", "erl.exe")); err != nil {
		return "", fmt.Errorf("未找到随 RabbitMQ 安装包提供的 Erlang 运行时: %w", err)
	}
	confFile, err := filepath.Abs(confPath())
	if err != nil {
		return "", err
	}

	svc := winRabbitMQServiceXML{
		ID:          ServiceName,
		Name:        ServiceName,
		Description: "jarmaster rabbitmq",
		Executable:  serverBin,
		// WinSW supervises the process itself. -detached makes the batch process
		// exit immediately and leaves an orphan broker process behind.
		Arguments:  "",
		StartMode:  "Automatic",
		WorkingDir: home,
		LogPath:    logDir,
		Log:        winLogXML{Mode: "reset"},
		Env: []winEnv{
			{Name: "ERLANG_HOME", Value: erlangDir},
			{Name: "RABBITMQ_HOME", Value: home},
			{Name: "RABBITMQ_CONFIG_FILE", Value: strings.TrimSuffix(confFile, ".conf")},
			{Name: "RABBITMQ_BASE", Value: dataDir},
			{Name: "RABBITMQ_ENABLED_PLUGINS_FILE", Value: filepath.ToSlash(enabledPluginsPath(home))},
		},
	}
	output, err := xml.MarshalIndent(svc, "", "  ")
	if err != nil {
		return "", err
	}
	xmlContent := xml.Header + string(output)
	if err := fileutil.WriteFileManageWithEncoding(xmlPath, xmlContent, "UTF-8"); err != nil {
		return "", err
	}

	i.progress("已生成 WinSW 配置: %s", xmlPath)

	var out strings.Builder
	// A previous install may still be registered, possibly from another
	// directory. Both commands fail harmlessly when no service exists.
	i.progress("停止并注销可能存在的旧服务")
	out.WriteString(cmdutil.ExecuteWindowCommand("net stop " + ServiceName))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe uninstall", installDir))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe install", installDir))
	out.WriteString(cmdutil.ExecuteWindowCommand("net start " + ServiceName))
	i.progress("已注册并启动 Windows 服务")
	return out.String(), nil
}
