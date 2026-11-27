package appservice

import (
	"context"
	"jarmaster-go/db/mysqlbackup"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkerRecoveryPreservesResultsAndBlocksInterruptedRestore(t *testing.T) {
	old, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}
	if err := backupjobs.Init(); err != nil {
		t.Fatal(err)
	}
	cfg := configutil.GetMySQLBackupConfig()
	cfg.Enabled = true
	// Recovery does not need a database server or systemd.
	t1, err := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "delete", RequestID: "one"}, true)
	if err != nil {
		t.Fatal(err)
	}
	t1.Status = "running"
	if err = backupjobs.Save(t1); err != nil {
		t.Fatal(err)
	}
	if err = recoverBackupTasks("mysql"); err != nil {
		t.Fatal(err)
	}
	got, _ := backupjobs.Get(t1.ID)
	if got.Status != "interrupted" {
		t.Fatal(got.Status)
	}
	t2, err := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "restore", RequestID: "two"}, true)
	if err != nil {
		t.Fatal(err)
	}
	t2.Status = "running"
	backupjobs.Save(t2)
	if err = recoverBackupTasks("mysql"); err != nil {
		t.Fatal(err)
	}
	got, _ = backupjobs.Get(t2.ID)
	if got.Status != "recovery_required" {
		t.Fatal(got.Status)
	}
	if _, err = backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "delete"}, true); err == nil {
		t.Fatal("restore recovery did not block")
	}
	if err = recoverBackupTasks("mysql"); err != nil {
		t.Fatal(err)
	}
	got, _ = backupjobs.Get(t2.ID)
	if got.Status != "recovery_required" {
		t.Fatal("repeated startup cleared recovery")
	}
	if err = backupjobs.Acknowledge("mysql", t2.ID); err != nil {
		t.Fatal(err)
	}
	t3, err := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "delete", RequestID: "three"}, true)
	if err != nil {
		t.Fatal(err)
	}
	backupjobs.SetCurrent(&t3)
	if err = backupjobs.Commit([]backupjobs.Statement{{SQL: "UPDATE MySQLBackupSet SET Status='completed' WHERE SetID='no-such-set'"}}); err != nil {
		t.Fatal(err)
	}
	backupjobs.SetCurrent(nil)
	if err = recoverBackupTasks("mysql"); err != nil {
		t.Fatal(err)
	}
	got, _ = backupjobs.Get(t3.ID)
	if got.Status != "succeeded" {
		t.Fatal(got.Status)
	}
	oldSet := &mysqlbackup.Set{SetID: "old", Status: "active", FullCompletedAt: "2026-11-26"}
	newSet := &mysqlbackup.Set{SetID: "new", Status: "creating", FullCompletedAt: "2026-11-27"}
	if err = mysqlbackup.InsertSet(oldSet); err != nil {
		t.Fatal(err)
	}
	if err = mysqlbackup.InsertSet(newSet); err != nil {
		t.Fatal(err)
	}
	run := &mysqlbackup.Run{SetID: newSet.SetID, Type: "full", Status: "success"}
	if err = mysqlbackup.InsertRun(run); err != nil {
		t.Fatal(err)
	}
	task4, err := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "delete", RequestID: "four"}, true)
	if err != nil {
		t.Fatal(err)
	}
	backupjobs.SetCurrent(&task4)
	c, _ := databaseutil.GetConnection()
	if _, err = c.Exec("CREATE TRIGGER fail_new_chain BEFORE UPDATE ON MySQLBackupSet WHEN NEW.SetID='new' BEGIN SELECT RAISE(ABORT,'injected commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	if err = mysqlbackup.Complete(newSet, run); err == nil {
		t.Fatal("commit unexpectedly succeeded")
	}
	oldAfter, _ := mysqlbackup.SelectSet("old")
	if oldAfter.Status != "active" {
		t.Fatal("old chain closed before new committed")
	}
	c.Exec("DROP TRIGGER fail_new_chain")
	backupjobs.SetCurrent(nil)
	if err = recoverBackupTasks("mysql"); err != nil {
		t.Fatal(err)
	}
	oldAfter, _ = mysqlbackup.SelectSet("old")
	newAfter, _ := mysqlbackup.SelectSet("new")
	if oldAfter.Status != "completed" || newAfter.Status != "active" {
		t.Fatalf("replayed chain: %s %s", oldAfter.Status, newAfter.Status)
	}

}

// A separate process continues executing independently of an HTTP/request process.
func TestIndependentWorkerProcess(t *testing.T) {
	dir := os.Getenv("BACKUP_WORKER_FIXTURE")
	if dir == "" {
		t.Skip("worker subprocess")
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	configutil.Init()
	if err := databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}
	if err := backupjobs.Init(); err != nil {
		t.Fatal(err)
	}
	workerTaskExecutor = func(task *backupjobs.Task) error {
		task.Status = "running"
		if err := backupjobs.Save(*task); err != nil {
			return err
		}
		for {
			if _, err := os.Stat("release-task"); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return backupjobs.Finish(task, nil)
	}
	if err := RunBackupWorker(context.Background(), "mysql"); err != nil {
		t.Fatal(err)
	}
}
func TestWorkerRunsWithoutManagementServer(t *testing.T) {
	if os.Getenv("BACKUP_WORKER_FIXTURE") != "" {
		t.Skip("parent only")
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "run/resources"), 0700)
	config := []byte("mysql:\n  backup:\n    enabled: false\npostgres:\n  backup:\n    enabled: false\n")
	os.WriteFile(filepath.Join(dir, "run/resources/application.yml"), config, 0600)
	os.WriteFile(filepath.Join(dir, "run/resources/application-custom.yml"), config, 0600)
	cmd := exec.Command(os.Args[0], "-test.run=^TestIndependentWorkerProcess$")
	cmd.Env = append(os.Environ(), "BACKUP_WORKER_FIXTURE="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	// Use a second submitting process: it exits while the independent worker runs.
	submitter := exec.Command(os.Args[0], "-test.run=^TestWorkerSubmitter$")
	submitter.Env = append(os.Environ(), "BACKUP_SUBMITTER_FIXTURE="+dir)
	if out, err := submitter.CombinedOutput(); err != nil {
		t.Fatalf("submitter: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "release-task"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(filepath.Join(dir, "task-finished"))
		if string(data) == "succeeded" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("worker did not complete after submitter exited")
}
func TestWorkerSubmitter(t *testing.T) {
	dir := os.Getenv("BACKUP_SUBMITTER_FIXTURE")
	if dir == "" {
		t.Skip("submitter subprocess")
	}
	os.Chdir(dir)
	configutil.Init()
	if err := databaseutil.InitDataBase(); err != nil {
		t.Fatal(err)
	}
	if err := backupjobs.Init(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !backupjobs.Available("mysql") {
		if time.Now().After(deadline) {
			t.Fatal("worker did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	task, err := backupjobs.Submit(backupjobs.Request{Engine: "mysql", Action: "delete"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for {
		current, e := backupjobs.Get(task.ID)
		if e != nil {
			t.Fatal(e)
		}
		if current.Status == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not claim task")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Observe completion independently, without keeping the submitting request alive.
	observer := exec.Command(os.Args[0], "-test.run=^TestWorkerObserver$")
	observer.Env = append(os.Environ(), "BACKUP_OBSERVER_FIXTURE="+dir, "BACKUP_OBSERVER_TASK="+task.ID)
	if err := observer.Start(); err != nil {
		t.Fatal(err)
	}
	observer.Process.Release()
}
func TestWorkerObserver(t *testing.T) {
	dir := os.Getenv("BACKUP_OBSERVER_FIXTURE")
	if dir == "" {
		t.Skip("observer subprocess")
	}
	os.Chdir(dir)
	databaseutil.InitDataBase()
	backupjobs.Init()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		task, err := backupjobs.Get(os.Getenv("BACKUP_OBSERVER_TASK"))
		if err == nil && task.Status == "succeeded" {
			os.WriteFile("task-finished", []byte(task.Status), 0600)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("completion timeout")
}
