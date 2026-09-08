package nginxfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateNginxDirectory(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0755); err != nil {
		t.Fatal(err)
	}
	for _, currentPath := range []string{root, nested} {
		if err := createNginxDirectory(currentPath, "assets"); err != nil {
			t.Fatalf("createNginxDirectory(%q) = %v", currentPath, err)
		}
		if info, err := os.Stat(filepath.Join(currentPath, "assets")); err != nil || !info.IsDir() {
			t.Fatalf("created directory stat = %v, info = %v", err, info)
		}
	}
}

func TestCreateNginxDirectoryRejectsInvalidNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"", " ", ".", "..", "../outside", "nested/folder", `nested\\folder`} {
		if err := createNginxDirectory(root, name); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("createNginxDirectory(%q) error = %v, want invalid name", name, err)
		}
	}
}

func TestResolvePrefixClampsOutsideNginxRoot(t *testing.T) {
	root := t.TempDir()
	if got := resolvePrefix(root, "../outside"); got != root {
		t.Fatalf("resolvePrefix outside root = %q, want %q", got, root)
	}
}
