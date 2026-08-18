package mysqlbackup

import (
	"os"
	"testing"
	"time"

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
		StartedAt: time.Now().Format(time.RFC3339),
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
}
