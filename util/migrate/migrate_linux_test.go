package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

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
		"CREATE TABLE DepolyProject(JarPackagePath TEXT, JavaHome TEXT, DepolyBeforeParam TEXT, DepolyAfterParam TEXT)",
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
