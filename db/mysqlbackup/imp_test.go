package mysqlbackup

import (
	"fmt"
	"os"
	"testing"

	"jarmaster-go/util/databaseutil"
)

func TestLastSuccessfulRunByType(t *testing.T) {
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

	set := &Set{
		StartedAt: "2026-08-01T02:00:00Z",
		Status:    SetStatusActive,
		Platform:  "linux",
		BackupDir: dir,
	}
	InsertSet(set)

	fullRun := &Run{
		SetID:      set.SetID,
		Type:       RunTypeFull,
		Status:     RunStatusSuccess,
		StartedAt:  "2026-08-10T02:00:00Z",
		FinishedAt: "2026-08-10T02:05:00Z",
	}
	InsertRun(fullRun)

	incRun := &Run{
		SetID:      set.SetID,
		Type:       RunTypeIncremental,
		Status:     RunStatusSuccess,
		StartedAt:  "2026-08-10T02:10:00Z",
		FinishedAt: "2026-08-10T02:11:00Z",
	}
	InsertRun(incRun)

	gotFull, err := LastSuccessfulRunByType(RunTypeFull)
	if err != nil || gotFull == nil || gotFull.FinishedAt != fullRun.FinishedAt {
		t.Fatalf("full run: err=%v got=%v", err, gotFull)
	}

	gotInc, err := LastSuccessfulRunByType(RunTypeIncremental)
	if err != nil || gotInc == nil || gotInc.FinishedAt != incRun.FinishedAt {
		t.Fatalf("incremental run: err=%v got=%v", err, gotInc)
	}

	for day := 2; day <= 12; day++ {
		extraSet := &Set{
			StartedAt: fmt.Sprintf("2026-08-%02dT02:00:00Z", day),
			Status:    SetStatusCompleted,
			Platform:  "linux",
			BackupDir: dir,
		}
		InsertSet(extraSet)
	}
	setTotal, err := CountSets()
	if err != nil || setTotal != 12 {
		t.Fatalf("set total: err=%v total=%d", err, setTotal)
	}
	firstSetPage, err := SelectSetsPage(1, 10)
	if err != nil || len(firstSetPage) != 10 || firstSetPage[0].StartedAt != "2026-08-12T02:00:00Z" {
		t.Fatalf("first set page: err=%v len=%d first=%v", err, len(firstSetPage), firstSetPage)
	}
	lastSetPage, err := SelectSetsPage(2, 10)
	if err != nil || len(lastSetPage) != 2 || lastSetPage[1].StartedAt != "2026-08-01T02:00:00Z" {
		t.Fatalf("last set page: err=%v len=%d last=%v", err, len(lastSetPage), lastSetPage)
	}
	emptySetPage, err := SelectSetsPage(3, 10)
	if err != nil || len(emptySetPage) != 0 {
		t.Fatalf("out-of-range set page: err=%v len=%d", err, len(emptySetPage))
	}

	for day := 11; day <= 20; day++ {
		InsertRun(&Run{
			SetID:     set.SetID,
			Type:      RunTypeIncremental,
			Status:    RunStatusSuccess,
			StartedAt: fmt.Sprintf("2026-08-%02dT02:10:00Z", day),
		})
	}
	runTotal, err := CountRuns()
	if err != nil || runTotal != 12 {
		t.Fatalf("run total: err=%v total=%d", err, runTotal)
	}
	firstRunPage, err := SelectRunsPage(1, 10)
	if err != nil || len(firstRunPage) != 10 || firstRunPage[0].StartedAt != "2026-08-20T02:10:00Z" {
		t.Fatalf("first run page: err=%v len=%d first=%v", err, len(firstRunPage), firstRunPage)
	}
	lastRunPage, err := SelectRunsPage(2, 10)
	if err != nil || len(lastRunPage) != 2 || lastRunPage[1].StartedAt != "2026-08-10T02:00:00Z" {
		t.Fatalf("last run page: err=%v len=%d last=%v", err, len(lastRunPage), lastRunPage)
	}
	emptyRunPage, err := SelectRunsPage(3, 10)
	if err != nil || len(emptyRunPage) != 0 {
		t.Fatalf("out-of-range run page: err=%v len=%d", err, len(emptyRunPage))
	}
}
