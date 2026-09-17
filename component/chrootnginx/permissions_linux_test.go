//go:build linux

package chrootnginx

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMakePublicReadable(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "private", "nested")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "app.apk")
	if err := os.WriteFile(file, []byte("apk"), 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(nested, "keep-owner-execute")
	if err := os.WriteFile(executable, []byte("script"), 0700); err != nil {
		t.Fatal(err)
	}

	external := filepath.Join(t.TempDir(), "external.apk")
	if err := os.WriteFile(external, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(root, "external-link")); err != nil {
		t.Fatal(err)
	}

	uid, gid := fileOwner(t, file)
	if err := MakePublicReadable(root); err != nil {
		t.Fatal(err)
	}

	assertPermissions(t, filepath.Join(root, "private"), 0755)
	assertPermissions(t, nested, 0755)
	assertPermissions(t, file, 0644)
	assertPermissions(t, executable, 0744)
	assertPermissions(t, external, 0600)
	gotUID, gotGID := fileOwner(t, file)
	if gotUID != uid || gotGID != gid {
		t.Fatalf("owner changed from %d:%d to %d:%d", uid, gid, gotUID, gotGID)
	}
}

func assertPermissions(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s permissions = %04o, want %04o", path, got, want)
	}
}

func fileOwner(t *testing.T, path string) (uint32, uint32) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("%s has unexpected stat type %T", path, info.Sys())
	}
	return stat.Uid, stat.Gid
}
