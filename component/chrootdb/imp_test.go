package chrootdb

import (
	"jarmaster-go/component/chrootbundle"
	"os"
	"path/filepath"
	"reflect"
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

// The Redis bundle keeps its configuration outside the rootfs and takes the
// directory as a flag; the database bundles have no such flag and reject
// unknown arguments.
func TestInstallArgsAppendConfDirOnlyWhenSet(t *testing.T) {
	withConfDir := Kind{
		Bundle:         chrootbundle.Bundle{ServiceName: "chroot-redis"},
		DefaultPrefix:  "/opt/chroot-redis",
		DefaultDataDir: "/var/lib/chroot-redis/data",
		DefaultPort:    "6379",
		ListenFlag:     "--bind",
		ListenDefault:  "127.0.0.1",
		ConfDirFlag:    "--conf-dir",
		DefaultConfDir: "/etc/chroot-redis/conf",
	}

	args := withConfDir.installArgs("/tmp/pkg/install.sh", InstallOptions{})
	if got := argValue(args, "--conf-dir"); got != "/etc/chroot-redis/conf" {
		t.Errorf("--conf-dir = %q, want /etc/chroot-redis/conf", got)
	}
	if got := argValue(args, "--bind"); got != "127.0.0.1" {
		t.Errorf("--bind = %q, want 127.0.0.1", got)
	}
	if got := argValue(MySQL.installArgs("/tmp/pkg/install.sh", InstallOptions{}), "--conf-dir"); got != "" {
		t.Errorf("mysql --conf-dir = %q, want it absent", got)
	}
}

func TestInstallEnvUsesPasswordEnvKey(t *testing.T) {
	env := MySQL.InstallEnv(InstallOptions{Password: "HeadlessPass1"})
	if len(env) != 1 || env[0] != "CHROOT_MYSQL_PASSWORD=HeadlessPass1" {
		t.Fatalf("env = %v, want CHROOT_MYSQL_PASSWORD=HeadlessPass1", env)
	}
	if got := argValue(MySQL.installArgs("/tmp/pkg/install.sh", InstallOptions{Password: "HeadlessPass1"}), "--password"); got != "" {
		t.Fatalf("--password = %q, want password omitted from argv", got)
	}
	if MySQL.InstallEnv(InstallOptions{}) != nil {
		t.Fatal("InstallEnv without password should return nil")
	}
}

func TestPostgresInstallEnvPinsLocale(t *testing.T) {
	if got := Postgres.InstallEnv(InstallOptions{}); !reflect.DeepEqual(got, []string{"LANG=C.UTF-8", "LC_ALL=C.UTF-8"}) {
		t.Fatalf("env = %v, want PostgreSQL locale environment", got)
	}

	got := Postgres.InstallEnv(InstallOptions{Password: "HeadlessPass1"})
	want := []string{"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "CHROOT_PG_PASSWORD=HeadlessPass1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("env = %v, want %v", got, want)
	}
	seen := make(map[string]bool)
	for _, item := range got {
		name, _, ok := strings.Cut(item, "=")
		if !ok || seen[name] {
			t.Fatalf("environment contains duplicate or invalid entry: %v", got)
		}
		seen[name] = true
	}
}

// The Redis bundle has a single built-in account, so its credentials file
// carries no user entry.
func TestCredentialsWithoutUserKey(t *testing.T) {
	kind := Kind{
		Bundle:          chrootbundle.Bundle{Label: "Redis"},
		DefaultUser:     "default",
		CredentialsPath: filepath.Join(t.TempDir(), "credentials"),
		CredPasswordKey: "REDIS_PASSWORD",
	}
	content := "REDIS_PASSWORD=deadbeef\nREDIS_PORT=6380\n"
	if err := os.WriteFile(kind.CredentialsPath, []byte(content), 0600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	credentials, err := kind.ReadCredentials()
	if err != nil {
		t.Fatalf("ReadCredentials: %v", err)
	}
	if credentials.User != "default" {
		t.Errorf("user = %q, want the built-in account", credentials.User)
	}
	if credentials.Password != "deadbeef" || credentials.Port != "6380" {
		t.Errorf("credentials = %+v, want deadbeef/6380", credentials)
	}

	if err := kind.WriteCredentials(Credentials{Password: "rotated1", Port: "6380"}); err != nil {
		t.Fatalf("WriteCredentials: %v", err)
	}
	written, err := os.ReadFile(kind.CredentialsPath)
	if err != nil {
		t.Fatalf("read credentials: %v", err)
	}
	// install.sh only understands the two keys it writes itself.
	if want := "REDIS_PASSWORD=rotated1\nREDIS_PORT=6380\n"; string(written) != want {
		t.Errorf("file = %q, want %q", written, want)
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
