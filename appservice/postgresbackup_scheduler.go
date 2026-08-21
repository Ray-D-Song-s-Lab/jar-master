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
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		cfg := configutil.GetPostgresBackupConfig()
		if !cfg.Enabled {
			continue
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
