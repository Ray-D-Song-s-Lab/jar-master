package appservice

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"jarmaster-go/db/mysqlbackup"
	"jarmaster-go/db/postgresbackup"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/filelock"
	"jarmaster-go/util/maintenance"
	"jarmaster-go/util/mysqlbackuputil"
	"jarmaster-go/util/postgresbackuputil"
	"jarmaster-go/util/privatefile"
	"jarmaster-go/util/taskexec"
)

var workerTaskExecutor = executeBackupTask

func RunBackupWorker(ctx context.Context, engine string) error {
	if !backupjobs.ValidEngine(engine) {
		return errors.New("invalid backup engine")
	}
	release, lifetimeErr := maintenance.Job()
	if lifetimeErr != nil {
		return lifetimeErr
	}
	defer release()
	if err := privatefile.Dir("run/backup-worker"); err != nil {
		return err
	}
	lock, err := filelock.Try(filepath.Join("run/backup-worker", engine+".lock"))
	if err != nil {
		return fmt.Errorf("backup worker already running: %w", err)
	}
	defer lock.Close()
	taskexec.Context = ctx
	if err = recoverBackupResources(engine); err != nil {
		return err
	}
	if err = recoverBackupTasks(engine); err != nil {
		return err
	}
	done := make(chan struct{})
	heartbeatDone := make(chan struct{})
	beat := func() {
		if e := backupjobs.Heartbeat(backupjobs.Worker{Engine: engine, Version: "1"}); e != nil {
			log.Printf("backup heartbeat: %v", e)
		}
	}
	beat()
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				beat()
			}
		}
	}()
	defer func() {
		close(done)
		<-heartbeatDone
		_ = backupjobs.Heartbeat(backupjobs.Worker{Engine: engine, Error: "worker stopped"})
	}()
	retry := initialFullRetryState{}
	nextSchedule := time.Time{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		draining := backupjobs.Draining(engine)
		tasks, e := backupjobs.Tasks(engine, true)
		if e != nil {
			return e
		}
		if len(tasks) > 0 {
			t := tasks[0]
			if t.Status == "finalizing" {
				if e := backupjobs.Replay(t); e == nil {
					if e = backupjobs.Finish(&t, nil); e != nil {
						return e
					}
				}
			} else if t.Status == "queued" && !draining {
				if e := workerTaskExecutor(&t); e != nil {
					return e
				}
				if t.Action == "full" && t.Status == "failed" {
					hour := configutil.GetMySQLBackupConfig().FullAtHour
					if engine == "postgres" {
						hour = configutil.GetPostgresBackupConfig().FullAtHour
					}
					retry.failed(time.Now(), hour)
				}
			}
		} else if !draining && time.Now().After(nextSchedule) {
			if engine == "postgres" {
				if err := cleanupFailedPostgresSlots(); err != nil {
					log.Printf("replication slot cleanup pending: %v", err)
				}
			}
			if engine == "mysql" {
				runMySQLBackupSchedule(time.Now(), &retry)
			} else {
				runPostgresBackupSchedule(time.Now(), &retry)
			}
			nextSchedule = time.Now().Add(time.Minute)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
func queueScheduled(engine, action string) error {
	_, err := backupjobs.Submit(backupjobs.Request{Engine: engine, Action: action, RequestID: fmt.Sprintf("schedule-%s-%d", action, time.Now().Unix()/60)}, true)
	return err
}
func executeBackupTask(t *backupjobs.Task) (retErr error) {
	if t.Protocol != backupjobs.Protocol {
		return fmt.Errorf("incompatible backup task protocol %d", t.Protocol)
	}
	release, err := maintenance.Job()
	if err != nil {
		return err
	}
	defer release()
	restore, err := backupjobs.Snapshot(*t)
	if err != nil {
		return backupjobs.Finish(t, err)
	}
	defer restore()
	t.Status = "running"
	if err = backupjobs.Save(*t); err != nil {
		return err
	}
	lastProgress := time.Time{}
	mysqlbackuputil.OnMessage = func(msg string) {
		if time.Since(lastProgress) >= time.Second {
			lastProgress = time.Now()
			if err := backupjobs.Progress(t.ID, msg); err != nil {
				log.Printf("task progress: %v", err)
			}
		}
	}
	defer func() { mysqlbackuputil.OnMessage = nil }()
	backupjobs.SetCurrent(t)
	defer backupjobs.SetCurrent(nil)
	defer func() {
		if recovered := recover(); recovered != nil {
			retErr = finishWorkerTask(t, fmt.Errorf("backup panic: %v", recovered))
		}
	}()
	var jobErr error
	switch t.Action {
	case "full", "incremental":
		if t.Engine == "mysql" {
			jobErr = RunMySQLBackup(t.Action, true)
		} else {
			jobErr = RunPostgresBackup(t.Action, true)
		}
	case "restore":
		if t.Engine == "mysql" {
			_, jobErr = RestoreMySQLBackup(t.SetID, t.PointInTime, configutil.GetConfigValue("password"), t.TargetMismatchConfirmed)
		} else {
			_, manual, e := RestorePostgresBackup(t.SetID, t.PointInTime, configutil.GetConfigValue("password"), t.TargetMismatchConfirmed)
			jobErr = e
			if manual != nil {
				jobErr = manual
			}
		}
	case "delete":
		if t.Engine == "mysql" {
			jobErr = DeleteMySQLBackupSet(t.SetID)
		} else {
			jobErr = DeletePostgresBackupSet(t.SetID)
		}
	case "wal-sync":
		jobErr = runWorkerWALSync()
	default:
		jobErr = errors.New("unsupported task")
	}
	return finishWorkerTask(t, jobErr)
}
func finishWorkerTask(t *backupjobs.Task, err error) error {
	if backupjobs.JournalExists(t.ID) && err != nil {
		t.Status = "finalizing"
		t.Error = err.Error()
		return backupjobs.Save(*t)
	}
	if err != nil {
		log.Printf("%s %s: %v", t.Engine, t.Action, err)
		table := "MySQL"
		if t.Engine == "postgres" {
			table = "Postgres"
		}
		if e := databaseutil.ExecuteSQLWithArgs("UPDATE "+table+"BackupRun SET Status='failed',ErrorMsg=?,FinishedAt=? WHERE Status='running'", err.Error(), time.Now().Format(time.RFC3339Nano)); e != nil {
			return e
		}
		if e := databaseutil.ExecuteSQLWithArgs("UPDATE " + table + "BackupSet SET Status='failed' WHERE Status='creating'"); e != nil {
			return e
		}
	}
	return backupjobs.Finish(t, err)
}
func runWorkerWALSync() error {
	cfg := configutil.GetPostgresBackupConfig()
	target := postgresTarget()
	set, err := postgresbackup.SelectActiveSet()
	if err != nil {
		return err
	}
	if set == nil {
		return nil
	}
	if postgresbackuputil.IsRemoteTarget(target) || postgresbackuputil.PlatformName() == "windows" {
		return postgresbackuputil.SyncRemoteWAL(target, absoluteBackupDir(cfg.BackupDir), set.SetID, set.ReplicationSlot, nil)
	}
	return postgresbackuputil.SyncWAL(target, absoluteBackupDir(cfg.BackupDir), nil)
}
func recoverBackupTasks(engine string) error {
	tasks, err := backupjobs.Tasks(engine, true)
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if t.Status == "queued" || t.Status == "recovery_required" {
			continue
		}
		if backupjobs.JournalExists(t.ID) {
			if err = backupjobs.Replay(t); err != nil {
				return err
			}
			if err = backupjobs.Finish(&t, nil); err != nil {
				return err
			}
			continue
		}
		t.Status = "interrupted"
		t.Error = "备份服务中断，输出未被确认为成功"
		t.Finished = time.Now().Format(time.RFC3339Nano)
		if t.Action == "restore" {
			t.Status = "recovery_required"
			t.Error = "数据恢复已中断，需要管理员检查现场"
		}
		if err = backupjobs.Save(t); err != nil {
			return err
		}
		if t.Status != "recovery_required" {
			if err = backupjobs.RemoveCredentials(t); err != nil {
				return err
			}
		}
	}
	table := "MySQL"
	if engine == "postgres" {
		table = "Postgres"
	}
	if err = databaseutil.ExecuteSQLWithArgs("UPDATE "+table+"BackupRun SET Status='failed',ErrorMsg=?,FinishedAt=? WHERE Status='running'", "备份服务中断", time.Now().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if err := databaseutil.ExecuteSQLWithArgs("UPDATE " + table + "BackupSet SET Status='failed' WHERE Status='creating' OR (Status='active' AND (FullCompletedAt IS NULL OR FullCompletedAt=''))"); err != nil {
		return err
	}
	active, err := backupjobs.Tasks(engine, true)
	if err != nil {
		return err
	}
	if len(active) > 0 {
		return nil
	}
	c, err := databaseutil.GetConnection()
	if err != nil {
		return err
	}
	var setID string
	err = c.QueryRow("SELECT SetID FROM " + table + "BackupSet WHERE Status='restoring' LIMIT 1").Scan(&setID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	t, err := backupjobs.Submit(backupjobs.Request{Engine: engine, Action: "restore", SetID: setID, RequestID: "legacy-restore-" + setID}, true)
	if err != nil {
		return err
	}
	t.Status = "recovery_required"
	t.Error = "旧版本的数据恢复已中断，需要检查现场"
	return backupjobs.Save(t)
}

// Database-backed status survives management-service and worker restarts.
func DatabaseWorkerState(engine string) (busy bool, kind, message, lastError string) {
	if w, e := backupjobs.WorkerStatus(engine); e == nil && w.Error != "" && w.Error != "worker stopped" {
		lastError = w.Error
	}
	tasks, err := backupjobs.Tasks(engine, false)
	if err != nil {
		return false, "", "", err.Error()
	}
	for _, t := range tasks {
		if t.Status == "queued" || t.Status == "running" || t.Status == "finalizing" || t.Status == "recovery_required" {
			return true, t.Action, t.Message, t.Error
		}
	}
	for _, t := range tasks {
		if t.Action == "wal-sync" {
			continue
		}
		if t.Error != "" {
			lastError = t.Error
		}
		return false, "", t.Message, lastError
	}
	return
}
func SubmitDatabaseBackup(engine, action, requestID string) (backupjobs.Task, error) {
	if action != "full" && action != "incremental" {
		return backupjobs.Task{}, errors.New("无效的备份类型")
	}
	if action == "incremental" {
		if engine == "mysql" {
			set, err := mysqlbackup.SelectActiveSet()
			if err != nil {
				return backupjobs.Task{}, err
			}
			if set == nil {
				return backupjobs.Task{}, errors.New("没有可用的全量备份链，请先执行全量备份")
			}
		} else if engine == "postgres" {
			set, err := postgresbackup.SelectActiveSet()
			if err != nil {
				return backupjobs.Task{}, err
			}
			if set == nil {
				return backupjobs.Task{}, errors.New("没有可用的全量备份链，请先执行全量备份")
			}
		}
	}
	return backupjobs.Submit(backupjobs.Request{Engine: engine, Action: action, RequestID: requestID}, false)
}
func SubmitDatabaseDelete(engine, setID, requestID string) (backupjobs.Task, error) {
	return backupjobs.Submit(backupjobs.Request{Engine: engine, Action: "delete", SetID: setID, RequestID: requestID}, false)
}
func TaskDetail(engine, id string) (backupjobs.Task, error) {
	t, e := backupjobs.Get(id)
	if e == nil && t.Engine != engine {
		return backupjobs.Task{}, errors.New("任务不属于此数据库")
	}
	return t, e
}
func AcknowledgeDatabaseRecovery(engine, id, password string) error {
	if !verifyAdminPassword(password) {
		return errors.New("管理员密码不正确")
	}
	if !backupjobs.Available(engine) {
		return errors.New("备份服务不可用")
	}
	t, err := backupjobs.Get(id)
	if err != nil {
		return err
	}
	if t.Engine != engine || t.Status != "recovery_required" {
		return errors.New("任务不需要恢复确认")
	}
	table := "MySQL"
	if engine == "postgres" {
		table = "Postgres"
	}
	return backupjobs.Acknowledge(engine, id, backupjobs.Statement{SQL: "UPDATE " + table + "BackupSet SET Status='failed' WHERE SetID=? AND Status='restoring'", Args: []any{t.SetID}})
}

func RetryDatabaseRecovery(engine, id, password string) error {
	if !verifyAdminPassword(password) {
		return errors.New("管理员密码不正确")
	}
	if !backupjobs.Available(engine) {
		return errors.New("备份服务不可用")
	}
	t, err := backupjobs.Get(id)
	if err != nil {
		return err
	}
	if t.Engine != engine || t.Status != "recovery_required" {
		return errors.New("任务不需要恢复确认")
	}
	t.Status = "queued"
	t.Error = ""
	t.Finished = ""
	t.Message = "管理员请求重新执行数据恢复"
	return backupjobs.TransitionRecovery(t)
}

// Persisted identities make abandoned replication slots discoverable after a crash.
func cleanupFailedPostgresSlots() error {
	sets, err := postgresbackup.SelectSetsOrdered("Status='failed' AND ReplicationSlot<>''", "StartedAt ASC")
	if err != nil {
		return err
	}
	target := postgresTarget()
	for _, set := range sets {
		if set.ReplicationSlot != postgresbackuputil.ReplicationSlotName(set.SetID) || set.SourceHost != target.Host || set.SourcePort != target.Port || set.SourceUser != target.User || set.SystemIdentifier == "" {
			continue
		}
		identity, e := dbutil.PostgreSQLSystemIdentifier(target)
		if e != nil {
			return e
		}
		if identity != set.SystemIdentifier {
			continue
		}
		slot, e := dbutil.PostgreSQLReplicationSlotStatus(target, set.ReplicationSlot)
		if e != nil {
			return e
		}
		if slot.Active {
			continue
		}
		if slot.Exists {
			if e = postgresbackuputil.DropReplicationSlot(target, absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir), set.SetID, set.ReplicationSlot, nil); e != nil {
				return e
			}
		}
		set.ReplicationSlot = ""
		if e = postgresbackup.UpdateSet(set); e != nil {
			return e
		}
	}
	return nil
}
