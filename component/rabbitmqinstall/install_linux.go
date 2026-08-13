//go:build linux

package rabbitmqinstall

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

func writeScripts(i *installer) (string, error) {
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
	if err := fileutil.CopyFile(filepath.Join(res, "rabbitmq-start.sh"), startPath); err != nil {
		return "", err
	}
	if err := fileutil.CopyFile(filepath.Join(res, "rabbitmq-stop.sh"), stopPath); err != nil {
		return "", err
	}

	home, err := filepath.Abs(ServerHome())
	if err != nil {
		return "", err
	}
	erl, err := filepath.Abs(erlangHome())
	if err != nil {
		return "", err
	}
	confBase, err := filepath.Abs(strings.TrimSuffix(confPath(), ".conf"))
	if err != nil {
		return "", err
	}
	dataDir, err := filepath.Abs(filepath.Join(InstallPath(), "data"))
	if err != nil {
		return "", err
	}
	pairs := map[string]string{
		"[rabbitmqHome]": home,
		"[erlangHome]":   erl,
		"[confFileBase]": confBase,
		"[dataDir]":      dataDir,
	}
	if err := replaceFile(startPath, pairs); err != nil {
		return "", err
	}
	if err := replaceFile(stopPath, pairs); err != nil {
		return "", err
	}
	_ = os.Chmod(startPath, 0755)
	_ = os.Chmod(stopPath, 0755)
	i.progress("已生成启动脚本: %s", dir)
	return dir, nil
}

func registerAndStart(i *installer) (string, error) {
	dir, err := writeScripts(i)
	if err != nil {
		return "", err
	}
	if !privilegeutil.IsRoot() {
		return "", fmt.Errorf("安装 RabbitMQ 需要 root 权限，请先以 root 运行 jarmaster")
	}
	return registerSystemService(i, dir)
}

func registerSystemService(i *installer, dir string) (string, error) {
	servicePath := filepath.Join("/etc/systemd/system", ServiceName+".service")
	templatePath := filepath.Join(linuxResourceDir(), "rabbitmq.service")
	// Stop before rewriting the unit: a previous install may still be running
	// from another directory, and its ExecStop must still point at the scripts
	// that started it. Reinstalling without this leaves the old broker holding
	// the AMQP port.
	i.progress("停止可能存在的旧服务")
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

	i.progress("已注册 systemd 服务: %s", ServiceName)

	var out strings.Builder
	i.progress("执行 systemctl daemon-reload")
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl daemon-reload"))
	i.progress("执行 systemctl reset-failed")
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl reset-failed"))
	i.progress("执行 systemctl enable %s.service", ServiceName)
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl enable " + ServiceName + ".service"))
	i.progress("执行 systemctl start %s.service", ServiceName)
	out.WriteString(cmdutil.ExecuteLinuxCommand("systemctl start " + ServiceName + ".service"))
	i.progress("已发送 RabbitMQ 服务启动请求")
	i.trace("systemd unit=%s", servicePath)
	i.trace("systemctl show: %s", strings.TrimSpace(cmdutil.ExecuteLinuxCommand("systemctl show "+ServiceName+" -p ActiveState,SubState,MainPID,ExecMainStartTimestamp --value")))
	if pid, uptime := findBeamProcess(); pid > 0 {
		i.trace("启动后 beam.smp pid=%d 运行时长=%s", pid, uptime)
	}
	return out.String(), nil
}
