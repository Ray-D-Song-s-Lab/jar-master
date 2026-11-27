//go:build linux

package mysqlbackuputil

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"jarmaster-go/util/taskexec"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
)

func PlatformName() string { return "linux" }

type BackupResult struct {
	Path                string
	SizeBytes           int64
	ToLSN               string
	BinlogFile          string
	BinlogPosition      string
	BinlogStartFile     string
	BinlogStartPosition string
	BinlogEndFile       string
	BinlogEndPosition   string
	ManifestPath        string
	Checksum            string
}

type pxbCLIResult struct {
	Path           string `json:"path"`
	SizeBytes      int64  `json:"sizeBytes"`
	ToLSN          string `json:"toLSN"`
	BinlogFile     string `json:"binlogFile"`
	BinlogPosition string `json:"binlogPosition"`
}

var pxbCommandRunner = runPXBCommand

func pxbCLIPath() string {
	return filepath.Join(chrootdb.MySQL.InstallPath(), "bin", "chroot-mysql-pxb")
}

func pxbCommonArgs(target dbutil.Target, setRoot string) []string {
	return []string{
		"--rootfs", filepath.Join(chrootdb.MySQL.InstallPath(), "rootfs"),
		"--data-dir", chrootdb.MySQL.DataPath(),
		"--credentials-file", chrootdb.MySQL.CredentialsFile(),
		"--backup-dir", setRoot,
		"--host", target.Host,
		"--port", target.Port,
		"--user", target.User,
	}
}

func runPXBCommand(logFn func(string), args ...string) (pxbCLIResult, error) {
	cmd := taskexec.Command(pxbCLIPath(), args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return pxbCLIResult{}, err
	}
	if err := cmd.Start(); err != nil {
		return pxbCLIResult{}, err
	}
	var stderrLines []string
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		stderrLines = append(stderrLines, line)
		if len(stderrLines) > 40 {
			stderrLines = stderrLines[len(stderrLines)-40:]
		}
		if logFn != nil {
			logFn(line)
		}
	}
	if err := scanner.Err(); err != nil {
		_ = taskexec.Kill(cmd)
		_ = cmd.Wait()
		return pxbCLIResult{}, err
	}
	if err := cmd.Wait(); err != nil {
		return pxbCLIResult{}, pxbCommandError(err, stderrLines)
	}
	var result pxbCLIResult
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		return pxbCLIResult{}, fmt.Errorf("chroot-mysql-pxb returned invalid JSON: %w", err)
	}
	return result, nil
}

func pxbCommandError(err error, stderrLines []string) error {
	message := strings.TrimSpace(strings.Join(stderrLines, "\n"))
	if message == "" {
		return err
	}
	const maxStderrLength = 4096
	if len(message) > maxStderrLength {
		message = message[len(message)-maxStderrLength:]
	}
	return fmt.Errorf("%w: %s", err, message)
}

func RunFullBackup(target dbutil.Target, setRoot string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	mode, err := ResolveMode(PlatformName(), target, configutil.GetMySQLBackupConfig().Mode)
	if err != nil {
		return BackupResult{}, err
	}
	if mode == ModeLogical {
		return RunLogicalFullBackup(target, setRoot, compress, throttleMBps, logFn)
	}
	args := append(pxbCommonArgs(target, setRoot), "--throttle-mbps", fmt.Sprint(throttleMBps))
	if compress {
		args = append(args, "--compress")
	}
	result, err := pxbCommandRunner(logFn, append(args, "backup-full")...)
	if err != nil {
		return BackupResult{}, err
	}
	return finalizePXBResult(result, FullDir(setRoot), setRoot, target, logFn), nil
}

func RunIncrementalBackup(target dbutil.Target, setRoot, baseDir, runID string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	mode, err := ResolveMode(PlatformName(), target, configutil.GetMySQLBackupConfig().Mode)
	if err != nil {
		return BackupResult{}, err
	}
	if mode == ModeLogical {
		return RunLogicalIncrementalBackup(target, setRoot, logFn)
	}
	baseRunID := "full"
	if filepath.Clean(baseDir) != filepath.Clean(FullDir(setRoot)) {
		baseRunID = filepath.Base(baseDir)
	}
	args := append(pxbCommonArgs(target, setRoot), "--throttle-mbps", fmt.Sprint(throttleMBps))
	if compress {
		args = append(args, "--compress")
	}
	result, err := pxbCommandRunner(logFn, append(args, "--run-id", runID, "--base-run-id", baseRunID, "backup-incremental")...)
	if err != nil {
		return BackupResult{}, err
	}
	return finalizePXBResult(result, IncrementalDir(setRoot, runID), setRoot, target, logFn), nil
}

func finalizePXBResult(result pxbCLIResult, hostPath, setRoot string, target dbutil.Target, logFn func(string)) BackupResult {
	if err := syncBinlogFiles(setRoot, target, logFn); err != nil && logFn != nil {
		logFn("同步 binlog 警告: " + err.Error())
	}
	return BackupResult{Path: hostPath, SizeBytes: result.SizeBytes, ToLSN: result.ToLSN, BinlogFile: result.BinlogFile, BinlogPosition: result.BinlogPosition}
}

func syncBinlogFiles(setRoot string, target dbutil.Target, logFn func(string)) error {
	srcDir, err := mysqlBinlogDirectory(target)
	if err != nil {
		return err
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
		if entry.IsDir() || (!strings.HasPrefix(name, "mysql-bin") && !strings.Contains(name, "bin.")) || strings.HasSuffix(name, ".index") {
			continue
		}
		if logFn != nil {
			logFn("复制 binlog: " + name)
		}
		if err := fileutil.CopyFile(filepath.Join(srcDir, name), filepath.Join(destDir, name)); err != nil {
			return err
		}
	}
	return nil
}

func mysqlBinlogDirectory(target dbutil.Target) (string, error) {
	if basename, err := QueryVariable(target, "log_bin_basename"); err == nil && basename != "" {
		return filepath.Dir(basename), nil
	}
	dataDir := chrootdb.MySQL.DataPath()
	if cfg := configutil.GetMySQLConfig(); strings.TrimSpace(cfg.DataPath) != "" {
		dataDir = cfg.DataPath
	}
	return dataDir, nil
}

func RestoreBackup(target dbutil.Target, setRoot string, pointInTime string, stopService bool, compressed bool, logFn func(string)) error {
	manifestPath := ManifestPath(setRoot)
	if manifest, err := ReadBackupManifest(setRoot); err == nil {
		if manifest.Format == "logical" {
			return RestoreLogicalBackup(target, setRoot, pointInTime, logFn)
		}
	} else if _, statErr := os.Stat(manifestPath); statErr == nil {
		return fmt.Errorf("备份清单无效，无法判断恢复格式: %w", err)
	}
	args := pxbCommonArgs(target, setRoot)
	if compressed {
		if _, err := pxbCommandRunner(logFn, append(args, "decompress")...); err != nil {
			return err
		}
	}
	if _, err := pxbCommandRunner(logFn, append(args, "prepare")...); err != nil {
		return err
	}
	cfg := configutil.GetMySQLBackupConfig()
	if stopService && cfg.StopServiceOnRestore {
		if logFn != nil {
			logFn("停止 MySQL 服务…")
		}
		if _, err := chrootdb.MySQL.ControlService("stop"); err != nil {
			return err
		}
	}
	dataPath := chrootdb.MySQL.DataPath()
	if mysqlCfg := configutil.GetMySQLConfig(); strings.TrimSpace(mysqlCfg.DataPath) != "" {
		dataPath = mysqlCfg.DataPath
	}
	if logFn != nil {
		logFn("清空数据目录并 copy-back…")
	}
	if err := clearDirContents(dataPath); err != nil {
		return err
	}
	if _, err := pxbCommandRunner(logFn, append(args, "copy-back")...); err != nil {
		return err
	}
	if strings.TrimSpace(pointInTime) != "" {
		if err := applyBinlogPITR(target, setRoot, pointInTime, logFn); err != nil {
			return err
		}
	}
	if stopService && cfg.StopServiceOnRestore {
		if logFn != nil {
			logFn("启动 MySQL 服务…")
		}
		if _, err := chrootdb.MySQL.ControlService("start"); err != nil {
			return err
		}
		var lastErr error
		for attempt := 0; attempt < 30; attempt++ {
			if lastErr = dbutil.Ping(target); lastErr == nil {
				return nil
			}
			time.Sleep(time.Second)
		}
		return fmt.Errorf("MySQL restored but did not become ready: %w", lastErr)
	}
	return dbutil.Ping(target)
}

func applyBinlogPITR(target dbutil.Target, setRoot, pointInTime string, logFn func(string)) error {
	mysqlBin, err := mysqlClientBin()
	if err != nil {
		return err
	}
	mysqlbinlog, err := mysqlbinlogBin()
	if err != nil {
		return err
	}
	defaults, cleanup, err := logicalClientDefaultsFile(target)
	if err != nil {
		return err
	}
	defer cleanup()
	entries, err := os.ReadDir(BinlogDir(setRoot))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), ".index") {
			continue
		}
		path := filepath.Join(BinlogDir(setRoot), entry.Name())
		if logFn != nil {
			logFn("应用 binlog PITR: " + entry.Name())
		}
		inputPath, inputCleanup, err := stageToolInput(mysqlbinlog, path)
		if err != nil {
			return err
		}
		args := []string{"--stop-datetime=" + mysqlbinlogStopDatetime(pointInTime), inputPath}
		pipeErr := pipeCommand(mysqlbinlog, args, mysqlBin, []string{defaultsArg(defaults)})
		inputCleanup()
		if pipeErr != nil {
			return pipeErr
		}
	}
	return nil
}

func clearDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		} else if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func mysqlRootfsPath() string {
	return filepath.Join(chrootdb.MySQL.InstallPath(), "rootfs")
}

func mysqlToolCommand(name string) ([]string, error) {
	rootfs := mysqlRootfsPath()
	if mysqlUseChroot() {
		chroot, lookupErr := execLookPathImpl("chroot")
		if lookupErr != nil {
			return nil, fmt.Errorf("找不到 chroot，无法执行 MySQL 客户端工具 %s", name)
		}
		return []string{chroot, rootfs, "/usr/bin/env", "LD_LIBRARY_PATH=/usr/lib/private", filepath.ToSlash(filepath.Join("/usr/bin", name))}, nil
	}
	path, err := execLookPathImpl(name)
	if err != nil {
		return nil, fmt.Errorf("缺少 MySQL logical 客户端工具 %s", name)
	}
	return []string{path}, nil
}

func mysqlUseChroot() bool {
	if info, err := os.Stat(mysqlRootfsPath()); err != nil || !info.IsDir() {
		return false
	}
	for _, name := range []string{"mysqldump", "mysql", "mysqlbinlog"} {
		if _, err := os.Stat(filepath.Join(mysqlRootfsPath(), "usr", "bin", name)); err != nil {
			return false
		}
	}
	return true
}

func logicalEnsureTools(_ func(string)) error {
	for _, name := range []string{"mysqldump", "mysql", "mysqlbinlog"} {
		if _, err := mysqlToolCommand(name); err != nil {
			return err
		}
	}
	return nil
}

func logicalMysqldumpBin() ([]string, error) { return mysqlToolCommand("mysqldump") }

func logicalMysqlBin() ([]string, error) { return mysqlToolCommand("mysql") }

func logicalMysqlbinlogBin() ([]string, error) { return mysqlToolCommand("mysqlbinlog") }

func mysqlClientBin() ([]string, error) { return mysqlToolCommand("mysql") }
func mysqlbinlogBin() ([]string, error) { return mysqlToolCommand("mysqlbinlog") }
