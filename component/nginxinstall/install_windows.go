//go:build windows

package nginxinstall

import (
	"encoding/xml"
	"fmt"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/fileutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type winNginxServiceXML struct {
	XMLName        xml.Name  `xml:"service"`
	ID             string    `xml:"id"`
	Name           string    `xml:"name"`
	Description    string    `xml:"description"`
	Executable     string    `xml:"executable"`
	Arguments      string    `xml:"arguments"`
	StopExecutable string    `xml:"stopexecutable"`
	StopArguments  string    `xml:"stoparguments"`
	StartMode      string    `xml:"startmode"`
	WorkingDir     string    `xml:"workingdirectory"`
	LogPath        string    `xml:"logpath"`
	Log            winLogXML `xml:"log"`
}

type winLogXML struct {
	Mode string `xml:"mode,attr"`
}

func registerAndStart(prefix string, emit func(string, ...any)) (string, error) {
	bin := BinOf(prefix)
	exePath := filepath.Join(prefix, ServiceName+".exe")
	xmlPath := filepath.Join(prefix, ServiceName+".xml")
	logDir := filepath.Join(prefix, "logs")
	if err := fileutil.InitFolderPath(logDir); err != nil {
		return "", err
	}

	if _, err := os.Stat(exePath); os.IsNotExist(err) {
		src := filepath.Join("run", "resources", "windows", "deploy.exe")
		if _, err := os.Stat(src); os.IsNotExist(err) {
			src = filepath.Join("resources", "windows", "deploy.exe")
		}
		if err := fileutil.CopyFile(src, exePath); err != nil {
			return "", err
		}
	}

	svc := winNginxServiceXML{
		ID:          ServiceName,
		Name:        ServiceName,
		Description: "jarmaster nginx",
		Executable:  bin,
		Arguments:   "-p " + prefix,
		// Killing the master leaves the workers running and the listening
		// socket bound, so hand the shutdown to nginx itself.
		StopExecutable: bin,
		StopArguments:  "-p " + prefix + " -s stop",
		StartMode:      "Automatic",
		WorkingDir:     prefix,
		LogPath:        logDir,
		Log:            winLogXML{Mode: "reset"},
	}
	output, err := xml.MarshalIndent(svc, "", "  ")
	if err != nil {
		return "", err
	}
	if err := fileutil.WriteFileManageWithEncoding(xmlPath, xml.Header+string(output), "UTF-8"); err != nil {
		return "", err
	}
	emit("已生成 WinSW 配置: %s", xmlPath)

	var out strings.Builder
	// A previous install may still be registered, possibly from another
	// directory. Both commands fail harmlessly when no service exists.
	emit("停止并注销可能存在的旧服务")
	out.WriteString(cmdutil.ExecuteWindowCommand("net stop " + ServiceName))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe uninstall", prefix))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe install", prefix))
	out.WriteString(cmdutil.ExecuteWindowCommand("net start " + ServiceName))
	emit("已注册并启动 Windows 服务")
	return out.String(), nil
}

// ServiceActive reports whether the WinSW service is running.
func ServiceActive() bool {
	output, _ := exec.Command("sc", "query", ServiceName).CombinedOutput()
	return strings.Contains(string(output), "RUNNING")
}

// ControlService runs one of start/stop/restart/reload against the install.
func ControlService(action string) (string, error) {
	prefix := InstallPath()
	switch action {
	case "start", "stop", "restart":
		output := cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe "+action, prefix)
		if action != "stop" && !ServiceActive() {
			return output, fmt.Errorf("Nginx 服务%s失败: %s", actionLabel(action), strings.TrimSpace(output))
		}
		return output, nil
	case "reload":
		return runNginx(prefix, "-s", "reload")
	}
	return "", fmt.Errorf("不支持的操作: %s", action)
}

// TestConfig runs "nginx -t" against the install and returns its output either
// way, since that is what names the offending directive.
func TestConfig() (string, error) {
	return runNginx(InstallPath(), "-t")
}

func runNginx(prefix string, args ...string) (string, error) {
	output, err := exec.Command(BinOf(prefix), append([]string{"-p", prefix}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

func actionLabel(action string) string {
	switch action {
	case "start":
		return "启动"
	case "restart":
		return "重启"
	}
	return action
}
