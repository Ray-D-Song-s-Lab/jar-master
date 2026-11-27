//go:build windows

package postgresbackuputil

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"jarmaster-go/util/taskexec"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
)

const postgresClientToolName = "postgres-client"

const windowsReplicationSlotReleaseTimeout = 30 * time.Second

func PlatformName() string { return "windows" }

func postgresToolDir() string { return filepath.Join("run", "tools", postgresClientToolName) }

func postgresTool(name string) (string, error) {
	for _, candidate := range []string{filepath.Join(postgresToolDir(), name), filepath.Join(postgresToolDir(), strings.TrimSuffix(name, ".exe"))} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	var found string
	_ = filepath.Walk(postgresToolDir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() && strings.EqualFold(info.Name(), name) {
			found = path
		}
		return nil
	})
	if found != "" {
		return found, nil
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("未找到 PostgreSQL 客户端工具: %s", name)
}

func EnsurePostgresClientTools(logFn func(string)) error {
	if _, err := postgresTool("pg_basebackup.exe"); err == nil {
		return nil
	}
	var bundle string
	for _, candidate := range []string{filepath.Join("run", "resources", postgresClientToolName, "windows-amd64.zip"), filepath.Join("resources", postgresClientToolName, "windows-amd64.zip")} {
		if _, err := os.Stat(candidate); err == nil {
			bundle = candidate
			break
		}
	}
	if bundle == "" {
		return fmt.Errorf("未找到 PostgreSQL 17 客户端工具包，请将 windows-amd64.zip 放入 resources/%s", postgresClientToolName)
	}
	dest := postgresToolDir()
	if logFn != nil {
		logFn("解压 PostgreSQL 17 客户端工具…")
	}
	_ = os.RemoveAll(dest)
	if err := fileutil.InitFolderPath(dest); err != nil {
		return err
	}
	return runPostgresCommand(logFn, "powershell", []string{"-NoProfile", "-Command", fmt.Sprintf("Expand-Archive -Path '%s' -DestinationPath '%s' -Force", bundle, dest)}, nil)
}

func postgresDefaultsFile(target dbutil.Target) (string, func(), error) {
	tmpDir, err := filepath.Abs(filepath.Join("run", "tmp"))
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(tmpDir, 0700); err != nil {
		return "", nil, err
	}
	file, err := os.CreateTemp(tmpDir, "postgres-backup-*.pgpass")
	if err != nil {
		return "", nil, err
	}
	_ = file.Chmod(0600)
	host := target.Host
	if host == "" {
		host = "127.0.0.1"
	}
	// Replication clients identify the database as "replication". Keep the
	// wildcard entry as well for pg_basebackup/client versions that use a
	// regular maintenance database while opening the replication connection.
	contents := fmt.Sprintf("%s:%s:replication:%s:%s\n%s:%s:*:%s:%s\n",
		pgpassEscape(host), pgpassEscape(target.Port), pgpassEscape(target.User), pgpassEscape(target.Password),
		pgpassEscape(host), pgpassEscape(target.Port), pgpassEscape(target.User), pgpassEscape(target.Password))
	if _, err := file.WriteString(contents); err != nil {
		file.Close()
		_ = os.Remove(file.Name())
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", nil, err
	}
	return file.Name(), func() { _ = os.Remove(file.Name()) }, nil
}

func pgpassEscape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, ":", `\:`)
	return value
}

func pgEnv(target dbutil.Target, passFile string) []string {
	mode := strings.ToLower(strings.TrimSpace(target.TLSMode))
	if mode == "" {
		mode = "disabled"
	}
	if mode == "disabled" {
		mode = "disable"
	} else if mode == "required" {
		mode = "require"
	} else if mode == "verify-identity" {
		mode = "verify-full"
	}
	// Keep PGPASSFILE for normal libpq behavior, but also pass the password to
	// the Windows client process. pg_receivewal can be launched from a Windows
	// service context where password-file resolution differs from psql's
	// interactive environment. The value is scoped to this short-lived child.
	env := []string{"PGPASSFILE=" + passFile, "PGPASSWORD=" + target.Password, "PGSSLMODE=" + mode}
	if mode == "verify-ca" || mode == "verify-full" {
		env = append(env, "PGSSLROOTCERT="+target.TLSCAFile)
	}
	return env
}

func pgEnvWithApplicationName(target dbutil.Target, passFile, applicationName string) []string {
	env := pgEnv(target, passFile)
	if strings.TrimSpace(applicationName) != "" {
		env = append(env, "PGAPPNAME="+applicationName)
	}
	return env
}

func runPostgresCommand(logFn func(string), name string, args []string, env []string) error {
	cmd := taskexec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	var lines []string
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			lines = append(lines, line)
			if logFn != nil {
				logFn(line)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		_ = taskexec.Kill(cmd)
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		if len(lines) > 0 {
			return fmt.Errorf("PostgreSQL 客户端失败: %s: %w", strings.Join(lines, " | "), err)
		}
		return err
	}
	return nil
}

func CheckPrerequisites(target dbutil.Target) error {
	if err := EnsurePostgresClientTools(nil); err != nil {
		return err
	}
	health, err := dbutil.PostgreSQLBackupHealth(target)
	if err != nil {
		return fmt.Errorf("无法读取 PostgreSQL 备份前置条件: %w", err)
	}
	if health.MajorVersion != 17 {
		return fmt.Errorf("PostgreSQL 原生增量备份仅支持 17，当前为 %d", health.MajorVersion)
	}
	if health.WalLevel != "replica" && health.WalLevel != "logical" {
		return fmt.Errorf("wal_level 必须至少为 replica，当前为 %s", health.WalLevel)
	}
	if !health.SummarizeWAL || !health.WALSummaryAvailable {
		return errors.New("summarize_wal 或 WAL summary 不可用，无法执行 PG17 增量备份")
	}
	if !health.ReplicationRole || health.MaxWALSenders < 1 || health.MaxReplicationSlots < 1 {
		return errors.New("当前账号没有 replication 权限，或 max_wal_senders/max_replication_slots 不足")
	}
	return nil
}

func RunFullBackup(target dbutil.Target, backupDir, setID string, mappings []string, logFn func(string)) (BackupResult, error) {
	if err := CheckPrerequisites(target); err != nil {
		return BackupResult{}, err
	}
	if err := os.MkdirAll(SetRoot(backupDir, setID), 0750); err != nil {
		return BackupResult{}, err
	}
	if err := os.MkdirAll(RemoteWALDir(backupDir, setID), 0750); err != nil {
		return BackupResult{}, err
	}
	passFile, cleanup, err := postgresDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	base, err := postgresTool("pg_basebackup.exe")
	if err != nil {
		return BackupResult{}, err
	}
	output := FullDir(SetRoot(backupDir, setID))
	_ = os.RemoveAll(output)
	args := []string{"-w", "-h", target.Host, "-p", target.Port, "-U", target.User, "-D", output, "-Fp", "-X", "stream", "-c", "fast", "-P", "--manifest-checksums=SHA256"}
	slot := ""
	// Windows never controls a PostgreSQL service or PGDATA directly, so even
	// 127.0.0.1 uses the TCP replication-slot/WAL path.
	slot = ReplicationSlotName(setID)
	if err := createWindowsReplicationSlot(target, backupDir, setID, slot, logFn); err != nil {
		return BackupResult{}, err
	}
	succeeded := false
	defer func() {
		if !succeeded {
			_ = DropReplicationSlot(target, backupDir, setID, slot, logFn)
		}
	}()
	args = append(args, "--slot="+slot)
	for _, mapping := range mappings {
		args = append(args, "--tablespace-mapping="+mapping)
	}
	if err := runPostgresCommand(logFn, base, args, pgEnvWithApplicationName(target, passFile, "jarmaster-basebackup-"+setID)); err != nil {
		return BackupResult{}, err
	}
	if err := waitWindowsReplicationSlotInactive(target, slot, "pg_basebackup", logFn); err != nil {
		return BackupResult{}, err
	}
	if err := SyncRemoteWAL(target, backupDir, setID, slot, logFn); err != nil {
		return BackupResult{}, err
	}
	if _, err := verifyWindowsBackup(target, backupDir, setID, output, logFn); err != nil {
		return BackupResult{}, err
	}
	result, err := windowsManifestResult(output)
	result.ReplicationSlot = slot
	succeeded = err == nil
	return result, err
}

func RunIncrementalBackup(target dbutil.Target, backupDir, setID, runID, baseManifest string, mappings []string, logFn func(string)) (BackupResult, error) {
	if err := CheckPrerequisites(target); err != nil {
		return BackupResult{}, err
	}
	if _, err := os.Stat(baseManifest); err != nil {
		return BackupResult{}, fmt.Errorf("前置 manifest 不存在: %w", err)
	}
	passFile, cleanup, err := postgresDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	base, err := postgresTool("pg_basebackup.exe")
	if err != nil {
		return BackupResult{}, err
	}
	output := IncrementalDir(SetRoot(backupDir, setID), runID)
	_ = os.RemoveAll(output)
	if err := os.MkdirAll(filepath.Dir(output), 0750); err != nil {
		return BackupResult{}, err
	}
	if err := os.MkdirAll(RemoteWALDir(backupDir, setID), 0750); err != nil {
		return BackupResult{}, err
	}
	args := []string{"-w", "-h", target.Host, "-p", target.Port, "-U", target.User, "-D", output, "-Fp", "-X", "stream", "-c", "fast", "-P", "--incremental=" + baseManifest, "--manifest-checksums=SHA256"}
	slot := ""
	slot = ReplicationSlotName(setID)
	if err := waitWindowsReplicationSlotInactive(target, slot, "增量备份开始前", logFn); err != nil {
		return BackupResult{}, err
	}
	args = append(args, "--slot="+slot)
	for _, mapping := range mappings {
		args = append(args, "--tablespace-mapping="+mapping)
	}
	if err := runPostgresCommand(logFn, base, args, pgEnvWithApplicationName(target, passFile, "jarmaster-basebackup-"+setID)); err != nil {
		return BackupResult{}, err
	}
	if err := waitWindowsReplicationSlotInactive(target, slot, "pg_basebackup", logFn); err != nil {
		return BackupResult{}, err
	}
	if err := SyncRemoteWAL(target, backupDir, setID, slot, logFn); err != nil {
		return BackupResult{}, err
	}
	if _, err := verifyWindowsBackup(target, backupDir, setID, output, logFn); err != nil {
		return BackupResult{}, err
	}
	result, err := windowsManifestResult(output)
	result.ReplicationSlot = slot
	return result, err
}

func windowsManifestResult(output string) (BackupResult, error) {
	info, err := os.Stat(output)
	if err != nil {
		return BackupResult{}, err
	}
	manifestPath := filepath.Join(output, "backup_manifest")
	manifest, err := readWindowsNativeManifest(manifestPath)
	if err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Path: output, SizeBytes: info.Size(), ManifestPath: manifestPath, BackupStartLSN: manifest.StartLSN, BackupEndLSN: manifest.EndLSN, SystemIdentifier: manifest.SystemIdentifier}, nil
}

type windowsNativeManifest struct{ SystemIdentifier, StartLSN, EndLSN string }

type manifestInfo struct{ SystemIdentifier, StartLSN, EndLSN string }

func readWindowsNativeManifest(path string) (windowsNativeManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return windowsNativeManifest{}, err
	}
	var value struct {
		SystemIdentifier json.RawMessage `json:"System-Identifier"`
		WALRanges        []struct {
			StartLSN string `json:"Start-LSN"`
			EndLSN   string `json:"End-LSN"`
		} `json:"WAL-Ranges"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return windowsNativeManifest{}, err
	}
	if len(value.WALRanges) == 0 {
		return windowsNativeManifest{}, errors.New("backup_manifest 没有 WAL-Ranges")
	}
	identifier := strings.Trim(string(value.SystemIdentifier), "\"")
	return windowsNativeManifest{SystemIdentifier: identifier, StartLSN: value.WALRanges[0].StartLSN, EndLSN: value.WALRanges[len(value.WALRanges)-1].EndLSN}, nil
}

func readManifest(path string) (manifestInfo, error) {
	value, err := readWindowsNativeManifest(path)
	if err != nil {
		return manifestInfo{}, err
	}
	return manifestInfo{SystemIdentifier: value.SystemIdentifier, StartLSN: value.StartLSN, EndLSN: value.EndLSN}, nil
}

func createWindowsReplicationSlot(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	return runWindowsSlotCommand(target, backupDir, setID, slot, "--create-slot", "jarmaster-slot-create-"+setID, logFn)
}

func ReplicationSlotName(setID string) string {
	return "jarmaster_" + strings.ReplaceAll(setID, "-", "_")
}

func DropReplicationSlot(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	if slot == "" {
		return nil
	}
	return runWindowsSlotCommand(target, backupDir, setID, slot, "--drop-slot", "jarmaster-slot-drop-"+setID, logFn)
}

func runWindowsSlotCommand(target dbutil.Target, backupDir, setID, slot, action, applicationName string, logFn func(string)) error {
	if err := EnsurePostgresClientTools(logFn); err != nil {
		return err
	}
	passFile, cleanup, err := postgresDefaultsFile(target)
	if err != nil {
		return err
	}
	defer cleanup()
	receive, err := postgresTool("pg_receivewal.exe")
	if err != nil {
		return err
	}
	slotDir := filepath.Join(backupDir, ".slot-"+setID)
	if err := os.MkdirAll(slotDir, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(slotDir)
	args := []string{"-w", "-D", slotDir, "-h", target.Host, "-p", target.Port, "-U", target.User, "--slot=" + slot, action}
	return runPostgresCommand(logFn, receive, args, pgEnvWithApplicationName(target, passFile, applicationName))
}

func SyncRemoteWAL(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	if err := EnsurePostgresClientTools(logFn); err != nil {
		return err
	}
	endpos, err := dbutil.PostgreSQLCurrentWALLSN(target)
	if err != nil {
		return err
	}
	passFile, cleanup, err := postgresDefaultsFile(target)
	if err != nil {
		return err
	}
	defer cleanup()
	receive, err := postgresTool("pg_receivewal.exe")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(RemoteWALDir(backupDir, setID), 0750); err != nil {
		return err
	}
	args := []string{"-w", "-D", RemoteWALDir(backupDir, setID), "-h", target.Host, "-p", target.Port, "-U", target.User, "--slot=" + slot, "--endpos=" + endpos, "--no-loop", "--synchronous", "--status-interval=10"}
	if err := waitWindowsReplicationSlotInactive(target, slot, "WAL 同步开始前", logFn); err != nil {
		return err
	}
	if err := runPostgresCommand(logFn, receive, args, pgEnvWithApplicationName(target, passFile, "jarmaster-wal-sync-"+setID)); err != nil {
		return err
	}
	return waitWindowsReplicationSlotInactive(target, slot, "pg_receivewal", logFn)
}

func waitWindowsReplicationSlotInactive(target dbutil.Target, slot, stage string, logFn func(string)) error {
	deadline := time.Now().Add(windowsReplicationSlotReleaseTimeout)
	lastPID := int64(0)
	for {
		status, err := dbutil.PostgreSQLReplicationSlotStatus(target, slot)
		if err != nil {
			return fmt.Errorf("检查 PostgreSQL replication slot %s 状态失败（%s）: %w", slot, stage, err)
		}
		if !status.Exists {
			return fmt.Errorf("PostgreSQL replication slot %s 不存在（%s）", slot, stage)
		}
		if !status.Active {
			return nil
		}
		if logFn != nil && status.ActivePID != lastPID {
			if status.ActivePID > 0 {
				logFn(fmt.Sprintf("等待 PostgreSQL replication slot %s 释放（阶段：%s，PID：%d）…", slot, stage, status.ActivePID))
			} else {
				logFn(fmt.Sprintf("等待 PostgreSQL replication slot %s 释放（阶段：%s）…", slot, stage))
			}
			lastPID = status.ActivePID
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if status.ActivePID > 0 {
				return fmt.Errorf("PostgreSQL replication slot %s 在 %s 完成后仍被 PID %d 占用", slot, stage, status.ActivePID)
			}
			return fmt.Errorf("PostgreSQL replication slot %s 在 %s 完成后仍处于 active 状态", slot, stage)
		}
		if remaining > 250*time.Millisecond {
			remaining = 250 * time.Millisecond
		}
		time.Sleep(remaining)
	}
}

func verifyWindowsBackup(target dbutil.Target, backupDir, setID, path string, logFn func(string)) (BackupResult, error) {
	if err := EnsurePostgresClientTools(logFn); err != nil {
		return BackupResult{}, err
	}
	passFile, cleanup, err := postgresDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	verify, err := postgresTool("pg_verifybackup.exe")
	if err != nil {
		return BackupResult{}, err
	}
	if err := runPostgresCommand(logFn, verify, []string{"--wal-directory=" + RemoteWALDir(backupDir, setID), path}, pgEnv(target, passFile)); err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Path: path, ManifestPath: filepath.Join(path, "backup_manifest")}, nil
}

func SyncWAL(target dbutil.Target, backupDir string, logFn func(string)) error {
	if IsRemoteTarget(target) {
		return errors.New("远程 PostgreSQL WAL 同步需要 active 备份集")
	}
	return errors.New("Windows 不自动读取 PostgreSQL 本机 WAL archive，请使用手工恢复包")
}
