package appservice

import (
	"jarmaster-go/util/maintenance"
	"time"

	"jarmaster-go/db/mysqlbackup"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/mysqlbackuputil"
)

// InitMySQLBackupScheduler starts periodic full and incremental backup loops.
func InitMySQLBackupScheduler() {
	logutil.Info("InitMySQLBackupScheduler: 启动 MySQL 备份调度")
	go runBackupScheduler()
}

func runBackupScheduler() {
	retry := initialFullRetryState{}
	runMySQLBackupSchedule(time.Now(), &retry)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		runMySQLBackupSchedule(now, &retry)
	}
}

func runMySQLBackupSchedule(now time.Time, retry *initialFullRetryState) {
	release, err := maintenance.Job()
	if err != nil {
		return
	}
	defer release()
	cfg := configutil.GetMySQLBackupConfig()
	if !cfg.Enabled {
		retry.reset()
		return
	}
	busy, _, _, _ := mysqlbackuputil.State().Snapshot()
	if busy {
		return
	}
	lastFull := lastSuccessfulBackupTime(mysqlbackup.RunTypeFull)
	if lastFull.IsZero() {
		if !retry.due(now) {
			return
		}
		if err := RunMySQLBackup(mysqlbackup.RunTypeFull, false); err != nil {
			if err == errBackupJobBusy {
				return
			}
			retry.failed(now, cfg.FullAtHour)
			logutil.Error("scheduled initial MySQL full backup: %v", err)
		} else {
			retry.reset()
		}
		return
	}
	activeSet, activeErr := mysqlbackup.SelectActiveSet()
	if activeErr != nil {
		logutil.Error("scheduled MySQL active backup set lookup: %v", activeErr)
		if !retry.due(now) {
			return
		}
	}
	if activeErr != nil || activeSet == nil {
		if !retry.due(now) {
			return
		}
		if err := RunMySQLBackup(mysqlbackup.RunTypeFull, false); err != nil {
			if err == errBackupJobBusy {
				return
			}
			retry.failed(now, cfg.FullAtHour)
			logutil.Error("scheduled MySQL full backup to rebuild missing active chain: %v", err)
		} else {
			retry.reset()
		}
		return
	}
	retry.reset()
	lastInc := lastSuccessfulBackupTime(mysqlbackup.RunTypeIncremental)
	if ShouldRunFullBackup(now, cfg, lastFull) {
		if err := RunMySQLBackup(mysqlbackup.RunTypeFull, false); err != nil {
			logutil.Error("scheduled full backup: %v", err)
		}
		return
	}
	if ShouldRunIncrementalBackup(now, cfg, lastInc) {
		if err := RunMySQLBackup(mysqlbackup.RunTypeIncremental, false); err != nil {
			logutil.Error("scheduled incremental backup: %v", err)
		}
	}
}
