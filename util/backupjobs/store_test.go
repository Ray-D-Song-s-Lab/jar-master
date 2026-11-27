package backupjobs

import (
	"errors"
	"jarmaster-go/util/databaseutil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestStoreProcess(t *testing.T) {
	dir := os.Getenv("BACKUP_QUEUE_TEST_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if err := databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	_, err := Submit(Request{Engine: os.Getenv("BACKUP_QUEUE_ENGINE"), Action: "delete", RequestID: "cross-process", SetID: "test"}, true)
	// Exactly one submitter wins; another gets the same idempotent task or busy.
	if err != nil && err.Error() != "已有备份、恢复或清理任务，请等待完成或处理恢复现场" {
		t.Fatal(err)
	}
}
func TestDurableQueueAndOutcomeReplay(t *testing.T) {
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err = databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}
	if err = Init(); err != nil {
		t.Fatal(err)
	}
	c, _ := databaseutil.GetConnection()
	var mode string
	if err = c.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal=%s err=%v", mode, err)
	}
	var timeout int
	c.QueryRow("PRAGMA busy_timeout").Scan(&timeout)
	if timeout != 5000 {
		t.Fatalf("timeout=%d", timeout)
	}
	if _, err = Submit(Request{Engine: "mysql", Action: "delete"}, false); err == nil {
		t.Fatal("accepted without worker")
	}
	if err = Heartbeat(Worker{Engine: "mysql"}); err != nil {
		t.Fatal(err)
	}
	first, err := Submit(Request{Engine: "mysql", Action: "delete", SetID: "a", RequestID: "same"}, false)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := Submit(first.Request, false)
	if err != nil || duplicate.ID != first.ID {
		t.Fatalf("idempotency: %+v %v", duplicate, err)
	}
	changed := first.Request
	changed.SetID = "b"
	if _, err = Submit(changed, false); err == nil {
		t.Fatal("reused request key for a different payload")
	}
	if _, err = Submit(Request{Engine: "mysql", Action: "delete", RequestID: "other"}, true); err == nil {
		t.Fatal("concurrent same-engine task")
	}
	pg, err := Submit(Request{Engine: "postgres", Action: "delete", RequestID: "parallel"}, true)
	if err != nil {
		t.Fatalf("cross-engine task: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, e := os.Stat(filepath.Join(Directory(first.ID), "config.json"))
		if e != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("snapshot permissions: %v %v", info, e)
		}
	}
	if err = Finish(&pg, nil); err != nil {
		t.Fatal(err)
	}
	first.Status = "running"
	if err = Save(first); err != nil {
		t.Fatal(err)
	}
	first.Action = "full"
	SetCurrent(&first)
	if err = StageFile("manifest.json", []byte("verified manifest")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat("manifest.json"); !os.IsNotExist(err) {
		t.Fatal("published manifest before commit")
	}
	if data, err := ReadFile("manifest.json"); err != nil || string(data) != "verified manifest" {
		t.Fatalf("staged read: %s %v", data, err)
	}
	defer SetCurrent(nil)
	// A verified result survives a database failure without rerunning tools.
	statements := []Statement{{SQL: "INSERT OR REPLACE INTO Outcome(id,value) VALUES(?,?)", Args: []any{"result", "verified"}}}
	if err = Commit(statements); err == nil {
		t.Fatal("expected missing outcome table")
	}
	recovered, err := Get(first.ID)
	if err != nil || recovered.Status != "finalizing" {
		t.Fatalf("phase: %+v %v", recovered, err)
	}
	if !JournalExists(first.ID) {
		t.Fatal("lost durable outcome")
	}
	if _, err = c.Exec("CREATE TABLE Outcome(id TEXT PRIMARY KEY,value TEXT)"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = Replay(recovered); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	c.QueryRow("SELECT count(*) FROM Outcome").Scan(&count)
	if count != 1 {
		t.Fatalf("replay duplicated outcome: %d", count)
	}
	recovered.Error = "previous commit failure"
	if err = Finish(&recovered, nil); err != nil {
		t.Fatal(err)
	}
	if recovered.Error != "" {
		t.Fatal("successful replay retained an old error")
	}
	if _, err = os.Stat(filepath.Join(Directory(first.ID), "config.json")); !os.IsNotExist(err) {
		t.Fatal("credentials retained after completion")
	}
	restore, err := Submit(Request{Engine: "mysql", Action: "restore", RequestID: "restore"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = Finish(&restore, errors.New("interrupted")); err != nil {
		t.Fatal(err)
	}
	if restore.Status != "recovery_required" {
		t.Fatal(restore.Status)
	}
	if _, err = Submit(Request{Engine: "mysql", Action: "delete"}, true); err == nil {
		t.Fatal("accepted work during recovery")
	}
	if err = Acknowledge("mysql", restore.ID); err != nil {
		t.Fatal(err)
	}
	// Independent OS processes share the same SQLite uniqueness boundary.
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestStoreProcess$")
			cmd.Env = append(os.Environ(), "BACKUP_QUEUE_TEST_DIR="+dir, "BACKUP_QUEUE_ENGINE=mysql")
			out, e := cmd.CombinedOutput()
			if e != nil {
				errs <- errors.New(string(out))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	tasks, err := Tasks("mysql", true)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("active tasks: %d %v", len(tasks), err)
	}
	if err = Heartbeat(Worker{Engine: "mysql", Error: "stopped"}); err != nil {
		t.Fatal(err)
	}
	if Available("mysql") {
		t.Fatal("stopped worker available")
	}
	if err = Progress(tasks[0].ID, "uploading"); err != nil {
		t.Fatal(err)
	}
	progress, _ := Get(tasks[0].ID)
	if progress.Message != "uploading" {
		t.Fatal(progress)
	}
	_ = time.Second
}
