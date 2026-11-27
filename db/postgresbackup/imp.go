package postgresbackup

import (
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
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
	SetID            string
	StartedAt        string
	FullCompletedAt  string
	Status           string
	Mode             string
	Format           string
	BackupDir        string
	SourceHost       string
	SourcePort       string
	SourceUser       string
	SourceTLSMode    string
	ServerVersion    string
	SystemIdentifier string
	ReplicationSlot  string
	ManualRestore    bool
	LastLSN          string
	WALHealthy       bool
	ErrorMsg         string
}

type Run struct {
	RunID            string
	SetID            string
	Type             string
	Status           string
	StartedAt        string
	FinishedAt       string
	Path             string
	SizeBytes        int64
	BaseRunID        string
	ManifestPath     string
	BackupStartLSN   string
	BackupEndLSN     string
	ErrorMsg         string
	SystemIdentifier string
}

type Tablespace struct {
	RunID        string
	OID          string
	Name         string
	OriginalPath string
	BackupPath   string
}

func InsertSet(entity *Set) error {
	if entity.SetID == "" {
		entity.SetID = commonutil.GetNewGuid()
	}
	return databaseutil.Insert[Set]("PostgresBackupSet", *entity)
}

func UpdateSet(entity Set) error {
	return databaseutil.Update[Set]("PostgresBackupSet", entity, "SetID")
}

func DeleteSet(setID string) {
	databaseutil.ExecuteSQL("delete from PostgresBackupTablespace where RunID in (select RunID from PostgresBackupRun where SetID='" + setID + "')")
	databaseutil.ExecuteSQL("delete from PostgresBackupRun where SetID='" + setID + "'")
	databaseutil.ExecuteSQL("delete from PostgresBackupSet where SetID='" + setID + "'")
}

func SelectSet(setID string) (*Set, error) {
	return databaseutil.SelectOne[Set]("PostgresBackupSet", "SetID", setID)
}

func SelectSetsOrdered(where, orderBy string) ([]Set, error) {
	return databaseutil.SelectListWithOrder[Set]("PostgresBackupSet", where, orderBy)
}

func CountSets() (int, error) {
	return databaseutil.SelectCount("PostgresBackupSet", "1=1")
}

func SelectSetsPage(pageIndex, pageSize int) ([]Set, error) {
	offset := (pageIndex - 1) * pageSize
	return databaseutil.SelectListWithOrderAndPage[Set]("PostgresBackupSet", "1=1", "StartedAt desc, SetID desc", pageSize, offset)
}

func SelectActiveSet() (*Set, error) {
	sets, err := SelectSetsOrdered("Status='"+SetStatusActive+"'", "StartedAt desc")
	if err != nil || len(sets) == 0 {
		return nil, err
	}
	return &sets[0], nil
}

func InsertRun(entity *Run) error {
	entity.RunID = commonutil.GetNewGuid()
	return databaseutil.Insert[Run]("PostgresBackupRun", *entity)
}

func UpdateRun(entity Run) error {
	return databaseutil.Update[Run]("PostgresBackupRun", entity, "RunID")
}

func SelectRuns(setID string) ([]Run, error) {
	return databaseutil.SelectListWithOrder[Run]("PostgresBackupRun", "SetID='"+setID+"'", "StartedAt asc")
}

func CountRuns() (int, error) {
	return databaseutil.SelectCount("PostgresBackupRun", "1=1")
}

func SelectRunsPage(pageIndex, pageSize int) ([]Run, error) {
	offset := (pageIndex - 1) * pageSize
	return databaseutil.SelectListWithOrderAndPage[Run]("PostgresBackupRun", "1=1", "StartedAt desc, RunID desc", pageSize, offset)
}

func SelectRun(runID string) (*Run, error) {
	return databaseutil.SelectOne[Run]("PostgresBackupRun", "RunID", runID)
}

func LastSuccessfulRunAny(setID string) (*Run, error) {
	runs, err := databaseutil.SelectListWithOrder[Run]("PostgresBackupRun", "SetID='"+setID+"' and Status='"+RunStatusSuccess+"'", "FinishedAt desc")
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

func LastSuccessfulRunByType(runType string) (*Run, error) {
	runs, err := databaseutil.SelectListWithOrder[Run]("PostgresBackupRun", "Type='"+runType+"' and Status='"+RunStatusSuccess+"'", "FinishedAt desc")
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

func InsertTablespace(entity *Tablespace) {
	databaseutil.Insert[Tablespace]("PostgresBackupTablespace", *entity)
}

func SelectTablespaces(runID string) ([]Tablespace, error) {
	return databaseutil.SelectList[Tablespace]("PostgresBackupTablespace", "RunID='"+runID+"'")
}

// Complete commits a verified backup and activates a new full chain atomically.
func Complete(set *Set, run *Run, extra ...backupjobs.Statement) error {
	statements := extra
	if run.Type == RunTypeFull {
		set.Status = SetStatusActive
		statements = append(statements, backupjobs.Statement{SQL: "UPDATE PostgresBackupSet SET Status='completed' WHERE Status='active' AND SetID<>?", Args: []any{set.SetID}})
	}
	r, err := backupjobs.UpdateStatement("PostgresBackupRun", *run, "RunID")
	if err != nil {
		return err
	}
	st, err := backupjobs.UpdateStatement("PostgresBackupSet", *set, "SetID")
	if err != nil {
		return err
	}
	return backupjobs.Commit(append(statements, r, st))
}
