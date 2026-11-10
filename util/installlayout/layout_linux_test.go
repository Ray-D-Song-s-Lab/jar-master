//go:build linux

package installlayout

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutDefaultsAndLegacyState(t *testing.T) {
	t.Cleanup(func() { setRoot("") })
	setRoot("")
	if got := Path("/opt/chroot-pg", "components", "postgres"); got != "/opt/chroot-pg" {
		t.Fatal(got)
	}
	setRoot("/home/jarmaster")
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{[]string{"components", "postgres"}, "/home/jarmaster/run/components/postgres"},
		{[]string{"conf", "mysql", "credentials"}, "/home/jarmaster/run/conf/mysql/credentials"},
		{[]string{"data", "redis"}, "/home/jarmaster/run/data/redis"},
	} {
		if got := Path("old", tc.parts...); got != tc.want {
			t.Fatalf("got %s, want %s", got, tc.want)
		}
	}
	// A later unmarked installation cannot inherit state from a previous one.
	if err := Initialize(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	if Root() != "" {
		t.Fatal("legacy installation inherited home layout")
	}
}

func TestLayoutRecordRejectsMoveAndUnknownVersion(t *testing.T) {
	for _, tc := range []struct {
		data, root string
		valid      bool
	}{
		{`{"version":1,"root":"/home/jarmaster"}`, "/home/jarmaster", true},
		{`{"version":1,"root":"/home/old"}`, "/home/new", false},
		{`{"version":2,"root":"/home/jarmaster"}`, "/home/jarmaster", false},
		{`{"version":1,"root":"/opt/jarmaster"}`, "/opt/jarmaster", false},
		{`{`, "/home/jarmaster", false},
	} {
		_, err := decodeRecord([]byte(tc.data), tc.root)
		if (err == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.data, err)
		}
	}
}

func TestExistingInstallIsNotOptedIn(t *testing.T) {
	for _, path := range []string{"run/database/manage.db", "run/resources/application-custom.yml"} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		found, err := existingInstallation(root)
		if err != nil || !found {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestServiceConflictAndRestrictions(t *testing.T) {
	base := "LoadState=loaded\nExecStart={ path=/home/jarmaster/jarmaster ; argv[]=/home/jarmaster/jarmaster ; }\n"
	for _, tc := range []struct {
		properties string
		valid      bool
	}{
		{"LoadState=not-found", true},
		{base + "ProtectHome=no", true},
		{base + "ProtectHome=yes", false},
		{base + "ProtectHome=read-only", false},
		{base + "InaccessiblePaths=/home", false},
		{base + "ReadOnlyPaths=/home/jarmaster", false},
		{base + "ReadOnlyDirectories=/home/jarmaster", false},
		{base + "InaccessibleDirectories=/home", false},
		{base + "ReadOnlyPaths=/home/jarmaster/run", false},
		{base + "ReadOnlyPaths=/srv", true},
		{"LoadState=loaded\nExecStart={ path=/opt/old/jarmaster ; argv[]=/home/jarmaster ; }", false},
		{"LoadState=loaded\nExecStart={ path=/home/jarmaster-other/jarmaster ; }", false},
		{"LoadState=error", false},
	} {
		err := checkServiceProperties("jarmaster", "/home/jarmaster", parseServiceProperties(tc.properties))
		if (err == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.properties, err)
		}
	}
}

func TestCheckServiceHandlesMissingUnitWithNonzeroExit(t *testing.T) {
	commands := t.TempDir()
	t.Setenv("PATH", commands)
	fakeCommand(t, commands, "systemctl", "echo 'WorkingDirectory='\necho 'ProtectHome=no'\necho 'LoadState=not-found'\nexit 1\n")
	if err := CheckService("jarmaster", "/home/jarmaster"); err != nil {
		t.Fatalf("missing unit should allow installation: %v", err)
	}
	fakeCommand(t, commands, "systemctl", "echo 'Failed to connect to bus' >&2\nexit 1\n")
	if err := CheckService("jarmaster", "/home/jarmaster"); err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Fatalf("expected the systemd connection error, got %v", err)
	}
}

func TestMountRestrictions(t *testing.T) {
	for _, tc := range []struct {
		fs, options string
		valid       bool
	}{
		{"xfs", "rw,relatime,seclabel", true}, {"ext4", "rw,nodev,nosuid", true},
		{"ext4", "rw,noexec", false}, {"xfs", "ro,seclabel", false},
		{"xfs", "rw,context=system_u:object_r:usr_t:s0", false}, {"nfs4", "rw", false},
	} {
		if err := checkMount(tc.fs, tc.options); (err == nil) != tc.valid {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

func fakeCommand(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatal(err)
	}
}

func TestSELinuxRulesAreIdempotentAndDoNotOverwriteConflicts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	trace := filepath.Join(dir, "trace")
	t.Setenv("LAYOUT_TEST_TRACE", trace)
	fakeCommand(t, dir, "semanage", `if [ "$2" = "-l" ]; then printf '%s\n' "$LAYOUT_TEST_RULES"; else printf '%s\n' "$*" >> "$LAYOUT_TEST_TRACE"; fi`)
	pattern := `/home/jarmaster(/.*)?`
	t.Setenv("LAYOUT_TEST_RULES", pattern+" all files system_u:object_r:usr_t:s0")
	if err := ensureRule(pattern, "usr_t"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatal("existing rule was rewritten")
	}
	t.Setenv("LAYOUT_TEST_RULES", pattern+" all files system_u:object_r:user_home_t:s0")
	if err := ensureRule(pattern, "usr_t"); err == nil {
		t.Fatal("conflict overwritten")
	}
	t.Setenv("LAYOUT_TEST_RULES", "")
	if err := ensureRule(pattern, "usr_t"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(trace)
	if err != nil || !strings.Contains(string(data), "-a -t usr_t "+pattern) {
		t.Fatalf("%s: %v", data, err)
	}
}

func TestSELinuxApplyFailuresAreReturned(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	fakeCommand(t, dir, "getenforce", "echo Enforcing\n")
	fakeCommand(t, dir, "restorecon", "exit 1\n")
	fakeCommand(t, dir, "matchpathcon", "exit 0\n")
	if err := Relabel("/home/jarmaster", false); err == nil {
		t.Fatal("relabel failure ignored")
	}
	fakeCommand(t, dir, "restorecon", "exit 0\n")
	fakeCommand(t, dir, "matchpathcon", "exit 1\n")
	if err := Relabel("/home/jarmaster", false); err == nil {
		t.Fatal("label verification failure ignored")
	}
	fakeCommand(t, dir, "getenforce", "exit 1\n")
	if err := Relabel("/home/jarmaster", false); err == nil {
		t.Fatal("unknown SELinux state treated as disabled")
	}
}

func TestUserOwnedExecutableAndSymlinksRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jarmaster")
	if err := os.WriteFile(path, []byte("executable"), 0777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0777); err != nil {
		t.Fatal(err)
	}
	if err := validateOwnedFile(path, false); err == nil {
		t.Fatal("writable executable accepted")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := validateOwnedFile(link, false); err == nil {
		t.Fatal("symlink record accepted")
	}
}

// The root-only test runs a copy of the test executable in a disposable home
// directory. All policy/service commands are fakes, even on SELinux machines.
func TestInitializeHomeProcess(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to create a dedicated /home fixture")
	}
	if os.Getenv("JARMASTER_LAYOUT_CHILD") == "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		root := filepath.Dir(exe)
		commands := t.TempDir()
		fakeCommand(t, commands, "systemctl", "echo LoadState=not-found\n")
		fakeCommand(t, commands, "findmnt", "echo '/home /dev/layout-test ext4 rw'\n")
		fakeCommand(t, commands, "getenforce", "echo Disabled\n")
		t.Setenv("PATH", commands)
		fakeCommand(t, commands, "systemctl", "echo 'LoadState=loaded'\necho 'ExecStart={ path="+exe+" ; }'\n")
		if err := Initialize(root, true); err != nil || Root() != "" {
			t.Fatalf("existing service opted into new layout: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, Marker)); !os.IsNotExist(err) {
			t.Fatal("existing service received a marker")
		}
		fakeCommand(t, commands, "systemctl", "echo LoadState=not-found\n")
		if err := Initialize(root, true); err != nil {
			t.Fatal(err)
		}
		if Root() != root {
			t.Fatal("new home layout not activated")
		}
		if err := Prepare(root, true); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(root, Marker))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("record permissions: %v", err)
		}
		if err := Initialize(root, false); err != nil || Root() != root {
			t.Fatalf("layout not retained: %v", err)
		}
		if err := os.Remove(filepath.Join(root, Marker)); err != nil {
			t.Fatal(err)
		}
		custom := filepath.Join(root, "run/resources/application-custom.yml")
		if err := os.MkdirAll(filepath.Dir(custom), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(custom, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Initialize(root, true); err != nil || Root() != "" {
			t.Fatalf("legacy install changed: %v", err)
		}
		return
	}
	root, err := os.MkdirTemp("/home", "jarmaster-layout-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	copyPath := filepath.Join(root, "layout.test")
	target, err := os.OpenFile(copyPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0755)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy: %v, %v", copyErr, closeErr)
	}
	child := exec.Command(copyPath, "-test.run=^TestInitializeHomeProcess$", "-test.v")
	child.Env = append(os.Environ(), "JARMASTER_LAYOUT_CHILD=1")
	data, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if count := strings.Count(string(data), "安装目录 "+root+"；分区 "); count != 1 {
		t.Fatalf("expected one installation space report, got %d\n%s", count, data)
	}
}
