//go:build windows

package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

const (
	serviceName          = "jarmaster"
	moveFileReplace      = 0x1
	moveFileWriteThrough = 0x8
)

// RunInteractiveUpgrade replaces the executable registered for the JarMaster
// service when a different copy is double-clicked. The caller must already be
// elevated; main.go's existing UAC path provides that elevation.
func RunInteractiveUpgrade() (bool, error) {
	current, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("获取当前 JarMaster 路径失败: %w", err)
	}
	current, err = filepath.Abs(current)
	if err != nil {
		return false, fmt.Errorf("解析当前 JarMaster 路径失败: %w", err)
	}

	target, err := registeredExecutable()
	if err != nil {
		if errors.Is(err, errServiceNotInstalled) {
			return false, nil
		}
		return false, err
	}
	if sameExecutable(current, target) {
		return false, nil
	}

	if err := stopService(); err != nil {
		return false, err
	}
	if err := replaceExecutable(current, target); err != nil {
		return false, fmt.Errorf("覆盖旧版 JarMaster 失败: %w", err)
	}

	cmd := exec.Command(target, "init", "--windows-auto-init")
	cmd.Dir = filepath.Dir(target)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("启动升级后的 JarMaster 失败: %w", err)
	}
	return true, nil
}

func sameExecutable(current, target string) bool {
	return strings.EqualFold(filepath.Clean(current), filepath.Clean(target))
}

var errServiceNotInstalled = errors.New("jarmaster service is not installed")

func registeredExecutable() (string, error) {
	output, err := exec.Command("sc.exe", "qc", serviceName).CombinedOutput()
	if err != nil {
		return "", errServiceNotInstalled
	}
	for _, line := range strings.Split(string(output), "\n") {
		if value, ok := parseBinaryPathLine(line); ok {
			return filepath.Abs(value)
		}
	}
	return "", fmt.Errorf("sc.exe 未返回 jarmaster 服务的可执行文件路径")
}

func parseBinaryPathLine(line string) (string, bool) {
	line = strings.TrimSpace(line)
	key := strings.Index(strings.ToUpper(line), "BINARY_PATH_NAME")
	if key < 0 {
		return "", false
	}
	value := strings.TrimSpace(line[key+len("BINARY_PATH_NAME"):])
	value = strings.TrimSpace(strings.TrimPrefix(value, ":"))
	if value == "" {
		return "", false
	}
	if value[0] == '"' {
		if end := strings.IndexByte(value[1:], '"'); end >= 0 {
			return value[1 : end+1], true
		}
		return "", false
	}
	fields := strings.Fields(value)
	return fields[0], len(fields) > 0
}

func stopService() error {
	_ = exec.Command("sc.exe", "stop", serviceName).Run()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		output, err := exec.Command("sc.exe", "query", serviceName).CombinedOutput()
		if err != nil {
			return fmt.Errorf("查询 JarMaster 服务状态失败: %w", err)
		}
		if strings.Contains(strings.ToUpper(string(output)), "STOPPED") {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("等待 JarMaster 服务停止超时")
}

func replaceExecutable(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	temp, err := os.CreateTemp(filepath.Dir(target), ".jarmaster-upgrade-*.exe")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := io.Copy(temp, input); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(tempPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, moveFileReplace|moveFileWriteThrough)
}
