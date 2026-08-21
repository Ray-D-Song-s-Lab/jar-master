package configutil

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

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
