//go:build linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/chrootrabbitmq"
	"jarmaster-go/component/chrootredis"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/installlayout"
)

// Exercise the same persisted installation layout through config, status-path helpers
// and credentials, without installing services or changing SELinux policy.
func TestLinuxLayoutDefaultsAndExplicitPaths(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root-owned fixture")
	}
	for _, parent := range []string{"/home", "/opt"} {
		t.Run(filepath.Base(parent), func(t *testing.T) { testComponentDefaults(t, parent) })
	}
}

func testComponentDefaults(t *testing.T, parent string) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(parent, "jarmaster-defaults-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = installlayout.Initialize(previous, false); _ = os.RemoveAll(root) })
	resources := filepath.Join(root, "run/resources")
	if err := os.MkdirAll(resources, 0755); err != nil {
		t.Fatal(err)
	}
	marker, _ := json.Marshal(installlayout.Record{Version: 1, Root: root})
	if err := os.WriteFile(filepath.Join(root, installlayout.Marker), marker, 0600); err != nil {
		t.Fatal(err)
	}
	configuration := "jarmaster:\n  port: '18555'\nmysql:\n  host: 127.0.0.1\npostgres:\n  host: 127.0.0.1\nredis:\n  host: 127.0.0.1\n"
	if err := os.WriteFile(filepath.Join(resources, "application.yml"), []byte(configuration), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if err := installlayout.Initialize(root, false); err != nil {
		t.Fatal(err)
	}
	configutil.Init()
	for _, kind := range []chrootdb.Kind{chrootdb.MySQL, chrootdb.Postgres, chrootredis.Kind} {
		if got := kind.InstallPath(); got != filepath.Join(root, "run/components", kind.Name) {
			t.Fatal(got)
		}
		if got := kind.DataPath(); got != filepath.Join(root, "run/data", kind.Name) {
			t.Fatal(got)
		}
		credentials := chrootdb.Credentials{User: kind.DefaultUser, Password: "FixturePassword1", Port: kind.DefaultPort}
		if err := kind.WriteCredentials(credentials); err != nil {
			t.Fatal(err)
		}
		got, err := kind.ReadCredentials()
		if err != nil || got != credentials {
			t.Fatalf("%s: %+v, %v", kind.Name, got, err)
		}
		info, err := os.Stat(kind.CredentialsFile())
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("credentials mode: %v", err)
		}
		if err := configutil.UpdateDatabaseInstall(kind.Section, "/srv/custom-"+kind.Name, "/srv/data-"+kind.Name, kind.DefaultPort); err != nil {
			t.Fatal(err)
		}
		if kind.InstallPath() != "/srv/custom-"+kind.Name || kind.DataPath() != "/srv/data-"+kind.Name {
			t.Fatal("explicit paths lost")
		}
		if kind.CredentialsFile() != filepath.Join(root, "run/conf", kind.Name, "credentials") {
			t.Fatal("credentials path changed with runtime override")
		}
	}
	if got := chrootredis.ConfPath(); got != filepath.Join(root, "run/conf/redis/conf/redis.conf") {
		t.Fatal(got)
	}
	nginx := chrootnginx.Kind.Defaults()
	if nginx.WwwDir != filepath.Join(root, "run/data/nginx/www") || nginx.CertsDir != filepath.Join(root, "run/conf/nginx/certs") {
		t.Fatal(nginx)
	}
	rabbit, err := chrootrabbitmq.ResolveOptions(chrootrabbitmq.Options{})
	if err != nil || rabbit.InstallPath != filepath.Join(root, "run/components/rabbitmq") {
		t.Fatalf("%+v: %v", rabbit, err)
	}
	if chrootrabbitmq.CredentialsPathForConf(rabbit.ConfPath) != filepath.Join(root, "run/conf/rabbitmq/credentials") {
		t.Fatal("rabbitmq credential mismatch")
	}
	for _, file := range []string{"application.yml", "application-custom.yml"} {
		info, err := os.Stat(filepath.Join(resources, file))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("config mode for %s: %v", file, err)
		}
	}
}
