package mysqlbackup

import (
	"path/filepath"

	"jarmaster-go/appservice"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/configutil"
	converutil "jarmaster-go/util/converutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// StatusHandler POST /api/mysql/backup/status
func StatusHandler(c *gin.Context) {
	status, err := appservice.GetMySQLBackupStatus()
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	cfg := configutil.GetMySQLBackupConfig()
	result := resultutil.OkResult()
	result.Add("enabled", status.Enabled)
	result.Add("mode", status.Mode)
	result.Add("effectiveMode", status.EffectiveMode)
	result.Add("platform", status.Platform)
	result.Add("backupDir", status.BackupDir)
	result.Add("workerAvailable", backupjobs.Available("mysql"))
	tasks, taskErr := backupjobs.Tasks("mysql", true)
	if taskErr != nil {
		resultutil.ErrorResultWithMsg(taskErr.Error()).WriteJSON(c)
		return
	}
	if len(tasks) > 0 {
		result.Add("currentTask", tasks[0])
	}
	result.Add("busy", status.Busy)
	result.Add("currentJob", status.CurrentJob)
	result.Add("jobMessage", status.JobMessage)
	result.Add("lastError", status.LastError)
	result.Add("lastFullAt", status.LastFullAt)
	result.Add("lastIncrementalAt", status.LastIncrementalAt)
	result.Add("dirSizeBytes", status.DirSizeBytes)
	result.Add("dirSizeReady", status.DirSizeReady)
	result.Add("dirSizeRefreshing", status.DirSizeRefreshing)
	result.Add("dirSizeUpdatedAt", status.DirSizeUpdatedAt)
	result.Add("fullIntervalDays", cfg.FullIntervalDays)
	result.Add("fullAtHour", cfg.FullAtHour)
	result.Add("incrementalIntervalMinutes", cfg.IncrementalIntervalMinutes)
	result.Add("retainFullSets", cfg.RetainFullSets)
	result.Add("compress", cfg.Compress)
	result.Add("linuxThrottleMBps", status.LinuxThrottleMBps)
	result.Add("stopServiceOnRestore", cfg.StopServiceOnRestore)
	result.Add("binlogHealthy", status.BinlogHealthy)
	result.Add("binlogAutoPurge", status.BinlogAutoPurge)
	result.Add("binlogRetentionSeconds", status.BinlogRetentionSeconds)
	result.Add("binlogHealthMessage", status.BinlogHealthMessage)
	result.WriteJSON(c)
}

// ConfigSaveHandler POST /api/mysql/backup/config/save
func ConfigSaveHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	req := appservice.MySQLBackupConfigRequest{
		Enabled:                    converutil.Convert2Boolean(paramMap["enabled"]),
		Mode:                       converutil.Convert2String(paramMap["mode"]),
		BackupDir:                  converutil.Convert2String(paramMap["backupDir"]),
		FullIntervalDays:           converutil.Convert2Int(paramMap["fullIntervalDays"]),
		FullAtHour:                 converutil.Convert2Int(paramMap["fullAtHour"]),
		IncrementalIntervalMinutes: converutil.Convert2Int(paramMap["incrementalIntervalMinutes"]),
		RetainFullSets:             converutil.Convert2Int(paramMap["retainFullSets"]),
		Compress:                   converutil.Convert2Boolean(paramMap["compress"]),
		LinuxThrottleMBps:          converutil.Convert2Int(paramMap["linuxThrottleMBps"]),
		StopServiceOnRestore:       converutil.Convert2Boolean(paramMap["stopServiceOnRestore"]),
	}
	if err := appservice.SaveMySQLBackupConfig(req); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ListHandler POST /api/mysql/backup/list
func ListHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	setPageIndex := converutil.Convert2Int(paramMap["setPageIndex"])
	setPageSize := converutil.Convert2Int(paramMap["setPageSize"])
	runPageIndex := converutil.Convert2Int(paramMap["runPageIndex"])
	runPageSize := converutil.Convert2Int(paramMap["runPageSize"])
	sets, runsMap, setTotal, runTotal, err := appservice.ListMySQLBackupSets(setPageIndex, setPageSize, runPageIndex, runPageSize)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("sets", sets)
	result.Add("runs", runsMap)
	result.Add("setTotal", setTotal)
	result.Add("runTotal", runTotal)
	result.WriteJSON(c)
}

// RunHandler POST /api/mysql/backup/run
func RunHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	runType := converutil.Convert2String(paramMap["type"])
	if runType == "" {
		runType = converutil.Convert2String(paramMap["runType"])
	}
	task, err := appservice.SubmitDatabaseBackup("mysql", runType, converutil.Convert2String(paramMap["requestID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

// RestoreHandler POST /api/mysql/backup/restore
func RestoreHandler(c *gin.Context) {
	lock, lockErr := configutil.LockChanges()
	if lockErr != nil {
		resultutil.ErrorResultWithMsg(lockErr.Error()).WriteJSON(c)
		return
	}
	defer lock.Close()
	paramMap := resultutil.GetParamMap(c)
	setID := converutil.Convert2String(paramMap["setId"])
	pointInTime := converutil.Convert2String(paramMap["pointInTime"])
	confirmPassword := converutil.Convert2String(paramMap["confirmPassword"])
	targetMismatchConfirmed := converutil.Convert2Boolean(paramMap["targetMismatchConfirmed"])
	if mismatch, err := appservice.ValidateMySQLRestore(setID, pointInTime, confirmPassword, targetMismatchConfirmed); err != nil {
		result := resultutil.ErrorResultWithMsg(err.Error())
		if mismatch != nil {
			result.Add("code", "backup_target_mismatch")
			result.Add("source", mismatch.Source)
			result.Add("current", mismatch.Current)
		}
		result.WriteJSON(c)
		return
	}
	task, submitErr := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "restore", SetID: converutil.Convert2String(paramMap["setId"]), PointInTime: converutil.Convert2String(paramMap["pointInTime"]), TargetMismatchConfirmed: converutil.Convert2Boolean(paramMap["targetMismatchConfirmed"]), RequestID: converutil.Convert2String(paramMap["requestID"])}, false)
	if submitErr != nil {
		resultutil.ErrorResultWithMsg(submitErr.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

// DeleteHandler POST /api/mysql/backup/delete
func DeleteHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	task, err := appservice.SubmitDatabaseDelete("mysql", converutil.Convert2String(params["setId"]), converutil.Convert2String(params["requestID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

func DownloadHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	setID := converutil.Convert2String(paramMap["setId"])
	relPath := converutil.Convert2String(paramMap["path"])
	abs, err := appservice.ResolveBackupDownloadPath(setID, relPath)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(abs))
	c.File(abs)
}

func TaskHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	t, err := appservice.TaskDetail("mysql", converutil.Convert2String(params["taskID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("task", t).WriteJSON(c)
}
func RecoveryHandler(c *gin.Context) {
	p := resultutil.GetParamMap(c)
	if err := appservice.AcknowledgeDatabaseRecovery("mysql", converutil.Convert2String(p["taskID"]), converutil.Convert2String(p["confirmPassword"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func RecoveryRetryHandler(c *gin.Context) {
	p := resultutil.GetParamMap(c)
	if err := appservice.RetryDatabaseRecovery("mysql", converutil.Convert2String(p["taskID"]), converutil.Convert2String(p["confirmPassword"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
