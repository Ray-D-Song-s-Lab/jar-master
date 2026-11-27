package migrate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

func TestPropertiesHandlesMissingUnitWithNonzeroExit(t *testing.T) {
	commands := t.TempDir()
	t.Setenv("PATH", commands)
	script := "#!/bin/sh\necho 'LoadState=not-found'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(commands, "systemctl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := properties("chroot-pg")
	if err != nil || got["LoadState"] != "not-found" {
		t.Fatalf("missing optional unit: properties = %v, error = %v", got, err)
	}
}

func TestMigrationRebasesOnlyManagedPaths(t *testing.T) {
	p := inventory{Target: "/home/jarmaster", Moves: []move{
		{From: legacyRoot, To: "/home/jarmaster"},
		{From: "/var/lib/chroot-pg/data", To: "/home/jarmaster/run/data/postgres"},
	}}
	for from, want := range map[string]string{
		"/opt/jarmaster/run/backups/mysql": "/home/jarmaster/run/backups/mysql",
		"/opt/jarmaster-extra/data":        "/opt/jarmaster-extra/data",
		"run/backups/postgres":             "run/backups/postgres",
		"../../mnt/custom":                 "/mnt/custom",
		"/mnt/custom":                      "/mnt/custom",
		"/var/lib/chroot-pg/data/data":     "/home/jarmaster/run/data/postgres/data",
	} {
		if got := p.metadataPath(from); got != want {
			t.Errorf("metadataPath(%q) = %q, want %q", from, got, want)
		}
	}
	const command = "ExecStart=/opt/jarmaster/program --path=/var/lib/chroot-pg/data --other=/opt/jarmaster-old"
	const want = "ExecStart=/home/jarmaster/program --path=/home/jarmaster/run/data/postgres --other=/opt/jarmaster-old"
	if got := p.rewrite(command); got != want {
		t.Fatalf("rewritten command = %q", got)
	}
}

func TestEPMDHasRegisteredNodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		want bool
		bad  bool
	}{
		{name: "empty", out: "epmd: up and running on port 4369 with data:\n", want: false},
		{name: "active node", out: "epmd: up and running on port 4369 with data:\nname rabbit at port 25672\n", want: true},
		{name: "unknown response", out: "epmd is unavailable\n", bad: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := epmdHasRegisteredNodes(tc.out)
			if (err != nil) != tc.bad {
				t.Fatalf("epmdHasRegisteredNodes() error = %v, want error %t", err, tc.bad)
			}
			if err == nil && got != tc.want {
				t.Fatalf("epmdHasRegisteredNodes() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestRsyncProtectsComponentManifestInsideInstallTarget(t *testing.T) {
	target := "/home/jarmaster"
	flags := rsyncCopyFlags(move{To: filepath.Join(target, "run/components/mysql")}, target)
	if !reflect.DeepEqual(flags[len(flags)-1:], []string{"--filter=P /manifest.json"}) {
		t.Fatalf("component copy flags = %v, want manifest protection", flags)
	}
	rootFlags := rsyncCopyFlags(move{To: target}, target)
	if strings.Contains(strings.Join(rootFlags, " "), "manifest.json") {
		t.Fatalf("install-root copy unexpectedly protects manifest: %v", rootFlags)
	}
	outsideFlags := rsyncCopyFlags(move{To: "/var/lib/mysql"}, target)
	if strings.Contains(strings.Join(outsideFlags, " "), "manifest.json") {
		t.Fatalf("external copy unexpectedly protects manifest: %v", outsideFlags)
	}
}

func TestMigrationMoveOverlapAllowsComponentDestinationsInsideInstallRoot(t *testing.T) {
	target := "/home/jarmaster"
	rootMove := move{From: legacyRoot, To: target}
	componentTo := filepath.Join(target, "run/components/mysql")
	if movesOverlap(rootMove, "/opt/chroot-mysql", componentTo, target) {
		t.Fatal("component destination inside the main install target was rejected")
	}

	componentMove := move{From: "/opt/chroot-mysql", To: componentTo}
	for _, tc := range []struct {
		name string
		from string
		to   string
	}{
		{name: "nested source", from: "/opt/chroot-mysql/data", to: filepath.Join(target, "run/data/mysql")},
		{name: "overlapping component destination", from: "/var/lib/mysql-backup", to: filepath.Join(componentTo, "data")},
		{name: "duplicate component destination", from: "/var/lib/mysql-other", to: componentTo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !movesOverlap(componentMove, tc.from, tc.to, target) {
				t.Fatal("overlapping move was accepted")
			}
		})
	}

	if movesOverlap(rootMove, "/opt/chroot-mysql", target+"-other/run/components/mysql", target) {
		t.Fatal("path prefix without a directory boundary was treated as overlap")
	}
}

func TestMigrationAllowsOnlyBundledChrootDeviceNodes(t *testing.T) {
	root := "/opt/chroot-mysql"
	devices := map[string][2]uint32{
		"console": {5, 1},
		"full":    {1, 7},
		"null":    {1, 3},
		"ptmx":    {5, 2},
		"random":  {1, 8},
		"tty":     {5, 0},
		"urandom": {1, 9},
		"zero":    {1, 5},
	}
	for name, device := range devices {
		path := filepath.Join(root, "rootfs", "dev", name)
		info := syscall.Stat_t{Mode: syscall.S_IFCHR | 0666, Rdev: unix.Mkdev(device[0], device[1])}
		if !isManagedChrootDevice(path, root, info) {
			t.Errorf("expected bundled device node to be accepted: %s", path)
		}
	}

	console := syscall.Stat_t{Mode: syscall.S_IFCHR | 0666, Rdev: unix.Mkdev(5, 1)}
	for _, path := range []string{
		filepath.Join(root, "rootfs", "dev", "custom"),
		filepath.Join(root, "rootfs", "tmp", "console"),
		filepath.Join(root+"-other", "rootfs", "dev", "console"),
	} {
		if isManagedChrootDevice(path, root, console) {
			t.Errorf("unexpected device node accepted: %s", path)
		}
	}
	if isManagedChrootDevice(filepath.Join(root, "rootfs", "dev", "console"), root,
		syscall.Stat_t{Mode: syscall.S_IFCHR | 0666, Rdev: unix.Mkdev(1, 3)}) {
		t.Fatal("device name with mismatched major/minor was accepted")
	}
	if isManagedChrootDevice(filepath.Join(root, "rootfs", "dev", "console"), root,
		syscall.Stat_t{Mode: syscall.S_IFBLK | 0666, Rdev: unix.Mkdev(5, 1)}) {
		t.Fatal("block device node was accepted")
	}
}

func TestMigrationRecognizesOnlyStandardComponentMounts(t *testing.T) {
	config := settings{"rabbitmq": {
		"dataPath": "/var/lib/chroot-rabbitmq/data",
		"confPath": "/etc/chroot-rabbitmq/conf",
		"logPath":  "/var/log/chroot-rabbitmq",
	}}
	mounts := componentRuntimeMounts("rabbitmq", "/opt/chroot-rabbitmq", config)
	want := map[string]runtimeMount{
		"/opt/chroot-rabbitmq/rootfs/var/lib/rabbitmq": {Source: "/var/lib/chroot-rabbitmq/data"},
		"/opt/chroot-rabbitmq/rootfs/etc/rabbitmq":     {Source: "/etc/chroot-rabbitmq/conf"},
		"/opt/chroot-rabbitmq/rootfs/var/log/rabbitmq": {Source: "/var/log/chroot-rabbitmq"},
		"/opt/chroot-rabbitmq/rootfs/proc":             {Source: "proc", Filesystem: "proc"},
	}
	if !reflect.DeepEqual(mounts, want) {
		t.Fatalf("runtime mounts = %#v, want %#v", mounts, want)
	}
}

func TestMigrationRewritesExecutableConditionInSystemdUnit(t *testing.T) {
	unit := filepath.Join(t.TempDir(), "jarmaster.service")
	p := inventory{
		Target:   "/home/jarmaster",
		Moves:    []move{{From: legacyRoot, To: "/home/jarmaster"}},
		Services: []service{{Name: "jarmaster", Mounts: []string{"/home/jarmaster"}}},
		Files:    []change{{Path: unit, Before: []byte("[Unit]\nConditionFileIsExecutable=/opt/jarmaster/jarmaster\n[Service]\nExecStart=/opt/jarmaster/jarmaster\nWorkingDirectory=/opt/jarmaster\n")}},
	}
	if err := p.prepareServiceFiles(); err != nil {
		t.Fatal(err)
	}
	got := string(p.Files[0].After)
	for _, expected := range []string{
		"ConditionFileIsExecutable=/home/jarmaster/jarmaster",
		"ExecStart=/home/jarmaster/jarmaster",
		"WorkingDirectory=/home/jarmaster",
		"AssertPathIsMountPoint=/home",
	} {
		if !strings.Contains(got, expected) {
			t.Errorf("rewritten unit missing %q:\n%s", expected, got)
		}
	}
}

func TestMigrationAcceptsOnlyUbuntuSyslogLogParent(t *testing.T) {
	info := syscall.Stat_t{Uid: 0, Gid: 102, Mode: syscall.S_IFDIR | 0775}
	if !trustedSyslogLogDirectory("/var/log", info, "syslog") {
		t.Fatal("Ubuntu's root:syslog 0775 /var/log was rejected")
	}
	for _, tc := range []struct {
		name  string
		path  string
		info  syscall.Stat_t
		group string
	}{
		{name: "other directory", path: "/var/log/custom", info: info, group: "syslog"},
		{name: "other group", path: "/var/log", info: info, group: "adm"},
		{name: "non-root owner", path: "/var/log", info: syscall.Stat_t{Uid: 1, Gid: 102, Mode: syscall.S_IFDIR | 0775}, group: "syslog"},
		{name: "world writable", path: "/var/log", info: syscall.Stat_t{Uid: 0, Gid: 102, Mode: syscall.S_IFDIR | 0777}, group: "syslog"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if trustedSyslogLogDirectory(tc.path, tc.info, tc.group) {
				t.Fatalf("unsafe directory accepted: %s", tc.path)
			}
		})
	}
}

func TestMigrationParsesMountInfoAndVerifiesExpectedSource(t *testing.T) {
	parsed := parseMountInfo("36 25 8:1 /var/lib/chroot-rabbitmq/data /opt/chroot-rabbitmq/rootfs/var/lib/rabbitmq rw,relatime shared:1 - ext4 /dev/vda1 rw\n" +
		"37 25 0:42 / /opt/chroot-rabbitmq/rootfs/proc rw,nosuid,nodev,noexec - proc proc rw\n")
	if len(parsed) != 2 || parsed[0].Root != "/var/lib/chroot-rabbitmq/data" || parsed[1].Filesystem != "proc" {
		t.Fatalf("parsed mount info = %#v", parsed)
	}

	path := t.TempDir()
	if err := verifyRuntimeMount(mountInfo{Target: path}, runtimeMount{Source: path}); err != nil {
		t.Fatalf("same source directory rejected: %v", err)
	}
	if err := verifyRuntimeMount(parsed[1], runtimeMount{Source: "proc", Filesystem: "proc"}); err != nil {
		t.Fatalf("standard proc mount rejected: %v", err)
	}
	if err := verifyRuntimeMount(parsed[1], runtimeMount{Source: "tmpfs", Filesystem: "proc"}); err == nil {
		t.Fatal("proc mount with wrong source was accepted")
	}
	if err := verifyRuntimeMount(mountInfo{Target: path}, runtimeMount{Source: filepath.Dir(path)}); err == nil {
		t.Fatal("bind mount from a different directory was accepted")
	}
}

func TestComponentLayoutAndSystemdArgument(t *testing.T) {
	const raw = "{ path=/opt/chroot-pg/bin/chroot-pg-run ; argv[]=/opt/chroot-pg/bin/chroot-pg-run --rootfs /opt/chroot-pg/rootfs --data-dir /var/lib/chroot-pg/data ; start_time=[n/a] ; }"
	if got := unitArgument(raw, "--data-dir"); got != "/var/lib/chroot-pg/data" {
		t.Fatalf("data argument = %q", got)
	}
	if got := unitArgument("", "--data-dir"); got != "" {
		t.Fatalf("missing data argument = %q", got)
	}
	record, data := componentRecord(component{"postgres", "chroot-pg", map[string]string{
		"PREFIX":      "/home/jarmaster/run/components/postgres",
		"DATA_DIR":    "/mnt/custom-pg",
		"CREDENTIALS": "/home/jarmaster/run/conf/postgres/credentials",
	}})
	if record != "/home/jarmaster/run/conf/postgres/.install-layout-chroot-pg" ||
		!strings.Contains(string(data), "COMPONENT=pg\n") ||
		!strings.Contains(string(data), "DATA_DIR=/mnt/custom-pg\n") {
		t.Fatalf("bad component record: %s\n%s", record, data)
	}
}

func TestHomeMigrationRejectsUnsafeTarget(t *testing.T) {
	for _, path := range []string{"/", "/home", "/tmp", "home/test", "/home/test/../other", "/home/space here"} {
		if _, _, err := checkHome(path, true); err == nil {
			t.Errorf("unsafe target accepted: %s", path)
		}
	}
}

func TestMigrationYAMLRejectsAmbiguousPathKeys(t *testing.T) {
	for _, source := range []string{
		"mysql:\n  installPath: /opt/a\n  installPath: /opt/b\n",
		"mysql:\n  installPath: /opt/a\n---\nmysql:\n  installPath: /opt/b\n",
	} {
		path := filepath.Join(t.TempDir(), "application.yml")
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := yamlSettings(path, func(string, string, *yaml.Node) error { return nil }); err == nil {
			t.Fatalf("ambiguous configuration accepted: %s", source)
		}
	}
}

func TestMigrationPreservesBackupHistory(t *testing.T) {
	target := t.TempDir()
	p := inventory{Target: target, Moves: []move{{From: legacyRoot, To: target}}}
	dir := filepath.Join(target, "run/backups/postgres/sets/pg-1")
	manifest := filepath.Join(dir, "full/backup_manifest")
	if err := os.MkdirAll(filepath.Dir(manifest), 0755); err != nil {
		t.Fatal(err)
	}
	const native = "original native manifest"
	if err := os.WriteFile(manifest, []byte(native), 0600); err != nil {
		t.Fatal(err)
	}
	old := "/opt/jarmaster/run/backups/postgres/sets/pg-1"
	raw := `{"version":2,"format":"physical","platform":"linux","systemIdentifier":"123","walDir":"wal","runs":[{"runId":"run-1","path":"full","nativeManifest":"` + old + `/full/backup_manifest"}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(target, databaseFile)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	db, err := openDatabase(target, "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		"CREATE TABLE DepolyProject(ProjectID TEXT, ServiceName TEXT, DepolyType TEXT, JarPackagePath TEXT, JavaHome TEXT, DepolyBeforeParam TEXT, DepolyAfterParam TEXT)",
		"CREATE TABLE DepolyUploadVersion(VersionPath TEXT)",
		"CREATE TABLE DepolyConfig(ConfigID TEXT, ConfigValue TEXT)",
		"CREATE TABLE ExecuteCommand(CommandContent TEXT)",
		"CREATE TABLE MySQLBackupSet(BackupDir TEXT, Status TEXT)",
		"CREATE TABLE MySQLBackupRun(Path TEXT, ManifestPath TEXT, Status TEXT)",
		"CREATE TABLE PostgresBackupSet(SetID TEXT, BackupDir TEXT, Status TEXT, LastLSN TEXT)",
		"CREATE TABLE PostgresBackupRun(RunID TEXT, Path TEXT, ManifestPath TEXT, Status TEXT, BackupEndLSN TEXT)",
		"CREATE TABLE PostgresBackupTablespace(OriginalPath TEXT, BackupPath TEXT)",
		"INSERT INTO PostgresBackupSet VALUES ('pg-1','" + old + "','active','1/23')",
		"INSERT INTO PostgresBackupRun VALUES ('run-1','" + old + "/full','" + old + "/full/backup_manifest','success','1/23')",
		"INSERT INTO DepolyUploadVersion VALUES ('/srv/custom/version.jar')",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.updateDatabase(); err != nil {
		t.Fatal(err)
	}
	var gotPath, lsn string
	if err := db.QueryRow("SELECT ManifestPath, BackupEndLSN FROM PostgresBackupRun WHERE RunID = 'run-1'").Scan(&gotPath, &lsn); err != nil || gotPath != manifest || lsn != "1/23" {
		t.Fatalf("backup run path=%s LSN=%s err=%v", gotPath, lsn, err)
	}
	if data, err := os.ReadFile(manifest); err != nil || string(data) != native {
		t.Fatalf("native manifest changed: %s (%v)", data, err)
	}
	if err := db.QueryRow("SELECT VersionPath FROM DepolyUploadVersion").Scan(&gotPath); err != nil || gotPath != "/srv/custom/version.jar" {
		t.Fatalf("custom path=%s err=%v", gotPath, err)
	}
	if _, err := db.Exec("UPDATE PostgresBackupRun SET ManifestPath = ?", old+"/full/backup_manifest"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO ExecuteCommand VALUES ('cd /opt/jarmaster; ./custom.sh')"); err != nil {
		t.Fatal(err)
	}
	if err := p.updateDatabase(); err == nil {
		t.Fatal("custom command with a legacy path was accepted")
	}
	if err := db.QueryRow("SELECT ManifestPath FROM PostgresBackupRun").Scan(&gotPath); err != nil || gotPath != old+"/full/backup_manifest" {
		t.Fatalf("metadata changes survived a rejected custom command: %s, %v", gotPath, err)
	}
}

func TestMigrationRejectsUnsafeStateTransitions(t *testing.T) {
	if err := (&transaction{Phase: applying}).commit(); err == nil {
		t.Fatal("partial migration was committed")
	}
	if err := (&transaction{Phase: committed}).rollback(); err == nil {
		t.Fatal("committed migration was rolled back")
	}
	if err := (&transaction{Phase: ready}).cleanup(); err == nil {
		t.Fatal("old copies could be deleted before commit")
	}
}
