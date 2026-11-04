// Package chrootdb installs the chroot-packaged bundles produced by
// Ray-D-Song/chroot-mysql, Ray-D-Song/chroot-pg and Ray-D-Song/chroot-redis.
// The shared unpack-and-run machinery lives in component/chrootbundle; what is
// left here is the part these three have in common and nginx does not: a
// listening port, a data directory and a generated superuser password. The
// MySQL and PostgreSQL kinds live here; the Redis one lives in
// component/chrootredis together with its Redis-specific helpers.
package chrootdb

import (
	"jarmaster-go/component/chrootbundle"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/installlayout"
	"runtime"
	"strings"
)

// Manifest is the bundle version record shared by every chroot component.
type Manifest = chrootbundle.Manifest

// Kind describes one packaged database. Everything that differs between MySQL
// and PostgreSQL lives here so the install and status code stays single-copy.
type Kind struct {
	chrootbundle.Bundle
	// Section is the application.yml key holding this component's settings.
	Section string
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
	// PasswordEnvKey names the environment variable install.sh reads when a
	// custom initial password is supplied. JarMaster never passes --password on
	// the command line to avoid leaking it through ps.
	PasswordEnvKey string
}

var (
	// MySQL describes the chroot-mysql bundle.
	MySQL = Kind{
		Bundle: chrootbundle.Bundle{
			Name:             "mysql",
			Label:            "MySQL",
			ServiceName:      "chroot-mysql",
			EngineVersionKey: "mysql_package_version",
		},
		Section:         configutil.MySQLSection,
		DefaultPrefix:   "/opt/chroot-mysql",
		DefaultDataDir:  "/var/lib/chroot-mysql/data",
		CredentialsPath: "/etc/chroot-mysql/credentials",
		DefaultPort:     "3306",
		DefaultUser:     "root",
		ListenFlag:      "--bind-address",
		ListenDefault:   "0.0.0.0",
		RootfsProbe:     "usr/sbin/mysqld",
		CredUserKey:     "MYSQL_USER",
		CredPasswordKey: "MYSQL_PASSWORD",
		PasswordEnvKey:  "CHROOT_MYSQL_PASSWORD",
	}

	// Postgres describes the chroot-pg bundle.
	Postgres = Kind{
		Bundle: chrootbundle.Bundle{
			Name:             "postgres",
			Label:            "PostgreSQL",
			ServiceName:      "chroot-pg",
			EngineVersionKey: "postgres_package_version",
		},
		Section:         configutil.PostgresSection,
		DefaultPrefix:   "/opt/chroot-pg",
		DefaultDataDir:  "/var/lib/chroot-pg/data",
		CredentialsPath: "/etc/chroot-pg/credentials",
		DefaultPort:     "5432",
		DefaultUser:     "postgres",
		ListenFlag:      "--listen-addresses",
		ListenDefault:   "*",
		RootfsProbe:     "usr/lib/postgresql/17/bin/postgres",
		CredUserKey:     "POSTGRES_USER",
		CredPasswordKey: "POSTGRES_PASSWORD",
		PasswordEnvKey:  "CHROOT_PG_PASSWORD",
	}
)

// Kinds returns every supported database component.
func Kinds() []Kind {
	return []Kind{MySQL, Postgres}
}

// ArchName returns the normalized CPU architecture used in bundle filenames.
func ArchName() string {
	return chrootbundle.ArchName()
}

// TargetName returns "{os}-{arch}", e.g. linux-amd64.
func TargetName() string {
	return chrootbundle.TargetName()
}

// CanInstall reports whether auto-install is supported here.
func CanInstall() bool {
	return chrootbundle.CanInstall()
}

// PlatformName returns the deploy platform identifier for the status API.
func PlatformName() string {
	return chrootbundle.PlatformName()
}

// BundleName is the install package file name of the only supported target.
func BundleName() string {
	return chrootbundle.BundleName()
}

// InstallPath returns the configured rootfs prefix of the component.
func (k Kind) InstallPath() string {
	return configutil.GetDatabaseConfig(k.Section).InstallPathOrDefault(k.DefaultInstallPath())
}

func (k Kind) DefaultInstallPath() string {
	return installlayout.Path(k.DefaultPrefix, "components", k.Name)
}
func (k Kind) DefaultDataPath() string { return installlayout.Path(k.DefaultDataDir, "data", k.Name) }
func (k Kind) CredentialsFile() string {
	return installlayout.Path(k.CredentialsPath, "conf", k.Name, "credentials")
}
func (k Kind) ConfDir() string { return installlayout.Path(k.DefaultConfDir, "conf", k.Name, "conf") }

// DataPath returns the configured persistent data directory.
func (k Kind) DataPath() string {
	if runtime.GOOS == "windows" && k.Name == Postgres.Name {
		return strings.TrimSpace(configutil.GetDatabaseConfig(k.Section).DataPath)
	}
	return configutil.GetDatabaseConfig(k.Section).DataPathOrDefault(k.DefaultDataPath())
}

// EffectiveServiceName returns the configured native service for a Windows
// PostgreSQL instance, and the fixed bundle service name everywhere else.
func (k Kind) EffectiveServiceName() string {
	if runtime.GOOS == "windows" && k.Name == Postgres.Name {
		if name := strings.TrimSpace(configutil.GetDatabaseConfig(k.Section).ServiceName); name != "" {
			return name
		}
	}
	return k.ServiceName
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
	return k.RootfsInstalled(k.InstallPath(), k.RootfsProbe)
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
		prefix = k.DefaultInstallPath()
	}
	dataDir := strings.TrimSpace(options.DataPath)
	if dataDir == "" {
		dataDir = k.DefaultDataPath()
	}
	args := []string{
		script,
		"--prefix", prefix,
		"--data-dir", dataDir,
		"--port", port,
		k.ListenFlag, listen,
		"--service-name", k.ServiceName,
		"--credentials-file", k.CredentialsFile(),
	}
	if k.ConfDirFlag != "" {
		args = append(args, k.ConfDirFlag, k.ConfDir())
	}
	return args
}

// InstallEnv returns environment variables for install.sh when a custom initial
// password should be applied during bootstrap.
func (k Kind) InstallEnv(options InstallOptions) []string {
	env := []string{}
	if k.Name == Postgres.Name {
		env = append(env, "LANG=C.UTF-8", "LC_ALL=C.UTF-8")
	}
	password := strings.TrimSpace(options.Password)
	if password != "" && k.PasswordEnvKey != "" {
		env = append(env, k.PasswordEnvKey+"="+password)
	}
	if len(env) == 0 {
		return nil
	}
	return env
}
