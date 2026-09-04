package appservice

import (
	"errors"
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
	cfg := configutil.GetPostgresBackupConfig()
	if !cfg.Enabled {
		retry.reset()
		return
	}
	busy, _, _, _ := mysqlbackuputil.State().Snapshot()
	if busy {
		return
	}
	target := postgresTarget()
	var walErr error
	if postgresbackuputil.IsRemoteTarget(target) || postgresbackuputil.PlatformName() == "windows" {
		active, selectErr := postgresbackup.SelectActiveSet()
		if selectErr != nil || active == nil || active.ReplicationSlot == "" {
			walErr = errors.New("没有可用于远程 WAL 接收的 active 备份集")
		} else {
			walErr = postgresbackuputil.SyncRemoteWAL(target, absoluteBackupDir(cfg.BackupDir), active.SetID, active.ReplicationSlot, nil)
		}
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
	lastFull := lastPostgresBackupTime(postgresbackup.RunTypeFull)
	if lastFull.IsZero() {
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
		if !retry.due(now) {
			return
		}
	}
	if activeErr != nil || activeSet == nil {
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
