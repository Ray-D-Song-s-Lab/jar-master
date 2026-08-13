// Package chrootdb installs the chroot-packaged bundles produced by
// Ray-D-Song/chroot-mysql, Ray-D-Song/chroot-pg and Ray-D-Song/chroot-redis.
// Every bundle ships a Debian 12 rootfs plus an install.sh that registers a
// systemd unit, so the components only differ in a handful of constants
// captured by Kind. The MySQL and PostgreSQL kinds live here; the Redis one
// lives in component/chrootredis together with its Redis-specific helpers.
package chrootdb

import (
	"fmt"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/platformutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Kind describes one packaged database. Everything that differs between MySQL
// and PostgreSQL lives here so the install and status code stays single-copy.
type Kind struct {
	// Name is the resource directory and API path segment, e.g. "mysql".
	Name string
	// Label is the human readable name used in messages, e.g. "MySQL".
	Label string
	// Section is the application.yml key holding this component's settings.
	Section string
	// ServiceName is the systemd unit the bundle registers.
	ServiceName string
	// DefaultPrefix is the rootfs install directory used by install.sh.
	DefaultPrefix string
	// DefaultDataDir is the persistent cluster directory, kept across reinstalls.
	DefaultDataDir string
	// CredentialsPath is the root-only file install.sh writes the generated
	// superuser password into.
	CredentialsPath string
	// DefaultPort is the port used when the configuration does not set one.
	DefaultPort string
	// DefaultUser is the superuser install.sh provisions.
	DefaultUser string
	// ListenFlag differs between the upstream scripts.
	ListenFlag string
	// ListenDefault is the value passed with ListenFlag when unset.
	ListenDefault string
	// ConfDirFlag and DefaultConfDir describe the persistent configuration
	// directory. Only bundles that keep their configuration outside the rootfs
	// set them; an empty ConfDirFlag leaves the flag off the command line.
	ConfDirFlag    string
	DefaultConfDir string
	// RootfsProbe is a path below <prefix>/rootfs that only exists once the
	// bundle has been installed.
	RootfsProbe string
	// CredUserKey and CredPasswordKey name the entries of CredentialsPath.
	// CredUserKey is empty for bundles with a single built-in account, whose
	// credentials file only carries the password.
	CredUserKey     string
	CredPasswordKey string
	// EngineVersionKey is the manifest.json field carrying the upstream package
	// version, e.g. "mysql_package_version".
	EngineVersionKey string
}

var (
	// MySQL describes the chroot-mysql bundle.
	MySQL = Kind{
		Name:             "mysql",
		Label:            "MySQL",
		Section:          configutil.MySQLSection,
		ServiceName:      "chroot-mysql",
		DefaultPrefix:    "/opt/chroot-mysql",
		DefaultDataDir:   "/var/lib/chroot-mysql/data",
		CredentialsPath:  "/etc/chroot-mysql/credentials",
		DefaultPort:      "3306",
		DefaultUser:      "root",
		ListenFlag:       "--bind-address",
		ListenDefault:    "0.0.0.0",
		RootfsProbe:      "usr/sbin/mysqld",
		CredUserKey:      "MYSQL_USER",
		CredPasswordKey:  "MYSQL_PASSWORD",
		EngineVersionKey: "mysql_package_version",
	}

	// Postgres describes the chroot-pg bundle.
	Postgres = Kind{
		Name:             "postgres",
		Label:            "PostgreSQL",
		Section:          configutil.PostgresSection,
		ServiceName:      "chroot-pg",
		DefaultPrefix:    "/opt/chroot-pg",
		DefaultDataDir:   "/var/lib/chroot-pg/data",
		CredentialsPath:  "/etc/chroot-pg/credentials",
		DefaultPort:      "5432",
		DefaultUser:      "postgres",
		ListenFlag:       "--listen-addresses",
		ListenDefault:    "*",
		RootfsProbe:      "usr/lib/postgresql/17/bin/postgres",
		CredUserKey:      "POSTGRES_USER",
		CredPasswordKey:  "POSTGRES_PASSWORD",
		EngineVersionKey: "postgres_package_version",
	}
)

// Kinds returns every supported database component.
func Kinds() []Kind {
	return []Kind{MySQL, Postgres}
}

// ArchName returns the normalized CPU architecture used in bundle filenames.
func ArchName() string {
	switch runtime.GOARCH {
	case "amd64", "x86_64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return runtime.GOARCH
	}
}

// TargetName returns "{os}-{arch}", e.g. linux-amd64.
func TargetName() string {
	return runtime.GOOS + "-" + ArchName()
}

// CanInstall reports whether auto-install is supported here. The upstream
// bundles carry a Debian amd64 rootfs and require systemd, so Linux amd64 is
// the only target.
func CanInstall() bool {
	return TargetName() == "linux-amd64"
}

// PlatformName returns the deploy platform identifier for the status API.
func PlatformName() string {
	return platformutil.GetDepolyPlatform() + "/" + ArchName()
}

// InstallPath returns the configured rootfs prefix of the component.
func (k Kind) InstallPath() string {
	return configutil.GetDatabaseConfig(k.Section).InstallPathOrDefault(k.DefaultPrefix)
}

// DataPath returns the configured persistent data directory.
func (k Kind) DataPath() string {
	return configutil.GetDatabaseConfig(k.Section).DataPathOrDefault(k.DefaultDataDir)
}

// Port returns the configured port of the component.
func (k Kind) Port() string {
	return configutil.GetDatabaseConfig(k.Section).PortOrDefault(k.DefaultPort)
}

// User returns the configured superuser of the component.
func (k Kind) User() string {
	return configutil.GetDatabaseConfig(k.Section).UserOrDefault(k.DefaultUser)
}

// IsInstalled reports whether the bundle rootfs has been unpacked into the
// configured prefix.
func (k Kind) IsInstalled() bool {
	_, err := os.Stat(filepath.Join(k.InstallPath(), "rootfs", filepath.FromSlash(k.RootfsProbe)))
	return err == nil
}

// StateDir is where JarMaster keeps its own per-component files, currently only
// the manifest copied out of the bundle.
func (k Kind) StateDir() string {
	return filepath.Join("run", "components", k.Name)
}

// BundleName is the install package file name of the only supported target.
func BundleName() string {
	return "linux-amd64.tar.gz"
}

// BundlePath locates the install package, preferring the copy unpacked from the
// embedded resources at startup.
func (k Kind) BundlePath() (string, error) {
	name := BundleName()
	candidates := []string{
		filepath.Join("run", "resources", k.Name, name),
		filepath.Join("resources", k.Name, name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s 安装包不存在，请将 %s 放入 resources/%s/ 目录（可执行 task fetch-db-res -- --only=%s）",
		k.Label, name, k.Name, k.Name)
}

// InstallOptions carries the choices made in the install dialog. Empty fields
// fall back to the upstream defaults.
type InstallOptions struct {
	InstallPath string
	DataPath    string
	Port        string
	Listen      string
	Password    string
}

// Result reports the connection settings of a finished install.
type Result struct {
	Host     string
	Port     string
	User     string
	Password string
}

// installArgs renders the install.sh command line. It is separate from the
// install itself so the argument order can be covered by tests on any platform.
func (k Kind) installArgs(script string, options InstallOptions) []string {
	listen := strings.TrimSpace(options.Listen)
	if listen == "" {
		listen = k.ListenDefault
	}
	port := strings.TrimSpace(options.Port)
	if port == "" {
		port = k.DefaultPort
	}
	prefix := strings.TrimSpace(options.InstallPath)
	if prefix == "" {
		prefix = k.DefaultPrefix
	}
	dataDir := strings.TrimSpace(options.DataPath)
	if dataDir == "" {
		dataDir = k.DefaultDataDir
	}
	args := []string{
		script,
		"--prefix", prefix,
		"--data-dir", dataDir,
		"--port", port,
		k.ListenFlag, listen,
		"--service-name", k.ServiceName,
		"--credentials-file", k.CredentialsPath,
	}
	if k.ConfDirFlag != "" {
		args = append(args, k.ConfDirFlag, k.DefaultConfDir)
	}
	return args
}
