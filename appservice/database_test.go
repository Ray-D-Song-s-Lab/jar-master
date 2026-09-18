package appservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
)

func initDatabaseTestConfig(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("run", "resources"), 0755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	config := "jarmaster:\n  contextpath: /\n" +
		"mysql:\n  open: true\n  host: 127.0.0.1\n  port: 3306\n  user: root\n  password: DefaultPwd1!\n" +
		"postgres:\n  open: true\n  host: 127.0.0.1\n  port: 5432\n  user: postgres\n  password: DefaultPwd1!\n"
	if err := os.WriteFile(filepath.Join("run", "resources", "application.yml"), []byte(config), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	configutil.Init()
}

func TestResolveDatabaseInstallRequestRejectsInvalidInput(t *testing.T) {
	initDatabaseTestConfig(t)

	_, err := ResolveDatabaseInstallRequest(chrootdb.MySQL, DatabaseRequest{InstallPath: "/opt/我的数据库/mysql"})
	if err == nil || !strings.Contains(err.Error(), "不能包含中文") {
		t.Fatalf("err = %v, want Chinese path rejection", err)
	}
	if path := configutil.GetMySQLConfig().InstallPath; path != "" {
		t.Fatalf("installPath = %q, want untouched", path)
	}

	_, err = ResolveDatabaseInstallRequest(chrootdb.Postgres, DatabaseRequest{DataPath: "/var/lib/pg data"})
	if err == nil || !strings.Contains(err.Error(), "不能包含空格") {
		t.Fatalf("err = %v, want space rejection", err)
	}

	_, err = ResolveDatabaseInstallRequest(chrootdb.MySQL, DatabaseRequest{Port: "70000"})
	if err == nil || !strings.Contains(err.Error(), "1-65535") {
		t.Fatalf("err = %v, want port range rejection", err)
	}

	_, err = ResolveDatabaseInstallRequest(chrootdb.Postgres, DatabaseRequest{Listen: "127.0.0.1;rm"})
	if err == nil || !strings.Contains(err.Error(), "监听地址") {
		t.Fatalf("err = %v, want listen rejection", err)
	}

	_, err = ResolveDatabaseInstallRequest(chrootdb.MySQL, DatabaseRequest{Password: "short"})
	if err == nil || !strings.Contains(err.Error(), "8 到 64") {
		t.Fatalf("err = %v, want password rejection", err)
	}
}

func TestResolveDatabaseInstallRequestStoresPasswordInOptions(t *testing.T) {
	initDatabaseTestConfig(t)

	options, err := ResolveDatabaseInstallRequest(chrootdb.MySQL, DatabaseRequest{
		InstallPath: "/opt/chroot-mysql-test",
		Password:    "HeadlessPass1",
	})
	if err != nil {
		t.Fatalf("ResolveDatabaseInstallRequest: %v", err)
	}
	if options.Password != "HeadlessPass1" {
		t.Fatalf("options.Password = %q, want HeadlessPass1", options.Password)
	}
}

func TestResolveDatabaseInstallRequestUsesConfiguredPasswordWhenEmpty(t *testing.T) {
	initDatabaseTestConfig(t)

	options, err := ResolveDatabaseInstallRequest(chrootdb.Postgres, DatabaseRequest{})
	if err != nil {
		t.Fatalf("ResolveDatabaseInstallRequest: %v", err)
	}
	if options.Password != "DefaultPwd1!" {
		t.Fatalf("options.Password = %q, want configured default", options.Password)
	}
}

func TestInstallPasswordPrefersExplicitPassword(t *testing.T) {
	if got := installPassword("ExplicitPwd1!", "DefaultPwd1!"); got != "ExplicitPwd1!" {
		t.Fatalf("explicit password = %q", got)
	}
	if got := installPassword("", "DefaultPwd1!"); got != "DefaultPwd1!" {
		t.Fatalf("fallback password = %q", got)
	}
}

func TestRabbitMQInstallPasswordRequiresConfiguredOrExplicitPassword(t *testing.T) {
	if got := (configutil.RabbitMQConfig{}).UserOrDefault(); got != "admin" {
		t.Fatalf("default user = %q, want admin", got)
	}
	if got := (configutil.RabbitMQConfig{}).PasswordOrDefault(); got != "" {
		t.Fatalf("empty default password = %q, want empty", got)
	}
	if _, err := rabbitMQInstallPassword("", ""); err == nil {
		t.Fatal("empty password should be rejected")
	}
	if got, err := rabbitMQInstallPassword("", "DefaultPwd1!"); err != nil || got != "DefaultPwd1!" {
		t.Fatalf("configured password = %q, err = %v", got, err)
	}
	if got, err := rabbitMQInstallPassword("ExplicitPwd1!", "DefaultPwd1!"); err != nil || got != "ExplicitPwd1!" {
		t.Fatalf("explicit password = %q, err = %v", got, err)
	}
}
