package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHeadlessResourcesReady(t *testing.T) {
	root := t.TempDir()
	resources := filepath.Join(root, "run", "resources")
	if headlessResourcesReady(resources) {
		t.Fatal("missing runtime resources must require initialization")
	}
	if err := os.MkdirAll(resources, 0755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		for _, rel := range windowsHeadlessBundleRelPaths() {
			path := filepath.Join(resources, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("zip"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !headlessResourcesReady(resources) {
		t.Fatal("existing runtime resources should be reused")
	}
	if err := os.RemoveAll(resources); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resources, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if headlessResourcesReady(resources) {
		t.Fatal("a file must not count as runtime resources")
	}
}

func TestMissingHeadlessResourceFiles(t *testing.T) {
	root := t.TempDir()
	resources := filepath.Join(root, "run", "resources")
	if missing := missingHeadlessResourceFiles(resources, "windows"); len(missing) == 0 {
		t.Fatal("missing directory must not be ready on windows")
	}
	if err := os.MkdirAll(resources, 0755); err != nil {
		t.Fatal(err)
	}
	if missing := missingHeadlessResourceFiles(resources, "linux"); len(missing) != 0 {
		t.Fatalf("linux should reuse an existing resources dir, missing=%v", missing)
	}
	if missing := missingHeadlessResourceFiles(resources, "windows"); len(missing) == 0 {
		t.Fatal("windows must re-extract when redis/rabbitmq zips are missing")
	}
	for _, rel := range windowsHeadlessBundleRelPaths() {
		path := filepath.Join(resources, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("zip"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if missing := missingHeadlessResourceFiles(resources, "windows"); len(missing) != 0 {
		t.Fatalf("complete windows resources should be reused, missing=%v", missing)
	}
}
