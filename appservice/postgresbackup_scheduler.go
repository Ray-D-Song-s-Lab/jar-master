package appservice

import (
	"jarmaster-go/util/maintenance"
	"time"

	"jarmaster-go/db/postgresbackup"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/mysqlbackuputil"
	"jarmaster-go/util/postgresbackuputil"
)

// InitPostgresBackupScheduler starts the PG17 full/incremental scheduler.
func InitPostgresBackupScheduler() {
	logutil.Info("InitPostgresBackupScheduler: 启动 PostgreSQL 备份调度")
	go runPostgresBackupScheduler()
}

func runPostgresBackupScheduler() {
	retry := initialFullRetryState{}
	runPostgresBackupSchedule(time.Now(), &retry)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		runPostgresBackupSchedule(now, &retry)
	}
}

func runPostgresBackupSchedule(now time.Time, retry *initialFullRetryState) {
	release, err := maintenance.Job()
	if err != nil {
		return
	}
	defer release()
	cfg := configutil.GetPostgresBackupConfig()
	if !cfg.Enabled {
		retry.reset()
		setPostgresWALSyncError(nil)
		return
	}
	busy, _, _, _ := mysqlbackuputil.State().Snapshot()
	if busy {
		return
	}
	lastFull := lastPostgresBackupTime(postgresbackup.RunTypeFull)
	if lastFull.IsZero() {
		setPostgresWALSyncError(nil)
		if !retry.due(now) {
			return
		}
		if err := RunPostgresBackup(postgresbackup.RunTypeFull, false); err != nil {
			if err == errBackupJobBusy {
				return
			}
			retry.failed(now, cfg.FullAtHour)
			logutil.Error("scheduled initial PostgreSQL full backup: %v", err)
		} else {
			retry.reset()
		}
		return
	}

	activeSet, activeErr := postgresbackup.SelectActiveSet()
	if activeErr != nil {
		logutil.Error("scheduled PostgreSQL active backup set lookup: %v", activeErr)
	}
	target := postgresTarget()
	requiresReplicationSlot := postgresbackuputil.IsRemoteTarget(target) || postgresbackuputil.PlatformName() == "windows"
	if activeErr != nil || !postgresWALSyncReady(lastFull, activeSet, requiresReplicationSlot) {
		setPostgresWALSyncError(nil)
		if !retry.due(now) {
			return
		}
		if err := RunPostgresBackup(postgresbackup.RunTypeFull, false); err != nil {
			if err == errBackupJobBusy {
				return
			}
			retry.failed(now, cfg.FullAtHour)
			logutil.Error("scheduled PostgreSQL full backup to rebuild missing active chain: %v", err)
		} else {
			retry.reset()
		}
		return
	}

	var walErr error
	if postgresbackuputil.IsRemoteTarget(target) || postgresbackuputil.PlatformName() == "windows" {
		walErr = postgresbackuputil.SyncRemoteWAL(target, absoluteBackupDir(cfg.BackupDir), activeSet.SetID, activeSet.ReplicationSlot, nil)
	} else {
		walErr = postgresbackuputil.SyncWAL(target, absoluteBackupDir(cfg.BackupDir), nil)
	}
	if walErr != nil {
		setPostgresWALSyncError(walErr)
	} else {
		setPostgresWALSyncError(nil)
	}
	busy, _, _, _ = mysqlbackuputil.State().Snapshot()
	if busy {
		return
	}
	retry.reset()
	lastIncremental := lastPostgresBackupTime(postgresbackup.RunTypeIncremental)
	if ShouldRunPostgresFull(now, cfg, lastFull) {
		if err := RunPostgresBackup(postgresbackup.RunTypeFull, false); err != nil {
			logutil.Error("scheduled PostgreSQL full backup: %v", err)
		}
		return
	}
	if ShouldRunPostgresIncremental(now, cfg, lastIncremental) {
		if err := RunPostgresBackup(postgresbackup.RunTypeIncremental, false); err != nil {
			logutil.Error("scheduled PostgreSQL incremental backup: %v", err)
		}
	}
}

func postgresWALSyncReady(lastFull time.Time, activeSet *postgresbackup.Set, requiresReplicationSlot bool) bool {
	return !lastFull.IsZero() && activeSet != nil && (!requiresReplicationSlot || activeSet.ReplicationSlot != "")
}

func lastPostgresBackupTime(runType string) time.Time {
	run, err := postgresbackup.LastSuccessfulRunByType(runType)
	if err != nil || run == nil {
		return time.Time{}
	}
	value, err := time.Parse(time.RFC3339, run.FinishedAt)
	if err != nil {
		return time.Time{}
	}
	return value
}
