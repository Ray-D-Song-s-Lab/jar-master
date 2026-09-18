package mysqlbackuputil

import (
	"errors"
	"testing"
)

func TestSnapshotForFiltersJobFamily(t *testing.T) {
	var state JobState
	if !state.TryBegin("mysql-full") {
		t.Fatal("expected MySQL job to start")
	}
	state.SetMessage("执行全量备份")
	busyKind, startedAt, busyMessage := state.BusyDetails()
	if busyKind != "mysql-full" || startedAt.IsZero() || busyMessage != "执行全量备份" {
		t.Fatalf("busy details = %q, %v, %q", busyKind, startedAt, busyMessage)
	}

	busy, kind, message, lastError := state.SnapshotFor("mysql-")
	if !busy || kind != "full" || message != "执行全量备份" || lastError != "" {
		t.Fatalf("MySQL snapshot = %v, %q, %q, %q", busy, kind, message, lastError)
	}
	busy, kind, message, _ = state.SnapshotFor("postgres-")
	if busy || kind != "" || message != "" {
		t.Fatalf("PostgreSQL snapshot unexpectedly exposed MySQL job: %v, %q, %q", busy, kind, message)
	}

	state.Finish(errors.New("backup failed"))
	_, _, _, lastError = state.SnapshotFor("mysql-")
	if lastError != "backup failed" {
		t.Fatalf("MySQL last error = %q", lastError)
	}
	_, _, _, lastError = state.SnapshotFor("postgres-")
	if lastError != "" {
		t.Fatalf("PostgreSQL unexpectedly exposed MySQL error: %q", lastError)
	}
}
