//go:build linux

package redisinstall

import (
	"jarmanage-go/util/cmdutil"
	"jarmanage-go/util/fileutil"
	"os"
	"path/filepath"
	"strings"
)

func registerAndStart(log *strings.Builder) (string, error) {
	bin, err := filepath.Abs(BinPath())
	if err != nil {
		return "", err
	}
	conf, err := filepath.Abs(confPath())
	if err != nil {
		return "", err
	}

	startPath := filepath.Join("/etc/systemd/system", ServiceName+"start.sh")
	stopPath := filepath.Join("/etc/systemd/system", ServiceName+"stop.sh")
	servicePath := filepath.Join("/etc/systemd/system", ServiceName+".service")

	_ = os.Remove(startPath)
	_ = os.Remove(stopPath)
	_ = os.Remove(servicePath)

	linuxRes := filepath.Join("run", "resources", "linux")
	if _, err := os.Stat(linuxRes); os.IsNotExist(err) {
		linuxRes = filepath.Join("resources", "linux")
	}

	_ = fileutil.CopyFile(filepath.Join(linuxRes, "redis-start.sh"), startPath)
	_ = fileutil.CopyFile(filepath.Join(linuxRes, "redis-stop.sh"), stopPath)
	_ = fileutil.CopyFile(filepath.Join(linuxRes, "redis.service"), servicePath)

	replaceFile := func(path string, pairs map[string]string) error {
		content, err := fileutil.ReadFileWithEncodingKeepLine(path, "UTF-8")
		if err != nil {
			return err
		}
		for k, v := range pairs {
			content = strings.ReplaceAll(content, k, v)
		}
		return fileutil.WriteFileManage(path, content)
	}

	if err := replaceFile(startPath, map[string]string{
		"[redisBin]": bin,
		"[redisConf]": conf,
	}); err != nil {
		return "", err
	}
	if err := replaceFile(stopPath, map[string]string{
		"[redisBin]": bin,
		"[redisConf]": conf,
	}); err != nil {
		return "", err
	}
	if err := replaceFile(servicePath, map[string]string{
		"[serviceName]": ServiceName,
	}); err != nil {
		return "", err
	}

	log.WriteString("已注册 systemd 服务: " + ServiceName + "\n")

	var out strings.Builder
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl daemon-reload"))
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl reset-failed"))
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl enable " + ServiceName + ".service"))
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl start " + ServiceName + ".service"))
	log.WriteString("已启动服务\n")
	return out.String(), nil
}
