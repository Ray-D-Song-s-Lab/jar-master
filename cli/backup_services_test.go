package cli

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedBackupSource(t *testing.T) {
	oldFS, oldRoot := embeddedWorkerFS, embeddedWorkerRoot
	t.Cleanup(func() { embeddedWorkerFS, embeddedWorkerRoot = oldFS, oldRoot })
	root := t.TempDir()
	name := "backup-worker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	asset := path.Join("assets", "backup-worker", runtime.GOOS+"-"+runtime.GOARCH, name)
	payload := []byte("current embedded worker")
	SetEmbeddedBackupWorker(fstest.MapFS{asset: &fstest.MapFile{Data: payload}}, "assets")
	// An obsolete adjacent download must not override the embedded version.
	if err := os.WriteFile(filepath.Join(root, name), []byte("old adjacent worker"), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := embeddedBackupSource(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(source)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("payload=%q err=%v", got, err)
	}
	if !strings.HasPrefix(source, filepath.Join(root, "run", "backup-worker", "releases")) {
		t.Fatalf("unsafe worker location: %s", source)
	}
	// Missing/mismatched platform assets fail rather than using an old download.
	SetEmbeddedBackupWorker(fstest.MapFS{}, "assets")
	if _, err := embeddedBackupSource(root); err == nil || !strings.Contains(err.Error(), runtime.GOOS+"/"+runtime.GOARCH) {
		t.Fatalf("missing-platform error: %v", err)
	}
	SetEmbeddedBackupWorker(nil, "")
	if _, err := embeddedBackupSource(root); err == nil {
		t.Fatal("accepted a build without embedded worker")
	}
}
