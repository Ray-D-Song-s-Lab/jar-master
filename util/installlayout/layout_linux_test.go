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
		{`{"version":1,"root":"/opt/jarmaster"}`, "/opt/jarmaster", true},
		{`{"version":1,"root":"/data"}`, "/data", true},
		{`{"version":1,"root":"/data/jarmaster"}`, "/data/jarmaster", true},
		{`{"version":1,"root":"/srv/apps/jm-1.2_3"}`, "/srv/apps/jm-1.2_3", true},
		{`{"version":1,"root":"/data/jarmaster"}`, "/home/jarmaster", false},
		{`{"version":1,"root":"/"}`, "/", false},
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
		{base + "WorkingDirectory=/home/jarmaster", true},
		{base + "WorkingDirectory=/data/old", false},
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

func TestInstallRulesScopeAndLegacyLabels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	trace := filepath.Join(dir, "trace")
	t.Setenv("LAYOUT_TEST_TRACE", trace)
	fakeCommand(t, dir, "semanage", `if [ "$2" = "-l" ]; then printf '%s\n' "$LAYOUT_TEST_RULES"; else printf '%s\n' "$*" >> "$LAYOUT_TEST_TRACE"; fi`)
	t.Setenv("LAYOUT_TEST_RULES", "/home/jm(/.*)? all files system_u:object_r:usr_t:s0\n/home/jm/jarmaster all files system_u:object_r:bin_t:s0")
	if err := ensureInstallRules("/home/jm", "/home/jm/jarmaster"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatal("new rule could shadow existing component labels")
	}
	t.Setenv("LAYOUT_TEST_RULES", "")
	if err := ensureInstallRules("/data", "/data/jarmaster"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(trace)
	want := "fcontext -a -t usr_t /data\nfcontext -a -t usr_t /data/run(/.*)?\nfcontext -a -t bin_t /data/jarmaster\n"
	if err != nil || string(got) != want {
		t.Fatalf("unexpected persistent rules: %s, %v", got, err)
	}
}

func TestSymlinkedRunIsNotAnExistingInstallation(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "unrelated"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "run")); err != nil {
		t.Fatal(err)
	}
	if err := Initialize(root, true); err == nil || !strings.Contains(err.Error(), "符号链接") {
		t.Fatalf("unsafe run directory accepted: %v", err)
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

func TestDedicatedInstallPath(t *testing.T) {
	for _, path := range []string{"/", "/home", "/var", "/usr/local/bin", "/opt", "data/jm", "/data/../opt", "/data/a b", "/data/中文", "/data//app", "/data/./app", "/data/app%"} {
		if validRootPath(path) {
			t.Errorf("unsafe root accepted: %q", path)
		}
	}
}

func TestNonHomeServiceRestrictions(t *testing.T) {
	root := "/data/jarmaster"
	props := parseServiceProperties("LoadState=loaded\nExecStart={ path=" + root + "/jarmaster ; }\nProtectHome=yes\nInaccessiblePaths=/home")
	if err := checkServiceProperties("jarmaster", root, props); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/data", "/data/jarmaster/run/data", "/srv/postgres", "/srv/postgres/data"} {
		props["ReadOnlyPaths"] = path
		if err := checkServiceProperties("jarmaster", root, props, "/srv/postgres"); err == nil {
			t.Errorf("unhandled restriction %s", path)
		}
	}
	delete(props, "ReadOnlyPaths")
	if err := checkServiceProperties("jarmaster", root, props, "/home/db"); err == nil {
		t.Fatal("ignored ProtectHome for explicit data location")
	}
	if err := checkServiceProperties("jarmaster", "/data", props); err == nil {
		t.Fatal("a service in a different installation was accepted")
	}
}

func TestBackupWorkerMustBelongToSelectedInstallation(t *testing.T) {
	const root = "/data/jarmaster"
	const worker = root + "/run/backup-worker"
	const name = "jarmaster-backup-postgres"
	props := parseServiceProperties("LoadState=loaded\nExecStart={ path=/data/run/backup-worker/releases/v1/backup-worker ; }")
	if err := checkServiceProperties(name, worker, props, root); err == nil {
		t.Fatal("accepted a worker from the old installation")
	}
	props["ExecStart"] = "{ path=" + worker + "/releases/v1/backup-worker ; }"
	if err := checkServiceProperties(name, worker, props, root); err != nil {
		t.Fatal(err)
	}
	props["ReadOnlyPaths"] = root + "/run/backups"
	if err := checkServiceProperties(name, worker, props, root); err == nil {
		t.Fatal("worker cannot write backups")
	}
}

func TestMountPoint(t *testing.T) {
	commands := t.TempDir()
	t.Setenv("PATH", commands)
	for _, mount := range []string{"/", "/data", "/data/apps"} {
		fakeCommand(t, commands, "findmnt", "echo "+mount)
		got, err := MountPoint("/data/apps/jm")
		if err != nil || got != strings.TrimSuffix(mount, "/") {
			t.Fatalf("target %s: %s %v", mount, got, err)
		}
	}
	fakeCommand(t, commands, "findmnt", "echo /dat")
	if _, err := MountPoint("/data/apps/jm"); err == nil {
		t.Fatal("accepted wrong mount")
	}
}

// The root-only test runs a copy of the test executable in a disposable
// directory. All policy/service commands are fakes, even on SELinux machines.
func TestInitializeLinuxProcess(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root-owned test directories")
	}
	if os.Getenv("JARMASTER_LAYOUT_CHILD") == "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		root := filepath.Dir(exe)
		commands := t.TempDir()
		fakeCommand(t, commands, "systemctl", "echo LoadState=not-found\n")
		fakeCommand(t, commands, "findmnt", "echo '"+filepath.Dir(root)+" /dev/layout-test ext4 rw'\n")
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
			t.Fatal("new layout not activated")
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
	for _, parent := range []string{"/home", "/opt"} {
		t.Run(filepath.Base(parent), func(t *testing.T) { testInstallProcess(t, parent) })
	}
}

func testInstallProcess(t *testing.T, parent string) {
	root, err := os.MkdirTemp(parent, "jarmaster-layout-test-")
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
	child := exec.Command(copyPath, "-test.run=^TestInitializeLinuxProcess$", "-test.v")
	child.Env = append(os.Environ(), "JARMASTER_LAYOUT_CHILD=1")
	data, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if count := strings.Count(string(data), "安装目录 "+root+"；分区 "); count != 1 {
		t.Fatalf("expected one installation space report, got %d\n%s", count, data)
	}
}
