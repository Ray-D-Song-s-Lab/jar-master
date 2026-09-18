package main

import (
	"os"
	"path/filepath"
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
