package postgresbackuputil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestManifestV2RoundTripAndTargetMismatch(t *testing.T) {
	root := t.TempDir()
	setRoot := filepath.Join(root, "set")
	target := dbutil.Target{Host: "db.example.com", Port: "5432", User: "backup", TLSMode: "required"}
	value := NewBackupManifest("linux", "auto", target, "123", "jarmaster_set", "17.10")
	value.Runs = append(value.Runs, ManifestRunFromResult("run-1", "full", setRoot, BackupResult{Path: filepath.Join(setRoot, "full"), ManifestPath: filepath.Join(setRoot, "full", "backup_manifest"), SystemIdentifier: "123"}))
	if err := WriteBackupManifest(setRoot, value); err != nil {
		t.Fatal(err)
	}
	got, err := ReadBackupManifest(setRoot)
	if err != nil || got.Version != ManifestVersion || got.Source.TLSMode != "required" || len(got.Runs) != 1 {
		t.Fatalf("manifest = %+v, err=%v", got, err)
	}
	if CheckBackupTarget(setRoot, target) != nil {
		t.Fatal("matching target reported as mismatch")
	}
	if mismatch := CheckBackupTarget(setRoot, dbutil.Target{Host: "other.example.com", Port: "5432", User: "backup", TLSMode: "required"}); mismatch == nil || mismatch.Source.Host != "db.example.com" {
		t.Fatalf("mismatch = %+v", mismatch)
	}
	if _, err := os.Stat(ManifestPath(setRoot)); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreInstructionsDoNotContainPassword(t *testing.T) {
	root := t.TempDir()
	setRoot := filepath.Join(root, "set")
	target := dbutil.Target{Host: "db.example.com", Port: "5432", User: "backup", Password: "secret-not-in-script"}
	manifest := NewBackupManifest("windows", "physical", target, "123", "", "17.10")
	manifest.Runs = append(manifest.Runs, BackupManifestRun{Type: "full", Path: "full"})
	if err := WriteBackupManifest(setRoot, manifest); err != nil {
		t.Fatal(err)
	}
	if err := EnsureRestoreInstructions(setRoot, "set", ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"restore-instructions.sh", "restore-instructions.ps1"} {
		data, err := os.ReadFile(filepath.Join(setRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) == "" || strings.Contains(string(data), target.Password) {
			t.Fatalf("%s contains a password", name)
		}
	}
	sh, err := os.ReadFile(filepath.Join(setRoot, "restore-instructions.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sh), `WAL_DIR="$SET_ROOT/wal"`) {
		t.Fatalf("remote restore script should use set-scoped WAL dir: %s", sh)
	}
	ps1, err := os.ReadFile(filepath.Join(setRoot, "restore-instructions.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ps1), `$RestoreWalDir = $WalDir.Replace('\', '\\')`) {
		t.Fatalf("Windows PowerShell restore script should escape native WAL path separators: %s", ps1)
	}
	if !strings.Contains(string(ps1), `$RestoreWalDir\\%f`) {
		t.Fatalf("Windows PowerShell restore command should preserve native WAL path separators: %s", ps1)
	}
}
