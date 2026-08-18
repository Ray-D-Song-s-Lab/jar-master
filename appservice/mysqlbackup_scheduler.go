package appservice

import (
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
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		cfg := configutil.GetMySQLBackupConfig()
		if !cfg.Enabled {
			continue
		}
		state := mysqlbackuputil.State()
		busy, _, _, _ := state.Snapshot()
		if busy {
			continue
		}
		lastFull := lastSuccessfulBackupTime(mysqlbackup.RunTypeFull)
		lastInc := lastSuccessfulBackupTime(mysqlbackup.RunTypeIncremental)
		if ShouldRunFullBackup(now, cfg, lastFull) {
			if err := RunMySQLBackup(mysqlbackup.RunTypeFull, false); err != nil {
				logutil.Error("scheduled full backup: %v", err)
			}
			continue
		}
		if ShouldRunIncrementalBackup(now, cfg, lastInc) {
			if err := RunMySQLBackup(mysqlbackup.RunTypeIncremental, false); err != nil {
				logutil.Error("scheduled incremental backup: %v", err)
			}
		}
	}
}
