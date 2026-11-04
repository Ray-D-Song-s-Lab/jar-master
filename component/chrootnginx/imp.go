// Package chrootnginx installs the chroot-packaged Nginx bundle produced by
// Ray-D-Song/chroot-nginx. The bundle uses the same unpack-and-run machinery as
// the database bundles (component/chrootbundle) but a different install.sh
// contract: no data directory, no port to listen on and no credentials, and
// instead four persistent directories that are bind mounted into the rootfs.
package chrootnginx

import (
	"fmt"
	"jarmaster-go/component/chrootbundle"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/pathutil"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Component describes the chroot-nginx bundle.
type Component struct {
	chrootbundle.Bundle
	// DefaultPrefix is the rootfs install directory used by install.sh.
	DefaultPrefix string
	// The remaining directories survive reinstalls; upstream bind mounts them
	// into the rootfs at /etc/nginx/conf.d, /etc/nginx/certs, /var/www/html and
	// /var/log/nginx.
	DefaultConfDir  string
	DefaultCertsDir string
	DefaultWwwDir   string
	DefaultLogDir   string
	// DefaultPort is the listen port install.sh seeds the default site with.
	DefaultPort string
	// RootfsProbe is a path below <prefix>/rootfs that only exists once the
	// bundle has been installed.
	RootfsProbe string
}

// Kind is the only chroot-nginx bundle.
//
// reload is part of the action set because the systemd unit ships an ExecReload
// that runs "nginx -t" before signalling the master, which is exactly what the
// configuration editor needs after a save.
var Kind = Component{
	Bundle: chrootbundle.Bundle{
		Name:             "nginx",
		Label:            "Nginx",
		ServiceName:      "chroot-nginx",
		EngineVersionKey: "nginx_package_version",
		ServiceActions:   []string{"start", "stop", "restart", "reload"},
	},
	DefaultPrefix:   "/opt/chroot-nginx",
	DefaultConfDir:  "/etc/chroot-nginx/conf.d",
	DefaultCertsDir: "/etc/chroot-nginx/certs",
	DefaultWwwDir:   "/var/lib/chroot-nginx/www",
	DefaultLogDir:   "/var/log/chroot-nginx",
	DefaultPort:     "80",
	RootfsProbe:     "usr/sbin/nginx",
}

// Options carries the choices made in the install dialog. Empty fields fall
// back to the upstream defaults.
type Options struct {
	InstallPath string
	ConfDir     string
	CertsDir    string
	WwwDir      string
	LogDir      string
	Port        string
}

// Defaults returns the upstream layout.
func (c Component) Defaults() Options {
	return Options{
		InstallPath: installlayout.Path(c.DefaultPrefix, "components", c.Name),
		ConfDir:     installlayout.Path(c.DefaultConfDir, "conf", c.Name, "conf.d"),
		CertsDir:    installlayout.Path(c.DefaultCertsDir, "conf", c.Name, "certs"),
		WwwDir:      installlayout.Path(c.DefaultWwwDir, "data", c.Name, "www"),
		LogDir:      installlayout.Path(c.DefaultLogDir, "logs", c.Name),
		Port:        c.DefaultPort,
	}
}

// Current returns the layout of the installed instance, taking whatever the
// last install recorded and falling back to the upstream defaults.
func (c Component) Current() Options {
	cfg := configutil.GetNginxConfig()
	defaults := c.Defaults()
	return Options{
		InstallPath: cfg.InstallPathOrDefault(defaults.InstallPath),
		ConfDir:     cfg.ConfPathOrDefault(defaults.ConfDir),
		CertsDir:    cfg.CertsPathOrDefault(defaults.CertsDir),
		WwwDir:      cfg.WwwPathOrDefault(defaults.WwwDir),
		LogDir:      cfg.LogPathOrDefault(defaults.LogDir),
		Port:        cfg.PortOrDefault(c.DefaultPort),
	}
}

// IsInstalled reports whether the bundle rootfs has been unpacked into the
// configured prefix.
func (c Component) IsInstalled() bool {
	return c.RootfsInstalled(c.Current().InstallPath, c.RootfsProbe)
}

// RunnerPath returns the chroot launcher install.sh puts next to the rootfs. It
// runs nginx inside a mount namespace and also implements the -t style check.
func (c Component) RunnerPath(prefix string) string {
	return filepath.Join(prefix, "bin", "chroot-nginx-run")
}

// Install unpacks the bundle and runs its install.sh, forwarding the script
// output to onProgress. It returns the resolved layout so the caller can record
// exactly what was installed.
func (c Component) Install(options Options, onProgress func(string)) (Options, error) {
	options, err := c.ResolveOptions(options)
	if err != nil {
		return options, err
	}
	if onProgress != nil {
		onProgress(fmt.Sprintf("安装目录: %s，配置目录: %s，站点目录: %s，默认站点端口: %s",
			options.InstallPath, options.ConfDir, options.WwwDir, options.Port))
	}
	install := func(script string) []string { return c.installArgs(script, options) }
	if err := c.RunInstall(install, nil, onProgress); err != nil {
		return options, err
	}
	return options, nil
}

// TestConfig runs the bundle's configuration check against the current layout
// and returns the nginx output either way, since that is what tells the
// operator which directive is wrong.
func (c Component) TestConfig() (string, error) {
	if runtime.GOOS != "linux" {
		return "", fmt.Errorf("仅 Linux 支持检查 %s 配置", c.Label)
	}
	options := c.Current()
	cmd := exec.Command(c.RunnerPath(options.InstallPath),
		"--test",
		"--rootfs", filepath.Join(options.InstallPath, "rootfs"),
		"--conf-dir", options.ConfDir,
		"--certs-dir", options.CertsDir,
		"--www-dir", options.WwwDir,
		"--log-dir", options.LogDir,
	)
	output, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

// ResolveOptions fills in the upstream defaults and rejects values install.sh
// would refuse. It is exported so the API can validate a request without
// running an install.
func (c Component) ResolveOptions(options Options) (Options, error) {
	defaults := c.Defaults()
	if options.InstallPath == "" {
		options.InstallPath = defaults.InstallPath
	}
	if options.ConfDir == "" {
		options.ConfDir = defaults.ConfDir
	}
	if options.CertsDir == "" {
		options.CertsDir = defaults.CertsDir
	}
	if options.WwwDir == "" {
		options.WwwDir = defaults.WwwDir
	}
	if options.LogDir == "" {
		options.LogDir = defaults.LogDir
	}
	if options.Port == "" {
		options.Port = defaults.Port
	}

	dirs := []struct {
		label  string
		target *string
	}{
		{"Nginx ", &options.InstallPath},
		{"Nginx 配置", &options.ConfDir},
		{"Nginx 证书", &options.CertsDir},
		{"Nginx 站点", &options.WwwDir},
		{"Nginx 日志", &options.LogDir},
	}
	for _, dir := range dirs {
		resolved, err := pathutil.ValidateInstallPath(dir.label, *dir.target)
		if err != nil {
			return options, err
		}
		// install.sh refuses "/" for every directory it creates.
		if resolved == string(filepath.Separator) {
			return options, fmt.Errorf("%s目录不能是根目录", strings.TrimSpace(dir.label))
		}
		*dir.target = resolved
	}
	if err := ValidatePort(options.Port); err != nil {
		return options, err
	}
	return options, nil
}

// ValidatePort rejects ports install.sh would reject.
func ValidatePort(port string) error {
	value, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || value < 1 || value > 65535 {
		return fmt.Errorf("端口必须是 1-65535 之间的数字")
	}
	return nil
}

// installArgs renders the install.sh command line. It is separate from the
// install itself so the argument order can be covered by tests on any platform.
func (c Component) installArgs(script string, options Options) []string {
	return []string{
		script,
		"--prefix", options.InstallPath,
		"--conf-dir", options.ConfDir,
		"--certs-dir", options.CertsDir,
		"--www-dir", options.WwwDir,
		"--log-dir", options.LogDir,
		"--http-port", options.Port,
		"--service-name", c.ServiceName,
	}
}
