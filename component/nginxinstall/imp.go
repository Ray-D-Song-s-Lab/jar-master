// Package nginxinstall installs the official nginx.org Windows build from the
// packaged zip and registers it as a WinSW service. Linux is served by the
// chroot bundle in component/chrootnginx, which does not depend on the host
// distribution.
//
// The layout mirrors the chroot bundle so the management UI does not have to
// care which installer ran: the main nginx.conf is generated and rewritten on
// every install, and everything the operator edits lives in conf/conf.d,
// conf/certs and html.
package nginxinstall

import (
	"encoding/json"
	"fmt"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/platformutil"
	"jarmaster-go/util/ziputil"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ServiceName is the Windows service WinSW registers.
const ServiceName = "jarmaster-nginx"

const defaultInstallRoot = "run/components/nginx"

// DefaultPort is the port the generated default site listens on.
const DefaultPort = "80"

// Options carries the choices made in the install dialog.
type Options struct {
	InstallPath string
	Port        string
}

// DefaultInstallPath returns the install directory used when no custom path is
// configured. The UI shows it as the placeholder of the install form.
func DefaultInstallPath() string {
	abs, err := filepath.Abs(defaultInstallRoot)
	if err != nil {
		return defaultInstallRoot
	}
	return abs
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

// TargetName returns "{os}-{arch}" used for install package selection.
func TargetName() string {
	return runtime.GOOS + "-" + ArchName()
}

// CanInstall reports whether auto-install is supported on the current OS/arch.
// nginx.org only publishes a 32/64-bit Windows binary for amd64 hosts.
func CanInstall() bool {
	return TargetName() == "windows-amd64"
}

// PlatformName returns the deploy platform identifier for the status API.
func PlatformName() string {
	return platformutil.GetDepolyPlatform() + "/" + ArchName()
}

// InstallPath returns the configured install directory of the component.
func InstallPath() string {
	root := configutil.GetNginxConfig().InstallPathOrDefault(defaultInstallRoot)
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

// Port returns the port the last install seeded the default site with.
func Port() string {
	return configutil.GetNginxConfig().PortOrDefault(DefaultPort)
}

// ConfDirOf returns the directory holding the editable site configuration.
func ConfDirOf(prefix string) string { return filepath.Join(prefix, "conf", "conf.d") }

// CertsDirOf returns the TLS certificate directory.
func CertsDirOf(prefix string) string { return filepath.Join(prefix, "conf", "certs") }

// WwwDirOf returns the site content directory.
func WwwDirOf(prefix string) string { return filepath.Join(prefix, "html") }

// LogDirOf returns the access and error log directory.
func LogDirOf(prefix string) string { return filepath.Join(prefix, "logs") }

// MainConfOf returns the generated main configuration file.
func MainConfOf(prefix string) string { return filepath.Join(prefix, "conf", "nginx.conf") }

// BinOf returns the nginx executable of an install.
func BinOf(prefix string) string { return filepath.Join(prefix, "nginx.exe") }

// IsInstalled reports whether the nginx binary has been extracted.
func IsInstalled() bool {
	_, err := os.Stat(BinOf(InstallPath()))
	return err == nil
}

// Install extracts the package, generates the configuration and registers the
// service. It returns the resolved options so the caller can record them.
func Install(options Options, onProgress func(string)) (Options, error) {
	emit := func(format string, values ...any) {
		if onProgress != nil {
			onProgress(fmt.Sprintf(format, values...))
		}
	}
	if !CanInstall() {
		return options, fmt.Errorf("当前系统不支持自动安装 Nginx（%s）", TargetName())
	}
	options, err := ResolveOptions(options)
	if err != nil {
		return options, err
	}
	prefix := options.InstallPath
	emit("目标平台: %s", TargetName())
	emit("安装目录: %s，默认站点端口: %s", prefix, options.Port)

	if err := extract(prefix, emit); err != nil {
		return options, err
	}
	if err := writeLayout(prefix, options.Port, emit); err != nil {
		return options, err
	}
	output, err := registerAndStart(prefix, emit)
	if output != "" {
		emit("%s", strings.TrimSpace(output))
	}
	return options, err
}

// ResolveOptions fills in the defaults and rejects values nginx cannot handle.
func ResolveOptions(options Options) (Options, error) {
	if strings.TrimSpace(options.InstallPath) == "" {
		options.InstallPath = defaultInstallRoot
	}
	if strings.TrimSpace(options.Port) == "" {
		options.Port = DefaultPort
	}
	installPath, err := pathutil.ValidateInstallPath("Nginx ", options.InstallPath)
	if err != nil {
		return options, err
	}
	options.InstallPath = installPath
	if err := ValidatePort(options.Port); err != nil {
		return options, err
	}
	return options, nil
}

// ValidatePort rejects ports nginx would refuse.
func ValidatePort(port string) error {
	value, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || value < 1 || value > 65535 {
		return fmt.Errorf("端口必须是 1-65535 之间的数字")
	}
	return nil
}

func bundlePath() (string, error) {
	name := TargetName() + ".zip"
	candidates := []string{
		filepath.Join("run", "resources", "nginx", name),
		filepath.Join("resources", "nginx", name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("Nginx 安装包不存在，请将 %s 放入 resources/nginx/ 目录（可执行 task fetch-db-res -- --only=nginx）", name)
}

func extract(prefix string, emit func(string, ...any)) error {
	zipPath, err := bundlePath()
	if err != nil {
		return err
	}
	emit("使用安装包: %s", zipPath)
	extractDir := filepath.Join(prefix, "_extract")
	_ = os.RemoveAll(extractDir)
	if err := ziputil.Unzip(zipPath, extractDir); err != nil {
		return fmt.Errorf("解压失败: %w", err)
	}
	defer os.RemoveAll(extractDir)

	source, err := findPackageDir(extractDir)
	if err != nil {
		return err
	}
	if err := copyTree(source, prefix); err != nil {
		return err
	}
	saveVersion(filepath.Base(source), emit)
	emit("已解压 Nginx 到: %s", prefix)
	return nil
}

func stateDir() string {
	return filepath.Join("run", "components", "nginx")
}

// saveVersion records the packaged nginx version, which is only visible in the
// archive's top level directory name and is gone once the extract is deleted.
// Failing here only costs the version display, so it must not fail the install.
func saveVersion(packageDir string, emit func(string, ...any)) {
	version := strings.TrimPrefix(packageDir, "nginx-")
	if err := fileutil.InitFolderPath(stateDir()); err != nil {
		emit("记录安装包版本失败: %v", err)
		return
	}
	content := fmt.Sprintf(`{"bundle_version":%q,"nginx_package_version":%q}`, packageDir, version)
	if err := os.WriteFile(filepath.Join(stateDir(), "manifest.json"), []byte(content), 0644); err != nil {
		emit("记录安装包版本失败: %v", err)
	}
}

// Version returns the nginx version of the current install, or an empty string
// when it was installed before this record existed.
func Version() string {
	data, err := os.ReadFile(filepath.Join(stateDir(), "manifest.json"))
	if err != nil {
		return ""
	}
	var manifest struct {
		NginxPackageVersion string `json:"nginx_package_version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ""
	}
	return manifest.NginxPackageVersion
}

// findPackageDir locates the directory holding nginx.exe. The archive's top
// level directory carries the version, so it cannot be hard-coded.
func findPackageDir(extractDir string) (string, error) {
	if _, err := os.Stat(filepath.Join(extractDir, "nginx.exe")); err == nil {
		return extractDir, nil
	}
	entries, err := os.ReadDir(extractDir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(extractDir, entry.Name())
		if _, err := os.Stat(filepath.Join(candidate, "nginx.exe")); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("压缩包中未找到 nginx.exe")
}

// copyTree installs the package over an existing directory. Files the operator
// owns are never overwritten, so a reinstall upgrades the binary and the
// bundled helpers while keeping the site and its configuration intact.
func copyTree(source, destination string) error {
	return filepath.Walk(source, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		target := filepath.Join(destination, relative)
		if info.IsDir() {
			return fileutil.InitFolderPath(target)
		}
		if keepsOperatorEdits(relative) {
			if _, err := os.Stat(target); err == nil {
				return nil
			}
		}
		if err := fileutil.InitFolderPath(filepath.Dir(target)); err != nil {
			return err
		}
		return fileutil.CopyFile(path, target)
	})
}

// keepsOperatorEdits reports whether a packaged file may already have been
// edited by the operator. The main configuration is excluded because JarMaster
// generates it on every install, exactly like the chroot bundle does.
func keepsOperatorEdits(relative string) bool {
	slashed := filepath.ToSlash(relative)
	return strings.HasPrefix(slashed, "html/") || strings.HasPrefix(slashed, "conf/")
}

func writeLayout(prefix, port string, emit func(string, ...any)) error {
	for _, dir := range []string{ConfDirOf(prefix), CertsDirOf(prefix), WwwDirOf(prefix), LogDirOf(prefix), filepath.Join(prefix, "temp")} {
		if err := fileutil.InitFolderPath(dir); err != nil {
			return fmt.Errorf("创建目录失败: %s", dir)
		}
	}
	if err := os.WriteFile(MainConfOf(prefix), []byte(MainConf()), 0644); err != nil {
		return fmt.Errorf("写入 nginx.conf 失败: %w", err)
	}
	emit("已生成主配置: %s", MainConfOf(prefix))

	entries, err := os.ReadDir(ConfDirOf(prefix))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".conf") {
			return nil
		}
	}
	site := filepath.Join(ConfDirOf(prefix), "default.conf")
	if err := os.WriteFile(site, []byte(DefaultSiteConf(port)), 0644); err != nil {
		return fmt.Errorf("写入默认站点配置失败: %w", err)
	}
	emit("已种入默认站点配置: %s", site)
	return nil
}

// MainConf renders the generated main configuration. It carries no server
// block of its own: every site lives in conf/conf.d, which nginx resolves
// relative to the directory of this file.
func MainConf() string {
	return `# Generated by JarMaster on every Nginx install. Put site configuration in
# conf/conf.d instead; this file is rewritten and your edits would be lost.
worker_processes  1;

error_log  logs/error.log  notice;
pid        logs/nginx.pid;

events {
    worker_connections  1024;
}

http {
    include       mime.types;
    default_type  application/octet-stream;

    log_format  main  '$remote_addr - $remote_user [$time_local] "$request" '
                      '$status $body_bytes_sent "$http_referer" '
                      '"$http_user_agent" "$http_x_forwarded_for"';

    access_log  logs/access.log  main;

    sendfile        on;
    keepalive_timeout  65;
    server_tokens   off;

    include conf.d/*.conf;
}
`
}

// DefaultSiteConf renders the site seeded on the first install. Paths are
// relative to the install directory, which is what nginx resolves them against.
func DefaultSiteConf(port string) string {
	return fmt.Sprintf(`server {
    listen       %s;
    server_name  _;

    root  html;
    index index.html index.htm;

    error_page 500 502 503 504 /50x.html;
}

# TLS example. Put the certificate and key in conf/certs.
#
#server {
#    listen              443 ssl;
#    server_name         example.com;
#    ssl_certificate     conf/certs/fullchain.pem;
#    ssl_certificate_key conf/certs/privkey.pem;
#    ssl_protocols       TLSv1.2 TLSv1.3;
#
#    root  html;
#    index index.html index.htm;
#}
`, port)
}
