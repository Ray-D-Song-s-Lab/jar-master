package nginxsvc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateConfNameRejectsTraversal(t *testing.T) {
	valid := []string{"default.conf", "api-gateway.conf", "site_1.conf"}
	for _, name := range valid {
		if err := ValidateConfName(name); err != nil {
			t.Errorf("ValidateConfName(%q) = %v, want it accepted", name, err)
		}
	}
	invalid := []string{"", "site.txt", "../../etc/passwd.conf", "sub/dir.conf", `win\dir.conf`, "站点.conf", ".conf.."}
	for _, name := range invalid {
		if err := ValidateConfName(name); err == nil {
			t.Errorf("ValidateConfName(%q) = nil, want it rejected", name)
		}
	}
}

func TestConfPathStaysInsideConfDir(t *testing.T) {
	layout := Layout{Mode: ModeChroot, ConfMode: ConfModeDir, ConfDir: "/etc/chroot-nginx/conf.d"}

	path, err := ConfPath(layout, "default.conf")
	if err != nil {
		t.Fatalf("ConfPath: %v", err)
	}
	if path != filepath.Join(layout.ConfDir, "default.conf") {
		t.Errorf("path = %q, want it under the conf directory", path)
	}
	if _, err := ConfPath(layout, "../nginx.conf"); err == nil {
		t.Error("ConfPath accepted a traversal, want an error")
	}
	if _, err := ConfPath(Layout{Mode: ModeNone}, "default.conf"); err == nil {
		t.Error("ConfPath succeeded without an instance, want an error")
	}
}

// An external install has no conf.d, so only its main file is exposed and no
// new file may be created next to it.
func TestExternalLayoutExposesOnlyMainConf(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nginx.conf"), []byte("events {}\n"), 0644); err != nil {
		t.Fatalf("write nginx.conf: %v", err)
	}
	layout := Layout{Mode: ModeExternal, ConfMode: ConfModeSingle, ConfDir: dir}

	if Editable(layout) {
		t.Error("Editable = true, want an external install to be read-only for adds and deletes")
	}
	if _, err := ConfPath(layout, "extra.conf"); err == nil {
		t.Error("ConfPath accepted a second file, want an error")
	}
	files, err := ConfFiles(layout)
	if err != nil {
		t.Fatalf("ConfFiles: %v", err)
	}
	if len(files) != 1 || files[0].Name != "nginx.conf" {
		t.Errorf("files = %+v, want only nginx.conf", files)
	}
}

func TestConfFilesListsOnlyConfFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.conf", "a.conf", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "nested.conf"), 0755); err != nil {
		t.Fatalf("create directory: %v", err)
	}

	files, err := ConfFiles(Layout{Mode: ModeChroot, ConfMode: ConfModeDir, ConfDir: dir})
	if err != nil {
		t.Fatalf("ConfFiles: %v", err)
	}
	if len(files) != 2 || files[0].Name != "a.conf" || files[1].Name != "b.conf" {
		t.Errorf("files = %+v, want a.conf and b.conf in name order", files)
	}

	// A fresh install has an empty conf.d; that is not an error.
	empty, err := ConfFiles(Layout{Mode: ModeChroot, ConfMode: ConfModeDir, ConfDir: filepath.Join(dir, "absent")})
	if err != nil {
		t.Fatalf("ConfFiles on a missing directory: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("files = %+v, want none", empty)
	}
}
