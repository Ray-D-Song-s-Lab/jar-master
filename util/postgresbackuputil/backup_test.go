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
