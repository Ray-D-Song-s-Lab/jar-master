package jreinstall

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSafeArchivePath(t *testing.T) {
	root := t.TempDir()
	if _, err := safeArchivePath(root, "../escape"); err == nil {
		t.Fatal("expected traversal archive path to fail")
	}
	if _, err := safeArchivePath(root, "jdk/bin/java"); err != nil {
		t.Fatalf("safe archive path failed: %v", err)
	}
}

func TestSafeSymlinkTarget(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "jdk", "legal", "link")
	if _, err := safeSymlinkTarget(root, path, "../LICENSE"); err != nil {
		t.Fatalf("safe relative symlink failed: %v", err)
	}
	if _, err := safeSymlinkTarget(root, path, "../../../escape"); err == nil {
		t.Fatal("expected escaping symlink to fail")
	}
}

func TestResolveJavaCustomExecutable(t *testing.T) {
	root := t.TempDir()
	name := javaName()
	java := filepath.Join(root, name)
	if err := os.WriteFile(java, []byte(""), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveJava(RuntimeEmbedded17, java)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(java)
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveJavaRequiresCustomHome(t *testing.T) {
	if _, err := ResolveJava(RuntimeCustom, ""); err == nil {
		t.Fatal("expected empty custom home to fail")
	}
}

func TestResolveJavaCustomHome(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	java := filepath.Join(bin, javaName())
	if err := os.WriteFile(java, []byte(""), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveJava(RuntimeEmbedded8, root)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(java)
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBundlePathUsesNormalizedTarGZName(t *testing.T) {
	got := BundlePath("17")
	want := filepath.Join("run", "resources", "jre", "jre-17-"+runtime.GOOS+"-"+runtime.GOARCH+".tar.gz")
	if got != want {
		t.Fatalf("BundlePath = %q, want %q", got, want)
	}
}

func TestExtractBundledLinuxJRE(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux amd64 bundled JRE")
	}
	archive := filepath.Join("..", "..", "resources", "jre", "jre-17-linux-amd64.tar.gz")
	destination := t.TempDir()
	if err := extractTarGZ(archive, destination); err != nil {
		t.Fatalf("extract bundled JRE: %v", err)
	}
	home, err := archiveRoot(destination)
	if err != nil {
		t.Fatal(err)
	}
	java := javaAt(home)
	if err := validJava(home); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(java, 0755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(java, "-version").CombinedOutput(); err != nil {
		t.Fatalf("java -version: %v: %s", err, output)
	}
}
