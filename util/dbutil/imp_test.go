package dbutil

import (
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  string
	}{
		{name: "typical", password: "S3cret-pass_1"},
		{name: "punctuation", password: "a!#%^*+=:.,~-b"},
		{name: "too short", password: "short1", wantErr: "8 到 64"},
		{name: "too long", password: strings.Repeat("a", 65), wantErr: "8 到 64"},
		{name: "single quote", password: "pass'word", wantErr: "引号"},
		{name: "backslash", password: "pass\\word", wantErr: "引号"},
		{name: "space", password: "pass word", wantErr: "空格"},
		{name: "chinese", password: "密码密码密码", wantErr: "ASCII"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidatePassword(%q) = %v, want nil", tc.password, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ValidatePassword(%q) = nil, want an error mentioning %q", tc.password, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want it to mention %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateIdentifierRejectsInjection(t *testing.T) {
	if err := validateIdentifier("root"); err != nil {
		t.Fatalf("validateIdentifier(root) = %v, want nil", err)
	}
	if err := validateIdentifier("root'; DROP"); err == nil {
		t.Error("validateIdentifier accepted a quoted name, want an error")
	}
	if err := validateIdentifier(""); err == nil {
		t.Error("validateIdentifier accepted an empty name, want an error")
	}
}

func TestGlobalVariableQuery(t *testing.T) {
	query, err := globalVariableQuery("binlog_expire_logs_seconds")
	if err != nil {
		t.Fatalf("globalVariableQuery: %v", err)
	}
	if query != "SELECT @@GLOBAL.binlog_expire_logs_seconds" {
		t.Errorf("query = %q", query)
	}
	if _, err := globalVariableQuery("log_bin; DROP TABLE mysql.user"); err == nil {
		t.Error("globalVariableQuery accepted an injected variable name")
	}
}

func TestDSNEscapesGeneratedPasswords(t *testing.T) {
	// Both install scripts generate passwords from openssl, so "+", "/" and "="
	// show up regularly and must not corrupt the connection string.
	password := "ab+cd/ef=="

	driver, dsn, err := Target{
		Engine: EngineMySQL, Host: "127.0.0.1", Port: "3306", User: "root", Password: password,
	}.dsn()
	if err != nil {
		t.Fatalf("mysql dsn: %v", err)
	}
	if driver != "mysql" {
		t.Errorf("driver = %q, want mysql", driver)
	}
	if !strings.Contains(dsn, "root:"+password+"@tcp(127.0.0.1:3306)") {
		t.Errorf("dsn = %q, want the literal credentials", dsn)
	}

	driver, dsn, err = Target{
		Engine: EnginePostgres, Host: "127.0.0.1", Port: "5432", User: "postgres", Password: password,
	}.dsn()
	if err != nil {
		t.Fatalf("postgres dsn: %v", err)
	}
	if driver != "pgx" {
		t.Errorf("driver = %q, want pgx", driver)
	}
	// "+" is a literal in the userinfo component, "/" has to be escaped.
	if !strings.Contains(dsn, "postgres:ab+cd%2Fef==@127.0.0.1:5432/postgres") {
		t.Errorf("dsn = %q, want the password escaped for a URL", dsn)
	}
	if !strings.Contains(dsn, "sslmode=disable") {
		t.Errorf("dsn = %q, want sslmode=disable", dsn)
	}
}

func TestDSNRequiresPort(t *testing.T) {
	if _, _, err := (Target{Engine: EngineMySQL, Host: "127.0.0.1"}).dsn(); err == nil {
		t.Error("dsn without a port succeeded, want an error")
	}
	if _, _, err := (Target{Engine: "sqlite", Port: "1"}).dsn(); err == nil {
		t.Error("dsn for an unknown engine succeeded, want an error")
	}
}

func TestDSNRequiredTLS(t *testing.T) {
	_, dsn, err := (Target{Engine: EngineMySQL, Host: "db.example.com", Port: "3306", User: "root", TLSMode: "required"}).dsn()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dsn, "tls=skip-verify") {
		t.Fatalf("dsn = %q, want required TLS", dsn)
	}
}

func TestPostgresTLSModes(t *testing.T) {
	_, dsn, err := (Target{Engine: EnginePostgres, Host: "db.example.com", Port: "5432", User: "backup", TLSMode: "required"}).dsn()
	if err != nil || !strings.Contains(dsn, "sslmode=require") {
		t.Fatalf("required PostgreSQL TLS dsn = %q, err=%v", dsn, err)
	}
	_, dsn, err = (Target{Engine: EnginePostgres, Host: "db.example.com", Port: "5432", User: "backup", TLSMode: "verify-identity", TLSCAFile: "/etc/ssl/ca.pem"}).dsn()
	if err != nil || !strings.Contains(dsn, "sslmode=verify-full") || !strings.Contains(dsn, "sslrootcert=%2Fetc%2Fssl%2Fca.pem") {
		t.Fatalf("verify-identity PostgreSQL TLS dsn = %q, err=%v", dsn, err)
	}
}

func TestDSNRejectsMissingTLSCA(t *testing.T) {
	if _, _, err := (Target{Engine: EngineMySQL, Host: "db.example.com", Port: "3306", TLSMode: "verify-ca"}).dsn(); err == nil {
		t.Fatal("verify-ca without CA succeeded")
	}
}

func TestPasswordStatements(t *testing.T) {
	mysql := passwordStatements(Target{Engine: EngineMySQL, User: "root"}, "newpass1")
	if len(mysql) != 3 {
		t.Fatalf("mysql statements = %d, want 3", len(mysql))
	}
	// The bundle creates root@localhost and root@'%'; both have to be rotated.
	if !strings.Contains(mysql[0], "'root'@'localhost'") {
		t.Errorf("statement[0] = %q, want the localhost account", mysql[0])
	}
	if !strings.Contains(mysql[1], "'root'@'%'") {
		t.Errorf("statement[1] = %q, want the wildcard account", mysql[1])
	}

	postgres := passwordStatements(Target{Engine: EnginePostgres, User: "postgres"}, "newpass1")
	if len(postgres) != 1 {
		t.Fatalf("postgres statements = %d, want 1", len(postgres))
	}
	if !strings.Contains(postgres[0], `ALTER ROLE "postgres" WITH PASSWORD 'newpass1'`) {
		t.Errorf("statement = %q, want an ALTER ROLE", postgres[0])
	}
}

func TestChangePasswordValidatesBeforeConnecting(t *testing.T) {
	// Port 1 is never a live database: reaching the dial would mean validation
	// was skipped.
	target := Target{Engine: EngineMySQL, Host: "127.0.0.1", Port: "1", User: "root", Password: "x"}
	if err := ChangePassword(target, "short"); err == nil {
		t.Fatal("ChangePassword accepted a short password, want an error")
	} else if !strings.Contains(err.Error(), "8 到 64") {
		t.Errorf("err = %v, want the length error", err)
	}
}
