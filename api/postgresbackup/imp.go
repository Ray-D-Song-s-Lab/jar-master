package postgresbackup

import (
	"path/filepath"

	"jarmaster-go/appservice"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/configutil"
	converutil "jarmaster-go/util/converutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

func StatusHandler(c *gin.Context) {
	status, err := appservice.GetPostgresBackupStatus()
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("enabled", status.Enabled)
	result.Add("mode", status.Mode)
	result.Add("effectiveMode", status.EffectiveMode)
	result.Add("remote", status.Remote)
	result.Add("platform", status.Platform)
	result.Add("backupDir", status.BackupDir)
	result.Add("workerAvailable", backupjobs.Available("postgres"))
	tasks, taskErr := backupjobs.Tasks("postgres", true)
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
	result.Add("fullIntervalDays", status.FullIntervalDays)
	result.Add("fullAtHour", status.FullAtHour)
	result.Add("incrementalIntervalMinutes", status.IncrementalIntervalMinutes)
	result.Add("retainFullSets", status.RetainFullSets)
	result.Add("stopServiceOnRestore", status.StopServiceOnRestore)
	result.Add("manualRestoreOnly", status.ManualRestoreOnly)
	result.Add("autoRestoreAvailable", status.AutoRestoreAvailable)
	result.Add("autoRestoreReason", status.AutoRestoreReason)
	result.Add("serviceName", status.ServiceName)
	result.Add("dataPath", status.DataPath)
	result.Add("walHealthy", status.WALHealthy)
	result.Add("walHealthMessage", status.WALHealthMessage)
	result.Add("walSummaryAvailable", status.WALSummaryAvailable)
	result.Add("walSummaryCount", status.WALSummaryCount)
	result.Add("archiverFailedCount", status.ArchiverFailedCount)
	result.Add("lastArchivedWAL", status.LastArchivedWAL)
	result.Add("lastArchivedAt", status.LastArchivedAt)
	result.WriteJSON(c)
}

func ConfigSaveHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	req := appservice.PostgresBackupConfigRequest{
		Mode:                       converutil.Convert2String(params["mode"]),
		Enabled:                    converutil.Convert2Boolean(params["enabled"]),
		BackupDir:                  converutil.Convert2String(params["backupDir"]),
		FullIntervalDays:           converutil.Convert2Int(params["fullIntervalDays"]),
		FullAtHour:                 converutil.Convert2Int(params["fullAtHour"]),
		IncrementalIntervalMinutes: converutil.Convert2Int(params["incrementalIntervalMinutes"]),
		RetainFullSets:             converutil.Convert2Int(params["retainFullSets"]),
		StopServiceOnRestore:       converutil.Convert2Boolean(params["stopServiceOnRestore"]),
	}
	if err := appservice.SavePostgresBackupConfig(req); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func ListHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	setPageIndex := converutil.Convert2Int(params["setPageIndex"])
	setPageSize := converutil.Convert2Int(params["setPageSize"])
	runPageIndex := converutil.Convert2Int(params["runPageIndex"])
	runPageSize := converutil.Convert2Int(params["runPageSize"])
	sets, runs, setTotal, runTotal, err := appservice.ListPostgresBackupSets(setPageIndex, setPageSize, runPageIndex, runPageSize)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("sets", sets)
	result.Add("runs", runs)
	result.Add("setTotal", setTotal)
	result.Add("runTotal", runTotal)
	result.WriteJSON(c)
}

func RunHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	runType := converutil.Convert2String(params["type"])
	if runType == "" {
		runType = converutil.Convert2String(params["runType"])
	}
	task, err := appservice.SubmitDatabaseBackup("postgres", runType, converutil.Convert2String(params["requestID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

func RestoreHandler(c *gin.Context) {
	lock, lockErr := configutil.LockChanges()
	if lockErr != nil {
		resultutil.ErrorResultWithMsg(lockErr.Error()).WriteJSON(c)
		return
	}
	defer lock.Close()
	params := resultutil.GetParamMap(c)
	mismatch, manual, err := appservice.ValidatePostgresRestore(
		converutil.Convert2String(params["setId"]),
		converutil.Convert2String(params["pointInTime"]),
		converutil.Convert2String(params["confirmPassword"]),
		converutil.Convert2Boolean(params["targetMismatchConfirmed"]),
	)
	if err != nil {
		result := resultutil.ErrorResultWithMsg(err.Error())
		if mismatch != nil {
			result.Add("code", "backup_target_mismatch")
			result.Add("source", mismatch.Source)
			result.Add("current", mismatch.Current)
		}
		result.WriteJSON(c)
		return
	}
	if manual != nil {
		result := resultutil.ErrorResultWithMsg(manual.Error())
		result.Add("code", "postgres_manual_restore_required")
		result.Add("source", manual.Source)
		result.Add("current", manual.Current)
		result.Add("manualRestoreReason", manual.Reason)
		result.Add("bundlePath", manual.BundlePath)
		result.Add("instructionsPath", manual.InstructionsPath)
		result.WriteJSON(c)
		return
	}
	task, submitErr := backupjobs.Submit(backupjobs.Request{Engine: "postgres", Action: "restore", SetID: converutil.Convert2String(params["setId"]), PointInTime: converutil.Convert2String(params["pointInTime"]), TargetMismatchConfirmed: converutil.Convert2Boolean(params["targetMismatchConfirmed"]), RequestID: converutil.Convert2String(params["requestID"])}, false)
	if submitErr != nil {
		resultutil.ErrorResultWithMsg(submitErr.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

func DeleteHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	task, err := appservice.SubmitDatabaseDelete("postgres", converutil.Convert2String(params["setId"]), converutil.Convert2String(params["requestID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("taskID", task.ID).Add("status", task.Status).WriteJSON(c)
}

func DownloadHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	setID := converutil.Convert2String(params["setId"])
	path := converutil.Convert2String(params["path"])
	if setID == "" {
		setID = c.Query("setId")
	}
	if path == "" {
		path = c.Query("path")
	}
	abs, err := appservice.ResolvePostgresBackupDownloadPath(setID, path)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(abs))
	c.File(abs)
}

func BundleHandler(c *gin.Context) {
	setID := c.Query("setId")
	if setID == "" {
		setID = converutil.Convert2String(resultutil.GetParamMap(c)["setId"])
	}
	c.Header("Content-Type", "application/gzip")
	c.Header("Content-Disposition", `attachment; filename="postgres-backup-`+setID+`.tar.gz"`)
	if err := appservice.StreamPostgresBackupBundle(c.Writer, setID); err != nil {
		if !c.Writer.Written() {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		}
	}
}

func TaskHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	t, err := appservice.TaskDetail("postgres", converutil.Convert2String(params["taskID"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().Add("task", t).WriteJSON(c)
}
func RecoveryHandler(c *gin.Context) {
	p := resultutil.GetParamMap(c)
	if err := appservice.AcknowledgeDatabaseRecovery("postgres", converutil.Convert2String(p["taskID"]), converutil.Convert2String(p["confirmPassword"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func RecoveryRetryHandler(c *gin.Context) {
	p := resultutil.GetParamMap(c)
	if err := appservice.RetryDatabaseRecovery("postgres", converutil.Convert2String(p["taskID"]), converutil.Convert2String(p["confirmPassword"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
