package appservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/db/postgresbackup"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/mysqlbackuputil"
	"jarmaster-go/util/postgresbackuputil"
)

type PostgresBackupConfigRequest struct {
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
	Platform                   string
	BackupDir                  string
	Busy                       bool
	CurrentJob                 string
	JobMessage                 string
	LastError                  string
	LastFullAt                 string
	LastIncrementalAt          string
	DirSizeBytes               int64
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
		Enabled:                    req.Enabled,
		BackupDir:                  req.BackupDir,
		FullIntervalDays:           req.FullIntervalDays,
		FullAtHour:                 req.FullAtHour,
		IncrementalIntervalMinutes: req.IncrementalIntervalMinutes,
		RetainFullSets:             req.RetainFullSets,
		StopServiceOnRestore:       req.StopServiceOnRestore,
	}.WithDefaultsFor("run/backups/postgres")
	if err := cfg.Validate(); err != nil {
		return err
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
	return configutil.UpdatePostgresBackupConfig(cfg)
}

func GetPostgresBackupStatus() (PostgresBackupStatus, error) {
	cfg := configutil.GetPostgresBackupConfig()
	state := mysqlbackuputil.State()
	busy, job, message, _ := state.Snapshot()
	lastErr := state.LastErrorFor("postgres-")
	status := PostgresBackupStatus{
		Enabled:                    cfg.Enabled,
		Platform:                   postgresbackuputil.PlatformName(),
		BackupDir:                  cfg.BackupDir,
		Busy:                       busy,
		CurrentJob:                 job,
		JobMessage:                 message,
		LastError:                  lastErr,
		DirSizeBytes:               backupDirSize(cfg.BackupDir),
		FullIntervalDays:           cfg.FullIntervalDays,
		FullAtHour:                 cfg.FullAtHour,
		IncrementalIntervalMinutes: cfg.IncrementalIntervalMinutes,
		RetainFullSets:             cfg.RetainFullSets,
		StopServiceOnRestore:       cfg.StopServiceOnRestore,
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

func RunPostgresBackup(runType string, manual bool) error {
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
		return errors.New("已有备份或恢复任务正在运行")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			state.Finish(fmt.Errorf("%v", recovered))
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
	for _, set := range mustPostgresSets("Status='" + postgresbackup.SetStatusActive + "'") {
		set.Status = postgresbackup.SetStatusCompleted
		postgresbackup.UpdateSet(set)
	}
	backupDir := absoluteBackupDir(cfg.BackupDir)
	setID := postgresbackuputil.NewSetID()
	setRoot := postgresbackuputil.SetRoot(backupDir, setID)
	if err := os.MkdirAll(setRoot, 0750); err != nil {
		return err
	}
	set := &postgresbackup.Set{SetID: setID, StartedAt: time.Now().Format(time.RFC3339), Status: postgresbackup.SetStatusActive, BackupDir: setRoot}
	postgresbackup.InsertSet(set)
	run := &postgresbackup.Run{SetID: set.SetID, Type: postgresbackup.RunTypeFull, Status: postgresbackup.RunStatusRunning, StartedAt: time.Now().Format(time.RFC3339)}
	postgresbackup.InsertRun(run)
	tablespaces, err := dbutil.PostgreSQLTablespaces(target)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	mappings, err := postgresTablespaceMappings(setRoot, run.RunID, tablespaces)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	result, err := postgresbackuputil.RunFullBackup(target, backupDir, set.SetID, mappings, logFn)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	storePostgresRun(run, result)
	for _, ts := range tablespaces {
		postgresbackup.InsertTablespace(&postgresbackup.Tablespace{RunID: run.RunID, OID: ts.OID, Name: ts.Name, OriginalPath: ts.Location, BackupPath: postgresbackuputil.TablespaceDir(setRoot, ts.OID, run.RunID)})
	}
	set.FullCompletedAt = run.FinishedAt
	set.LastLSN = result.BackupEndLSN
	set.SystemIdentifier = result.SystemIdentifier
	set.WALHealthy = true
	postgresbackup.UpdateSet(*set)
	return enforcePostgresRetention(cfg)
}

func runPostgresIncremental(target dbutil.Target, cfg configutil.PostgresBackupConfig, logFn func(string)) error {
	set, err := postgresbackup.SelectActiveSet()
	if err != nil || set == nil {
		return errors.New("没有可用的全量备份链，请先执行全量备份")
	}
	baseRun, err := postgresbackup.LastSuccessfulRunAny(set.SetID)
	if err != nil || baseRun == nil || baseRun.ManifestPath == "" {
		return errors.New("未找到成功的前置 manifest，备份链已断裂")
	}
	run := &postgresbackup.Run{SetID: set.SetID, Type: postgresbackup.RunTypeIncremental, Status: postgresbackup.RunStatusRunning, StartedAt: time.Now().Format(time.RFC3339), BaseRunID: baseRun.RunID}
	postgresbackup.InsertRun(run)
	tablespaces, err := dbutil.PostgreSQLTablespaces(target)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	mappings, err := postgresTablespaceMappings(set.BackupDir, run.RunID, tablespaces)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	result, err := postgresbackuputil.RunIncrementalBackup(target, absoluteBackupDir(cfg.BackupDir), set.SetID, run.RunID, baseRun.ManifestPath, mappings, logFn)
	if err != nil {
		return finishPostgresRun(run, set, err)
	}
	storePostgresRun(run, result)
	for _, ts := range tablespaces {
		postgresbackup.InsertTablespace(&postgresbackup.Tablespace{RunID: run.RunID, OID: ts.OID, Name: ts.Name, OriginalPath: ts.Location, BackupPath: postgresbackuputil.TablespaceDir(set.BackupDir, ts.OID, run.RunID)})
	}
	set.LastLSN = result.BackupEndLSN
	set.SystemIdentifier = result.SystemIdentifier
	set.WALHealthy = true
	postgresbackup.UpdateSet(*set)
	return nil
}

func finishPostgresRun(run *postgresbackup.Run, set *postgresbackup.Set, err error) error {
	run.Status = postgresbackup.RunStatusFailed
	run.ErrorMsg = err.Error()
	run.FinishedAt = time.Now().Format(time.RFC3339)
	postgresbackup.UpdateRun(*run)
	set.Status = postgresbackup.SetStatusFailed
	set.ErrorMsg = err.Error()
	postgresbackup.UpdateSet(*set)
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
	postgresbackup.UpdateRun(*run)
}

func postgresTablespaceMappings(setRoot, runID string, spaces []dbutil.PostgresTablespace) ([]string, error) {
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
		if postgresbackuputil.IsWithin(backupBase, original) || postgresbackuputil.IsWithin(chrootdb.Postgres.DataPath(), original) {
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

func RestorePostgresBackup(setID, pointInTime, confirmPassword string) error {
	if !verifyAdminPassword(confirmPassword) {
		return errors.New("管理员密码不正确")
	}
	set, err := postgresbackup.SelectSet(setID)
	if err != nil || set == nil {
		return errors.New("备份集不存在")
	}
	state := mysqlbackuputil.State()
	if !state.TryBegin("postgres-restore") {
		return errors.New("已有备份或恢复任务正在运行")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			state.Finish(fmt.Errorf("%v", recovered))
		}
	}()
	set.Status = postgresbackup.SetStatusRestoring
	postgresbackup.UpdateSet(*set)
	runs, err := postgresbackup.SelectRuns(setID)
	if err != nil {
		state.Finish(err)
		return err
	}
	chainRuns, chainErr := postgresRestoreChain(runs)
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
		set.Status = postgresbackup.SetStatusFailed
		set.ErrorMsg = err.Error()
		postgresbackup.UpdateSet(*set)
		state.Finish(err)
		return err
	}
	set.Status = postgresbackup.SetStatusCompleted
	postgresbackup.UpdateSet(*set)
	state.Finish(nil)
	return nil
}

func postgresRestoreChain(runs []postgresbackup.Run) ([]postgresbackup.Run, error) {
	success := make(map[string]postgresbackup.Run, len(runs))
	var latest postgresbackup.Run
	found := false
	for _, run := range runs {
		if run.Status != postgresbackup.RunStatusSuccess {
			continue
		}
		success[run.RunID] = run
		latest = run
		found = true
	}
	if !found {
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
	if set.Status == postgresbackup.SetStatusActive || set.Status == postgresbackup.SetStatusRestoring {
		return errors.New("当前备份集正在使用，无法删除")
	}
	backupRoot := filepath.Join(absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), "sets")
	if !postgresbackuputil.IsWithin(backupRoot, set.BackupDir) {
		return errors.New("备份集路径不在 PostgreSQL 备份目录内")
	}
	if set.BackupDir != "" {
		if err := os.RemoveAll(set.BackupDir); err != nil {
			return err
		}
	}
	postgresbackup.DeleteSet(setID)
	return nil
}

func ListPostgresBackupSets() ([]postgresbackup.Set, map[string][]postgresbackup.Run, error) {
	sets, err := postgresbackup.SelectSetsOrdered("1=1", "StartedAt desc")
	if err != nil {
		return nil, nil, err
	}
	runs := make(map[string][]postgresbackup.Run, len(sets))
	for _, set := range sets {
		runs[set.SetID], err = postgresbackup.SelectRuns(set.SetID)
		if err != nil {
			return nil, nil, err
		}
	}
	return sets, runs, nil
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

func ShouldRunPostgresFull(now time.Time, cfg configutil.PostgresBackupConfig, lastFull time.Time) bool {
	if !cfg.Enabled || now.Hour() != cfg.FullAtHour {
		return false
	}
	return lastFull.IsZero() || now.Sub(lastFull) >= time.Duration(cfg.FullIntervalDays)*24*time.Hour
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

func absoluteBackupDir(dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	abs, _ := filepath.Abs(dir)
	return abs
}

func backupDirSize(dir string) int64 {
	size, _ := mysqlbackuputil.DirSize(dir)
	return size
}

func mustPostgresSets(where string) []postgresbackup.Set {
	sets, _ := postgresbackup.SelectSetsOrdered(where, "StartedAt desc")
	return sets
}
