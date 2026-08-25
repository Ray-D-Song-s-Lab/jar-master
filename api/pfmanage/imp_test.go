package pfmanage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePfDirKeepsRequestsInsideProjectRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "lib"), 0755); err != nil {
		t.Fatal(err)
	}

	if got, err := resolvePfDir(root, "lib"); err != nil || got != filepath.Join(root, "lib") {
		t.Fatalf("resolvePfDir(lib) = %q, %v", got, err)
	}
	for _, prefix := range []string{"..", "../outside", filepath.Join("lib", "..", "..")} {
		if _, err := resolvePfDir(root, prefix); err == nil {
			t.Errorf("resolvePfDir(%q) unexpectedly succeeded", prefix)
		}
	}
}

func TestResolvePfDirRejectsSymlinkOutsideProjectRoot(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("symlink permissions vary on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if _, err := resolvePfDir(root, "linked"); err == nil {
		t.Fatal("resolvePfDir unexpectedly followed an outside symlink")
	}
}

func TestValidatePfFileNameOnlyAllowsDirectChildren(t *testing.T) {
	for _, fileName := range []string{"", ".", "..", "nested/file.txt", `nested\file.txt`, "../file.txt"} {
		if err := validatePfFileName(fileName); err == nil {
			t.Errorf("validatePfFileName(%q) unexpectedly succeeded", fileName)
		}
	}
	if err := validatePfFileName("application.yml"); err != nil {
		t.Fatalf("validatePfFileName(application.yml) = %v", err)
	}
}

func TestSavePfFileSupportsNewAndOverwrittenFiles(t *testing.T) {
	target := filepath.Join(t.TempDir(), "application.yml")
	overwritten, err := savePfFile(target, bytes.NewBufferString("first"))
	if err != nil || overwritten {
		t.Fatalf("first save = overwritten:%v err:%v", overwritten, err)
	}
	overwritten, err = savePfFile(target, bytes.NewBufferString("second"))
	if err != nil || !overwritten {
		t.Fatalf("second save = overwritten:%v err:%v", overwritten, err)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "second" {
		t.Fatalf("content = %q, want second", content)
	}
}

func TestDeletePfPathRemovesFilesAndDirectoriesRecursively(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "lib", "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "application.yml")
	if err := os.WriteFile(file, []byte("config"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lib", "nested", "data.bin"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := deletePfPath(root, "", "application.yml"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("deleted file stat = %v", err)
	}
	if err := deletePfPath(root, "", "lib"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "lib")); !os.IsNotExist(err) {
		t.Fatalf("deleted directory stat = %v", err)
	}
	if err := deletePfPath(root, "", "."); err == nil {
		errorOnRoot, statErr := os.Stat(root)
		t.Fatalf("root deletion unexpectedly succeeded, root=%v stat=%v", errorOnRoot, statErr)
	}
}
