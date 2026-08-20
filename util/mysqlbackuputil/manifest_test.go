package mysqlbackuputil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupManifestRoundTrip(t *testing.T) {
	root := t.TempDir()
	manifest := NewBackupManifest("windows", "full/dump.sql.gz", true, BinlogCoordinate{File: "mysql-bin.000123", Position: "456"})
	manifest.ArchivedFiles = []ArchivedBinlog{{Name: "mysql-bin.000125"}, {Name: "mysql-bin.000124"}}
	if err := WriteBackupManifest(root, manifest); err != nil {
		t.Fatal(err)
	}
	got, err := ReadBackupManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Baseline.File != manifest.Baseline.File || got.Baseline.Position != manifest.Baseline.Position {
		t.Fatalf("baseline = %#v", got.Baseline)
	}
	if len(got.ArchivedFiles) != 2 || got.ArchivedFiles[0].Name != "mysql-bin.000124" {
		t.Fatalf("archived files = %#v", got.ArchivedFiles)
	}
}

func TestSHA256File(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup")
	if err := os.WriteFile(path, []byte("jarmaster"), 0600); err != nil {
		t.Fatal(err)
	}
	checksum, size, err := SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	if size != 9 || checksum != "106ed0bf4a7513f9e95081d0b516aaf10a49892e834a631a6623f13cf4997e44" {
		t.Fatalf("checksum=%s size=%d", checksum, size)
	}
}
