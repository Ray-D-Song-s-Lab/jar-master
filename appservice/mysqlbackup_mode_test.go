package appservice

import (
	"os"
	"path/filepath"
	"testing"

	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/mysqlbackuputil"
)

func TestValidateBackupChainMode(t *testing.T) {
	root := t.TempDir()
	target := dbutil.Target{Host: "db.example.com", Port: "3306", User: "backup"}
	if err := validateBackupChainMode(root, mysqlbackuputil.ModePhysical, target); err != nil {
		t.Fatalf("legacy physical chain = %v, want nil", err)
	}
	if err := validateBackupChainMode(root, mysqlbackuputil.ModeLogical, target); err == nil {
		t.Fatal("logical mode accepted a legacy physical chain")
	}

	manifest := mysqlbackuputil.NewLogicalBackupManifest(
		"linux",
		target,
		"full/dump.sql", false,
		mysqlbackuputil.BinlogCoordinate{File: "mysql-bin.000001", Position: "4"},
	)
	if err := mysqlbackuputil.WriteBackupManifest(root, manifest); err != nil {
		t.Fatal(err)
	}
	if err := validateBackupChainMode(root, mysqlbackuputil.ModeLogical, target); err != nil {
		t.Fatalf("logical chain = %v, want nil", err)
	}
	if err := validateBackupChainMode(root, mysqlbackuputil.ModePhysical, target); err == nil {
		t.Fatal("physical mode accepted a logical chain")
	}

	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := validateBackupChainMode(root, mysqlbackuputil.ModePhysical, target); err == nil {
		t.Fatal("physical mode accepted an invalid manifest")
	}
}
