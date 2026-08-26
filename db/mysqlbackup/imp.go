package mysqlbackup

import (
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/logutil"
)

const (
	SetStatusActive    = "active"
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

func InsertSet(entity *Set) {
	entity.SetID = commonutil.GetNewGuid()
	databaseutil.Insert[Set]("MySQLBackupSet", *entity)
	logutil.Info("Insert MySQLBackupSet: %s", entity.SetID)
}

func UpdateSet(entity Set) {
	databaseutil.Update[Set]("MySQLBackupSet", entity, "SetID")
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

func InsertRun(entity *Run) {
	entity.RunID = commonutil.GetNewGuid()
	databaseutil.Insert[Run]("MySQLBackupRun", *entity)
	logutil.Info("Insert MySQLBackupRun: %s", entity.RunID)
}

func UpdateRun(entity Run) {
	databaseutil.Update[Run]("MySQLBackupRun", entity, "RunID")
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
