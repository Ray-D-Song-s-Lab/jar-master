package appservice

import (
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
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		cfg := configutil.GetPostgresBackupConfig()
		if !cfg.Enabled {
			continue
		}
		if err := postgresbackuputil.SyncWAL(postgresTarget(), absoluteBackupDir(cfg.BackupDir), nil); err != nil {
			setPostgresWALSyncError(err)
		} else {
			setPostgresWALSyncError(nil)
		}
		busy, _, _, _ := mysqlbackuputil.State().Snapshot()
		if busy {
			continue
		}
		lastFull := lastPostgresBackupTime(postgresbackup.RunTypeFull)
		lastIncremental := lastPostgresBackupTime(postgresbackup.RunTypeIncremental)
		if ShouldRunPostgresFull(now, cfg, lastFull) {
			if err := RunPostgresBackup(postgresbackup.RunTypeFull, false); err != nil {
				logutil.Error("scheduled PostgreSQL full backup: %v", err)
			}
			continue
		}
		if ShouldRunPostgresIncremental(now, cfg, lastIncremental) {
			if err := RunPostgresBackup(postgresbackup.RunTypeIncremental, false); err != nil {
				logutil.Error("scheduled PostgreSQL incremental backup: %v", err)
			}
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
