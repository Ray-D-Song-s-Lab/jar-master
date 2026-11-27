package backupservice

import (
	"strings"
	"testing"
)

func TestWorkerServicesAreIndependent(t *testing.T) {
	for _, engine := range []string{"mysql", "postgres"} {
		c := Config("/opt/jarmaster", engine, "/opt/worker")
		if c.Name != "jarmaster-backup-"+engine || c.Executable != "/opt/worker" || c.WorkingDirectory != "/opt/jarmaster" {
			t.Fatalf("%+v", c)
		}
		if len(c.Dependencies) != 0 {
			t.Fatal("worker depends on management service")
		}
		for _, bad := range []string{"PartOf=", "BindsTo=", "Requires=jarmaster", "--scope"} {
			if strings.Contains(linuxUnit, bad) {
				t.Fatal(bad)
			}
		}
		if !strings.Contains(linuxUnit, "KillMode=control-group") {
			t.Fatal("orphan tool protection missing")
		}
	}
}
