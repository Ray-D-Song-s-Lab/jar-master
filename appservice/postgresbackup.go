package appservice

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/db/postgresbackup"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/mysqlbackuputil"
	"jarmaster-go/util/postgresbackuputil"
)

type PostgresBackupConfigRequest struct {
	Mode                       string
	Enabled                    bool
	BackupDir                  string
	FullIntervalDays           int
	FullAtHour                 int
	IncrementalIntervalMinutes int
	RetainFullSets             int
	StopServiceOnRestore       bool
}

type PostgresBackupStatus struct {
	Enabled                    bool
	Mode                       string
	EffectiveMode              string
	Remote                     bool
	Platform                   string
	BackupDir                  string
	Busy                       bool
	CurrentJob                 string
	JobMessage                 string
	LastError                  string
	LastFullAt                 string
	LastIncrementalAt          string
	DirSizeBytes               int64
	DirSizeReady               bool
	DirSizeRefreshing          bool
	DirSizeUpdatedAt           string
	WALHealthy                 bool
	WALHealthMessage           string
	WALSummaryAvailable        bool
	WALSummaryCount            int64
	ArchiverFailedCount        int64
	LastArchivedWAL            string
	LastArchivedAt             string
	FullIntervalDays           int
	FullAtHour                 int
	IncrementalIntervalMinutes int
	RetainFullSets             int
	StopServiceOnRestore       bool
	ManualRestoreOnly          bool
	AutoRestoreAvailable       bool
	AutoRestoreReason          string
	ServiceName                string
	DataPath                   string
}

// PostgresBackupTargetMismatch is returned before a restore when the source
// cluster does not match the currently configured PostgreSQL target.
type PostgresBackupTargetMismatch = postgresbackuputil.BackupTargetMismatch

// PostgresManualRestoreError tells the UI that the backup is valid but cannot
// safely replace the current target automatically.
type PostgresManualRestoreError struct {
	Source           postgresbackuputil.BackupSource
	Current          postgresbackuputil.BackupSource
	Reason           string
	BundlePath       string
	InstructionsPath string
}

func (e *PostgresManualRestoreError) Error() string {
	return "该 PostgreSQL 备份需要下载恢复包并在目标服务器手工恢复"
}

var postgresWALSyncState struct {
	sync.RWMutex
	lastError string
}

func setPostgresWALSyncError(err error) {
	postgresWALSyncState.Lock()
	defer postgresWALSyncState.Unlock()
	if err == nil {
		postgresWALSyncState.lastError = ""
	} else {
		postgresWALSyncState.lastError = err.Error()
	}
}

func postgresWALSyncError() string {
	postgresWALSyncState.RLock()
	defer postgresWALSyncState.RUnlock()
	return postgresWALSyncState.lastError
}

func postgresTarget() dbutil.Target { return DatabaseTarget(chrootdb.Postgres) }

func SavePostgresBackupConfig(req PostgresBackupConfigRequest) error {
	cfg := configutil.PostgresBackupConfig{
		Mode:                       req.Mode,
		Enabled:                    req.Enabled,
		BackupDir:                  req.BackupDir,
		FullIntervalDays:           req.FullIntervalDays,
		FullAtHour:                 req.FullAtHour,
		IncrementalIntervalMinutes: req.IncrementalIntervalMinutes,
		RetainFullSets:             req.RetainFullSets,
		StopServiceOnRestore:       req.StopServiceOnRestore,
	}.WithDefaultsFor("run/backups/postgres")
	if err := cfg.ValidatePostgres(); err != nil {
		return err
	}
	if postgresbackuputil.PlatformName() == "windows" && postgresbackuputil.IsLocalTarget(postgresTarget()) && !cfg.StopServiceOnRestore {
		return errors.New("Windows PostgreSQL 自动恢复必须启用恢复前停止服务")
	}
	if cfg.Enabled {
		if err := dbutil.Ping(postgresTarget()); err != nil {
			return fmt.Errorf("PostgreSQL 不可用，无法启用备份: %w", err)
		}
		if err := postgresbackuputil.CheckPrerequisites(postgresTarget()); err != nil {
			return fmt.Errorf("PostgreSQL 备份前置条件不满足: %w", err)
		}
		if err := fileutil.InitFolderPath(absoluteBackupDir(cfg.BackupDir)); err != nil {
			return err
		}
	}
	if err := configutil.UpdatePostgresBackupConfig(cfg); err != nil {
		return err
	}
	requestBackupDirSizeRefresh(absoluteBackupDir(cfg.BackupDir))
	return nil
}

func GetPostgresBackupStatus() (PostgresBackupStatus, error) {
	cfg := configutil.GetPostgresBackupConfig()
	busy, job, message, lastErr := DatabaseWorkerState("postgres")
	status := PostgresBackupStatus{
		Enabled:                    cfg.Enabled,
		Mode:                       cfg.Mode,
		EffectiveMode:              string(postgresbackuputil.ModePhysical),
		Remote:                     postgresbackuputil.IsRemoteTarget(postgresTarget()),
		Platform:                   postgresbackuputil.PlatformName(),
		BackupDir:                  cfg.BackupDir,
		Busy:                       busy,
		CurrentJob:                 job,
		JobMessage:                 message,
		LastError:                  lastErr,
		DirSizeBytes:               0,
		FullIntervalDays:           cfg.FullIntervalDays,
		FullAtHour:                 cfg.FullAtHour,
		IncrementalIntervalMinutes: cfg.IncrementalIntervalMinutes,
		RetainFullSets:             cfg.RetainFullSets,
		StopServiceOnRestore:       cfg.StopServiceOnRestore,
	}
	dirSize := getBackupDirSizeStatus(absoluteBackupDir(cfg.BackupDir))
	status.DirSizeBytes = dirSize.SizeBytes
	status.DirSizeReady = dirSize.Ready
	status.DirSizeRefreshing = dirSize.Refreshing
	status.DirSizeUpdatedAt = dirSize.UpdatedAt
	if status.Platform == "windows" {
		capability := postgresbackuputil.AutomaticRestoreCapability(postgresTarget())
		status.ServiceName = capability.ServiceName
		status.DataPath = capability.DataPath
		status.AutoRestoreAvailable = capability.Available
		status.AutoRestoreReason = capability.Reason
		status.ManualRestoreOnly = !capability.Available
	} else {
		status.AutoRestoreAvailable = !status.Remote
		status.ManualRestoreOnly = status.Remote
		if status.Remote {
			status.AutoRestoreReason = "远程 PostgreSQL 不允许 JarMaster 自动控制目标服务"
		}
	}
	if run, err := postgresbackup.LastSuccessfulRunByType(postgresbackup.RunTypeFull); err == nil && run != nil {
		status.LastFullAt = run.FinishedAt
	}
	if run, err := postgresbackup.LastSuccessfulRunByType(postgresbackup.RunTypeIncremental); err == nil && run != nil {
		status.LastIncrementalAt = run.FinishedAt
	}
	if !dbutil.Available(postgresTarget()) {
		status.WALHealthMessage = "PostgreSQL 当前不可连接"
		return status, nil
	}
	health, err := dbutil.PostgreSQLBackupHealth(postgresTarget())
	if err != nil {
		status.WALHealthMessage = "无法读取 WAL 状态: " + err.Error()
		return status, nil
	}
	status.WALSummaryAvailable = health.WALSummaryAvailable
	status.WALSummaryCount = health.WALSummaryCount
	status.ArchiverFailedCount = health.ArchiverFailedCount
	status.LastArchivedWAL = health.ArchiverLastArchivedWAL
	status.LastArchivedAt = health.ArchiverLastArchivedAt
	if err := postgresbackuputil.CheckPrerequisites(postgresTarget()); err != nil {
		status.WALHealthMessage = err.Error()
	} else {
		status.WALHealthy = true
	}
	if syncErr := postgresWALSyncError(); syncErr != "" {
		status.WALHealthy = false
		status.WALHealthMessage = "WAL 独立归档同步失败: " + syncErr
	}
	return status, nil
}

func RunPostgresBackup(runType string, manual bool) (retErr error) {
	cfg := configutil.GetPostgresBackupConfig()
	if !cfg.Enabled && !manual {
		return nil
	}
	if !cfg.Enabled {
		return errors.New("PostgreSQL 备份未启用")
	}
	target := postgresTarget()
	if err := postgresbackuputil.CheckPrerequisites(target); err != nil {
		return err
	}
	state := mysqlbackuputil.State()
	if !state.TryBegin("postgres-" + runType) {
		kind, startedAt, message := state.BusyDetails()
		logutil.Warn("拒绝 PostgreSQL %s：已有任务正在运行（类型=%s，开始时间=%s，阶段=%s）", runType, kind, startedAt.Format(time.RFC3339), message)
		return errBackupJobBusy
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			retErr = fmt.Errorf("%v", recovered)
			state.Finish(retErr)
		}
	}()
	logFn := func(line string) { state.SetMessage(line) }
	var err error
	switch runType {
	case postgresbackup.RunTypeFull:
		err = runPostgresFull(target, cfg, logFn)
	case postgresbackup.RunTypeIncremental:
		err = runPostgresIncremental(target, cfg, logFn)
	default:
		err = fmt.Errorf("未知备份类型: %s", runType)
	}
	state.Finish(err)
	return err
}

func runPostgresFull(target dbutil.Target, cfg configutil.PostgresBackupConfig, logFn func(string)) error {
	backupDir := absoluteBackupDir(cfg.BackupDir)
	setID := postgresbackuputil.NewSetID()
	setRoot := postgresbackuputil.SetRoot(backupDir, setID)
	if err := os.MkdirAll(setRoot, 0750); err != nil {
		return err
	}
	configuredMode, err := postgresbackuputil.NormalizeMode(cfg.Mode)
	if err != nil {
		return err
	}
	if _, err := postgresbackuputil.ResolveMode(string(configuredMode)); err != nil {
		return err
	}
	serverVersion, err := dbutil.PostgreSQLServerVersion(target)
	if err != nil {
		return fmt.Errorf("读取 PostgreSQL 服务端版本失败: %w", err)
	}
	manualRestore := postgresbackuputil.IsRemoteTarget(target)
	set := &postgresbackup.Set{
		SetID: setID, StartedAt: time.Now().Format(time.RFC3339), Status: postgresbackup.SetStatusCreating,
		Mode: string(configuredMode), Format: "physical", BackupDir: setRoot,
		SourceHost: target.Host, SourcePort: target.Port, SourceUser: target.User,
		SourceTLSMode: postgresbackuputil.TargetTLSMode(target.TLSMode), ServerVersion: serverVersion,
		ManualRestore: manualRestore,
	}
	if err := postgresbackup.InsertSet(set); err != nil {
		return err
	}
	run := &postgresbackup.Run{SetID: set.SetID, Type: postgresbackup.RunTypeFull, Status: postgresbackup.RunStatusRunning, StartedAt: time.Now().Format(time.RFC3339)}
	if err := postgresbackup.InsertRun(run); err != nil {
		return err
	}
	tablespaces, err := dbutil.PostgreSQLTablespaces(target)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	mappings, err := postgresTablespaceMappings(target, setRoot, run.RunID, tablespaces)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	if postgresbackuputil.IsRemoteTarget(target) || postgresbackuputil.PlatformName() == "windows" {
		set.ReplicationSlot = postgresbackuputil.ReplicationSlotName(set.SetID)
		set.SystemIdentifier, err = dbutil.PostgreSQLSystemIdentifier(target)
		if err != nil {
			return finishPostgresRun(run, set, err)
		}
		if err = postgresbackup.UpdateSet(*set); err != nil {
			return err
		}
	}
	result, err := postgresbackuputil.RunFullBackup(target, backupDir, set.SetID, mappings, logFn)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	manifest := postgresbackuputil.NewBackupManifest(postgresbackuputil.PlatformName(), "physical", target, result.SystemIdentifier, result.ReplicationSlot, serverVersion)
	manifest.Recovery.Manual = manualRestore
	manifest.Runs = append(manifest.Runs, postgresbackuputil.ManifestRunFromResult(run.RunID, postgresbackup.RunTypeFull, setRoot, result))
	if err := postgresbackuputil.WriteBackupManifest(setRoot, manifest); err != nil {
		return finishPostgresRun(run, set, fmt.Errorf("写入 PostgreSQL 备份清单失败: %w", err))
	}
	storePostgresRun(run, result)
	extra := []backupjobs.Statement{{SQL: "DELETE FROM PostgresBackupTablespace WHERE RunID=?", Args: []any{run.RunID}}}
	for _, ts := range tablespaces {
		statement, statementErr := backupjobs.InsertStatement("PostgresBackupTablespace", &postgresbackup.Tablespace{RunID: run.RunID, OID: ts.OID, Name: ts.Name, OriginalPath: ts.Location, BackupPath: postgresbackuputil.TablespaceDir(setRoot, ts.OID, run.RunID)})
		if statementErr != nil {
			return finishPostgresRun(run, set, statementErr)
		}
		extra = append(extra, statement)
	}
	if err := postgresbackuputil.EnsureRestoreInstructions(setRoot, setID, "", postgresRestoreTablespaceMappings(tablespaces)); err != nil {
		return finishPostgresRun(run, set, fmt.Errorf("生成 PostgreSQL 恢复命令失败: %w", err))
	}
	set.FullCompletedAt = run.FinishedAt
	set.LastLSN = result.BackupEndLSN
	set.SystemIdentifier = result.SystemIdentifier
	set.ReplicationSlot = result.ReplicationSlot
	set.WALHealthy = true
	if err := postgresbackup.Complete(set, run, extra...); err != nil {
		return err
	}
	if err := enforcePostgresRetention(cfg); err != nil {
		return err
	}
	prunePostgresWAL(target, cfg)
	return nil
}

func runPostgresIncremental(target dbutil.Target, cfg configutil.PostgresBackupConfig, logFn func(string)) error {
	set, err := postgresbackup.SelectActiveSet()
	if err != nil || set == nil {
		return errors.New("没有可用的全量备份链，请先执行全量备份")
	}
	if err := validatePostgresActiveSet(set, target, cfg); err != nil {
		return err
	}
	baseRun, err := postgresbackup.LastSuccessfulRunAny(set.SetID)
	if err != nil || baseRun == nil || baseRun.ManifestPath == "" {
		return errors.New("未找到成功的前置 manifest，备份链已断裂")
	}
	run := &postgresbackup.Run{SetID: set.SetID, Type: postgresbackup.RunTypeIncremental, Status: postgresbackup.RunStatusRunning, StartedAt: time.Now().Format(time.RFC3339), BaseRunID: baseRun.RunID}
	if err := postgresbackup.InsertRun(run); err != nil {
		return err
	}
	tablespaces, err := dbutil.PostgreSQLTablespaces(target)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	mappings, err := postgresTablespaceMappings(target, set.BackupDir, run.RunID, tablespaces)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	result, err := postgresbackuputil.RunIncrementalBackup(target, absoluteBackupDir(cfg.BackupDir), set.SetID, run.RunID, baseRun.ManifestPath, mappings, logFn)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	manifest, manifestErr := postgresbackuputil.ReadBackupManifest(set.BackupDir)
	if manifestErr != nil {
		return finishPostgresRun(run, set, fmt.Errorf("读取 PostgreSQL 备份清单失败: %w", manifestErr))
	}
	manifest.Runs = append(manifest.Runs, postgresbackuputil.ManifestRunFromResult(run.RunID, postgresbackup.RunTypeIncremental, set.BackupDir, result))
	manifest.ReplicationSlot = result.ReplicationSlot
	if err := postgresbackuputil.WriteBackupManifest(set.BackupDir, manifest); err != nil {
		return finishPostgresRun(run, set, fmt.Errorf("更新 PostgreSQL 备份清单失败: %w", err))
	}
	storePostgresRun(run, result)
	extra := []backupjobs.Statement{{SQL: "DELETE FROM PostgresBackupTablespace WHERE RunID=?", Args: []any{run.RunID}}}
	for _, ts := range tablespaces {
		statement, statementErr := backupjobs.InsertStatement("PostgresBackupTablespace", &postgresbackup.Tablespace{RunID: run.RunID, OID: ts.OID, Name: ts.Name, OriginalPath: ts.Location, BackupPath: postgresbackuputil.TablespaceDir(set.BackupDir, ts.OID, run.RunID)})
		if statementErr != nil {
			return finishPostgresRun(run, set, statementErr)
		}
		extra = append(extra, statement)
	}
	if err := postgresbackuputil.EnsureRestoreInstructions(set.BackupDir, set.SetID, "", postgresRestoreTablespaceMappings(tablespaces)); err != nil {
		return finishPostgresRun(run, set, fmt.Errorf("生成 PostgreSQL 恢复命令失败: %w", err))
	}
	set.LastLSN = result.BackupEndLSN
	set.SystemIdentifier = result.SystemIdentifier
	set.ReplicationSlot = result.ReplicationSlot
	set.WALHealthy = true
	return postgresbackup.Complete(set, run, extra...)
}

func finishPostgresRun(run *postgresbackup.Run, set *postgresbackup.Set, err error) error {
	run.Status = postgresbackup.RunStatusFailed
	run.ErrorMsg = err.Error()
	run.FinishedAt = time.Now().Format(time.RFC3339)
	if saveErr := postgresbackup.UpdateRun(*run); saveErr != nil {
		return errors.Join(err, saveErr)
	}
	if run.Type == postgresbackup.RunTypeFull {
		set.Status = postgresbackup.SetStatusFailed
	}
	set.ErrorMsg = err.Error()
	if saveErr := postgresbackup.UpdateSet(*set); saveErr != nil {
		return errors.Join(err, saveErr)
	}
	return err
}

func storePostgresRun(run *postgresbackup.Run, result postgresbackuputil.BackupResult) {
	run.Status = postgresbackup.RunStatusSuccess
	run.FinishedAt = time.Now().Format(time.RFC3339)
	run.Path = result.Path
	run.SizeBytes = result.SizeBytes
	run.ManifestPath = result.ManifestPath
	run.BackupStartLSN = result.BackupStartLSN
	run.BackupEndLSN = result.BackupEndLSN
	run.SystemIdentifier = result.SystemIdentifier
}

func validatePostgresActiveSet(set *postgresbackup.Set, target dbutil.Target, cfg configutil.PostgresBackupConfig) error {
	if set.Format != "" && set.Format != "physical" {
		return errors.New("当前 PostgreSQL 备份链不是 physical 格式，请先执行全量备份")
	}
	if set.Mode != "" {
		configuredMode, err := postgresbackuputil.NormalizeMode(cfg.Mode)
		if err != nil {
			return err
		}
		if set.Mode != string(configuredMode) {
			return errors.New("当前 PostgreSQL 备份链模式已变化，请先执行全量备份")
		}
	}
	manifest, err := postgresbackuputil.ReadBackupManifest(set.BackupDir)
	if err != nil {
		if os.IsNotExist(err) {
			if postgresbackuputil.IsRemoteTarget(target) {
				return errors.New("旧 PostgreSQL 备份集没有来源清单，无法安全执行远程增量，请先执行全量备份")
			}
			return nil
		}
		return fmt.Errorf("读取 PostgreSQL 备份清单失败: %w", err)
	}
	if manifest.Format != "physical" || manifest.Mode == "logical" {
		return errors.New("当前 PostgreSQL 备份链格式与模式不一致，请先执行全量备份")
	}
	if mismatch := postgresbackuputil.CheckBackupTarget(set.BackupDir, target); mismatch != nil {
		return errors.New("当前 PostgreSQL 目标与备份来源不一致，请先执行全量备份")
	}
	identifier, err := dbutil.PostgreSQLSystemIdentifier(target)
	if err != nil {
		return fmt.Errorf("读取 PostgreSQL system identifier 失败: %w", err)
	}
	if manifest.SystemIdentifier != identifier || (set.SystemIdentifier != "" && set.SystemIdentifier != identifier) {
		return errors.New("当前 PostgreSQL cluster 与备份链 system identifier 不一致，请先执行全量备份")
	}
	if postgresbackuputil.IsRemoteTarget(target) && strings.TrimSpace(manifest.ReplicationSlot) == "" {
		return errors.New("当前远程 PostgreSQL 备份集没有 replication slot，请先执行全量备份")
	}
	return nil
}

func postgresTablespaceMappings(target dbutil.Target, setRoot, runID string, spaces []dbutil.PostgresTablespace) ([]string, error) {
	mappings := make([]string, 0, len(spaces))
	for _, space := range spaces {
		if space.OID == "" || strings.Trim(space.OID, "0123456789") != "" {
			return nil, fmt.Errorf("tablespace %s OID 非法", space.Name)
		}
		original, err := filepath.Abs(space.Location)
		if err != nil || original == "/" || strings.Contains(original, "\x00") {
			return nil, fmt.Errorf("tablespace %s 路径不安全", space.Name)
		}
		resolved, resolveErr := filepath.EvalSymlinks(original)
		if resolveErr == nil {
			original = resolved
		}
		backupBase := filepath.Dir(filepath.Dir(setRoot))
		if !postgresbackuputil.IsRemoteTarget(target) && (postgresbackuputil.IsWithin(backupBase, original) || postgresbackuputil.IsWithin(chrootdb.Postgres.DataPath(), original)) {
			return nil, fmt.Errorf("tablespace %s 路径不能位于备份目录或 PostgreSQL 数据目录内", space.Name)
		}
		destination := postgresbackuputil.TablespaceDir(setRoot, space.OID, runID)
		if !postgresbackuputil.IsWithin(setRoot, destination) {
			return nil, fmt.Errorf("tablespace %s 映射路径越界", space.Name)
		}
		mappings = append(mappings, original+"="+destination)
	}
	return mappings, nil
}

func postgresRestoreTablespaceMappings(spaces []dbutil.PostgresTablespace) []string {
	mappings := make([]string, 0, len(spaces))
	for _, space := range spaces {
		original, err := filepath.Abs(space.Location)
		if err != nil || original == "/" || strings.Contains(original, "\x00") {
			continue
		}
		mappings = append(mappings, original+"="+original)
	}
	return mappings
}

func ValidatePostgresRestore(setID, pointInTime, confirmPassword string, targetMismatchConfirmed bool) (mismatchResult *PostgresBackupTargetMismatch, manualResult *PostgresManualRestoreError, retErr error) {
	if !verifyAdminPassword(confirmPassword) {
		return nil, nil, errors.New("管理员密码不正确")
	}
	set, err := postgresbackup.SelectSet(setID)
	if err != nil || set == nil {
		return nil, nil, errors.New("备份集不存在")
	}
	target := postgresTarget()
	setRoot := set.BackupDir
	manifest, manifestErr := postgresbackuputil.ReadBackupManifest(setRoot)
	if manifestErr != nil && !os.IsNotExist(manifestErr) {
		return nil, nil, manifestErr
	}
	if manifestErr == nil {
		if mismatch := postgresbackuputil.CheckBackupTarget(setRoot, target); mismatch != nil && !targetMismatchConfirmed {
			return mismatch, nil, errors.New("当前 PostgreSQL 目标与备份来源不一致，需要二次确认")
		}
	}
	source := postgresbackuputil.BackupSource{Host: set.SourceHost, Port: set.SourcePort, User: set.SourceUser, TLSMode: set.SourceTLSMode, ServerVersion: set.ServerVersion}
	if manifestErr == nil && manifest.Source.Host != "" {
		source = manifest.Source
	}
	current := postgresbackuputil.BackupSource{Host: target.Host, Port: target.Port, User: target.User, TLSMode: postgresbackuputil.TargetTLSMode(target.TLSMode)}
	manual := false
	manualReason := ""
	if postgresbackuputil.PlatformName() == "windows" {
		capability := postgresbackuputil.AutomaticRestoreCapability(target)
		if !capability.Available {
			manual = true
			manualReason = capability.Reason
		} else if manifestErr != nil {
			manual = true
			manualReason = "备份集缺少有效 manifest，无法安全执行 Windows 自动恢复"
		} else if sourceErr := postgresbackuputil.ValidateAutomaticRestoreSource(setRoot, target); sourceErr != nil {
			manual = true
			manualReason = sourceErr.Error()
		}
	} else {
		manual = set.ManualRestore || postgresbackuputil.IsRemoteTarget(target)
		if manifestErr == nil {
			manual = manual || manifest.Recovery.Manual
		}
	}
	if manual {
		if err := postgresbackuputil.EnsureRestoreInstructions(setRoot, setID, pointInTime); err != nil {
			return nil, nil, fmt.Errorf("生成 PostgreSQL 手工恢复命令失败: %w", err)
		}
		return nil, &PostgresManualRestoreError{
			Source: source, Current: current,
			Reason:           manualReason,
			BundlePath:       "/api/postgres/backup/bundle?setId=" + setID,
			InstructionsPath: "/api/postgres/backup/download?setId=" + setID + "&path=restore-instructions.sh",
		}, nil
	}
	return nil, nil, nil
}

func RestorePostgresBackup(setID, pointInTime, confirmPassword string, targetMismatchConfirmed bool) (mismatchResult *PostgresBackupTargetMismatch, manualResult *PostgresManualRestoreError, retErr error) {
	if mismatch, manual, err := ValidatePostgresRestore(setID, pointInTime, confirmPassword, targetMismatchConfirmed); err != nil || manual != nil {
		return mismatch, manual, err
	}
	set, err := postgresbackup.SelectSet(setID)
	if err != nil {
		return nil, nil, err
	}
	state := mysqlbackuputil.State()
	if !state.TryBegin("postgres-restore") {
		kind, startedAt, message := state.BusyDetails()
		logutil.Warn("拒绝 PostgreSQL 恢复：已有任务正在运行（类型=%s，开始时间=%s，阶段=%s）", kind, startedAt.Format(time.RFC3339), message)
		return nil, nil, errBackupJobBusy
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			retErr = fmt.Errorf("%v", recovered)
			state.Finish(retErr)
		}
	}()
	set.Status = postgresbackup.SetStatusRestoring
	if err = postgresbackup.UpdateSet(*set); err != nil {
		state.Finish(err)
		return nil, nil, err
	}
	runs, err := postgresbackup.SelectRuns(setID)
	if err != nil {
		state.Finish(err)
		return nil, nil, err
	}
	chainRuns, chainErr := postgresRestoreChain(runs, pointInTime)
	var chain []string
	if chainErr == nil {
		for _, run := range chainRuns {
			chain = append(chain, run.Path)
		}
	}
	if chainErr != nil {
		err = chainErr
	} else if len(chain) == 0 {
		err = errors.New("备份集没有完整成功链")
	} else {
		mapped := make([]dbutil.PostgresTablespace, 0)
		for _, chainRun := range chainRuns {
			tablespaces, tableErr := postgresbackup.SelectTablespaces(chainRun.RunID)
			if tableErr != nil {
				err = tableErr
				break
			}
			for _, table := range tablespaces {
				mapped = append(mapped, dbutil.PostgresTablespace{OID: table.OID, Name: table.Name, Location: table.OriginalPath, BackupPath: table.BackupPath})
			}
		}
		if err == nil {
			err = postgresbackuputil.RestoreBackup(postgresTarget(), absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), setID, chain, mapped, pointInTime, configutil.GetPostgresBackupConfig().StopServiceOnRestore, func(line string) { state.SetMessage(line) })
		}
	}
	if err != nil {
		set.Status = postgresbackup.SetStatusRestoring
		set.ErrorMsg = err.Error()
		if saveErr := postgresbackup.UpdateSet(*set); saveErr != nil {
			err = errors.Join(err, saveErr)
		}
		state.Finish(err)
		return nil, nil, err
	}
	set.Status = postgresbackup.SetStatusCompleted
	statement, saveErr := backupjobs.UpdateStatement("PostgresBackupSet", *set, "SetID")
	if saveErr != nil {
		return nil, nil, saveErr
	}
	saveErr = backupjobs.Commit([]backupjobs.Statement{statement})
	state.Finish(saveErr)
	return nil, nil, saveErr
}

func postgresRestoreChain(runs []postgresbackup.Run, pointInTime string) ([]postgresbackup.Run, error) {
	success := make(map[string]postgresbackup.Run, len(runs))
	var latest postgresbackup.Run
	var latestFinished time.Time
	found := false
	var target time.Time
	if pointInTime != "" {
		parsed, err := time.Parse(time.RFC3339Nano, pointInTime)
		if err != nil {
			return nil, fmt.Errorf("PITR 时间必须是 RFC3339: %w", err)
		}
		target = parsed
	}
	for _, run := range runs {
		if run.Status != postgresbackup.RunStatusSuccess {
			continue
		}
		success[run.RunID] = run
		if pointInTime == "" {
			latest = run
			found = true
			continue
		}
		finished, err := time.Parse(time.RFC3339Nano, run.FinishedAt)
		if err != nil {
			return nil, fmt.Errorf("无法解析 PostgreSQL 备份完成时间 %q（运行 %s）: %w", run.FinishedAt, run.RunID, err)
		}
		if finished.After(target) {
			continue
		}
		if !found || !finished.Before(latestFinished) {
			latest = run
			latestFinished = finished
			found = true
		}
	}
	if !found {
		if pointInTime != "" {
			return nil, errors.New("指定 PITR 时间早于所有可用 PostgreSQL 备份完成时间")
		}
		return nil, errors.New("备份集没有完整成功链")
	}
	var reverse []postgresbackup.Run
	for {
		reverse = append(reverse, latest)
		if latest.Type == postgresbackup.RunTypeFull {
			break
		}
		base, ok := success[latest.BaseRunID]
		if !ok {
			return nil, fmt.Errorf("备份运行 %s 缺少前置运行 %s", latest.RunID, latest.BaseRunID)
		}
		latest = base
	}
	chain := make([]postgresbackup.Run, len(reverse))
	for i := range reverse {
		chain[len(reverse)-1-i] = reverse[i]
	}
	return chain, nil
}

func DeletePostgresBackupSet(setID string) error {
	set, err := postgresbackup.SelectSet(setID)
	if err != nil || set == nil {
		return errors.New("备份集不存在")
	}
	if set.Status == postgresbackup.SetStatusRestoring {
		return errors.New("备份集正在恢复中，无法删除")
	}
	backupRoot := filepath.Join(absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), "sets")
	if !postgresbackuputil.IsWithin(backupRoot, set.BackupDir) {
		return errors.New("备份集路径不在 PostgreSQL 备份目录内")
	}
	if set.ReplicationSlot != "" {
		slotTarget := postgresTarget()
		if set.SourceHost != "" {
			slotTarget.Host = set.SourceHost
		}
		if set.SourcePort != "" {
			slotTarget.Port = set.SourcePort
		}
		if set.SourceUser != "" {
			slotTarget.User = set.SourceUser
		}
		if set.SourceTLSMode != "" {
			slotTarget.TLSMode = set.SourceTLSMode
		}
		if err := postgresbackuputil.DropReplicationSlot(slotTarget, absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), set.SetID, set.ReplicationSlot, nil); err != nil {
			logutil.Warn("释放 PostgreSQL replication slot %s 失败，保留本地备份文件: %v", set.ReplicationSlot, err)
			return fmt.Errorf("释放 PostgreSQL replication slot %s 失败，本地备份文件已保留: %w", set.ReplicationSlot, err)
		}
	}
	if set.BackupDir != "" {
		if err := os.RemoveAll(set.BackupDir); err != nil {
			return err
		}
	}
	postgresbackup.DeleteSet(setID)
	return nil
}

func ListPostgresBackupSets(setPageIndex, setPageSize, runPageIndex, runPageSize int) ([]postgresbackup.Set, map[string][]postgresbackup.Run, int, int, error) {
	setPageIndex = normalizeBackupPageIndex(setPageIndex)
	setPageSize = normalizeBackupPageSize(setPageSize)
	runPageIndex = normalizeBackupPageIndex(runPageIndex)
	runPageSize = normalizeBackupPageSize(runPageSize)
	setTotal, err := postgresbackup.CountSets()
	if err != nil {
		return nil, nil, 0, 0, err
	}
	sets, err := postgresbackup.SelectSetsPage(setPageIndex, setPageSize)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	runTotal, err := postgresbackup.CountRuns()
	if err != nil {
		return nil, nil, 0, 0, err
	}
	runRows, err := postgresbackup.SelectRunsPage(runPageIndex, runPageSize)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	runs := make(map[string][]postgresbackup.Run, len(runRows))
	for _, run := range runRows {
		runs[run.SetID] = append(runs[run.SetID], run)
	}
	return sets, runs, setTotal, runTotal, nil
}

func enforcePostgresRetention(cfg configutil.PostgresBackupConfig) error {
	sets, err := postgresbackup.SelectSetsOrdered("1=1", "StartedAt desc")
	if err != nil {
		return err
	}
	kept := 0
	for _, set := range sets {
		if set.Status == postgresbackup.SetStatusActive {
			continue
		}
		kept++
		if kept > cfg.RetainFullSets {
			if err := DeletePostgresBackupSet(set.SetID); err != nil {
				return err
			}
		}
	}
	return nil
}

func prunePostgresWAL(target dbutil.Target, cfg configutil.PostgresBackupConfig) {
	if postgresbackuputil.PlatformName() != "linux" || postgresbackuputil.IsRemoteTarget(target) {
		return
	}
	sets, err := postgresbackup.SelectSetsOrdered("1=1", "StartedAt asc")
	if err != nil {
		logutil.Warn("读取 PostgreSQL 备份集以清理 WAL 失败，保留全部 WAL: %v", err)
		return
	}
	if len(sets) == 0 {
		return
	}
	runs, err := postgresbackup.SelectRuns(sets[0].SetID)
	if err != nil {
		logutil.Warn("读取最早 PostgreSQL 备份链以清理 WAL 失败，保留全部 WAL: %v", err)
		return
	}
	for _, run := range runs {
		if run.Type != postgresbackup.RunTypeFull || run.Status != postgresbackup.RunStatusSuccess {
			continue
		}
		cutoff, err := postgresbackuputil.WALCutoffFromBackupLabel(filepath.Join(run.Path, "backup_label"))
		if err != nil {
			logutil.Warn("无法读取最早 PostgreSQL 备份链的 WAL 边界，保留全部 WAL: %v", err)
			return
		}
		if err := postgresbackuputil.PruneWALBefore(postgresbackuputil.WALDir(absoluteBackupDir(cfg.BackupDir)), cutoff); err != nil {
			logutil.Warn("清理 PostgreSQL 过期 WAL 失败，保留其余 WAL: %v", err)
		}
		return
	}
	logutil.Warn("最早 PostgreSQL 备份链没有成功的全量备份，保留全部 WAL")
}

func ShouldRunPostgresFull(now time.Time, cfg configutil.PostgresBackupConfig, lastFull time.Time) bool {
	if !cfg.Enabled {
		return false
	}
	if lastFull.IsZero() {
		return true
	}
	if now.Hour() != cfg.FullAtHour {
		return false
	}
	return now.Sub(lastFull) >= time.Duration(cfg.FullIntervalDays)*24*time.Hour
}

func ShouldRunPostgresIncremental(now time.Time, cfg configutil.PostgresBackupConfig, lastInc time.Time) bool {
	if !cfg.Enabled {
		return false
	}
	last := lastInc
	if last.IsZero() {
		run, _ := postgresbackup.LastSuccessfulRunByType(postgresbackup.RunTypeFull)
		if run == nil {
			return false
		}
		last, _ = time.Parse(time.RFC3339, run.FinishedAt)
	}
	return !last.IsZero() && now.Sub(last) >= time.Duration(cfg.IncrementalIntervalMinutes)*time.Minute
}

func ResolvePostgresBackupDownloadPath(setID, relPath string) (string, error) {
	set, err := postgresbackup.SelectSet(setID)
	if err != nil || set == nil {
		return "", errors.New("备份集不存在")
	}
	root := set.BackupDir
	relPath = strings.TrimPrefix(relPath, "/")
	abs := filepath.Join(root, relPath)
	if !postgresbackuputil.IsWithin(root, abs) {
		return "", errors.New("非法路径")
	}
	if _, err := os.Stat(abs); err != nil {
		return "", errors.New("文件不存在")
	}
	return abs, nil
}

// StreamPostgresBackupBundle creates the download stream on demand. It keeps
// only the original full/incremental/WAL files on disk and never creates a
// second multi-gigabyte archive beside the backup set.
func StreamPostgresBackupBundle(w io.Writer, setID string) error {
	set, err := postgresbackup.SelectSet(setID)
	if err != nil || set == nil {
		return errors.New("备份集不存在")
	}
	root := set.BackupDir
	backupRoot := filepath.Dir(filepath.Dir(root))
	if !postgresbackuputil.IsWithin(filepath.Join(absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), "sets"), root) {
		return errors.New("备份集路径不安全")
	}
	if err := postgresbackuputil.EnsureRestoreInstructions(root, setID, ""); err != nil {
		return err
	}
	gzipStream := gzip.NewWriter(w)
	archiveWriter := tar.NewWriter(gzipStream)
	defer func() {
		_ = archiveWriter.Close()
		_ = gzipStream.Close()
	}()
	addTree := func(source, prefix string) error {
		return filepath.Walk(source, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.IsDir() && filepath.Base(path) == ".restore" {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(filepath.Join(prefix, rel))
			header, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			header.Name = name
			if err := archiveWriter.WriteHeader(header); err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				file, err := os.Open(path)
				if err != nil {
					return err
				}
				_, copyErr := io.Copy(archiveWriter, file)
				closeErr := file.Close()
				if copyErr != nil {
					return copyErr
				}
				return closeErr
			}
			return nil
		})
	}
	if err := addTree(root, setID); err != nil {
		return err
	}
	manifest, manifestErr := postgresbackuputil.ReadBackupManifest(root)
	wal := filepath.Join(backupRoot, "wal")
	if manifestErr == nil && (postgresbackuputil.IsRemoteSource(manifest.Source) || manifest.Platform == "windows" || manifest.Recovery.Manual) {
		wal = filepath.Join(root, "wal")
	}
	if info, statErr := os.Stat(wal); statErr == nil && info.IsDir() {
		prefix := "wal"
		if manifestErr == nil && (postgresbackuputil.IsRemoteSource(manifest.Source) || manifest.Platform == "windows" || manifest.Recovery.Manual) {
			prefix = filepath.Join(setID, "wal")
		}
		if err := addTree(wal, prefix); err != nil {
			return err
		}
	}
	return nil
}

func absoluteBackupDir(dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	abs, _ := filepath.Abs(dir)
	return abs
}

func mustPostgresSets(where string) []postgresbackup.Set {
	sets, _ := postgresbackup.SelectSetsOrdered(where, "StartedAt desc")
	return sets
}
