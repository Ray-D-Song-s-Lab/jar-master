package chrootbundle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallerReadsPropertiesOnOlderSystemd(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
case "$1 $2" in
  'show missing.service') printf 'ProtectHome=no\nLoadState=not-found\n'; [ "$#" = 2 ]; exit $? ;;
  'show loaded.service') printf 'LoadState=loaded\nReadOnlyDirectories=/home\n'; [ "$#" = 2 ]; exit $? ;;
  'show broken.service') echo 'Failed to connect to bus' >&2; exit 1 ;;
  'start missing.service') echo 'Unit not found' >&2; exit 5 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	if !needsLegacySystemd("missing") || !needsLegacySystemd("loaded") || needsLegacySystemd("broken") {
		t.Fatal("the compatibility path must be limited to unsupported properties")
	}
	script := filepath.Join(dir, "install.sh")
	if err := os.WriteFile(script, []byte("set -euo pipefail\nsystemctl \"$@\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		action, unit, output string
		failure              bool
	}{
		{"show", "missing.service", "LoadState=not-found", false},
		{"show", "loaded.service", "ReadOnlyPaths=/home", false},
		{"show", "broken.service", "Failed to connect to bus", true},
		{"start", "missing.service", "Unit not found", true},
	} {
		args := []string{"-c", legacySystemd, "install-test", script, tc.action, tc.unit}
		if tc.action == "show" {
			args = append(args, "--property=LoadState,ExecStart,ProtectHome,InaccessiblePaths,ReadOnlyPaths")
		}
		out, err := exec.Command(bash, args...).CombinedOutput()
		if (err != nil) != tc.failure || !strings.Contains(string(out), tc.output) {
			t.Errorf("%s %s: output = %q, error = %v", tc.action, tc.unit, out, err)
		}
	}
}

func TestManagedPathsIncludesAllComponentDirectories(t *testing.T) {
	prefix, paths := managedPaths([]string{"install.sh", "--prefix", "/data/jm/run/components/nginx",
		"--conf-dir", "/conf", "--www-dir", "/www", "--certs-dir", "/certs",
		"--service-name", "chroot-nginx", "--log-dir", "/log", "--data-dir", "/data/db",
		"--credentials-file", "/conf/credentials", "--port", "8080"})
	if prefix != "/data/jm/run/components/nginx" || strings.Join(paths, ",") != "/conf,/www,/certs,/log,/data/db,/conf/credentials" {
		t.Fatalf("prefix=%q paths=%v", prefix, paths)
	}
}

func TestComponentSELinuxOnDedicatedVolumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install-layout.sh")
	const source = `layout_prepare() {
  layout_home=0
  if [[ "$path" == /home/* ]]; then layout_home=1; fi
  layout_check_paths || return 1
  [[ "$layout_home" == 1 ]] || return 0
  layout_selinux_enabled || return 0
  layout_rule "$PREFIX" usr_t || return 1
}
`
	if err := os.WriteFile(path, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	if err := enableLayoutSELinux(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	want := strings.Replace(source, `  [[ "$layout_home" == 1 ]] || return 0`+"\n", "", 1)
	if err != nil || string(got) != want {
		t.Fatalf("unexpected component script: %s %v", got, err)
	}
	if err := enableLayoutSELinux(path); err == nil {
		t.Fatal("unrecognized layout script accepted")
	}
}
