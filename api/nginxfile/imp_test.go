package nginxfile

import (
	"errors"
	"jarmaster-go/component/nginxsvc"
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
		if _, err := createNginxDirectory(currentPath, "assets"); err != nil {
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
		if _, err := createNginxDirectory(root, name); !errors.Is(err, os.ErrInvalid) {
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

func TestEnsureNginxContentReadableOnlyTouchesChrootWww(t *testing.T) {
	root := t.TempDir()
	wwwDir := filepath.Join(root, "www")
	certsDir := filepath.Join(root, "certs")
	if err := os.MkdirAll(wwwDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(certsDir, 0700); err != nil {
		t.Fatal(err)
	}
	wwwFile := filepath.Join(wwwDir, "app.apk")
	certFile := filepath.Join(certsDir, "private.key")
	if err := os.WriteFile(wwwFile, []byte("apk"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certFile, []byte("key"), 0600); err != nil {
		t.Fatal(err)
	}
	layout := nginxsvc.Layout{Mode: nginxsvc.ModeChroot, WwwDir: wwwDir}

	if err := ensureNginxContentReadableForLayout(rootCerts, layout, certFile); err != nil {
		t.Fatal(err)
	}
	assertMode(t, certFile, 0600)
	if err := ensureNginxContentReadableForLayout(rootWww, layout, wwwFile); err != nil {
		t.Fatal(err)
	}
	assertMode(t, wwwFile, 0644)
	if err := os.Chmod(wwwFile, 0600); err != nil {
		t.Fatal(err)
	}
	if err := ensureNginxContentReadableForLayout("unknown", layout, wwwFile); err != nil {
		t.Fatal(err)
	}
	assertMode(t, wwwFile, 0644)

	if err := os.Chmod(wwwFile, 0600); err != nil {
		t.Fatal(err)
	}
	layout.Mode = nginxsvc.ModeExternal
	if err := ensureNginxContentReadableForLayout(rootWww, layout, wwwFile); err != nil {
		t.Fatal(err)
	}
	assertMode(t, wwwFile, 0600)

	externalDir := t.TempDir()
	externalFile := filepath.Join(externalDir, "outside.apk")
	if err := os.WriteFile(externalFile, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(externalDir, filepath.Join(wwwDir, "outside")); err != nil {
		t.Fatal(err)
	}
	layout.Mode = nginxsvc.ModeChroot
	linkedPath := filepath.Join(wwwDir, "outside", "outside.apk")
	if err := ensureNginxContentReadableForLayout(rootWww, layout, linkedPath); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("symlink escape error = %v, want permission denied", err)
	}
	assertMode(t, externalFile, 0600)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s permissions = %04o, want %04o", path, got, want)
	}
}
