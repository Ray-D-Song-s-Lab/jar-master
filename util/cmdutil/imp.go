package cmdutil

import (
	"context"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/platformutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	commandDir = "run/command"
)

// ExecuteWindowCommand 执行一条 Windows 命令，返回执行结果（不删除临时文件）。
// Windows 命令输出通常为 GBK 编码。
func ExecuteWindowCommand(stam string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	cmd := exec.Command("cmd.exe", "/c", stam)
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	err = cmd.Run()
	if err != nil {
		logutil.Error("%v", err)
	}
	content, err := fileutil.ReadFileWithEncoding(resultFilePath, "GBK")
	if err != nil {
		logutil.Error("ExecuteWindowCommand read error: %v", err)
	}
	return content
}

// ExecuteWindowCommandWithPath 执行一条 Windows 命令，并指定工作目录（执行后删除临时文件）。
func ExecuteWindowCommandWithPath(stam, executePath string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	cmd := exec.Command("cmd.exe", "/c", stam)
	cmd.Dir = executePath
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	err = cmd.Run()
	if err != nil {
		logutil.Error("%v", err)
	}
	content, err := fileutil.ReadFileWithEncoding(resultFilePath, "GBK")
	if err != nil {
		logutil.Error("ExecuteWindowCommandWithPath read error: %v", err)
	}
	_ = os.Remove(resultFilePath)
	return content
}

// ExecuteWindowCommandStoreFile 执行一条 Windows 命令，仅返回保存输出内容的临时文件路径。
func ExecuteWindowCommandStoreFile(stam string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	cmd := exec.Command("cmd.exe", "/c", stam)
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	err = cmd.Run()
	if err != nil {
		logutil.Error("%v", err)
	}
	return resultFilePath
}

// ExecuteCommandWithEnv runs a binary with args and extra environment variables.
func ExecuteCommandWithEnv(extraEnv []string, bin string, args ...string) string {
	return ExecuteCommandWithEnvTimeout(0, extraEnv, bin, args...)
}

// ExecuteCommandWithEnvTimeout runs a binary with optional process timeout (0 = no limit).
func ExecuteCommandWithEnvTimeout(timeout time.Duration, extraEnv []string, bin string, args ...string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	ctx := context.Background()
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = mergeEnv(os.Environ(), extraEnv)
	setCommandProcessGroup(cmd)
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	runErr := cmd.Run()
	if timeout > 0 && ctx.Err() == context.DeadlineExceeded && cmd.Process != nil {
		killProcessGroup(cmd.Process.Pid)
	}
	if runErr != nil {
		logutil.Error("%v", runErr)
	}
	enc := "UTF-8"
	if platformutil.GetDepolyPlatform() == platformutil.Windows {
		enc = "GBK"
	}
	content, err := fileutil.ReadFileWithEncoding(resultFilePath, enc)
	if err != nil {
		logutil.Error("ExecuteCommandWithEnv read error: %v", err)
	}
	_ = os.Remove(resultFilePath)
	if timeout > 0 && ctx.Err() == context.DeadlineExceeded {
		if content != "" {
			content += "\n"
		}
		content += "Error: command timed out"
	}
	return content
}

// mergeEnv applies overrides by variable name. Appending overrides directly
// leaves duplicate names in execve's environment, where some Linux runtimes
// read the first value instead of the intended override.
func mergeEnv(base, overrides []string) []string {
	result := append([]string(nil), base...)
	index := make(map[string]int, len(result))
	for i, item := range result {
		if name, _, ok := strings.Cut(item, "="); ok {
			index[name] = i
		}
	}
	for _, item := range overrides {
		name, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if i, exists := index[name]; exists {
			result[i] = item
			continue
		}
		index[name] = len(result)
		result = append(result, item)
	}
	return result
}

// ExecuteLinuxCommand 执行一条 Linux 命令，返回执行结果（执行后删除临时文件）。
func ExecuteLinuxCommand(stam string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	cmd := exec.Command("/bin/sh", "-c", stam)
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	err = cmd.Run()
	if err != nil {
		logutil.Error("%v", err)
	}
	content, err := fileutil.ReadFileWithEncoding(resultFilePath, "UTF-8")
	if err != nil {
		logutil.Error("ExecuteLinuxCommand read error: %v", err)
	}
	_ = os.Remove(resultFilePath)
	return content
}

// ExecuteLinuxCommandWithStore 执行一条 Linux 命令，仅返回保存输出内容的临时文件路径。
func ExecuteLinuxCommandWithStore(stam string) string {
	clearCommandLog()
	resultFilePath, err := prepareTempFile()
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}

	cmd := exec.Command("/bin/sh", "-c", stam)
	outFile, err := os.Create(resultFilePath)
	if err != nil {
		logutil.Error("%v", err)
		return ""
	}
	defer outFile.Close()
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	err = cmd.Run()
	if err != nil {
		logutil.Error("%v", err)
	}
	return resultFilePath
}

// ExecuteCommandKeepLine 执行命令并保留输出中的换行符。
func ExecuteCommandKeepLine(stam string) string {
	var filePath, result string
	var err error
	if platformutil.GetDepolyPlatform() == platformutil.Windows {
		filePath = ExecuteWindowCommandStoreFile(stam)
		result, err = fileutil.ReadFileWithEncodingKeepLine(filePath, "GBK")
		if err != nil {
			logutil.Error("ExecuteCommandKeepLine GBK read error: %v", err)
		}
	} else {
		filePath = ExecuteLinuxCommandWithStore(stam)
		result, err = fileutil.ReadFileWithEncodingKeepLine(filePath, "UTF-8")
		if err != nil {
			logutil.Error("ExecuteCommandKeepLine read error: %v", err)
		}
	}
	return result
}

// clearCommandLog 清理超过60秒的旧临时文件
func clearCommandLog() {
	folderPath := commandDir
	info, err := os.Stat(folderPath)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		logutil.Error("%v", err)
		return
	}
	if !info.IsDir() {
		return
	}

	entries, err := os.ReadDir(folderPath)
	if err != nil {
		logutil.Error("%v", err)
		return
	}

	cutoff := time.Now().Add(-60 * time.Second)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fullPath := filepath.Join(folderPath, entry.Name())
		fileInfo, err := entry.Info()
		if err != nil {
			continue
		}
		if fileInfo.ModTime().Before(cutoff) {
			_ = os.Remove(fullPath)
		}
	}
}

// prepareTempFile 创建 command 目录，并以随机 UUID 生成临时 .cmd 文件
func prepareTempFile() (string, error) {
	folderPath := commandDir
	if err := os.MkdirAll(folderPath, os.ModePerm); err != nil {
		return "", err
	}
	newGuid := commonutil.GetNewGuid()
	tempFileName := newGuid + ".cmd"
	return filepath.Join(folderPath, tempFileName), nil
}
