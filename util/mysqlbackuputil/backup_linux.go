//go:build linux

package mysqlbackuputil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
)

const xtrabackupToolName = "percona-xtrabackup"

const pxbParallelism = 4

func PlatformName() string {
	return "linux"
}

func xtrabackupBin() (string, error) {
	extracted := filepath.Join("run", "tools", xtrabackupToolName, "xtrabackup")
	if _, err := os.Stat(extracted); err == nil {
		return extracted, nil
	}
	// tarball may place binary in bin/
	alt := filepath.Join("run", "tools", xtrabackupToolName, "bin", "xtrabackup")
	if _, err := os.Stat(alt); err == nil {
		return alt, nil
	}
	if path, err := execLookPathImpl("xtrabackup"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("未找到 xtrabackup，请执行 task fetch-xtrabackup-res")
}

func EnsureXtrabackupTool(logFn func(string)) error {
	if _, err := xtrabackupBin(); err == nil {
		return nil
	}
	bundleCandidates := []string{
		filepath.Join("run", "resources", xtrabackupToolName, "linux-amd64.tar.gz"),
		filepath.Join("resources", xtrabackupToolName, "linux-amd64.tar.gz"),
	}
	var bundle string
	for _, c := range bundleCandidates {
		if _, statErr := os.Stat(c); statErr == nil {
			bundle = c
			break
		}
	}
	if bundle == "" {
		return fmt.Errorf("未找到 xtrabackup 安装包")
	}
	dest := filepath.Join("run", "tools", xtrabackupToolName)
	if logFn != nil {
		logFn("解压 Percona XtraBackup 工具包…")
	}
	_ = os.RemoveAll(dest)
	if err := fileutil.InitFolderPath(dest); err != nil {
		return err
	}
	return runCommand(logFn, "tar", "-xzf", bundle, "-C", dest)
}

func connectionArgs(target dbutil.Target) []string {
	host := target.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return []string{
		"--host=" + host,
		"--port=" + target.Port,
		"--user=" + target.User,
		"--password=" + target.Password,
	}
}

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

// RunBinlogHealthCheck is only enforced by the Windows remote archive mode.
func RunBinlogHealthCheck(_ dbutil.Target, _ int64) error { return nil }

func RunFullBackup(target dbutil.Target, setRoot string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	if err := EnsureXtrabackupTool(logFn); err != nil {
		return BackupResult{}, err
	}
	bin, err := xtrabackupBin()
	if err != nil {
		return BackupResult{}, err
	}
	fullDir := FullDir(setRoot)
	if err := fileutil.InitFolderPath(fullDir); err != nil {
		return BackupResult{}, err
	}
	metadataDir := PXBMetadataDir(fullDir)
	if err := fileutil.InitFolderPath(metadataDir); err != nil {
		return BackupResult{}, err
	}
	args := pxbBackupArgs([]string{"--backup", "--target-dir=" + fullDir, "--extra-lsndir=" + metadataDir}, compress, throttleMBps)
	args = append(args, connectionArgs(target)...)
	if err := runCommand(logFn, bin, args...); err != nil {
		return BackupResult{}, err
	}
	return finalizePXBBackup(fullDir, metadataDir, setRoot, target, logFn)
}

func RunIncrementalBackup(target dbutil.Target, setRoot, baseDir, runID string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	if err := EnsureXtrabackupTool(logFn); err != nil {
		return BackupResult{}, err
	}
	bin, err := xtrabackupBin()
	if err != nil {
		return BackupResult{}, err
	}
	incDir := IncrementalDir(setRoot, runID)
	if err := fileutil.InitFolderPath(incDir); err != nil {
		return BackupResult{}, err
	}
	metadataDir := PXBMetadataDir(incDir)
	if err := fileutil.InitFolderPath(metadataDir); err != nil {
		return BackupResult{}, err
	}
	baseMetadataDir := PXBMetadataDir(baseDir)
	if _, err := os.Stat(filepath.Join(baseMetadataDir, "xtrabackup_checkpoints")); err != nil {
		// Backups created before compressed PXB support keep metadata in the
		// backup directory itself.
		baseMetadataDir = baseDir
	}
	args := pxbBackupArgs([]string{
		"--backup",
		"--incremental",
		"--target-dir=" + incDir,
		"--incremental-basedir=" + baseMetadataDir,
		"--extra-lsndir=" + metadataDir,
	}, compress, throttleMBps)
	args = append(args, connectionArgs(target)...)
	if err := runCommand(logFn, bin, args...); err != nil {
		return BackupResult{}, err
	}
	return finalizePXBBackup(incDir, metadataDir, setRoot, target, logFn)
}

// PXBThrottleChunks converts the user-facing approximate MB/s limit to the
// xtrabackup --throttle unit (one 10 MB chunk per second).
func PXBThrottleChunks(mbps int) int {
	if mbps <= 0 {
		return 0
	}
	return mbps / 10
}

func pxbBackupArgs(args []string, compress bool, throttleMBps int) []string {
	args = append(args, fmt.Sprintf("--parallel=%d", pxbParallelism))
	if compress {
		args = append(args, "--compress")
	}
	if chunks := PXBThrottleChunks(throttleMBps); chunks > 0 {
		args = append(args, fmt.Sprintf("--throttle=%d", chunks))
	}
	return args
}

func pxbPrepareArgs(args ...string) []string {
	return append(args, fmt.Sprintf("--parallel=%d", pxbParallelism))
}

func decompressPXBChain(setRoot string, compressed bool, decompress func(string) error) error {
	if !compressed {
		return nil
	}
	if err := decompress(FullDir(setRoot)); err != nil {
		return err
	}
	incrementalRoot := filepath.Join(setRoot, "incremental")
	entries, err := os.ReadDir(incrementalRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if err := decompress(filepath.Join(incrementalRoot, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func finalizePXBBackup(backupDir, metadataDir, setRoot string, target dbutil.Target, logFn func(string)) (BackupResult, error) {
	checkpoint, err := ParseCheckpoint(filepath.Join(metadataDir, "xtrabackup_checkpoints"))
	toLSN := ""
	if err == nil {
		toLSN = checkpoint.ToLSN
	}
	binlog, err := ParseBinlogInfo(filepath.Join(metadataDir, "xtrabackup_binlog_info"))
	binlogFile, binlogPos := "", ""
	if err == nil {
		binlogFile, binlogPos = binlog.File, binlog.Position
	}
	if syncErr := syncBinlogFiles(setRoot, target, logFn); syncErr != nil && logFn != nil {
		logFn("同步 binlog 警告: " + syncErr.Error())
	}
	size, _ := DirSize(backupDir)
	return BackupResult{
		Path:           backupDir,
		SizeBytes:      size,
		ToLSN:          toLSN,
		BinlogFile:     binlogFile,
		BinlogPosition: binlogPos,
	}, nil
}

func syncBinlogFiles(setRoot string, target dbutil.Target, logFn func(string)) error {
	srcDir, err := binlogSourceDir(target)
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
		if entry.IsDir() {
			continue
		}
		if !strings.HasPrefix(name, "mysql-bin") && !strings.Contains(name, "bin.") {
			continue
		}
		if strings.HasSuffix(name, ".index") {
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

func binlogSourceDir(target dbutil.Target) (string, error) {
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
	if err := EnsureXtrabackupTool(logFn); err != nil {
		return err
	}
	bin, err := xtrabackupBin()
	if err != nil {
		return err
	}
	fullDir := FullDir(setRoot)
	incrementalRoot := filepath.Join(setRoot, "incremental")
	if err := decompressPXBChain(setRoot, compressed, func(dir string) error {
		if logFn != nil {
			logFn("解压备份: " + filepath.Base(dir))
		}
		return runCommand(logFn, bin, pxbPrepareArgs("--decompress", "--target-dir="+dir)...)
	}); err != nil {
		return err
	}
	if logFn != nil {
		logFn("准备全量备份…")
	}
	if err := runCommand(logFn, bin, pxbPrepareArgs("--prepare", "--apply-log-only", "--target-dir="+fullDir)...); err != nil {
		return err
	}
	if entries, err := os.ReadDir(incrementalRoot); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			incDir := filepath.Join(incrementalRoot, entry.Name())
			if logFn != nil {
				logFn("准备增量: " + entry.Name())
			}
			if err := runCommand(logFn, bin, pxbPrepareArgs("--prepare", "--apply-log-only", "--target-dir="+fullDir, "--incremental-dir="+incDir)...); err != nil {
				return err
			}
		}
	}
	if logFn != nil {
		logFn("最终 prepare…")
	}
	if err := runCommand(logFn, bin, pxbPrepareArgs("--prepare", "--target-dir="+fullDir)...); err != nil {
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
	if err := runCommand(logFn, bin, pxbPrepareArgs("--copy-back", "--target-dir="+fullDir, "--datadir="+dataPath)...); err != nil {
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
	}
	return dbutil.Ping(target)
}

func applyBinlogPITR(target dbutil.Target, setRoot, pointInTime string, logFn func(string)) error {
	binlogDir := BinlogDir(setRoot)
	mysqlBin, err := mysqlClientBin()
	if err != nil {
		return err
	}
	mysqlbinlog, err := mysqlbinlogBin()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(binlogDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), ".index") {
			continue
		}
		path := filepath.Join(binlogDir, entry.Name())
		if logFn != nil {
			logFn("应用 binlog PITR: " + entry.Name())
		}
		shell := fmt.Sprintf("%s --stop-datetime=%s %s | %s -h%s -P%s -u%s -p%s",
			mysqlbinlog, pointInTime, path,
			mysqlBin, target.Host, target.Port, target.User, target.Password)
		if err := runCommand(logFn, "bash", "-c", shell); err != nil {
			return err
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
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func mysqlClientBin() (string, error) {
	prefix := chrootdb.MySQL.InstallPath()
	candidate := filepath.Join(prefix, "rootfs", "usr", "bin", "mysql")
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return execLookPathImpl("mysql")
}

func mysqlbinlogBin() (string, error) {
	prefix := chrootdb.MySQL.InstallPath()
	candidate := filepath.Join(prefix, "rootfs", "usr", "bin", "mysqlbinlog")
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return execLookPathImpl("mysqlbinlog")
}
