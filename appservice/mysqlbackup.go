package appservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/db/mysqlbackup"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/mysqlbackuputil"
	"jarmaster-go/util/postgresbackuputil"
)

type MySQLBackupConfigRequest struct {
	Enabled                    bool
	Mode                       string
	BackupDir                  string
	FullIntervalDays           int
	FullAtHour                 int
	IncrementalIntervalMinutes int
	RetainFullSets             int
	Compress                   bool
	LinuxThrottleMBps          int
	StopServiceOnRestore       bool
}

type MySQLBackupStatus struct {
	Enabled                bool
	Mode                   string
	EffectiveMode          string
	Platform               string
	BackupDir              string
	Busy                   bool
	CurrentJob             string
	JobMessage             string
	LastError              string
	LastFullAt             string
	LastIncrementalAt      string
	DirSizeBytes           int64
	DirSizeReady           bool
	DirSizeRefreshing      bool
	DirSizeUpdatedAt       string
	BinlogHealthy          bool
	BinlogAutoPurge        bool
	BinlogRetentionSeconds int64
	BinlogHealthMessage    string
	LinuxThrottleMBps      int
}

const minMySQLBinlogRetentionSeconds int64 = 7 * 24 * 60 * 60

var errBackupJobBusy = errors.New("已有备份或恢复任务正在运行")

func mysqlTarget() dbutil.Target {
	return DatabaseTarget(chrootdb.MySQL)
}

func SaveMySQLBackupConfig(req MySQLBackupConfigRequest) error {
	cfg := configutil.MySQLBackupConfig{
		Enabled:                    req.Enabled,
		Mode:                       req.Mode,
		BackupDir:                  req.BackupDir,
		FullIntervalDays:           req.FullIntervalDays,
		FullAtHour:                 req.FullAtHour,
		IncrementalIntervalMinutes: req.IncrementalIntervalMinutes,
		RetainFullSets:             req.RetainFullSets,
		Compress:                   req.Compress,
		LinuxThrottleMBps:          req.LinuxThrottleMBps,
		StopServiceOnRestore:       req.StopServiceOnRestore,
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	mode, err := mysqlbackuputil.ResolveMode(mysqlbackuputil.PlatformName(), mysqlTarget(), cfg.Mode)
	if err != nil {
		return err
	}
	if mysqlbackuputil.PlatformName() == "windows" && strings.TrimSpace(cfg.Mode) == "physical" {
		return errors.New("Windows 仅支持 logical 备份模式")
	}
	if cfg.Enabled && mode == mysqlbackuputil.ModeLogical {
		if err := mysqlbackuputil.RunBinlogHealthCheck(mysqlTarget(), minMySQLBinlogRetentionSeconds); err != nil {
			return fmt.Errorf("无法启用 MySQL logical 备份: %w", err)
		}
	}
	if err := configutil.UpdateMySQLBackupConfig(cfg); err != nil {
		return err
	}
	if cfg.Enabled {
		if err := fileutil.InitFolderPath(absoluteBackupDir(cfg.WithDefaults().BackupDir)); err != nil {
			return err
		}
	}
	requestBackupDirSizeRefresh(absoluteBackupDir(cfg.WithDefaults().BackupDir))
	return nil
}

func GetMySQLBackupStatus() (MySQLBackupStatus, error) {
	backupCfg := configutil.GetMySQLBackupConfig()
	busy, kind, msg, lastErr := DatabaseWorkerState("mysql")
	dirSize := getBackupDirSizeStatus(absoluteBackupDir(backupCfg.BackupDir))
	lastFullAt, lastIncAt := lastSuccessfulFinishedAtStrings()
	status := MySQLBackupStatus{
		Enabled:           backupCfg.Enabled,
		Mode:              backupCfg.WithDefaults().Mode,
		EffectiveMode:     "",
		Platform:          mysqlbackuputil.PlatformName(),
		BackupDir:         backupCfg.BackupDir,
		Busy:              busy,
		CurrentJob:        kind,
		JobMessage:        msg,
		LastError:         lastErr,
		LastFullAt:        lastFullAt,
		LastIncrementalAt: lastIncAt,
		DirSizeBytes:      dirSize.SizeBytes,
		DirSizeReady:      dirSize.Ready,
		DirSizeRefreshing: dirSize.Refreshing,
		DirSizeUpdatedAt:  dirSize.UpdatedAt,
		LinuxThrottleMBps: backupCfg.LinuxThrottleMBps,
	}
	if mode, err := mysqlbackuputil.ResolveMode(status.Platform, mysqlTarget(), backupCfg.Mode); err == nil {
		status.EffectiveMode = string(mode)
	}
	if status.EffectiveMode == string(mysqlbackuputil.ModeLogical) {
		health, err := dbutil.MySQLBinlogHealth(mysqlTarget())
		if err != nil {
			status.BinlogHealthMessage = "无法读取 MySQL binlog 保留策略: " + err.Error()
		} else {
			status.BinlogAutoPurge = health.AutoPurge
			status.BinlogRetentionSeconds = health.RetentionSeconds
			if !health.Enabled {
				status.BinlogHealthMessage = "MySQL 未开启 binary log"
			} else if health.AutoPurge && health.RetentionSeconds < minMySQLBinlogRetentionSeconds {
				status.BinlogHealthMessage = "MySQL binlog 自动保留期不足 7 天，logical 备份不可恢复"
			} else {
				status.BinlogHealthy = true
			}
		}
	}
	return status, nil
}

func lastSuccessfulFinishedAtStrings() (fullAt, incrementalAt string) {
	if run, err := mysqlbackup.LastSuccessfulRunByType(mysqlbackup.RunTypeFull); err == nil && run != nil {
		fullAt = strings.TrimSpace(run.FinishedAt)
	}
	if run, err := mysqlbackup.LastSuccessfulRunByType(mysqlbackup.RunTypeIncremental); err == nil && run != nil {
		incrementalAt = strings.TrimSpace(run.FinishedAt)
	}
	return fullAt, incrementalAt
}

func lastSuccessfulBackupTime(runType string) time.Time {
	run, err := mysqlbackup.LastSuccessfulRunByType(runType)
	if err != nil || run == nil {
		return time.Time{}
	}
	finishedAt := strings.TrimSpace(run.FinishedAt)
	if finishedAt == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, finishedAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

func RunMySQLBackup(runType string, manual bool) (retErr error) {
	backupCfg := configutil.GetMySQLBackupConfig()
	if !backupCfg.Enabled && !manual {
		return nil
	}
	if !backupCfg.Enabled && manual {
		return errors.New("MySQL 备份未启用")
	}
	target := mysqlTarget()
	mode, err := mysqlbackuputil.ResolveMode(mysqlbackuputil.PlatformName(), target, backupCfg.Mode)
	if err != nil {
		return err
	}
	if mode == mysqlbackuputil.ModePhysical && !mysqlbackuputil.IsLocalTarget(target) {
		return errors.New("physical 备份只支持本机 MySQL，请切换到 logical 模式")
	}
	if !dbutil.Available(target) {
		return errors.New("MySQL 不可用，无法执行备份")
	}
	state := mysqlbackuputil.State()
	if !state.TryBegin("mysql-" + runType) {
		return errBackupJobBusy
	}
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("%v", r)
			state.Finish(retErr)
		}
	}()

	logFn := func(line string) { state.SetMessage(line) }
	var runErr error
	switch runType {
	case mysqlbackup.RunTypeFull:
		runErr = runFullBackup(target, backupCfg, logFn)
	case mysqlbackup.RunTypeIncremental:
		runErr = runIncrementalBackup(target, backupCfg, logFn)
	default:
		runErr = fmt.Errorf("未知备份类型: %s", runType)
	}
	state.Finish(runErr)
	return runErr
}

func runFullBackup(target dbutil.Target, backupCfg configutil.MySQLBackupConfig, logFn func(string)) error {
	setID := mysqlbackuputil.NewSetID()
	setRoot := mysqlbackuputil.SetRoot(absoluteBackupDir(backupCfg.WithDefaults().BackupDir), setID)
	if err := fileutil.InitFolderPath(setRoot); err != nil {
		return err
	}
	set := &mysqlbackup.Set{
		SetID:      setID,
		StartedAt:  time.Now().Format(time.RFC3339),
		Status:     mysqlbackup.SetStatusCreating,
		Platform:   mysqlbackuputil.PlatformName(),
		BackupDir:  setRoot,
		Compressed: mysqlbackuputil.PlatformName() == "linux" && backupCfg.Compress,
	}
	if err := mysqlbackup.InsertSet(set); err != nil {
		return err
	}

	run := &mysqlbackup.Run{
		SetID:     set.SetID,
		Type:      mysqlbackup.RunTypeFull,
		Status:    mysqlbackup.RunStatusRunning,
		StartedAt: time.Now().Format(time.RFC3339),
	}
	if err := mysqlbackup.InsertRun(run); err != nil {
		return err
	}

	result, err := mysqlbackuputil.RunFullBackup(target, setRoot, backupCfg.Compress, backupCfg.LinuxThrottleMBps, logFn)
	if err != nil {
		run.Status = mysqlbackup.RunStatusFailed
		run.ErrorMsg = err.Error()
		run.FinishedAt = time.Now().Format(time.RFC3339)
		if saveErr := mysqlbackup.UpdateRun(*run); saveErr != nil {
			return errors.Join(err, saveErr)
		}
		set.Status = mysqlbackup.SetStatusFailed
		if err := mysqlbackup.UpdateSet(*set); err != nil {
			return err
		}
		return err
	}
	run.Status = mysqlbackup.RunStatusSuccess
	run.FinishedAt = time.Now().Format(time.RFC3339)
	run.Path = result.Path
	run.SizeBytes = result.SizeBytes
	run.ToLSN = result.ToLSN
	run.BinlogFile = result.BinlogFile
	run.BinlogPosition = result.BinlogPosition
	run.BinlogStartFile = result.BinlogStartFile
	run.BinlogStartPosition = result.BinlogStartPosition
	run.BinlogEndFile = result.BinlogEndFile
	run.BinlogEndPosition = result.BinlogEndPosition
	run.ManifestPath = result.ManifestPath
	run.Checksum = result.Checksum
	set.FullCompletedAt = run.FinishedAt
	set.LastLSN = result.ToLSN
	set.BinlogFile = result.BinlogFile
	set.BinlogPosition = result.BinlogPosition
	if err := mysqlbackup.Complete(set, run); err != nil {
		return err
	}
	return enforceRetention(backupCfg)
}

func runIncrementalBackup(target dbutil.Target, backupCfg configutil.MySQLBackupConfig, logFn func(string)) error {
	set, err := mysqlbackup.SelectActiveSet()
	if err != nil || set == nil {
		return errors.New("没有可用的全量备份链，请先执行全量备份")
	}
	setRoot := absoluteBackupDir(set.BackupDir)
	if set.BackupDir == "" {
		setRoot = mysqlbackuputil.SetRoot(absoluteBackupDir(backupCfg.WithDefaults().BackupDir), set.SetID)
	}
	mode, err := mysqlbackuputil.ResolveMode(mysqlbackuputil.PlatformName(), target, backupCfg.Mode)
	if err != nil {
		return err
	}
	if err := validateBackupChainMode(setRoot, mode, target); err != nil {
		return err
	}
	baseRun, err := mysqlbackup.LastSuccessfulRunAny(set.SetID)
	if err != nil || baseRun == nil {
		return errors.New("未找到成功的基线备份")
	}
	baseDir := baseRun.Path
	if strings.TrimSpace(baseDir) != "" {
		baseDir = absoluteBackupDir(baseDir)
	}
	runID := commonutil.GetNewGuid()
	run := &mysqlbackup.Run{
		SetID:     set.SetID,
		Type:      mysqlbackup.RunTypeIncremental,
		Status:    mysqlbackup.RunStatusRunning,
		StartedAt: time.Now().Format(time.RFC3339),
	}
	if err := mysqlbackup.InsertRun(run); err != nil {
		return err
	}

	result, err := mysqlbackuputil.RunIncrementalBackup(target, setRoot, baseDir, runID, set.Compressed, backupCfg.LinuxThrottleMBps, logFn)
	if err != nil {
		run.Status = mysqlbackup.RunStatusFailed
		run.ErrorMsg = err.Error()
		run.FinishedAt = time.Now().Format(time.RFC3339)
		if saveErr := mysqlbackup.UpdateRun(*run); saveErr != nil {
			return errors.Join(err, saveErr)
		}
		return err
	}
	run.Status = mysqlbackup.RunStatusSuccess
	run.FinishedAt = time.Now().Format(time.RFC3339)
	run.Path = result.Path
	run.SizeBytes = result.SizeBytes
	run.ToLSN = result.ToLSN
	run.BinlogFile = result.BinlogFile
	run.BinlogPosition = result.BinlogPosition
	run.BinlogStartFile = result.BinlogStartFile
	run.BinlogStartPosition = result.BinlogStartPosition
	run.BinlogEndFile = result.BinlogEndFile
	run.BinlogEndPosition = result.BinlogEndPosition
	run.ManifestPath = result.ManifestPath
	run.Checksum = result.Checksum
	set.LastLSN = result.ToLSN
	set.BinlogFile = result.BinlogFile
	set.BinlogPosition = result.BinlogPosition
	return mysqlbackup.Complete(set, run)
}

func validateBackupChainMode(setRoot string, mode mysqlbackuputil.BackupMode, target dbutil.Target) error {
	manifest, err := mysqlbackuputil.ReadBackupManifest(setRoot)
	if err != nil {
		if os.IsNotExist(err) && mode == mysqlbackuputil.ModePhysical {
			return nil
		}
		if mode == mysqlbackuputil.ModeLogical {
			return errors.New("当前备份链不是 logical 格式，请先重新执行全量备份")
		}
		return errors.New("当前备份链格式无效，请先重新执行全量备份")
	}
	if mode != mysqlbackuputil.ModeLogical || manifest.Format != "logical" {
		return errors.New("当前备份链格式与备份模式不一致，请先重新执行全量备份")
	}
	if mysqlbackuputil.CheckBackupTarget(setRoot, target) != nil {
		return errors.New("当前 MySQL 目标与备份来源不一致，请先重新执行全量备份")
	}
	return nil
}

type BackupTarget struct {
	Host string `json:"host"`
	Port string `json:"port"`
	User string `json:"user"`
}

type BackupTargetMismatch struct {
	Source  BackupTarget
	Current BackupTarget
}

func ValidateMySQLRestore(setID, pointInTime, password string, confirmed bool) (*BackupTargetMismatch, error) {
	if !verifyAdminPassword(password) {
		return nil, errors.New("管理员密码不正确")
	}
	set, err := mysqlbackup.SelectSet(setID)
	if err != nil || set == nil {
		return nil, errors.New("备份集不存在")
	}
	target := mysqlTarget()
	root := absoluteBackupDir(set.BackupDir)
	if mysqlbackuputil.PlatformName() == "linux" {
		if _, e := mysqlbackuputil.ReadBackupManifest(root); e != nil && !mysqlbackuputil.IsLocalTarget(target) {
			return nil, errors.New("Linux PXB 备份集只能恢复到本机 MySQL")
		}
	}
	if m := mysqlbackuputil.CheckBackupTarget(root, target); m != nil && !confirmed {
		return &BackupTargetMismatch{Source: BackupTarget{Host: m.Source.Host, Port: m.Source.Port, User: m.Source.User}, Current: BackupTarget{Host: m.Current.Host, Port: m.Current.Port, User: m.Current.User}}, errors.New("备份来源与当前 MySQL 目标不一致，请确认后重试")
	}
	return nil, nil
}
func RestoreMySQLBackup(setID, pointInTime, confirmPassword string, targetMismatchConfirmed bool) (mismatchResult *BackupTargetMismatch, retErr error) {
	if mismatch, err := ValidateMySQLRestore(setID, pointInTime, confirmPassword, targetMismatchConfirmed); err != nil {
		return mismatch, err
	}
	set, err := mysqlbackup.SelectSet(setID)
	if err != nil {
		return nil, err
	}
	state := mysqlbackuputil.State()
	if !state.TryBegin("mysql-restore") {
		return nil, errBackupJobBusy
	}
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("%v", r)
		}
		state.Finish(retErr)
	}()
	set.Status = mysqlbackup.SetStatusRestoring
	if err = mysqlbackup.UpdateSet(*set); err != nil {
		return nil, err
	}
	cfg := configutil.GetMySQLBackupConfig()
	err = mysqlbackuputil.RestoreBackup(mysqlTarget(), absoluteBackupDir(set.BackupDir), pointInTime, cfg.StopServiceOnRestore, set.Compressed, state.SetMessage)
	if err != nil {
		return nil, err
	}
	set.Status = mysqlbackup.SetStatusCompleted
	statement, err := backupjobs.UpdateStatement("MySQLBackupSet", *set, "SetID")
	if err != nil {
		return nil, err
	}
	return nil, backupjobs.Commit([]backupjobs.Statement{statement})
}

func DeleteMySQLBackupSet(setID string) error {
	set, err := mysqlbackup.SelectSet(setID)
	if err != nil || set == nil {
		return errors.New("备份集不存在")
	}
	if set.Status == mysqlbackup.SetStatusRestoring {
		return errors.New("备份集正在恢复中，无法删除")
	}
	if set.BackupDir != "" {
		if !postgresbackuputil.IsWithin(absoluteBackupDir(configutil.GetMySQLBackupConfig().BackupDir), absoluteBackupDir(set.BackupDir)) {
			return errors.New("备份路径不在配置目录内")
		}
		if err := os.RemoveAll(absoluteBackupDir(set.BackupDir)); err != nil {
			return err
		}
	}
	mysqlbackup.DeleteSet(setID)
	return nil
}

type MySQLBackupSetView struct {
	mysqlbackup.Set
	Format      string
	SourceKnown bool
}

func ListMySQLBackupSets(setPageIndex, setPageSize, runPageIndex, runPageSize int) ([]MySQLBackupSetView, map[string][]mysqlbackup.Run, int, int, error) {
	setPageIndex = normalizeBackupPageIndex(setPageIndex)
	setPageSize = normalizeBackupPageSize(setPageSize)
	runPageIndex = normalizeBackupPageIndex(runPageIndex)
	runPageSize = normalizeBackupPageSize(runPageSize)
	setTotal, err := mysqlbackup.CountSets()
	if err != nil {
		return nil, nil, 0, 0, err
	}
	sets, err := mysqlbackup.SelectSetsPage(setPageIndex, setPageSize)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	runTotal, err := mysqlbackup.CountRuns()
	if err != nil {
		return nil, nil, 0, 0, err
	}
	runs, err := mysqlbackup.SelectRunsPage(runPageIndex, runPageSize)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	views := make([]MySQLBackupSetView, 0, len(sets))
	runsMap := make(map[string][]mysqlbackup.Run, len(runs))
	for _, set := range sets {
		format := "physical"
		sourceKnown := false
		setRoot := absoluteBackupDir(set.BackupDir)
		if set.BackupDir == "" {
			setRoot = mysqlbackuputil.SetRoot(absoluteBackupDir(configutil.GetMySQLBackupConfig().BackupDir), set.SetID)
		}
		if manifest, manifestErr := mysqlbackuputil.ReadBackupManifest(setRoot); manifestErr == nil {
			format = manifest.Format
			sourceKnown = strings.TrimSpace(manifest.Source.Host) != ""
		}
		views = append(views, MySQLBackupSetView{Set: set, Format: format, SourceKnown: sourceKnown})
	}
	for _, run := range runs {
		runsMap[run.SetID] = append(runsMap[run.SetID], run)
	}
	return views, runsMap, setTotal, runTotal, nil
}

func enforceRetention(backupCfg configutil.MySQLBackupConfig) error {
	sets, err := mysqlbackup.SelectSetsOrdered("1=1", "StartedAt desc")
	if err != nil {
		return err
	}
	if len(sets) <= backupCfg.RetainFullSets {
		return nil
	}
	for _, set := range sets[backupCfg.RetainFullSets:] {
		if set.Status == mysqlbackup.SetStatusActive {
			continue
		}
		if err := DeleteMySQLBackupSet(set.SetID); err != nil {
			return err
		}
	}
	return nil
}

func verifyAdminPassword(password string) bool {
	cfg := configutil.GetFullConfig()
	if cfg == nil {
		return false
	}
	return password == cfg.JarMaster.Password
}

func ShouldRunFullBackup(now time.Time, backupCfg configutil.MySQLBackupConfig, lastFull time.Time) bool {
	if !backupCfg.Enabled {
		return false
	}
	if lastFull.IsZero() {
		return true
	}
	if now.Hour() != backupCfg.FullAtHour {
		return false
	}
	days := now.Sub(lastFull).Hours() / 24
	return days >= float64(backupCfg.FullIntervalDays)
}

func ShouldRunIncrementalBackup(now time.Time, backupCfg configutil.MySQLBackupConfig, lastInc time.Time) bool {
	if !backupCfg.Enabled {
		return false
	}
	interval := time.Duration(backupCfg.IncrementalIntervalMinutes) * time.Minute
	if lastInc.IsZero() {
		lastFull := lastSuccessfulBackupTime(mysqlbackup.RunTypeFull)
		if lastFull.IsZero() {
			return false
		}
		return now.Sub(lastFull) >= interval
	}
	return now.Sub(lastInc) >= interval
}

// ResolveBackupDownloadPath returns an absolute file under a backup set for download.
func ResolveBackupDownloadPath(setID, relPath string) (string, error) {
	set, err := mysqlbackup.SelectSet(setID)
	if err != nil || set == nil {
		return "", errors.New("备份集不存在")
	}
	root := absoluteBackupDir(set.BackupDir)
	if set.BackupDir == "" {
		root = mysqlbackuputil.SetRoot(absoluteBackupDir(configutil.GetMySQLBackupConfig().BackupDir), set.SetID)
	}
	relPath = strings.TrimPrefix(relPath, "/")
	abs := filepath.Join(root, relPath)
	if !strings.HasPrefix(abs, filepath.Clean(root)+string(os.PathSeparator)) {
		return "", errors.New("非法路径")
	}
	if _, err := os.Stat(abs); err != nil {
		return "", errors.New("文件不存在")
	}
	return abs, nil
}
