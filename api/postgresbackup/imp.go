package postgresbackup

import (
	"path/filepath"

	"jarmaster-go/appservice"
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
	result.Add("platform", status.Platform)
	result.Add("backupDir", status.BackupDir)
	result.Add("busy", status.Busy)
	result.Add("currentJob", status.CurrentJob)
	result.Add("jobMessage", status.JobMessage)
	result.Add("lastError", status.LastError)
	result.Add("lastFullAt", status.LastFullAt)
	result.Add("lastIncrementalAt", status.LastIncrementalAt)
	result.Add("dirSizeBytes", status.DirSizeBytes)
	result.Add("fullIntervalDays", status.FullIntervalDays)
	result.Add("fullAtHour", status.FullAtHour)
	result.Add("incrementalIntervalMinutes", status.IncrementalIntervalMinutes)
	result.Add("retainFullSets", status.RetainFullSets)
	result.Add("stopServiceOnRestore", status.StopServiceOnRestore)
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
	sets, runs, err := appservice.ListPostgresBackupSets()
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("sets", sets)
	result.Add("runs", runs)
	result.WriteJSON(c)
}

func RunHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	runType := converutil.Convert2String(params["type"])
	if runType == "" {
		runType = converutil.Convert2String(params["runType"])
	}
	if err := appservice.RunPostgresBackup(runType, true); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func RestoreHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	if err := appservice.RestorePostgresBackup(converutil.Convert2String(params["setId"]), converutil.Convert2String(params["pointInTime"]), converutil.Convert2String(params["confirmPassword"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func DeleteHandler(c *gin.Context) {
	if err := appservice.DeletePostgresBackupSet(converutil.Convert2String(resultutil.GetParamMap(c)["setId"])); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

func DownloadHandler(c *gin.Context) {
	params := resultutil.GetParamMap(c)
	abs, err := appservice.ResolvePostgresBackupDownloadPath(converutil.Convert2String(params["setId"]), converutil.Convert2String(params["path"]))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(abs))
	c.File(abs)
}
