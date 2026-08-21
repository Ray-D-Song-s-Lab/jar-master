//go:build linux

package postgresbackuputil

import (
	"strings"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestRemoteWrapperArgsUseTCPWithoutLocalDataDir(t *testing.T) {
	args := strings.Join(wrapperArgs(dbutil.Target{Host: "db.example.com", Port: "5432", User: "backup", TLSMode: "verify-identity", TLSCAFile: "/etc/ca.pem"}, "/var/backups/pg", "set-1"), " ")
	for _, want := range []string{"--remote", "--host db.example.com", "--port 5432", "--user backup", "--ssl-mode verify-full", "--ssl-ca-file /etc/ca.pem"} {
		if !strings.Contains(args, want) {
			t.Fatalf("wrapper args %q do not contain %q", args, want)
		}
	}
	if strings.Contains(args, "--data-dir") {
		t.Fatalf("remote wrapper args unexpectedly bind local data dir: %s", args)
	}
}

func TestLocalWrapperArgsKeepDataDir(t *testing.T) {
	args := strings.Join(wrapperArgs(dbutil.Target{Host: "127.0.0.1", Port: "5432", User: "postgres"}, "/var/backups/pg", "set-1"), " ")
	if strings.Contains(args, "--remote") || !strings.Contains(args, "--data-dir") || !strings.Contains(args, "--ssl-mode disable") {
		t.Fatalf("local wrapper args = %s", args)
	}
}
