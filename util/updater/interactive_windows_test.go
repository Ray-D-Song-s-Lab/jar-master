//go:build windows

package updater

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegisteredExecutableLineParsing(t *testing.T) {
	for _, test := range []struct {
		line string
		want string
	}{
		{`BINARY_PATH_NAME   : "C:\Program Files\JarMaster\jarmaster.exe" init`, `C:\Program Files\JarMaster\jarmaster.exe`},
		{`BINARY_PATH_NAME   : C:\JarMaster\jarmaster.exe`, `C:\JarMaster\jarmaster.exe`},
	} {
		value, ok := parseBinaryPathLine(test.line)
		if !ok || value != test.want {
			t.Errorf("parseBinaryPathLine(%q) = %q, %v; want %q", test.line, value, ok, test.want)
		}
	}
}

func TestSameExecutable(t *testing.T) {
	if !sameExecutable(`C:\JarMaster\jarmaster.exe`, `c:\JarMaster\jarmaster.exe`) {
		t.Fatal("same executable paths should skip upgrade")
	}
	if sameExecutable(`C:\Downloads\jarmaster.exe`, `C:\JarMaster\jarmaster.exe`) {
		t.Fatal("different executable paths should trigger upgrade")
	}
}

func TestReplaceExecutable(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "new.exe")
	target := filepath.Join(dir, "old.exe")
	if err := os.WriteFile(source, []byte("new binary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old binary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(source, target); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new binary" {
		t.Fatalf("target content = %q, want new binary", data)
	}
}
