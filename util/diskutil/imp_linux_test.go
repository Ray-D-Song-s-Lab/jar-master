//go:build linux

package diskutil

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestFreeLinux(t *testing.T) {
	dir := t.TempDir()
	space, err := Free(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !space.Checked {
		t.Fatal("expected the directory filesystem to be checked on Linux")
	}
	if _, err := Free(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected an error for a missing path, got %v", err)
	}
}
