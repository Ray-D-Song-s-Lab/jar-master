package configutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestLoadConfigTracksBackupSectionPresence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "application.yml")
	data := []byte("mysql:\n  host: localhost\n  backup:\n    enabled: false\npostgres:\n  host: localhost\n")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	config, _ := loadConfig(path)
	if config == nil {
		t.Fatal("expected configuration to load")
	}
	if !config.MySQL.backupConfigured || config.MySQL.Backup.Enabled {
		t.Fatalf("MySQL backup presence = %v, config = %+v", config.MySQL.backupConfigured, config.MySQL.Backup)
	}
	if config.Postgres.backupConfigured {
		t.Fatal("missing PostgreSQL backup section was marked as configured")
	}
}

func TestPostgresBackupDefaults(t *testing.T) {
	cfg := (PostgresBackupConfig{}).WithDefaultsFor(defaultPostgresBackupDir)
	if cfg.BackupDir != defaultPostgresBackupDir || cfg.FullIntervalDays != 7 || cfg.IncrementalIntervalMinutes != 5 || cfg.RetainFullSets != 4 {
		t.Fatalf("unexpected PostgreSQL defaults: %+v", cfg)
	}
	if err := cfg.ValidatePostgres(); err != nil {
		t.Fatalf("default PostgreSQL config rejected: %v", err)
	}
}

func TestPostgresBackupModeValidation(t *testing.T) {
	if err := (DatabaseBackupConfig{Mode: "logical"}).ValidatePostgres(); err == nil {
		t.Fatal("PostgreSQL logical mode succeeded")
	}
	if err := (DatabaseBackupConfig{Mode: "physical"}).ValidatePostgres(); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePostgresTLS(t *testing.T) {
	if err := ValidateDatabaseTLS("PostgreSQL", "verify-identity", ""); err == nil {
		t.Fatal("verify-identity without CA succeeded")
	}
	if err := ValidateDatabaseTLS("PostgreSQL", "required", ""); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresBackupSectionOmitsMySQLOptions(t *testing.T) {
	section := postgresBackupSectionMap(PostgresBackupConfig{BackupDir: "/backup", FullIntervalDays: 7, FullAtHour: 2, IncrementalIntervalMinutes: 5, RetainFullSets: 4})
	if _, ok := section["compress"]; ok {
		t.Fatal("PostgreSQL configuration must not serialize MySQL compression")
	}
	if _, ok := section["linuxThrottleMBps"]; ok {
		t.Fatal("PostgreSQL configuration must not serialize MySQL throttle")
	}
}

func TestPostgresBackupYAMLOmitsMySQLOptions(t *testing.T) {
	data, err := yaml.Marshal(struct {
		Backup DatabaseBackupConfig `yaml:"backup"`
	}{Backup: DatabaseBackupConfig{Enabled: false, BackupDir: "run/backups/postgres"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "compress:") || strings.Contains(string(data), "linuxThrottleMBps:") {
		t.Fatalf("serialized PostgreSQL backup contains MySQL fields: %s", data)
	}
}

func TestPostgresServiceNameIsPersistedOnlyForPostgres(t *testing.T) {
	postgres := databaseSectionMapFor(PostgresSection, DatabaseConfig{DataPath: `C:\Program Files\PostgreSQL\17\data`, ServiceName: "postgresql-x64-17"})
	if postgres["serviceName"] != "postgresql-x64-17" {
		t.Fatalf("postgres serviceName = %v", postgres["serviceName"])
	}
	mysql := databaseSectionMapFor(MySQLSection, DatabaseConfig{ServiceName: "should-not-be-written"})
	if _, ok := mysql["serviceName"]; ok {
		t.Fatal("MySQL configuration unexpectedly serialized PostgreSQL serviceName")
	}
	var parsed DatabaseConfig
	applyDatabaseSection(&parsed, map[string]interface{}{"serviceName": "postgresql-x64-17", "dataPath": `C:\data`})
	if parsed.ServiceName != "postgresql-x64-17" || parsed.DataPath != `C:\data` {
		t.Fatalf("parsed Windows PostgreSQL config = %+v", parsed)
	}
}

func TestRedisBindAddressIsPersistedOnlyForRedis(t *testing.T) {
	redis := databaseSectionMapFor(RedisSection, DatabaseConfig{BindAddress: "0.0.0.0"})
	if redis["bindAddress"] != "0.0.0.0" {
		t.Fatalf("Redis bindAddress = %v", redis["bindAddress"])
	}
	mysql := databaseSectionMapFor(MySQLSection, DatabaseConfig{BindAddress: "127.0.0.1"})
	if _, ok := mysql["bindAddress"]; ok {
		t.Fatal("MySQL configuration unexpectedly serialized Redis bindAddress")
	}
	var parsed DatabaseConfig
	applyDatabaseSection(&parsed, map[string]interface{}{"bindAddress": "127.0.0.1"})
	if parsed.BindAddress != "127.0.0.1" {
		t.Fatalf("parsed Redis bindAddress = %q", parsed.BindAddress)
	}
}
