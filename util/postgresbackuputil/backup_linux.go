//go:build linux

package postgresbackuputil

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"jarmaster-go/util/taskexec"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/dbutil"
)

func PlatformName() string { return "linux" }

type cliResult struct {
	Path         string `json:"path"`
	SizeBytes    int64  `json:"sizeBytes"`
	ManifestPath string `json:"manifestPath"`
}

type manifest struct {
	SystemIdentifier json.RawMessage `json:"System-Identifier"`
	WALRanges        []struct {
		StartLSN string `json:"Start-LSN"`
		EndLSN   string `json:"End-LSN"`
	} `json:"WAL-Ranges"`
}

var runPGBackupCommand = runWrapperCommand
var walFilePattern = regexp.MustCompile(`^(?:[0-9A-Fa-f]{24}|[0-9A-Fa-f]{8}\.history)$`)
var walSyncMu sync.Mutex
var chownWALTree = chownPostgresTree

func wrapperPath() string {
	return filepath.Join(chrootdb.Postgres.InstallPath(), "bin", "chroot-pg-backup")
}

func wrapperArgs(target dbutil.Target, backupDir, setID string) []string {
	args := []string{
		"--rootfs", filepath.Join(chrootdb.Postgres.InstallPath(), "rootfs"),
		"--credentials-file", chrootdb.Postgres.CredentialsFile(),
		"--backup-dir", backupDir,
		"--host", target.Host,
		"--port", target.Port,
		"--user", target.User,
		"--set-id", setID,
	}
	if IsRemoteTarget(target) {
		args = append(args, "--remote")
	} else {
		args = append(args, "--data-dir", chrootdb.Postgres.DataPath())
	}
	sslMode := normalizedTLSMode(target.TLSMode)
	if sslMode == "disabled" {
		sslMode = "disable"
	} else if sslMode == "required" {
		sslMode = "require"
	} else if sslMode == "verify-identity" {
		sslMode = "verify-full"
	}
	args = append(args, "--ssl-mode", sslMode)
	if target.TLSCAFile != "" {
		args = append(args, "--ssl-ca-file", target.TLSCAFile)
	}
	return args
}

func ReplicationSlotName(setID string) string {
	return "jarmaster_" + strings.ReplaceAll(setID, "-", "_")
}

func createReplicationSlot(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	args := wrapperArgs(target, backupDir, setID)
	args = append(args, "--slot", slot, "create-slot")
	if logFn != nil {
		logFn("创建 PostgreSQL replication slot: " + slot)
	}
	_, err := runPGBackupCommand(logFn, args...)
	return err
}

func DropReplicationSlot(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	if strings.TrimSpace(slot) == "" || !IsRemoteTarget(target) {
		return nil
	}
	args := wrapperArgs(target, backupDir, setID)
	args = append(args, "--slot", slot, "drop-slot")
	if logFn != nil {
		logFn("释放 PostgreSQL replication slot: " + slot)
	}
	_, err := runPGBackupCommand(logFn, args...)
	return err
}

func syncRemoteWAL(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	if strings.TrimSpace(slot) == "" {
		return errors.New("远程 WAL 接收缺少 replication slot")
	}
	endpos, err := dbutil.PostgreSQLCurrentWALLSN(target)
	if err != nil {
		return fmt.Errorf("读取当前 WAL LSN 失败: %w", err)
	}
	walDir := RemoteWALDir(backupDir, setID)
	args := wrapperArgs(target, backupDir, setID)
	args = append(args, "--slot", slot, "--endpos", endpos, "--wal-dir", walDir, "receive-wal")
	if logFn != nil {
		logFn("接收远程 PostgreSQL WAL 至 " + endpos + "…")
	}
	_, err = runPGBackupCommand(logFn, args...)
	return err
}

func runWrapperCommand(logFn func(string), args ...string) (cliResult, error) {
	cmd := taskexec.Command(wrapperPath(), args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return cliResult{}, err
	}
	if err := cmd.Start(); err != nil {
		return cliResult{}, err
	}
	var stderrLines []string
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			stderrLines = append(stderrLines, line)
			if len(stderrLines) > 20 {
				stderrLines = stderrLines[len(stderrLines)-20:]
			}
			if logFn != nil {
				logFn(line)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		_ = taskexec.Kill(cmd)
		_ = cmd.Wait()
		return cliResult{}, err
	}
	if err := cmd.Wait(); err != nil {
		if len(stderrLines) > 0 {
			return cliResult{}, fmt.Errorf("chroot-pg-backup 失败: %s: %w", strings.Join(stderrLines, " | "), err)
		}
		return cliResult{}, fmt.Errorf("chroot-pg-backup 失败: %w", err)
	}
	var result cliResult
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		return cliResult{}, fmt.Errorf("chroot-pg-backup 返回无效 JSON: %w", err)
	}
	return result, nil
}

func CheckPrerequisites(target dbutil.Target) error {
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
	if !health.SummarizeWAL {
		return errors.New("summarize_wal 未开启，无法执行 PG17 增量备份")
	}
	if strings.TrimSpace(health.WALSummaryKeepTime) == "" {
		return errors.New("wal_summary_keep_time 未配置，无法保证增量备份链")
	}
	if !health.WALSummaryAvailable {
		return errors.New("WAL summary 状态不可用")
	}
	if !health.ReplicationRole || health.MaxWALSenders < 1 {
		return errors.New("当前数据库账号没有 replication 权限或 max_wal_senders/max_replication_slots 不足")
	}
	if IsRemoteTarget(target) {
		if health.MaxWALSenders < 2 || health.MaxReplicationSlots < 1 {
			return errors.New("远程物理备份要求 max_wal_senders 至少为 2、max_replication_slots 至少为 1")
		}
	} else {
		if !strings.EqualFold(health.ArchiveMode, "on") {
			return errors.New("archive_mode 未开启，请升级 chroot-pg 或重启 PostgreSQL")
		}
		if strings.TrimSpace(health.ArchiveCommand) == "" || strings.EqualFold(strings.TrimSpace(health.ArchiveCommand), "(disabled)") {
			return errors.New("archive_command 为空，无法保证 PITR")
		}
	}
	if health.ArchiverLastFailedAt != "" && (health.ArchiverLastArchivedAt == "" || health.ArchiverLastFailedAt > health.ArchiverLastArchivedAt) {
		return fmt.Errorf("WAL archiver 最近失败：%s", health.ArchiverLastFailedWAL)
	}
	return nil
}

func ensureBackupDir(backupDir, setID string, remote bool) error {
	if strings.TrimSpace(backupDir) == "" || !filepath.IsAbs(backupDir) {
		return errors.New("PostgreSQL 备份目录必须是绝对路径")
	}
	setRoot := SetRoot(backupDir, setID)
	dirs := []string{backupDir, setRoot, MetadataDir(setRoot), WALDir(backupDir)}
	if remote {
		dirs = append(dirs, RemoteWALDir(backupDir, setID))
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return err
		}
	}
	return nil
}

func addMappings(args []string, mappings []string) []string {
	for _, mapping := range mappings {
		args = append(args, "--tablespace-mapping", mapping)
	}
	return args
}

func RunFullBackup(target dbutil.Target, backupDir, setID string, mappings []string, logFn func(string)) (BackupResult, error) {
	if err := CheckPrerequisites(target); err != nil {
		return BackupResult{}, err
	}
	if err := ensureBackupDir(backupDir, setID, IsRemoteTarget(target)); err != nil {
		return BackupResult{}, err
	}
	output := FullDir(SetRoot(backupDir, setID))
	args := wrapperArgs(target, backupDir, setID)
	slot := ""
	slotCreated := false
	succeeded := false
	defer func() {
		if slotCreated && !succeeded {
			_ = DropReplicationSlot(target, backupDir, setID, slot, logFn)
		}
	}()
	if IsRemoteTarget(target) {
		slot = ReplicationSlotName(setID)
		if err := createReplicationSlot(target, backupDir, setID, slot, logFn); err != nil {
			return BackupResult{}, err
		}
		slotCreated = true
		args = append(args, "--slot", slot)
	}
	args = append(args, "--output", output)
	args = addMappings(args, mappings)
	result, err := runPGBackupCommand(logFn, append(args, "backup-full")...)
	if err != nil {
		return BackupResult{}, err
	}
	if IsRemoteTarget(target) {
		if err := syncRemoteWAL(target, backupDir, setID, slot, logFn); err != nil {
			return BackupResult{}, fmt.Errorf("接收远程 WAL 失败: %w", err)
		}
	} else if err := syncWALUntil(target, backupDir, 8*time.Second, logFn); err != nil {
		return BackupResult{}, fmt.Errorf("同步 WAL 失败: %w", err)
	}
	if _, err := verifyBackup(target, backupDir, setID, output, logFn); err != nil {
		return BackupResult{}, err
	}
	backupResult, err := manifestResult(result, output)
	backupResult.ReplicationSlot = slot
	succeeded = err == nil
	return backupResult, err
}

func RunIncrementalBackup(target dbutil.Target, backupDir, setID, runID, baseManifest string, mappings []string, logFn func(string)) (BackupResult, error) {
	if err := CheckPrerequisites(target); err != nil {
		return BackupResult{}, err
	}
	if _, err := os.Stat(baseManifest); err != nil {
		return BackupResult{}, fmt.Errorf("前置 manifest 不存在: %w", err)
	}
	baseInfo, err := readManifest(baseManifest)
	if err != nil {
		return BackupResult{}, err
	}
	currentIdentifier, err := dbutil.PostgreSQLSystemIdentifier(target)
	if err != nil {
		return BackupResult{}, fmt.Errorf("读取 PostgreSQL system identifier 失败: %w", err)
	}
	if baseInfo.SystemIdentifier != currentIdentifier {
		return BackupResult{}, errors.New("前置备份与当前 PostgreSQL cluster 的 system identifier 不一致")
	}
	if !IsWithin(SetRoot(backupDir, setID), baseManifest) {
		return BackupResult{}, errors.New("前置 manifest 不属于当前备份集")
	}
	if err := ensureBackupDir(backupDir, setID, IsRemoteTarget(target)); err != nil {
		return BackupResult{}, err
	}
	output := IncrementalDir(SetRoot(backupDir, setID), runID)
	args := wrapperArgs(target, backupDir, setID)
	slot := ""
	if IsRemoteTarget(target) {
		slot = ReplicationSlotName(setID)
		args = append(args, "--slot", slot)
	}
	args = append(args, "--output", output, "--base-manifest", baseManifest)
	args = addMappings(args, mappings)
	result, err := runPGBackupCommand(logFn, append(args, "backup-incremental")...)
	if err != nil {
		return BackupResult{}, err
	}
	if IsRemoteTarget(target) {
		if err := syncRemoteWAL(target, backupDir, setID, slot, logFn); err != nil {
			return BackupResult{}, fmt.Errorf("接收远程 WAL 失败: %w", err)
		}
	} else if err := syncWALUntil(target, backupDir, 8*time.Second, logFn); err != nil {
		return BackupResult{}, fmt.Errorf("同步 WAL 失败: %w", err)
	}
	if _, err := verifyBackup(target, backupDir, setID, output, logFn); err != nil {
		return BackupResult{}, err
	}
	backupResult, err := manifestResult(result, output)
	backupResult.ReplicationSlot = slot
	return backupResult, err
}

func manifestResult(result cliResult, fallback string) (BackupResult, error) {
	path := result.Path
	if path == "" {
		path = fallback
	}
	manifestPath := result.ManifestPath
	if manifestPath == "" {
		manifestPath = filepath.Join(path, "backup_manifest")
	}
	info, err := readManifest(manifestPath)
	if err != nil {
		return BackupResult{}, err
	}
	return BackupResult{
		Path:             path,
		SizeBytes:        result.SizeBytes,
		ManifestPath:     manifestPath,
		BackupStartLSN:   info.StartLSN,
		BackupEndLSN:     info.EndLSN,
		SystemIdentifier: info.SystemIdentifier,
	}, nil
}

type manifestInfo struct{ SystemIdentifier, StartLSN, EndLSN string }

func readManifest(path string) (manifestInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return manifestInfo{}, fmt.Errorf("读取 backup_manifest 失败: %w", err)
	}
	defer file.Close()
	var value manifest
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&value); err != nil {
		return manifestInfo{}, fmt.Errorf("解析 backup_manifest 失败: %w", err)
	}
	if len(value.WALRanges) == 0 {
		return manifestInfo{}, errors.New("backup_manifest 没有 WAL-Ranges")
	}
	identifier := strings.Trim(string(value.SystemIdentifier), "\"")
	return manifestInfo{SystemIdentifier: identifier, StartLSN: value.WALRanges[0].StartLSN, EndLSN: value.WALRanges[len(value.WALRanges)-1].EndLSN}, nil
}

func verifyBackup(target dbutil.Target, backupDir, setID, path string, logFn func(string)) (cliResult, error) {
	args := wrapperArgs(target, backupDir, setID)
	if IsRemoteTarget(target) {
		args = append(args, "--wal-dir", RemoteWALDir(backupDir, setID))
	}
	args = append(args, "--target", path, "verify")
	result, err := runPGBackupCommand(logFn, args...)
	if err != nil {
		return cliResult{}, fmt.Errorf("pg_verifybackup 校验失败: %w", err)
	}
	return result, nil
}

func SyncWAL(target dbutil.Target, backupDir string, logFn func(string)) error {
	if IsRemoteTarget(target) {
		return errors.New("远程 PostgreSQL WAL 同步需要备份集及 replication slot")
	}
	return syncWAL(target, backupDir, logFn)
}

func SyncRemoteWAL(target dbutil.Target, backupDir, setID, slot string, logFn func(string)) error {
	if !IsRemoteTarget(target) {
		return errors.New("SyncRemoteWAL 只适用于远程 PostgreSQL")
	}
	return syncRemoteWAL(target, backupDir, setID, slot, logFn)
}

func syncWALUntil(target dbutil.Target, backupDir string, timeout time.Duration, logFn func(string)) error {
	if _, err := dbutil.SwitchPostgreSQLWAL(target); err != nil {
		return fmt.Errorf("切换 WAL 失败: %w", err)
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		lastErr = syncWAL(target, backupDir, logFn)
		if lastErr == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return lastErr
}

func syncWAL(_ dbutil.Target, backupDir string, logFn func(string)) error {
	walSyncMu.Lock()
	defer walSyncMu.Unlock()
	source := filepath.Join(chrootdb.Postgres.DataPath(), "wal-archive")
	return syncWALDirs(source, WALDir(backupDir), logFn)
}

func syncWALDirs(source, destination string, logFn func(string)) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return fmt.Errorf("读取 WAL archive 失败: %w", err)
	}
	if _, err := os.Stat(destination); os.IsNotExist(err) {
		if err := os.MkdirAll(destination, 0750); err != nil {
			return err
		}
		if err := chownWALTree(destination); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	var syncedSources []string
	for _, entry := range entries {
		if entry.IsDir() || !walFilePattern.MatchString(entry.Name()) {
			continue
		}
		src := filepath.Join(source, entry.Name())
		dst := filepath.Join(destination, entry.Name())
		srcInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if dstInfo, err := os.Stat(dst); err == nil {
			if srcInfo.Size() == dstInfo.Size() {
				syncedSources = append(syncedSources, src)
				continue
			}
			same, compareErr := sameFileContent(src, dst)
			if compareErr != nil {
				return compareErr
			}
			if same {
				return fmt.Errorf("WAL 文件大小不一致，拒绝覆盖: %s", entry.Name())
			}
			return fmt.Errorf("WAL 文件内容不一致，拒绝覆盖: %s", entry.Name())
		} else if !os.IsNotExist(err) {
			return err
		}
		if logFn != nil {
			logFn("同步 WAL: " + entry.Name())
		}
		if err := copyImmutable(src, dst); err != nil {
			return err
		}
		if err := chownWALTree(dst); err != nil {
			return err
		}
		syncedSources = append(syncedSources, src)
	}
	for _, src := range syncedSources {
		if err := os.Remove(src); err != nil {
			return err
		}
	}
	return nil
}

func copyImmutable(src, dst string) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".wal-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	input, err := os.Open(src)
	if err != nil {
		tmp.Close()
		return err
	}
	if _, err = io.Copy(tmp, input); err == nil {
		err = tmp.Sync()
	}
	input.Close()
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}

func sameFileContent(left, right string) (bool, error) {
	leftHash, err := sha256File(left)
	if err != nil {
		return false, err
	}
	rightHash, err := sha256File(right)
	if err != nil {
		return false, err
	}
	return leftHash == rightHash, nil
}

var sha256File = func(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func RestoreBackup(target dbutil.Target, backupDir, setID string, chain []string, tablespaces []dbutil.PostgresTablespace, pointInTime string, stopService bool, logFn func(string)) error {
	if len(chain) == 0 || chain[0] != FullDir(SetRoot(backupDir, setID)) {
		return errors.New("恢复链必须从当前备份集 full 开始")
	}
	recoveryTargetTime := ""
	if pointInTime != "" {
		parsedPointInTime, err := time.Parse(time.RFC3339, pointInTime)
		if err != nil {
			return fmt.Errorf("PITR 时间必须是 RFC3339: %w", err)
		}
		// PostgreSQL accepts a timestamp with a space and timezone offset in
		// recovery_target_time, but rejects the RFC3339 T/Z spelling supplied by
		// the API. Normalize to UTC before writing postgresql.auto.conf.
		recoveryTargetTime = parsedPointInTime.UTC().Format("2006-01-02 15:04:05.999999+00")
	}
	restoreRoot := RestoreDir(SetRoot(backupDir, setID), fmt.Sprint(time.Now().UnixNano()))
	output := filepath.Join(restoreRoot, "cluster")
	if err := os.MkdirAll(restoreRoot, 0750); err != nil {
		return err
	}
	args := wrapperArgs(target, backupDir, setID)
	args = append(args, "--output", output)
	for _, item := range chain {
		args = append(args, "--input", item)
	}
	// pg_combinebackup expects the source path as it appears in the final
	// backup in the chain. Each run uses a unique destination for its plain
	// tablespace backup, so keep the newest record for each OID.
	latestTablespaces := latestTablespaceRecords(tablespaces)
	for _, space := range latestTablespaces {
		if space.OID == "" || strings.Trim(space.OID, "0123456789") != "" {
			return fmt.Errorf("tablespace %s OID 非法", space.Name)
		}
		original, err := filepath.Abs(space.Location)
		if err != nil || original == "/" {
			return fmt.Errorf("tablespace %s 路径不安全", space.Name)
		}
		if resolved, resolveErr := filepath.EvalSymlinks(original); resolveErr == nil {
			original = resolved
		}
		if IsWithin(backupDir, original) || IsWithin(chrootdb.Postgres.DataPath(), original) {
			return fmt.Errorf("tablespace %s 路径不能位于备份目录或 PostgreSQL 数据目录内", space.Name)
		}
		mappingSource := original
		if space.BackupPath != "" {
			mappingSource, err = filepath.Abs(space.BackupPath)
			if err != nil || !IsWithin(backupDir, mappingSource) {
				return fmt.Errorf("tablespace %s 备份路径不安全", space.Name)
			}
		}
		destination := filepath.Join(restoreRoot, "tablespaces", space.OID)
		args = append(args, "--tablespace-mapping", mappingSource+"="+destination)
	}
	if _, err := runPGBackupCommand(logFn, append(args, "combine")...); err != nil {
		return fmt.Errorf("pg_combinebackup 失败: %w", err)
	}
	if _, err := verifyBackup(target, backupDir, setID, output, logFn); err != nil {
		return err
	}
	if stopService {
		if _, err := chrootdb.Postgres.ControlService("stop"); err != nil {
			return err
		}
	} else if chrootdb.Postgres.ServiceActive() {
		return errors.New("恢复物理备份前必须停止 PostgreSQL 服务，或启用 stopServiceOnRestore")
	}
	dataCluster := filepath.Join(chrootdb.Postgres.DataPath(), "data")
	recoveryConf := recoveryConfPath(dataCluster)
	oldAutoConf, oldAutoConfErr := os.ReadFile(recoveryConf)
	preservedConfigs := make(map[string][]byte)
	for _, name := range []string{"postgresql.conf", "pg_hba.conf", "pg_ident.conf"} {
		if data, readErr := os.ReadFile(filepath.Join(dataCluster, name)); readErr == nil {
			preservedConfigs[name] = data
		}
	}
	if logFn != nil {
		logFn("替换 PostgreSQL cluster 数据目录…")
	}
	if err := clearDirContents(dataCluster); err != nil {
		return err
	}
	if err := copyFolderPreserve(output, dataCluster); err != nil {
		return err
	}
	for name, data := range preservedConfigs {
		path := filepath.Join(dataCluster, name)
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			if err := os.WriteFile(path, data, 0600); err != nil {
				return fmt.Errorf("恢复 PostgreSQL 配置文件 %s 失败: %w", name, err)
			}
		} else if statErr != nil {
			return statErr
		}
	}
	if err := restoreTablespaces(dataCluster, restoreRoot, latestTablespaces); err != nil {
		return err
	}
	if err := chownPostgresTree(dataCluster); err != nil {
		return fmt.Errorf("设置 PostgreSQL 数据目录权限失败: %w", err)
	}
	if err := copyWALToLocalArchive(backupDir); err != nil {
		return err
	}
	recovery := filepath.Join(dataCluster, "recovery.signal")
	if err := os.WriteFile(recovery, nil, 0600); err != nil {
		return err
	}
	if err := chownPostgresTree(recovery); err != nil {
		return fmt.Errorf("设置 recovery.signal 权限失败: %w", err)
	}
	restoreCommand := "/var/lib/postgresql/wal-archive/%f"
	conf := fmt.Sprintf("restore_command = 'cp %s %%p'\nrecovery_target_action = 'promote'\n", restoreCommand)
	if recoveryTargetTime == "" {
		conf += "recovery_target = 'immediate'\n"
	} else {
		conf += "recovery_target_time = '" + recoveryTargetTime + "'\n"
	}
	if err := os.WriteFile(recoveryConf, []byte(conf), 0600); err != nil {
		return err
	}
	if err := chownPostgresTree(recoveryConf); err != nil {
		return fmt.Errorf("设置恢复配置权限失败: %w", err)
	}
	if stopService {
		if _, err := chrootdb.Postgres.ControlService("start"); err != nil {
			return err
		}
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			if err := dbutil.Ping(target); err == nil {
				inRecovery, recoveryErr := dbutil.PostgreSQLInRecovery(target)
				if recoveryErr == nil && !inRecovery {
					_ = os.Remove(recovery)
					if oldAutoConfErr == nil {
						_ = os.WriteFile(recoveryConf, oldAutoConf, 0600)
						_ = chownPostgresTree(recoveryConf)
					} else {
						_ = os.Remove(recoveryConf)
					}
					return nil
				}
			}
			time.Sleep(2 * time.Second)
		}
		return errors.New("PostgreSQL 恢复后未能重新连接，保留恢复目录和错误现场")
	}
	return nil
}

func latestTablespaceRecords(records []dbutil.PostgresTablespace) []dbutil.PostgresTablespace {
	order := make([]string, 0, len(records))
	latest := make(map[string]dbutil.PostgresTablespace, len(records))
	for _, record := range records {
		if _, exists := latest[record.OID]; !exists {
			order = append(order, record.OID)
		}
		latest[record.OID] = record
	}
	result := make([]dbutil.PostgresTablespace, 0, len(order))
	for _, oid := range order {
		result = append(result, latest[oid])
	}
	return result
}

func recoveryConfPath(dataCluster string) string {
	return filepath.Join(dataCluster, "postgresql.auto.conf")
}

func restoreTablespaces(cluster, restoreRoot string, spaces []dbutil.PostgresTablespace) error {
	if len(spaces) == 0 {
		return nil
	}
	links := filepath.Join(cluster, "pg_tblspc")
	if err := os.MkdirAll(links, 0700); err != nil {
		return err
	}
	for _, space := range spaces {
		if space.OID == "" || strings.Trim(space.OID, "0123456789") != "" {
			return fmt.Errorf("tablespace %s OID 非法", space.Name)
		}
		original, err := filepath.Abs(space.Location)
		if err != nil || original == "/" {
			return fmt.Errorf("tablespace %s 路径不安全", space.Name)
		}
		if resolved, resolveErr := filepath.EvalSymlinks(original); resolveErr == nil {
			original = resolved
		}
		if IsWithin(chrootdb.Postgres.DataPath(), original) {
			return fmt.Errorf("tablespace %s 路径不能位于备份目录或 PostgreSQL 数据目录内", space.Name)
		}
		source := filepath.Join(restoreRoot, "tablespaces", space.OID)
		if err := clearDirContents(original); err != nil {
			return fmt.Errorf("清理 tablespace %s 失败: %w", space.Name, err)
		}
		if err := copyFolderPreserve(source, original); err != nil {
			return fmt.Errorf("恢复 tablespace %s 失败: %w", space.Name, err)
		}
		if err := chownPostgresTree(original); err != nil {
			return err
		}
		link := filepath.Join(links, space.OID)
		_ = os.RemoveAll(link)
		if err := os.Symlink(original, link); err != nil {
			return err
		}
	}
	return nil
}

func copyFolderPreserve(source, destination string) error {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	// filepath.Join(source, ".") cleans the trailing `/.` away, so cp would
	// copy the source directory itself below destination instead of its content.
	// Keep the literal suffix to make PG_VERSION land directly in the target.
	sourceContents := strings.TrimRight(source, string(os.PathSeparator)) + string(os.PathSeparator) + "."
	command := taskexec.Command("cp", "-a", sourceContents, destination)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("复制 PostgreSQL 备份目录失败: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func copyWALToLocalArchive(backupDir string) error {
	source := WALDir(backupDir)
	destination := filepath.Join(chrootdb.Postgres.DataPath(), "wal-archive")
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return fmt.Errorf("读取恢复 WAL archive 失败: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !walFilePattern.MatchString(entry.Name()) {
			continue
		}
		src := filepath.Join(source, entry.Name())
		dst := filepath.Join(destination, entry.Name())
		if _, err := os.Stat(dst); err == nil {
			same, compareErr := sameFileContent(src, dst)
			if compareErr != nil {
				return compareErr
			}
			if !same {
				return fmt.Errorf("恢复 WAL 与本地归档不一致: %s", entry.Name())
			}
			continue
		}
		if err := copyImmutable(src, dst); err != nil {
			return err
		}
	}
	return chownPostgresTree(destination)
}

func chownPostgresTree(root string) error {
	account, err := user.Lookup("chroot-pg")
	if err != nil {
		return err
	}
	uid := 0
	gid := 0
	if _, err := fmt.Sscanf(account.Uid, "%d", &uid); err != nil {
		return err
	}
	if _, err := fmt.Sscanf(account.Gid, "%d", &gid); err != nil {
		return err
	}
	return filepath.Walk(root, func(path string, _ os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		return os.Lchown(path, uid, gid)
	})
}

func clearDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return os.MkdirAll(dir, 0700)
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
