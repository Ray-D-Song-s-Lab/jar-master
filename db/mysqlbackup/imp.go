package mysqlbackup

import (
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/logutil"
)

const (
	SetStatusActive    = "active"
	SetStatusCreating  = "creating"
	SetStatusCompleted = "completed"
	SetStatusRestoring = "restoring"
	SetStatusFailed    = "failed"

	RunTypeFull        = "full"
	RunTypeIncremental = "incremental"

	RunStatusRunning = "running"
	RunStatusSuccess = "success"
	RunStatusFailed  = "failed"
)

type Set struct {
	SetID           string
	StartedAt       string
	FullCompletedAt string
	Status          string
	Platform        string
	BackupDir       string
	LastLSN         string
	BinlogFile      string
	BinlogPosition  string
	Compressed      bool
}

type Run struct {
	RunID               string
	SetID               string
	Type                string
	Status              string
	StartedAt           string
	FinishedAt          string
	Path                string
	SizeBytes           int64
	ErrorMsg            string
	ToLSN               string
	BinlogFile          string
	BinlogPosition      string
	BinlogStartFile     string
	BinlogStartPosition string
	BinlogEndFile       string
	BinlogEndPosition   string
	ManifestPath        string
	Checksum            string
}

func InsertSet(entity *Set) error {
	if entity.SetID == "" {
		entity.SetID = commonutil.GetNewGuid()
	}
	return databaseutil.Insert[Set]("MySQLBackupSet", *entity)
}

func UpdateSet(entity Set) error {
	return databaseutil.Update[Set]("MySQLBackupSet", entity, "SetID")
}

func DeleteSet(setID string) {
	databaseutil.ExecuteSQL("delete from MySQLBackupSet where SetID='" + setID + "'")
	databaseutil.ExecuteSQL("delete from MySQLBackupRun where SetID='" + setID + "'")
	logutil.Info("Delete MySQLBackupSet: %s", setID)
}

func SelectSet(setID string) (*Set, error) {
	return databaseutil.SelectOne[Set]("MySQLBackupSet", "SetID", setID)
}

func SelectSets(where string) ([]Set, error) {
	return databaseutil.SelectList[Set]("MySQLBackupSet", where)
}

func SelectSetsOrdered(where, orderBy string) ([]Set, error) {
	return databaseutil.SelectListWithOrder[Set]("MySQLBackupSet", where, orderBy)
}

func CountSets() (int, error) {
	return databaseutil.SelectCount("MySQLBackupSet", "1=1")
}

func SelectSetsPage(pageIndex, pageSize int) ([]Set, error) {
	offset := (pageIndex - 1) * pageSize
	return databaseutil.SelectListWithOrderAndPage[Set]("MySQLBackupSet", "1=1", "StartedAt desc, SetID desc", pageSize, offset)
}

func SelectActiveSet() (*Set, error) {
	list, err := SelectSetsOrdered("Status='"+SetStatusActive+"'", "StartedAt desc")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func InsertRun(entity *Run) error {
	entity.RunID = commonutil.GetNewGuid()
	return databaseutil.Insert[Run]("MySQLBackupRun", *entity)
}

func UpdateRun(entity Run) error {
	return databaseutil.Update[Run]("MySQLBackupRun", entity, "RunID")
}

func SelectRuns(setID string) ([]Run, error) {
	return databaseutil.SelectListWithOrder[Run]("MySQLBackupRun", "SetID='"+setID+"'", "StartedAt asc")
}

func CountRuns() (int, error) {
	return databaseutil.SelectCount("MySQLBackupRun", "1=1")
}

func SelectRunsPage(pageIndex, pageSize int) ([]Run, error) {
	offset := (pageIndex - 1) * pageSize
	return databaseutil.SelectListWithOrderAndPage[Run]("MySQLBackupRun", "1=1", "StartedAt desc, RunID desc", pageSize, offset)
}

func SelectRun(runID string) (*Run, error) {
	return databaseutil.SelectOne[Run]("MySQLBackupRun", "RunID", runID)
}

func LastSuccessfulRun(setID, runType string) (*Run, error) {
	list, err := databaseutil.SelectListWithOrder[Run]("MySQLBackupRun",
		"SetID='"+setID+"' and Type='"+runType+"' and Status='"+RunStatusSuccess+"'", "FinishedAt desc")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func LastSuccessfulRunAny(setID string) (*Run, error) {
	list, err := databaseutil.SelectListWithOrder[Run]("MySQLBackupRun",
		"SetID='"+setID+"' and Status='"+RunStatusSuccess+"'", "FinishedAt desc")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// LastSuccessfulRunByType returns the most recent successful run of the given type
// across all backup sets.
func LastSuccessfulRunByType(runType string) (*Run, error) {
	list, err := databaseutil.SelectListWithOrder[Run]("MySQLBackupRun",
		"Type='"+runType+"' and Status='"+RunStatusSuccess+"'", "FinishedAt desc")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// Complete commits a verified backup and activates a new full chain atomically.
func Complete(set *Set, run *Run, extra ...backupjobs.Statement) error {
	statements := extra
	if run.Type == RunTypeFull {
		set.Status = SetStatusActive
		statements = append(statements, backupjobs.Statement{SQL: "UPDATE MySQLBackupSet SET Status='completed' WHERE Status='active' AND SetID<>?", Args: []any{set.SetID}})
	}
	r, err := backupjobs.UpdateStatement("MySQLBackupRun", *run, "RunID")
	if err != nil {
		return err
	}
	st, err := backupjobs.UpdateStatement("MySQLBackupSet", *set, "SetID")
	if err != nil {
		return err
	}
	return backupjobs.Commit(append(statements, r, st))
}
