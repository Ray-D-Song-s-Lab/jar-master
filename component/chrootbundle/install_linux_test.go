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
