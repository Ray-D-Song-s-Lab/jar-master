package postgresbackuputil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestAndBackupChainPaths(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "backup_manifest")
	content := `{"System-Identifier":12345,"WAL-Ranges":[{"Start-LSN":"0/100","End-LSN":"0/200"}]}`
	if err := os.WriteFile(manifestPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := readManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.SystemIdentifier != "12345" || info.StartLSN != "0/100" || info.EndLSN != "0/200" {
		t.Fatalf("unexpected manifest info: %+v", info)
	}

	setRoot := SetRoot(root, "set-1")
	if !IsWithin(setRoot, FullDir(setRoot)) || IsWithin(setRoot, filepath.Join(root, "other")) {
		t.Fatal("backup path containment check failed")
	}
}

func TestWindowsManifestUsesSetScopedWALForInstructions(t *testing.T) {
	manifest := BackupManifest{Platform: "windows", Recovery: BackupRecoveryMetadata{Manual: false}}
	if got := restoreWALDirExpr(manifest); got != `"$SET_ROOT/wal"` {
		t.Fatalf("Windows restore WAL expression = %q", got)
	}
}

func TestWALCutoffFromBackupLabelAndPrune(t *testing.T) {
	dir := t.TempDir()
	label := filepath.Join(dir, "backup_label")
	if err := os.WriteFile(label, []byte("START WAL LOCATION: 1/200 (file 000000020000000100000002)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cutoff, err := WALCutoffFromBackupLabel(label)
	if err != nil || cutoff != "000000020000000100000002" {
		t.Fatalf("cutoff = %q, %v", cutoff, err)
	}
	walDir := filepath.Join(dir, "wal")
	if err := os.Mkdir(walDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"000000020000000100000001", cutoff, "000000020000000100000003", "00000002.history"} {
		if err := os.WriteFile(filepath.Join(walDir, name), []byte("wal"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := PruneWALBefore(walDir, cutoff); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{cutoff, "000000020000000100000003", "00000002.history"} {
		if _, err := os.Stat(filepath.Join(walDir, name)); err != nil {
			t.Fatalf("expected %s to remain: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(walDir, "000000020000000100000001")); !os.IsNotExist(err) {
		t.Fatalf("old WAL was not pruned: %v", err)
	}
}

func TestWALCutoffFromInvalidBackupLabelDoesNotPermitPruning(t *testing.T) {
	dir := t.TempDir()
	label := filepath.Join(dir, "backup_label")
	if err := os.WriteFile(label, []byte("START WAL LOCATION: 1/200\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := WALCutoffFromBackupLabel(label); err == nil {
		t.Fatal("expected invalid backup label error")
	}
}
