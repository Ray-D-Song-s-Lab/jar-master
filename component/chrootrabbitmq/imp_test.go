package chrootrabbitmq

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDefaultsAndBundleContract(t *testing.T) {
	if Bundle.ServiceName != "chroot-rabbitmq" || Bundle.EngineVersionKey != "rabbitmq_package_version" {
		t.Fatalf("unexpected bundle contract: %#v", Bundle)
	}
	o, err := ResolveOptions(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if o.InstallPath != DefaultPrefix || o.Port != DefaultPort || o.ManagementPort != DefaultManagementPort || o.BindAddress != DefaultBindAddress {
		t.Fatalf("defaults = %#v", o)
	}
	if DefaultBindAddress != "0.0.0.0" {
		t.Fatalf("default bind address = %q, want 0.0.0.0", DefaultBindAddress)
	}
}

func TestInstallArgsAndCredentials(t *testing.T) {
	o, err := ResolveOptions(Options{InstallPath: "/opt/rabbit", DataPath: "/var/lib/rabbit", ConfPath: "/etc/rabbit", LogPath: "/var/log/rabbit", Port: "5673", ManagementPort: "15673", BindAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"install.sh", "--prefix", "/opt/rabbit", "--data-dir", "/var/lib/rabbit", "--conf-dir", "/etc/rabbit", "--log-dir", "/var/log/rabbit", "--port", "5673", "--mgmt-port", "15673", "--bind-address", "127.0.0.1", "--service-name", "chroot-rabbitmq", "--credentials-file", "/etc/credentials"}
	if got := installArgs("install.sh", o); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %#v, want %#v", got, want)
	}
	file := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(file, []byte("RABBITMQ_USER=admin\nRABBITMQ_PASSWORD=secret123\nRABBITMQ_AMQP_PORT=5673\nRABBITMQ_MGMT_PORT=15673\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := readCredentials(file)
	if err != nil || c != (Credentials{User: "admin", Password: "secret123", Port: "5673", ManagementPort: "15673"}) {
		t.Errorf("credentials = %#v, %v", c, err)
	}
}

func TestCredentialsPathForConf(t *testing.T) {
	if got := CredentialsPathForConf(DefaultConfDir); got != CredentialsPath {
		t.Fatalf("default credentials path = %q, want %q", got, CredentialsPath)
	}
	if got := CredentialsPathForConf("/etc/rabbit-test/conf"); got != "/etc/rabbit-test/credentials" {
		t.Fatalf("custom credentials path = %q", got)
	}
}

func TestResolveOptionsRejectsInvalidValues(t *testing.T) {
	for _, input := range []Options{{Port: "0"}, {ManagementPort: "70000"}, {BindAddress: "127.0.0.1;rm"}, {Password: "short"}} {
		if _, err := ResolveOptions(input); err == nil {
			t.Errorf("ResolveOptions(%#v) succeeded", input)
		}
	}
}

func TestRootfsProbe(t *testing.T) {
	dir := t.TempDir()
	if IsInstalled(dir) {
		t.Fatal("empty directory reported installed")
	}
	probe := filepath.Join(dir, "rootfs", "usr", "sbin")
	if err := os.MkdirAll(probe, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(probe, "rabbitmq-server"), nil, 0755); err != nil {
		t.Fatal(err)
	}
	if !IsInstalled(dir) {
		t.Fatal("rootfs probe not detected")
	}
}

func TestWaitReadyRejectsClosedPort(t *testing.T) {
	if err := waitReady("1", "1", time.Millisecond, nil); err == nil {
		t.Fatal("WaitReady succeeded for closed ports")
	}
}
