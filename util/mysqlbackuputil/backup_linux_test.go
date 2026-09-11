//go:build linux

package mysqlbackuputil

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestPXBCommandErrorIncludesStderr(t *testing.T) {
	err := pxbCommandError(errors.New("exit status 1"), []string{"permission denied", "backup failed"})
	if !strings.Contains(err.Error(), "exit status 1") || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunFullBackupUsesSemanticPXBCommand(t *testing.T) {
	previous := pxbCommandRunner
	t.Cleanup(func() { pxbCommandRunner = previous })
	var got []string
	pxbCommandRunner = func(_ func(string), args ...string) (pxbCLIResult, error) {
		got = append([]string(nil), args...)
		return pxbCLIResult{SizeBytes: 42, ToLSN: "123", BinlogFile: "mysql-bin.000001", BinlogPosition: "4"}, nil
	}

	setRoot := filepath.Join(t.TempDir(), "set")
	result, err := RunFullBackup(dbutil.Target{Host: "127.0.0.1", Port: "3306", User: "root"}, setRoot, true, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Path != FullDir(setRoot) || result.SizeBytes != 42 || result.ToLSN != "123" {
		t.Fatalf("result = %#v", result)
	}
	joined := strings.Join(got, " ")
	for _, want := range []string{"--backup-dir " + setRoot, "--throttle-mbps 100", "--compress", "backup-full"} {
		if !strings.Contains(joined, want) {
			t.Errorf("command %q is missing %q", joined, want)
		}
	}
}

func TestRunIncrementalBackupUsesBaseRunID(t *testing.T) {
	previous := pxbCommandRunner
	t.Cleanup(func() { pxbCommandRunner = previous })
	var got []string
	pxbCommandRunner = func(_ func(string), args ...string) (pxbCLIResult, error) {
		got = append([]string(nil), args...)
		return pxbCLIResult{}, nil
	}

	setRoot := filepath.Join(t.TempDir(), "set")
	_, err := RunIncrementalBackup(dbutil.Target{Host: "127.0.0.1", Port: "3306", User: "root"}, setRoot, IncrementalDir(setRoot, "previous"), "next", false, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, "--base-run-id previous") || !strings.Contains(joined, "--run-id next") || !strings.HasSuffix(joined, "backup-incremental") {
		t.Fatalf("unexpected command: %q", joined)
	}
}
