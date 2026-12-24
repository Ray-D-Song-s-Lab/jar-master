package backupservice

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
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
		if !strings.Contains(linuxUnit, "RequiresMountsFor={{.WorkingDirectory|cmd}}") {
			t.Fatal("worker must wait for the installation volume")
		}
	}
}

func TestStageExecutablePreservesRunningVersions(t *testing.T) {
	root := t.TempDir()
	first := []byte("worker version one")
	oldPath, err := StageExecutable(root, first)
	if err != nil {
		t.Fatal(err)
	}
	oldTime := time.Unix(100000, 0)
	if err = os.Chtimes(oldPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	again, err := StageExecutable(root, first)
	if err != nil || again != oldPath {
		t.Fatalf("same payload path=%s err=%v", again, err)
	}
	info, err := os.Stat(again)
	if err != nil || !info.ModTime().Equal(oldTime) {
		t.Fatalf("rewrote existing executable: %v %v", info, err)
	}
	running, err := os.Open(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()
	newPath, err := StageExecutable(root, []byte("worker version two"))
	if err != nil || newPath == oldPath {
		t.Fatalf("new payload path=%s err=%v", newPath, err)
	}
	old, err := io.ReadAll(running)
	if err != nil || string(old) != string(first) {
		t.Fatalf("running version changed: %q %v", old, err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		t.Fatalf("executable mode=%o", info.Mode().Perm())
	}
	if err = os.WriteFile(newPath, []byte("tampered"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = StageExecutable(root, []byte("worker version two")); err == nil {
		t.Fatal("accepted a corrupted version directory")
	}
	if _, err = StageExecutable(root, nil); err == nil {
		t.Fatal("accepted empty embedded worker")
	}
}
