//go:build linux

package redisinstall

import (
	"fmt"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/privilegeutil"
	"os"
	"path/filepath"
	"strings"
)

func scriptDir() string {
	return filepath.Join(InstallPath(), "scripts")
}

func linuxResourceDir() string {
	linuxRes := filepath.Join("run", "resources", "linux")
	if _, err := os.Stat(linuxRes); os.IsNotExist(err) {
		linuxRes = filepath.Join("resources", "linux")
	}
	return linuxRes
}

func replaceFile(path string, pairs map[string]string) error {
	content, err := fileutil.ReadFileWithEncodingKeepLine(path, "UTF-8")
	if err != nil {
		return err
	}
	for k, v := range pairs {
		content = strings.ReplaceAll(content, k, v)
	}
	return fileutil.WriteFileManage(path, content)
}

func writeScripts(bin, conf string, log *strings.Builder) (string, error) {
	dir, err := filepath.Abs(scriptDir())
	if err != nil {
		return "", err
	}
	if err := fileutil.InitFolderPath(dir); err != nil {
		return "", fmt.Errorf("创建脚本目录失败: %w", err)
	}

	startPath := filepath.Join(dir, "start.sh")
	stopPath := filepath.Join(dir, "stop.sh")
	_ = os.Remove(startPath)
	_ = os.Remove(stopPath)

	res := linuxResourceDir()
	if err := fileutil.CopyFile(filepath.Join(res, "redis-start.sh"), startPath); err != nil {
		return "", err
	}
	if err := fileutil.CopyFile(filepath.Join(res, "redis-stop.sh"), stopPath); err != nil {
		return "", err
	}

	pairs := map[string]string{
		"[redisBin]":  bin,
		"[redisConf]": conf,
	}
	if err := replaceFile(startPath, pairs); err != nil {
		return "", err
	}
	if err := replaceFile(stopPath, pairs); err != nil {
		return "", err
	}
	_ = os.Chmod(startPath, 0755)
	_ = os.Chmod(stopPath, 0755)
	log.WriteString("已生成启动脚本: " + dir + "\n")
	return dir, nil
}

func registerAndStart(log *strings.Builder) (string, error) {
	bin, err := filepath.Abs(BinPath())
	if err != nil {
		return "", err
	}
	conf, err := filepath.Abs(confPath())
	if err != nil {
		return "", err
	}

	dir, err := writeScripts(bin, conf, log)
	if err != nil {
		return "", err
	}

	if !privilegeutil.IsRoot() {
		return "", fmt.Errorf("安装 Redis 需要 root 权限，请先以 root 运行 jarmaster（sudo ./jarmaster-linux-arm64 install && sudo systemctl start jarmaster）")
	}
	return registerSystemService(log, dir)
}

func registerSystemService(log *strings.Builder, dir string) (string, error) {
	servicePath := filepath.Join("/etc/systemd/system", ServiceName+".service")
	templatePath := filepath.Join(linuxResourceDir(), "redis.service")
	// Stop before rewriting the unit: a previous install may still be running
	// from another directory, and its ExecStop must still point at the scripts
	// that started it. Reinstalling without this leaves the old instance
	// holding the Redis port.
	log.WriteString("停止可能存在的旧服务\n")
	_ = cmdutil.ExecuteLinuxCommand("systemctl stop " + ServiceName + ".service")
	_ = os.Remove(servicePath)
	if err := fileutil.CopyFile(templatePath, servicePath); err != nil {
		return "", err
	}
	if err := replaceFile(servicePath, map[string]string{
		"[scriptDir]": dir,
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
