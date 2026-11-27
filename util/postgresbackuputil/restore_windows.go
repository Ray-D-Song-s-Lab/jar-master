//go:build windows

package postgresbackuputil

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"jarmaster-go/util/taskexec"
	"path/filepath"
	"strings"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/dbutil"
)

type windowsRestoreTablespace struct {
	OID        string
	Name       string
	Original   string
	BackupPath string
	StagedPath string
	OldPath    string
	LinkPath   string
	Moved      bool
	Deployed   bool
}

type windowsRestoreJournal struct {
	SetID       string `json:"setId"`
	RestoreRoot string `json:"restoreRoot"`
	DataPath    string `json:"dataPath"`
	WalDir      string `json:"walDir,omitempty"`
	OldDataPath string `json:"oldDataPath"`
	FailedPath  string `json:"failedPath"`
	DataMoved   bool   `json:"dataMoved"`
	Phase       string `json:"phase"`
	Error       string `json:"error,omitempty"`
}

// RestoreBackup replaces a validated, local Windows PostgreSQL cluster. All
// expensive backup work is completed before the service is stopped; after
// that point every mutation has a reversible sibling path.
func RestoreBackup(target dbutil.Target, backupDir, setID string, chain []string, tablespaces []dbutil.PostgresTablespace, pointInTime string, stopService bool, logFn func(string)) error {
	if !stopService {
		return errors.New("Windows PostgreSQL 自动恢复必须启用恢复前停止服务")
	}
	capability := AutomaticRestoreCapability(target)
	if !capability.Available {
		return errors.New(capability.Reason)
	}
	setRoot := SetRoot(backupDir, setID)
	if windowsWithin(backupDir, capability.DataPath) {
		return errors.New("PostgreSQL 数据目录不能位于备份目录内")
	}
	if err := ValidateAutomaticRestoreSource(setRoot, target); err != nil {
		return err
	}
	if len(chain) == 0 || !sameWindowsPath(chain[0], FullDir(setRoot)) {
		return errors.New("恢复链必须从当前备份集 full 开始")
	}
	for _, input := range chain {
		if !windowsWithin(setRoot, input) {
			return fmt.Errorf("恢复输入路径越界: %s", input)
		}
		if info, err := os.Stat(input); err != nil || !info.IsDir() {
			return fmt.Errorf("恢复输入目录不存在: %s", input)
		}
	}

	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return err
	}
	walDir := BackupWALDir(backupDir, setID, manifest.Platform == "windows" || manifest.Recovery.Manual || IsRemoteSource(manifest.Source))
	if info, err := os.Stat(walDir); err != nil || !info.IsDir() {
		return fmt.Errorf("恢复 WAL 目录不存在: %s", walDir)
	}
	recoveryTargetTime, err := normalizeWindowsRecoveryTarget(pointInTime)
	if err != nil {
		return err
	}

	restoreID := fmt.Sprintf("%d", time.Now().UnixNano())
	restoreRoot := RestoreDir(setRoot, restoreID)
	output := filepath.Join(restoreRoot, "cluster")
	if err := os.MkdirAll(restoreRoot, 0700); err != nil {
		return err
	}
	journal := windowsRestoreJournal{
		SetID: setID, RestoreRoot: restoreRoot, DataPath: capability.DataPath,
		WalDir:      walDir,
		OldDataPath: capability.DataPath + ".jarmaster-old-" + restoreID,
		FailedPath:  capability.DataPath + ".jarmaster-failed-" + restoreID,
		Phase:       "prepare",
	}
	statePath := filepath.Join(restoreRoot, "restore-state.json")
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return err
	}

	combine, err := postgresTool("pg_combinebackup.exe")
	if err != nil {
		return err
	}
	args := []string{"-o", output}
	spaces, err := prepareWindowsTablespaces(tablespaces, setRoot, backupDir, capability.DataPath, restoreRoot)
	if err != nil {
		return err
	}
	for _, space := range spaces {
		args = append(args, "--tablespace-mapping", space.BackupPath+"="+space.StagedPath)
	}
	args = append(args, chain...)
	if logFn != nil {
		logFn("合并 PostgreSQL full/incremental 备份链…")
	}
	if err := runPostgresCommand(logFn, combine, args, nil); err != nil {
		journal.Phase, journal.Error = "combine-failed", err.Error()
		_ = writeWindowsRestoreJournal(statePath, journal)
		return fmt.Errorf("pg_combinebackup 失败: %w", err)
	}
	verify, err := postgresTool("pg_verifybackup.exe")
	if err != nil {
		return err
	}
	if err := runPostgresCommand(logFn, verify, []string{"--wal-directory=" + walDir, output}, nil); err != nil {
		journal.Phase, journal.Error = "verify-failed", err.Error()
		_ = writeWindowsRestoreJournal(statePath, journal)
		return fmt.Errorf("合并后的 PostgreSQL 备份校验失败: %w", err)
	}

	oldAutoConfPath := filepath.Join(capability.DataPath, "postgresql.auto.conf")
	oldAutoConf, oldAutoConfErr := os.ReadFile(oldAutoConfPath)
	oldRecoverySignalPath := filepath.Join(capability.DataPath, "recovery.signal")
	oldRecoverySignal, oldRecoverySignalErr := os.ReadFile(oldRecoverySignalPath)
	if oldRecoverySignalErr != nil && !os.IsNotExist(oldRecoverySignalErr) {
		return oldRecoverySignalErr
	}
	preservedConfigs := make(map[string][]byte)
	for _, name := range []string{"postgresql.conf", "pg_hba.conf", "pg_ident.conf"} {
		if data, readErr := os.ReadFile(filepath.Join(capability.DataPath, name)); readErr == nil {
			preservedConfigs[name] = data
		} else if !os.IsNotExist(readErr) {
			return readErr
		}
	}

	journal.Phase = "prepared"
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return err
	}
	if logFn != nil {
		logFn("停止受控 PostgreSQL Windows 服务…")
	}
	if _, err := chrootdb.Postgres.ControlService("stop"); err != nil {
		return err
	}
	journal.Phase = "service-stopped"
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return err
	}

	if err := os.Rename(capability.DataPath, journal.OldDataPath); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, nil, fmt.Errorf("移动旧 PostgreSQL 数据目录失败: %w", err))
	}
	journal.DataMoved = true
	for i := range spaces {
		if _, err := os.Stat(spaces[i].Original); err == nil {
			if err := os.Rename(spaces[i].Original, spaces[i].OldPath); err != nil {
				return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("保存 tablespace %s 失败: %w", spaces[i].Name, err))
			}
			spaces[i].Moved = true
		}
	}
	journal.Phase = "old-data-preserved"
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}

	if err := copyWindowsTree(output, capability.DataPath); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("部署 PostgreSQL cluster 失败: %w", err))
	}
	if err := os.MkdirAll(filepath.Join(capability.DataPath, "pg_tblspc"), 0700); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	if err := preserveWindowsConfig(capability.DataPath, oldAutoConf, oldAutoConfErr, "postgresql.auto.conf"); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	for name, data := range preservedConfigs {
		if err := preserveWindowsConfig(capability.DataPath, data, nil, name); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, err)
		}
	}
	for i := range spaces {
		if err := os.MkdirAll(spaces[i].Original, 0700); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("创建 tablespace %s 失败: %w", spaces[i].Name, err))
		}
		if err := copyWindowsTree(spaces[i].StagedPath, spaces[i].Original); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("恢复 tablespace %s 失败: %w", spaces[i].Name, err))
		}
		link := filepath.Join(capability.DataPath, "pg_tblspc", spaces[i].OID)
		if err := removeWindowsPath(link); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, err)
		}
		if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, err)
		}
		if err := createWindowsJunction(link, spaces[i].Original); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("创建 tablespace junction %s 失败: %w", spaces[i].Name, err))
		}
		spaces[i].LinkPath = link
		spaces[i].Deployed = true
	}

	if err := writeWindowsRecoveryConfig(capability.DataPath, walDir, recoveryTargetTime); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	if err := os.WriteFile(filepath.Join(capability.DataPath, "recovery.signal"), nil, 0600); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	windowsRestoreDiagnostics(capability.ServiceName, capability.DataPath, walDir)
	journal.Phase = "new-data-installed"
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}

	if logFn != nil {
		logFn("启动 PostgreSQL 并等待恢复完成…")
	}
	if err := windowsRestoreStartFault("new"); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	if _, err := chrootdb.Postgres.StartServiceNoWait(); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	if err := waitWindowsPostgres(target, 90*time.Second); err != nil {
		return windowsRestoreFailure(target, &journal, statePath, spaces, err)
	}
	if oldAutoConfErr == nil {
		if err := os.WriteFile(oldAutoConfPath, oldAutoConf, 0600); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("恢复 postgresql.auto.conf 失败: %w", err))
		}
	} else if os.IsNotExist(oldAutoConfErr) {
		_ = os.Remove(oldAutoConfPath)
	}
	_ = os.Remove(oldRecoverySignalPath)
	if oldRecoverySignalErr == nil {
		if err := os.WriteFile(oldRecoverySignalPath, oldRecoverySignal, 0600); err != nil {
			return windowsRestoreFailure(target, &journal, statePath, spaces, fmt.Errorf("恢复 recovery.signal 失败: %w", err))
		}
	} else {
		_ = os.Remove(oldRecoverySignalPath)
	}
	journal.Phase = "completed"
	if err := writeWindowsRestoreJournal(statePath, journal); err != nil {
		return err
	}
	if logFn != nil {
		logFn("PostgreSQL Windows 自动恢复完成，旧数据目录已保留: " + journal.OldDataPath)
	}
	return nil
}

func prepareWindowsTablespaces(records []dbutil.PostgresTablespace, setRoot, backupDir, dataPath, restoreRoot string) ([]windowsRestoreTablespace, error) {
	latest := make(map[string]dbutil.PostgresTablespace)
	order := make([]string, 0, len(records))
	for _, record := range records {
		if _, exists := latest[record.OID]; !exists {
			order = append(order, record.OID)
		}
		latest[record.OID] = record
	}
	result := make([]windowsRestoreTablespace, 0, len(order))
	for _, oid := range order {
		record := latest[oid]
		if oid == "" || strings.Trim(oid, "0123456789") != "" {
			return nil, fmt.Errorf("tablespace %s OID 非法", record.Name)
		}
		original, err := filepath.Abs(strings.TrimSpace(record.Location))
		if err != nil || !filepath.IsAbs(original) || isWindowsRoot(original) {
			return nil, fmt.Errorf("tablespace %s 路径不安全", record.Name)
		}
		if windowsWithin(backupDir, original) || windowsWithin(dataPath, original) {
			return nil, fmt.Errorf("tablespace %s 路径不能位于备份目录或 PostgreSQL 数据目录内", record.Name)
		}
		if strings.TrimSpace(record.BackupPath) == "" {
			return nil, fmt.Errorf("tablespace %s 缺少备份路径", record.Name)
		}
		backupPath, err := filepath.Abs(strings.TrimSpace(record.BackupPath))
		if err != nil || !windowsWithin(setRoot, backupPath) {
			return nil, fmt.Errorf("tablespace %s 备份路径越界", record.Name)
		}
		staged := filepath.Join(restoreRoot, "tablespaces", oid)
		result = append(result, windowsRestoreTablespace{
			OID: oid, Name: record.Name, Original: original, BackupPath: backupPath,
			StagedPath: staged, OldPath: original + ".jarmaster-old-" + filepath.Base(restoreRoot),
		})
	}
	return result, nil
}

func windowsRestoreFailure(target dbutil.Target, journal *windowsRestoreJournal, statePath string, spaces []windowsRestoreTablespace, cause error) error {
	windowsRestoreFailureDiagnostics(journal.DataPath, journal.WalDir, cause)
	journal.Phase = "rollback"
	journal.Error = cause.Error()
	_ = writeWindowsRestoreJournal(statePath, *journal)
	rollbackErr := rollbackWindowsRestore(target, journal, spaces)
	if rollbackErr == nil {
		journal.Phase = "rolled-back"
		_ = writeWindowsRestoreJournal(statePath, *journal)
		return fmt.Errorf("PostgreSQL Windows 恢复失败，已自动回滚: %w", cause)
	}
	journal.Phase = "rollback-failed"
	journal.Error = cause.Error() + "; rollback: " + rollbackErr.Error()
	_ = writeWindowsRestoreJournal(statePath, *journal)
	return fmt.Errorf("PostgreSQL Windows 恢复失败且自动回滚失败，恢复现场保留在 %s: %w; rollback: %v", journal.RestoreRoot, cause, rollbackErr)
}

func rollbackWindowsRestore(target dbutil.Target, journal *windowsRestoreJournal, spaces []windowsRestoreTablespace) error {
	var failures []string
	newClusterPath := ""
	if _, err := chrootdb.Postgres.ControlService("stop"); err != nil {
		failures = append(failures, "停止新实例: "+err.Error())
	}
	if journal.DataMoved {
		if _, err := os.Stat(journal.DataPath); err == nil {
			newClusterPath = journal.DataPath
			if err := os.Rename(journal.DataPath, journal.FailedPath); err != nil {
				failures = append(failures, "保存失败的新数据目录: "+err.Error())
			} else {
				newClusterPath = journal.FailedPath
			}
		} else if !os.IsNotExist(err) {
			failures = append(failures, "检查新数据目录: "+err.Error())
		}
		if err := os.Rename(journal.OldDataPath, journal.DataPath); err != nil {
			failures = append(failures, "恢复旧数据目录: "+err.Error())
		}
	}
	for _, space := range spaces {
		// Once the old PGDATA has been restored, space.LinkPath points to its
		// original junction. Only remove the junction that belongs to the failed
		// new cluster at its actual post-rename location.
		if linkPath := windowsRollbackTablespaceLinkPath(newClusterPath, space); linkPath != "" {
			if err := removeWindowsPath(linkPath); err != nil {
				failures = append(failures, fmt.Sprintf("移除 tablespace junction %s: %v", space.Name, err))
			}
		}
		if space.Moved || space.Deployed {
			if err := removeWindowsPath(space.Original); err != nil {
				failures = append(failures, fmt.Sprintf("移除新 tablespace %s: %v", space.Name, err))
			}
		}
		if space.Moved {
			if err := os.Rename(space.OldPath, space.Original); err != nil {
				failures = append(failures, fmt.Sprintf("恢复旧 tablespace %s: %v", space.Name, err))
			}
		}
	}
	if err := windowsRestoreStartFault("rollback"); err != nil {
		failures = append(failures, "启动旧实例: "+err.Error())
	} else if _, err := chrootdb.Postgres.ControlService("start"); err != nil {
		failures = append(failures, "启动旧实例: "+err.Error())
	} else if err := waitWindowsPostgres(target, 90*time.Second); err != nil {
		failures = append(failures, "验证旧实例: "+err.Error())
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func windowsRollbackTablespaceLinkPath(newClusterPath string, space windowsRestoreTablespace) string {
	if strings.TrimSpace(newClusterPath) == "" || !space.Deployed {
		return ""
	}
	return filepath.Join(newClusterPath, "pg_tblspc", space.OID)
}

func writeWindowsRecoveryConfig(dataPath, walDir, targetTime string) error {
	restoreCommand, err := windowsRestoreCommand(dataPath, walDir)
	if err != nil {
		return err
	}
	content := "restore_command = '" + restoreCommand + "'\nrecovery_target_action = 'promote'\n"
	if targetTime == "" {
		content += "recovery_target = 'immediate'\n"
	} else {
		content += "recovery_target_time = '" + targetTime + "'\n"
	}
	return os.WriteFile(filepath.Join(dataPath, "postgresql.auto.conf"), []byte(content), 0600)
}

// escapeWindowsRecoveryConfigValue escapes a command for a single-quoted
// PostgreSQL configuration value. PostgreSQL consumes this layer before
// passing the command to cmd.exe, which must receive native Windows paths.
func escapeWindowsRecoveryConfigValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	return strings.ReplaceAll(value, `'`, `''`)
}

func normalizeWindowsRecoveryTarget(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", fmt.Errorf("PITR 时间必须是 RFC3339: %w", err)
	}
	return parsed.UTC().Format("2006-01-02 15:04:05.999999+00"), nil
}

func waitWindowsPostgres(target dbutil.Target, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := dbutil.Ping(target); err == nil {
			inRecovery, recoveryErr := dbutil.PostgreSQLInRecovery(target)
			if recoveryErr == nil && !inRecovery {
				return nil
			}
		}
		time.Sleep(2 * time.Second)
	}
	return errors.New("PostgreSQL 服务启动后未能完成恢复")
}

func preserveWindowsConfig(dataPath string, data []byte, readErr error, name string) error {
	if readErr != nil {
		if os.IsNotExist(readErr) {
			return nil
		}
		return readErr
	}
	path := filepath.Join(dataPath, name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return os.WriteFile(path, data, 0600)
	}
	return nil
}

func copyWindowsTree(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("备份路径不是目录: %s", source)
	}
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "pg_tblspc" {
			continue
		}
		src := filepath.Join(source, entry.Name())
		dst := filepath.Join(destination, entry.Name())
		entryInfo, err := os.Lstat(src)
		if err != nil {
			return err
		}
		if entryInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("备份目录包含不支持的符号链接: %s", src)
		}
		if entryInfo.IsDir() {
			if err := copyWindowsTree(src, dst); err != nil {
				return err
			}
			continue
		}
		if err := copyWindowsFile(src, dst, entryInfo.Mode()); err != nil {
			return err
		}
	}
	return nil
}

func copyWindowsFile(source, destination string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func createWindowsJunction(link, target string) error {
	if strings.ContainsAny(link+target, "\"\r\n\x00") {
		return errors.New("tablespace 路径包含非法字符")
	}
	// Pass the command and paths as separate process arguments. This lets the
	// Windows process launcher quote paths once, avoiding nested quote parsing
	// when cmd.exe evaluates the /c command line.
	output, err := taskexec.Command("cmd.exe", "/d", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		return fmt.Errorf("mklink 失败: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func removeWindowsPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(path)
	}
	return os.RemoveAll(path)
}

func writeWindowsRestoreJournal(path string, journal windowsRestoreJournal) error {
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func windowsWithin(root, path string) bool {
	rootAbs, rootErr := filepath.Abs(root)
	pathAbs, pathErr := filepath.Abs(path)
	if rootErr != nil || pathErr != nil {
		return false
	}
	rootAbs = strings.TrimRight(filepath.Clean(rootAbs), `\\/`)
	pathAbs = strings.TrimRight(filepath.Clean(pathAbs), `\\/`)
	if strings.EqualFold(rootAbs, pathAbs) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(pathAbs), strings.ToLower(rootAbs)+strings.ToLower(string(os.PathSeparator)))
}

func isWindowsRoot(path string) bool {
	clean := filepath.Clean(path)
	volume := filepath.VolumeName(clean)
	return volume != "" && strings.EqualFold(clean, volume+string(os.PathSeparator))
}
