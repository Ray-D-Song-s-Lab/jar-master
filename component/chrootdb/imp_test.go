package chrootdb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// argValue returns the value following flag in an install.sh command line.
func argValue(args []string, flag string) string {
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestInstallArgsUsePerKindListenFlag(t *testing.T) {
	cases := []struct {
		name       string
		kind       Kind
		options    InstallOptions
		wantFlag   string
		wantListen string
		wantPort   string
		wantPrefix string
	}{
		{
			name:       "mysql defaults",
			kind:       MySQL,
			wantFlag:   "--bind-address",
			wantListen: "0.0.0.0",
			wantPort:   "3306",
			wantPrefix: "/opt/chroot-mysql",
		},
		{
			name:       "postgres defaults",
			kind:       Postgres,
			wantFlag:   "--listen-addresses",
			wantListen: "*",
			wantPort:   "5432",
			wantPrefix: "/opt/chroot-pg",
		},
		{
			name:       "postgres overrides",
			kind:       Postgres,
			options:    InstallOptions{InstallPath: "/data/pg", Port: "6543", Listen: "127.0.0.1"},
			wantFlag:   "--listen-addresses",
			wantListen: "127.0.0.1",
			wantPort:   "6543",
			wantPrefix: "/data/pg",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := tc.kind.installArgs("/tmp/pkg/install.sh", tc.options)
			if args[0] != "/tmp/pkg/install.sh" {
				t.Fatalf("args[0] = %q, want the script path first", args[0])
			}
			if got := argValue(args, tc.wantFlag); got != tc.wantListen {
				t.Errorf("%s = %q, want %q", tc.wantFlag, got, tc.wantListen)
			}
			if got := argValue(args, "--port"); got != tc.wantPort {
				t.Errorf("--port = %q, want %q", got, tc.wantPort)
			}
			if got := argValue(args, "--prefix"); got != tc.wantPrefix {
				t.Errorf("--prefix = %q, want %q", got, tc.wantPrefix)
			}
			if got := argValue(args, "--service-name"); got != tc.kind.ServiceName {
				t.Errorf("--service-name = %q, want %q", got, tc.kind.ServiceName)
			}
			if got := argValue(args, "--credentials-file"); got != tc.kind.CredentialsPath {
				t.Errorf("--credentials-file = %q, want %q", got, tc.kind.CredentialsPath)
			}
			// The other kind's flag must never appear: install.sh rejects unknown
			// arguments outright.
			other := "--bind-address"
			if tc.wantFlag == other {
				other = "--listen-addresses"
			}
			if argValue(args, other) != "" {
				t.Errorf("args = %v, want no %s", args, other)
			}
		})
	}
}

func TestReadCredentialsParsesUpstreamFile(t *testing.T) {
	dir := t.TempDir()
	kind := MySQL
	kind.CredentialsPath = filepath.Join(dir, "credentials")
	content := "MYSQL_USER=root\nMYSQL_PASSWORD=abc123==+/\nMYSQL_PORT=3307\n"
	if err := os.WriteFile(kind.CredentialsPath, []byte(content), 0600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	credentials, err := kind.ReadCredentials()
	if err != nil {
		t.Fatalf("ReadCredentials: %v", err)
	}
	if credentials.User != "root" {
		t.Errorf("user = %q, want root", credentials.User)
	}
	// Generated passwords contain base64 padding, which must survive the parse.
	if credentials.Password != "abc123==+/" {
		t.Errorf("password = %q, want abc123==+/", credentials.Password)
	}
	if credentials.Port != "3307" {
		t.Errorf("port = %q, want 3307", credentials.Port)
	}
}

func TestReadCredentialsReportsMissingFile(t *testing.T) {
	kind := Postgres
	kind.CredentialsPath = filepath.Join(t.TempDir(), "absent")

	if _, err := kind.ReadCredentials(); err == nil {
		t.Fatal("ReadCredentials succeeded, want an error")
	} else if !strings.Contains(err.Error(), "不存在") {
		t.Errorf("err = %v, want it to mention the missing file", err)
	}
}

func TestWriteCredentialsRoundTripsAndRestrictsMode(t *testing.T) {
	kind := Postgres
	kind.CredentialsPath = filepath.Join(t.TempDir(), "etc", "credentials")

	written := Credentials{User: "postgres", Password: "s3cret-value", Port: "5432"}
	if err := kind.WriteCredentials(written); err != nil {
		t.Fatalf("WriteCredentials: %v", err)
	}
	info, err := os.Stat(kind.CredentialsPath)
	if err != nil {
		t.Fatalf("stat credentials: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Errorf("mode = %o, want 600", mode)
	}
	read, err := kind.ReadCredentials()
	if err != nil {
		t.Fatalf("ReadCredentials: %v", err)
	}
	if read != written {
		t.Errorf("read = %+v, want %+v", read, written)
	}
}

func TestReadManifestPicksPerKindEngineVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(Postgres.StateDir(), 0755); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	manifest := `{"bundle_version":"v0.1.1","architecture":"amd64","postgres_package_version":"17.10-1.pgdg12+1"}`
	if err := os.WriteFile(filepath.Join(Postgres.StateDir(), "manifest.json"), []byte(manifest), 0644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	got := Postgres.ReadManifest()
	if got.BundleVersion != "v0.1.1" {
		t.Errorf("bundleVersion = %q, want v0.1.1", got.BundleVersion)
	}
	if got.EngineVersion != "17.10-1.pgdg12+1" {
		t.Errorf("engineVersion = %q, want 17.10-1.pgdg12+1", got.EngineVersion)
	}
	// A component that was never installed reports empty versions rather than
	// failing the status endpoint.
	if empty := MySQL.ReadManifest(); empty != (Manifest{}) {
		t.Errorf("mysql manifest = %+v, want zero value", empty)
	}
}

func TestBundlePathPrefersRuntimeResources(t *testing.T) {
	t.Chdir(t.TempDir())

	if _, err := MySQL.BundlePath(); err == nil {
		t.Fatal("BundlePath succeeded without a bundle, want an error")
	}

	staged := filepath.Join("resources", "mysql")
	if err := os.MkdirAll(staged, 0755); err != nil {
		t.Fatalf("create resources dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staged, BundleName()), []byte("x"), 0644); err != nil {
		t.Fatalf("write bundle: %v", err)
	}
	path, err := MySQL.BundlePath()
	if err != nil {
		t.Fatalf("BundlePath: %v", err)
	}
	if path != filepath.Join("resources", "mysql", BundleName()) {
		t.Errorf("path = %q, want the staged bundle", path)
	}

	runtimeDir := filepath.Join("run", "resources", "mysql")
	if err := os.MkdirAll(runtimeDir, 0755); err != nil {
		t.Fatalf("create runtime dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, BundleName()), []byte("x"), 0644); err != nil {
		t.Fatalf("write runtime bundle: %v", err)
	}
	path, err = MySQL.BundlePath()
	if err != nil {
		t.Fatalf("BundlePath: %v", err)
	}
	if path != filepath.Join(runtimeDir, BundleName()) {
		t.Errorf("path = %q, want the unpacked runtime bundle", path)
	}
}
