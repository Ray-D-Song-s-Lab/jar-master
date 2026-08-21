package mysqlbackuputil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestBackupManifestRoundTrip(t *testing.T) {
	root := t.TempDir()
	manifest := NewLogicalBackupManifest("linux", dbutil.Target{Host: "db.example.com", Port: "3306", User: "backup", TLSMode: "disabled"}, "full/dump.sql.gz", true, BinlogCoordinate{File: "mysql-bin.000123", Position: "456"})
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
	if got.Format != "logical" || got.Source.Host != "db.example.com" {
		t.Fatalf("source = %#v format=%q", got.Source, got.Format)
	}
}

func TestReadLegacyV1Manifest(t *testing.T) {
	root := t.TempDir()
	data, err := json.Marshal(map[string]any{
		"version":  1,
		"platform": "windows",
		"dump":     map[string]any{"path": "full/dump.sql", "compressed": false, "sha256": "x"},
		"baseline": map[string]string{"file": "mysql-bin.000001", "position": "4"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadBackupManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != "logical" || got.Version != 1 {
		t.Fatalf("manifest = %#v", got)
	}
}

func TestCheckBackupTarget(t *testing.T) {
	root := t.TempDir()
	manifest := NewLogicalBackupManifest("linux", dbutil.Target{Host: "db.example.com", Port: "3306", User: "backup"}, "full/dump.sql", false, BinlogCoordinate{File: "mysql-bin.000001", Position: "4"})
	if err := WriteBackupManifest(root, manifest); err != nil {
		t.Fatal(err)
	}
	if mismatch := CheckBackupTarget(root, dbutil.Target{Host: "db.example.com", Port: "3306", User: "backup"}); mismatch != nil {
		t.Fatalf("same target mismatch = %#v", mismatch)
	}
	if mismatch := CheckBackupTarget(root, dbutil.Target{Host: "other.example.com", Port: "3306", User: "backup"}); mismatch == nil {
		t.Fatal("different target was accepted")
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
