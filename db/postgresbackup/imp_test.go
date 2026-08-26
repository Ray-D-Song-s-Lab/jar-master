package postgresbackup

import (
	"fmt"
	"os"
	"testing"

	"jarmaster-go/util/databaseutil"
)

func TestBackupPagesOrderAndTotals(t *testing.T) {
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	if err := os.MkdirAll("run", 0755); err != nil {
		t.Fatal(err)
	}
	if err := databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}

	var setID string
	for day := 1; day <= 12; day++ {
		set := &Set{
			StartedAt: fmt.Sprintf("2026-08-%02dT02:00:00Z", day),
			Status:    SetStatusCompleted,
			BackupDir: dir,
		}
		InsertSet(set)
		if day == 1 {
			setID = set.SetID
		}
	}

	for day := 1; day <= 12; day++ {
		InsertRun(&Run{
			SetID:     setID,
			Type:      RunTypeFull,
			Status:    RunStatusSuccess,
			StartedAt: fmt.Sprintf("2026-08-%02dT03:00:00Z", day),
		})
	}

	setTotal, err := CountSets()
	if err != nil || setTotal != 12 {
		t.Fatalf("set total: err=%v total=%d", err, setTotal)
	}
	sets, err := SelectSetsPage(2, 10)
	if err != nil || len(sets) != 2 || sets[1].StartedAt != "2026-08-01T02:00:00Z" {
		t.Fatalf("set page: err=%v len=%d sets=%v", err, len(sets), sets)
	}
	emptySets, err := SelectSetsPage(3, 10)
	if err != nil || len(emptySets) != 0 {
		t.Fatalf("out-of-range set page: err=%v len=%d", err, len(emptySets))
	}

	runTotal, err := CountRuns()
	if err != nil || runTotal != 12 {
		t.Fatalf("run total: err=%v total=%d", err, runTotal)
	}
	runs, err := SelectRunsPage(1, 10)
	if err != nil || len(runs) != 10 || runs[0].StartedAt != "2026-08-12T03:00:00Z" {
		t.Fatalf("run page: err=%v len=%d runs=%v", err, len(runs), runs)
	}
	emptyRuns, err := SelectRunsPage(3, 10)
	if err != nil || len(emptyRuns) != 0 {
		t.Fatalf("out-of-range run page: err=%v len=%d", err, len(emptyRuns))
	}
}
