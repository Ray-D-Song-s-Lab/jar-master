//go:build windows

package redisinstall

import (
	"encoding/xml"
	"fmt"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/fileutil"
	"os"
	"path/filepath"
	"strings"
)

type winRedisServiceXML struct {
	XMLName     xml.Name  `xml:"service"`
	ID          string    `xml:"id"`
	Name        string    `xml:"name"`
	Description string    `xml:"description"`
	Executable  string    `xml:"executable"`
	Arguments   string    `xml:"arguments"`
	StartMode   string    `xml:"startmode"`
	LogPath     string    `xml:"logpath"`
	Log         winLogXML `xml:"log"`
}

type winLogXML struct {
	Mode string `xml:"mode,attr"`
}

func registerAndStart(log *strings.Builder) (string, error) {
	installDir := InstallPath()
	bin, err := filepath.Abs(BinPath())
	if err != nil {
		return "", err
	}
	conf, err := filepath.Abs(confPath())
	if err != nil {
		return "", err
	}
	// The bundled Windows Redis is an MSYS2 build. Passing a native Windows
	// path makes its runtime prepend the working directory (for example,
	// /redis/C:\\...), so Redis cannot find its configuration file.
	confArg, err := msysPath(conf)
	if err != nil {
		return "", err
	}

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

	svc := winRedisServiceXML{
		ID:          ServiceName,
		Name:        ServiceName,
		Description: "jarmaster redis",
		Executable:  bin,
		Arguments:   confArg,
		StartMode:   "Automatic",
		LogPath:     logDir,
		Log:         winLogXML{Mode: "reset"},
	}
	output, err := xml.MarshalIndent(svc, "", "  ")
	if err != nil {
		return "", err
	}
	xmlContent := xml.Header + string(output)
	if err := fileutil.WriteFileManageWithEncoding(xmlPath, xmlContent, "UTF-8"); err != nil {
		return "", err
	}

	log.WriteString("已生成 WinSW 配置: " + xmlPath + "\n")

	var out strings.Builder
	// A previous install may still be registered, possibly from another
	// directory. Both commands fail harmlessly when no service exists.
	log.WriteString("停止并注销可能存在的旧服务\n")
	out.WriteString(cmdutil.ExecuteWindowCommand("net stop " + ServiceName))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe uninstall", installDir))
	out.WriteString(cmdutil.ExecuteWindowCommandWithPath(ServiceName+".exe install", installDir))
	out.WriteString(cmdutil.ExecuteWindowCommand("net start " + ServiceName))
	log.WriteString("已注册并启动 Windows 服务\n")
	return out.String(), nil
}

// msysPath converts an absolute Windows path to the form expected by MSYS2
// programs. Example: C:\\redis\\redis.conf becomes /cygdrive/c/redis/redis.conf.
func msysPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	volume := filepath.VolumeName(abs)
	if len(volume) != 2 || volume[1] != ':' {
		return "", fmt.Errorf("无法转换为 MSYS 路径: %s", abs)
	}
	rest := strings.TrimPrefix(abs, volume)
	return "/cygdrive/" + strings.ToLower(volume[:1]) + filepath.ToSlash(rest), nil
}
