//go:build linux

package postgresbackuputil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestRemoteWrapperArgsUseTCPWithoutLocalDataDir(t *testing.T) {
	args := strings.Join(wrapperArgs(dbutil.Target{Host: "db.example.com", Port: "5432", User: "backup", TLSMode: "verify-identity", TLSCAFile: "/etc/ca.pem"}, "/var/backups/pg", "set-1"), " ")
	for _, want := range []string{"--remote", "--host db.example.com", "--port 5432", "--user backup", "--ssl-mode verify-full", "--ssl-ca-file /etc/ca.pem"} {
		if !strings.Contains(args, want) {
			t.Fatalf("wrapper args %q do not contain %q", args, want)
		}
	}
	if strings.Contains(args, "--data-dir") {
		t.Fatalf("remote wrapper args unexpectedly bind local data dir: %s", args)
	}
}

func TestLocalWrapperArgsKeepDataDir(t *testing.T) {
	args := strings.Join(wrapperArgs(dbutil.Target{Host: "127.0.0.1", Port: "5432", User: "postgres"}, "/var/backups/pg", "set-1"), " ")
	if strings.Contains(args, "--remote") || !strings.Contains(args, "--data-dir") || !strings.Contains(args, "--ssl-mode disable") {
		t.Fatalf("local wrapper args = %s", args)
	}
}

func TestSyncWALDirsRemovesSourceWhenDestinationAlreadyMatches(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	name := "000000020000000100000001"
	for _, dir := range []string{source, destination} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	previous := chownWALTree
	chownWALTree = func(string) error { return nil }
	t.Cleanup(func() { chownWALTree = previous })
	if err := syncWALDirs(source, destination, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(source, name)); !os.IsNotExist(err) {
		t.Fatalf("source WAL remains: %v", err)
	}
}

func TestSyncWALDirsCopiesThenRemovesSource(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	name := "000000020000000100000001"
	if err := os.WriteFile(filepath.Join(source, name), []byte("new wal"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := chownWALTree
	chownWALTree = func(string) error { return nil }
	t.Cleanup(func() { chownWALTree = previous })
	if err := syncWALDirs(source, destination, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(source, name)); !os.IsNotExist(err) {
		t.Fatalf("source WAL remains: %v", err)
	}
	contents, err := os.ReadFile(filepath.Join(destination, name))
	if err != nil || string(contents) != "new wal" {
		t.Fatalf("destination WAL = %q, %v", contents, err)
	}
}

func TestSyncWALDirsKeepsSourceOnMismatchedDestination(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	name := "000000020000000100000001"
	if err := os.WriteFile(filepath.Join(source, name), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, name), []byte("dest"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syncWALDirs(source, destination, nil); err == nil {
		t.Fatal("expected mismatched WAL error")
	}
	if _, err := os.Stat(filepath.Join(source, name)); err != nil {
		t.Fatalf("source WAL was removed: %v", err)
	}
}

func TestSyncWALDirsKeepsSourceWhenCopyFails(t *testing.T) {
	source := t.TempDir()
	destination := filepath.Join(t.TempDir(), "not-a-directory")
	name := "000000020000000100000001"
	if err := os.WriteFile(filepath.Join(source, name), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syncWALDirs(source, destination, nil); err == nil {
		t.Fatal("expected copy error")
	}
	if _, err := os.Stat(filepath.Join(source, name)); err != nil {
		t.Fatalf("source WAL was removed: %v", err)
	}
}

func TestSyncWALDirsDoesNotHashMatchingSize(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	name := "000000020000000100000001"
	for _, dir := range []string{source, destination} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	previousHash := sha256File
	sha256File = func(string) (string, error) { return "", errors.New("must not hash") }
	t.Cleanup(func() { sha256File = previousHash })
	previousChown := chownWALTree
	chownWALTree = func(string) error { return nil }
	t.Cleanup(func() { chownWALTree = previousChown })
	if err := syncWALDirs(source, destination, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSyncWALDirsKeepsSourcesWhenOwnershipUpdateFails(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	name := "000000020000000100000001"
	if err := os.WriteFile(filepath.Join(source, name), []byte("wal"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := chownWALTree
	chownWALTree = func(string) error { return errors.New("chown failed") }
	t.Cleanup(func() { chownWALTree = previous })
	if err := syncWALDirs(source, destination, nil); err == nil {
		t.Fatal("expected ownership error")
	}
	if _, err := os.Stat(filepath.Join(source, name)); err != nil {
		t.Fatalf("source WAL was removed: %v", err)
	}
}
