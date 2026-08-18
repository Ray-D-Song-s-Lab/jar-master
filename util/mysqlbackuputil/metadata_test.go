package mysqlbackuputil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseCheckpoint(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "xtrabackup_checkpoints")
	if err := os.WriteFile(path, []byte("backup_type = full-backuped\nfrom_lsn = 0\nto_lsn = 12345\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cp, err := ParseCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	if cp.ToLSN != "12345" {
		t.Fatalf("to_lsn=%s", cp.ToLSN)
	}
}

func TestParseBinlogInfo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "xtrabackup_binlog_info")
	if err := os.WriteFile(path, []byte("mysql-bin.000003	157\n"), 0644); err != nil {
		t.Fatal(err)
	}
	info, err := ParseBinlogInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.File != "mysql-bin.000003" || info.Position != "157" {
		t.Fatalf("unexpected %s %s", info.File, info.Position)
	}
}
