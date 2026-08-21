//go:build linux

package mysqlbackuputil

import (
	"os"
	"strings"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestLogicalClientDefaultsFileIsPrivate(t *testing.T) {
	target := dbutil.Target{
		Host: "db.example.com", Port: "3306", User: "backup", Password: "secret-value",
		TLSMode: "verify-ca", TLSCAFile: "/etc/mysql/ca.pem",
	}
	path, cleanup, err := logicalClientDefaultsFile(target)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("defaults file permissions = %o, want 600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	contents := string(data)
	if !strings.Contains(contents, "password=\"secret-value\"") || !strings.Contains(contents, "ssl-mode=VERIFY-CA") || !strings.Contains(contents, "ssl-ca=\"/etc/mysql/ca.pem\"") {
		t.Fatalf("defaults file contents = %q", contents)
	}
	if strings.Contains(defaultsArg(path), target.Password) {
		t.Fatal("password appeared in command arguments")
	}
}

func TestParseDumpBinlogCoordinate(t *testing.T) {
	path := t.TempDir() + "/dump.sql"
	data := []byte("-- CHANGE REPLICATION SOURCE TO SOURCE_LOG_FILE='mysql-bin.000123', SOURCE_LOG_POS=456;\n")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ParseDumpBinlogCoordinate(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.File != "mysql-bin.000123" || got.Position != "456" {
		t.Fatalf("coordinate = %#v", got)
	}
}
