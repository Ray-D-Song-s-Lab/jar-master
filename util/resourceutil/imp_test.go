package resourceutil

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestExtractEmbeddedDirContinuesAfterWriteError(t *testing.T) {
	src := fstest.MapFS{
		"root/a.txt": {Data: []byte("a")},
		"root/b.txt": {Data: []byte("b")},
	}
	dst := t.TempDir()
	// Make a.txt unwritable as a file by putting a directory in its place.
	if err := os.MkdirAll(filepath.Join(dst, "a.txt"), 0755); err != nil {
		t.Fatal(err)
	}
	extractEmbeddedDir(src, "root", dst, false, false)
	got, err := os.ReadFile(filepath.Join(dst, "b.txt"))
	if err != nil {
		t.Fatalf("b.txt should still be extracted: %v", err)
	}
	if string(got) != "b" {
		t.Fatalf("b.txt = %q", got)
	}
}
