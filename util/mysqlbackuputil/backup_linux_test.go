//go:build linux

package mysqlbackuputil

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPXBThrottleChunks(t *testing.T) {
	for _, test := range []struct {
		mbps, want int
	}{
		{0, 0},
		{-1, 0},
		{10, 1},
		{100, 10},
	} {
		if got := PXBThrottleChunks(test.mbps); got != test.want {
			t.Errorf("PXBThrottleChunks(%d) = %d, want %d", test.mbps, got, test.want)
		}
	}
}

func TestPXBBackupArgs(t *testing.T) {
	args := pxbBackupArgs([]string{"--backup"}, true, 100)
	want := map[string]bool{"--backup": true, "--parallel=4": true, "--compress": true, "--throttle=10": true}
	for _, arg := range args {
		delete(want, arg)
	}
	if len(want) != 0 {
		t.Errorf("missing args: %#v", want)
	}
	args = pxbBackupArgs([]string{"--backup"}, false, 0)
	for _, arg := range args {
		if arg == "--compress" || arg == "--throttle=0" {
			t.Errorf("unexpected unlimited/uncompressed arg %s", arg)
		}
	}
}

func TestPXBPrepareArgs(t *testing.T) {
	args := pxbPrepareArgs("--prepare", "--target-dir=/backup")
	if len(args) != 3 || args[2] != "--parallel=4" {
		t.Fatalf("prepare args = %#v", args)
	}
}

func TestPXBDecompressArgs(t *testing.T) {
	args := pxbPrepareArgs("--decompress", "--target-dir=/backup")
	if len(args) != 3 || args[0] != "--decompress" || args[2] != "--parallel=4" {
		t.Fatalf("decompress args = %#v", args)
	}
}

func TestPXBMetadataDir(t *testing.T) {
	if got := PXBMetadataDir("/backup/full"); got != "/backup/full.metadata" {
		t.Fatalf("metadata dir = %q", got)
	}
}

func TestDecompressPXBChain(t *testing.T) {
	setRoot := t.TempDir()
	for _, dir := range []string{FullDir(setRoot), IncrementalDir(setRoot, "20260820-010000"), IncrementalDir(setRoot, "20260820-020000")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	if err := decompressPXBChain(setRoot, true, func(dir string) error {
		got = append(got, dir)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		FullDir(setRoot),
		filepath.Join(setRoot, "incremental", "20260820-010000"),
		filepath.Join(setRoot, "incremental", "20260820-020000"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decompress order = %#v, want %#v", got, want)
	}
}

func TestDecompressPXBChainSkipsUncompressedBackup(t *testing.T) {
	called := false
	if err := decompressPXBChain(t.TempDir(), false, func(string) error {
		called = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("uncompressed backup should not be decompressed")
	}
}
