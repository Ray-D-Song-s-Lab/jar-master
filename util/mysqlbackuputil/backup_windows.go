//go:build windows

package mysqlbackuputil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
)

const mysqlClientToolName = "mysql-client"

func PlatformName() string {
	return "windows"
}

func mysqlToolDir() string {
	return filepath.Join("run", "tools", mysqlClientToolName)
}

func mysqldumpBin() (string, error) {
	candidate := filepath.Join(mysqlToolDir(), "mysqldump.exe")
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return exec.LookPath("mysqldump")
}

func mysqlBin() (string, error) {
	candidate := filepath.Join(mysqlToolDir(), "mysql.exe")
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return exec.LookPath("mysql")
}

func mysqlbinlogBin() (string, error) {
	candidate := filepath.Join(mysqlToolDir(), "mysqlbinlog.exe")
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return exec.LookPath("mysqlbinlog")
}

func EnsureMySQLClientTools(logFn func(string)) error {
	if _, err := mysqldumpBin(); err == nil {
		return nil
	}
	bundleCandidates := []string{
		filepath.Join("run", "resources", mysqlClientToolName, "windows-amd64.zip"),
		filepath.Join("resources", mysqlClientToolName, "windows-amd64.zip"),
	}
	var bundle string
	for _, c := range bundleCandidates {
		if _, statErr := os.Stat(c); statErr == nil {
			bundle = c
			break
		}
	}
	if bundle == "" {
		return fmt.Errorf("未找到 MySQL 客户端工具包，请将 windows-amd64.zip 放入 resources/%s", mysqlClientToolName)
	}
	dest := mysqlToolDir()
	if logFn != nil {
		logFn("解压 MySQL 客户端工具…")
	}
	_ = os.RemoveAll(dest)
	if err := fileutil.InitFolderPath(dest); err != nil {
		return err
	}
	return runCommand(logFn, "powershell", "-NoProfile", "-Command",
		fmt.Sprintf("Expand-Archive -Path '%s' -DestinationPath '%s' -Force", bundle, dest))
}

type BackupResult struct {
	Path           string
	SizeBytes      int64
	ToLSN          string
	BinlogFile     string
	BinlogPosition string
}

func connectionFlags(target dbutil.Target) []string {
	host := target.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return []string{
		"-h" + host,
		"-P" + target.Port,
		"-u" + target.User,
		"-p" + target.Password,
	}
}

func RunFullBackup(target dbutil.Target, setRoot string, compress bool, logFn func(string)) (BackupResult, error) {
	if err := EnsureMySQLClientTools(logFn); err != nil {
		return BackupResult{}, err
	}
	dumpBin, err := mysqldumpBin()
	if err != nil {
		return BackupResult{}, err
	}
	fullDir := FullDir(setRoot)
	if err := fileutil.InitFolderPath(fullDir); err != nil {
		return BackupResult{}, err
	}
	dumpPath := DumpPath(setRoot, compress)
	args := []string{
		"--single-transaction",
		"--routines",
		"--triggers",
		"--events",
		"--source-data=2",
		"--all-databases",
	}
	args = append(args, connectionFlags(target)...)
	if compress {
		if logFn != nil {
			logFn("执行 mysqldump 并压缩…")
		}
		shell := fmt.Sprintf("\"%s\" %s | gzip > \"%s\"", dumpBin, strings.Join(args, " "), dumpPath)
		if err := runCommand(logFn, "cmd", "/c", shell); err != nil {
			return BackupResult{}, err
		}
	} else {
		args = append(args, "--result-file="+dumpPath)
		if err := runCommand(logFn, dumpBin, args...); err != nil {
			return BackupResult{}, err
		}
	}
	info, err := QueryBinlogStatus(target)
	if err != nil {
		return BackupResult{}, err
	}
	if err := syncBinlogFilesWindows(setRoot, logFn); err != nil && logFn != nil {
		logFn("同步 binlog 警告: " + err.Error())
	}
	size := int64(0)
	if fi, statErr := os.Stat(dumpPath); statErr == nil {
		size = fi.Size()
	}
	return BackupResult{
		Path:           dumpPath,
		SizeBytes:      size,
		BinlogFile:     info.File,
		BinlogPosition: info.Position,
	}, nil
}

func RunIncrementalBackup(target dbutil.Target, setRoot, _baseDir, runID string, logFn func(string)) (BackupResult, error) {
	cfg := configutil.GetMySQLBackupConfig()
	srcDir := strings.TrimSpace(cfg.BinlogSourceDir)
	if srcDir == "" {
		if datadir, err := QueryVariable(target, "datadir"); err == nil {
			srcDir = datadir
		}
	}
	if srcDir == "" {
		return BackupResult{}, fmt.Errorf("请配置 mysql.backup.binlogSourceDir 以便复制 binlog")
	}
	current, err := QueryBinlogStatus(target)
	if err != nil {
		return BackupResult{}, err
	}
	incDir := IncrementalDir(setRoot, runID)
	if err := fileutil.InitFolderPath(incDir); err != nil {
		return BackupResult{}, err
	}
	copied := 0
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return BackupResult{}, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasSuffix(name, ".index") {
			continue
		}
		if !strings.HasPrefix(name, "mysql-bin") && !strings.Contains(name, "bin.") {
			continue
		}
		if logFn != nil {
			logFn("复制 binlog: " + name)
		}
		if err := fileutil.CopyFile(filepath.Join(srcDir, name), filepath.Join(incDir, name)); err != nil {
			return BackupResult{}, err
		}
		copied++
	}
	if copied == 0 && logFn != nil {
		logFn("无新 binlog 文件需要复制")
	}
	if err := syncBinlogFilesWindows(setRoot, logFn); err != nil && logFn != nil {
		logFn("同步 binlog 警告: " + err.Error())
	}
	size, _ := DirSize(incDir)
	return BackupResult{
		Path:           incDir,
		SizeBytes:      size,
		BinlogFile:     current.File,
		BinlogPosition: current.Position,
	}, nil
}

func syncBinlogFilesWindows(setRoot string, logFn func(string)) error {
	cfg := configutil.GetMySQLBackupConfig()
	srcDir := strings.TrimSpace(cfg.BinlogSourceDir)
	if srcDir == "" {
		return nil
	}
	destDir := BinlogDir(setRoot)
	if err := fileutil.InitFolderPath(destDir); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasSuffix(name, ".index") {
			continue
		}
		if !strings.HasPrefix(name, "mysql-bin") && !strings.Contains(name, "bin.") {
			continue
		}
		if logFn != nil {
			logFn("归档 binlog: " + name)
		}
		if err := fileutil.CopyFile(filepath.Join(srcDir, name), filepath.Join(destDir, name)); err != nil {
			return err
		}
	}
	return nil
}

func RestoreBackup(target dbutil.Target, setRoot string, pointInTime string, _stopService bool, logFn func(string)) error {
	if err := EnsureMySQLClientTools(logFn); err != nil {
		return err
	}
	mysqlClient, err := mysqlBin()
	if err != nil {
		return err
	}
	cfg := configutil.GetMySQLBackupConfig()
	dumpPath := DumpPath(setRoot, cfg.Compress)
	if _, err := os.Stat(dumpPath); err != nil {
		dumpPath = DumpPath(setRoot, !cfg.Compress)
	}
	if logFn != nil {
		logFn("导入全量 dump…")
	}
	if strings.HasSuffix(dumpPath, ".gz") {
		shell := fmt.Sprintf("gzip -dc \"%s\" | \"%s\" %s", dumpPath, mysqlClient, strings.Join(connectionFlags(target), " "))
		if err := runCommand(logFn, "cmd", "/c", shell); err != nil {
			return err
		}
	} else {
		args := append(connectionFlags(target), "-e", "source "+dumpPath)
		if err := runCommand(logFn, mysqlClient, args...); err != nil {
			return err
		}
	}
	if strings.TrimSpace(pointInTime) != "" {
		if err := applyBinlogChain(target, setRoot, pointInTime, logFn); err != nil {
			return err
		}
	}
	return dbutil.Ping(target)
}

func applyBinlogChain(target dbutil.Target, setRoot, pointInTime string, logFn func(string)) error {
	mysqlClient, err := mysqlBin()
	if err != nil {
		return err
	}
	mysqlbinlog, err := mysqlbinlogBin()
	if err != nil {
		return err
	}
	dirs := []string{BinlogDir(setRoot), filepath.Join(setRoot, "incremental")}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				sub := filepath.Join(dir, entry.Name())
				subEntries, err := os.ReadDir(sub)
				if err != nil {
					continue
				}
				for _, subEntry := range subEntries {
					if subEntry.IsDir() || strings.HasSuffix(subEntry.Name(), ".index") {
						continue
					}
					path := filepath.Join(sub, subEntry.Name())
					if logFn != nil {
						logFn("应用 binlog: " + path)
					}
					shell := fmt.Sprintf("\"%s\" --stop-datetime=%s \"%s\" | \"%s\" %s",
						mysqlbinlog, pointInTime, path, mysqlClient, strings.Join(connectionFlags(target), " "))
					if err := runCommand(logFn, "cmd", "/c", shell); err != nil {
						return err
					}
				}
				continue
			}
			if strings.HasSuffix(entry.Name(), ".index") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if logFn != nil {
				logFn("应用 binlog: " + path)
			}
			shell := fmt.Sprintf("\"%s\" --stop-datetime=%s \"%s\" | \"%s\" %s",
				mysqlbinlog, pointInTime, path, mysqlClient, strings.Join(connectionFlags(target), " "))
			if err := runCommand(logFn, "cmd", "/c", shell); err != nil {
				return err
			}
		}
	}
	return nil
}
