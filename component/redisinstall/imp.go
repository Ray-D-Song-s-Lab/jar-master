// Package redisinstall installs Redis on Windows from the packaged msys2 build
// and registers it as a WinSW service. Linux is served by the chroot bundle in
// component/chrootredis, which does not depend on the host glibc.
package redisinstall

import (
	"errors"
	"fmt"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/platformutil"
	"jarmaster-go/util/ziputil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const ServiceName = "jarmaster-redis"

const defaultInstallRoot = "run/components/redis"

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
// Maps GOARCH values like "amd64"/"arm64" (and aliases) to stable names.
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

// TargetName returns "{os}-{arch}" used for install package selection, e.g. linux-arm64.
func TargetName() string {
	return runtime.GOOS + "-" + ArchName()
}

// CanInstall reports whether auto-install is supported on the current OS/arch.
// Only Windows still uses this installer; Linux installs the chroot bundle.
func CanInstall() bool {
	return TargetName() == "windows-amd64"
}

// InstallPath returns the Redis component install directory. A custom path
// from the configuration wins over the default under run/components, and every
// other path in this package derives from it.
func InstallPath() string {
	root := configutil.GetRedisConfig().InstallPathOrDefault(defaultInstallRoot)
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

// BinPath returns the redis-server binary path after install.
func BinPath() string {
	name := "redis-server"
	if runtime.GOOS == "windows" {
		name = "redis-server.exe"
	}
	return filepath.Join(InstallPath(), "bin", name)
}

func confPath() string {
	return filepath.Join(InstallPath(), "conf", "redis.conf")
}

func dataPath() string {
	return filepath.Join(InstallPath(), "data")
}

// IsInstalled reports whether the local Redis binary has been extracted.
func IsInstalled() bool {
	_, err := os.Stat(BinPath())
	return err == nil
}

// Install extracts Redis (if needed), writes config, registers and starts the service.
func Install() (string, error) {
	var log strings.Builder
	if !CanInstall() {
		return "", fmt.Errorf("当前系统不支持自动安装 Redis（%s）", TargetName())
	}
	// Guard here rather than only in the API layer, so CLI installs and paths
	// edited straight into the YAML are checked too.
	if _, err := pathutil.ValidateInstallPath("Redis ", InstallPath()); err != nil {
		return "", err
	}
	cfg := configutil.GetRedisConfig()
	log.WriteString("目标平台: " + TargetName() + "\n")
	if err := ensureLayout(&log); err != nil {
		return log.String(), err
	}
	if err := extractIfNeeded(&log); err != nil {
		return log.String(), err
	}
	if err := writeRedisConf(cfg, &log); err != nil {
		return log.String(), err
	}
	out, err := registerAndStart(&log)
	if out != "" {
		log.WriteString(out)
	}
	return log.String(), err
}

func ensureLayout(log *strings.Builder) error {
	dirs := []string{
		filepath.Join(InstallPath(), "bin"),
		filepath.Join(InstallPath(), "conf"),
		dataPath(),
	}
	for _, dir := range dirs {
		if err := fileutil.InitFolderPath(dir); err != nil {
			return fmt.Errorf("创建目录失败: %s", dir)
		}
	}
	log.WriteString("安装目录已就绪: " + InstallPath() + "\n")
	return nil
}

func bundleFileName() string {
	return TargetName() + ".zip"
}

func bundlePath() (string, error) {
	name := bundleFileName()
	candidates := []string{
		filepath.Join("run", "resources", "redis", name),
		filepath.Join("resources", "redis", name),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("安装包不存在，请将 %s 放入 resources/redis/ 目录（当前平台 %s）", name, TargetName())
}

func serverBinaryName() string {
	if runtime.GOOS == "windows" {
		return "redis-server.exe"
	}
	return "redis-server"
}

func findRedisBinary(root string) (string, error) {
	target := serverBinaryName()
	var found string
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() {
			return nil
		}
		if info.Name() == target {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil && !errors.Is(err, filepath.SkipAll) {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("压缩包中未找到 %s", target)
	}
	return found, nil
}

func extractIfNeeded(log *strings.Builder) error {
	zipPath, err := bundlePath()
	if err != nil {
		return err
	}
	if IsInstalled() {
		log.WriteString("检测到已有 Redis 二进制，将按当前架构 " + TargetName() + " 覆盖安装\n")
	}
	log.WriteString("使用安装包: " + zipPath + "\n")
	extractDir := filepath.Join(InstallPath(), "_extract")
	_ = os.RemoveAll(extractDir)
	if err := ziputil.Unzip(zipPath, extractDir); err != nil {
		return fmt.Errorf("解压失败: %w", err)
	}
	defer os.RemoveAll(extractDir)

	src, err := findRedisBinary(extractDir)
	if err != nil {
		return err
	}
	dst := BinPath()
	if err := fileutil.CopyFile(src, dst); err != nil {
		return fmt.Errorf("复制 redis-server 失败: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dst, 0755)
	} else {
		// msys2 builds need companion DLLs next to redis-server.exe
		srcDir := filepath.Dir(src)
		dstDir := filepath.Dir(dst)
		entries, _ := os.ReadDir(srcDir)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".dll") {
				continue
			}
			if err := fileutil.CopyFile(filepath.Join(srcDir, name), filepath.Join(dstDir, name)); err != nil {
				return fmt.Errorf("复制依赖 %s 失败: %w", name, err)
			}
		}
	}
	log.WriteString("已解压 Redis 到: " + dst + "（" + TargetName() + "）\n")
	return nil
}

func writeRedisConf(cfg configutil.RedisConfig, log *strings.Builder) error {
	port := cfg.Port
	if port == "" {
		port = "6379"
	}
	dataDir, err := filepath.Abs(dataPath())
	if err != nil {
		return err
	}
	confFile := confPath()
	bindAddress := strings.TrimSpace(cfg.BindAddress)
	if bindAddress == "" {
		bindAddress = configutil.DefaultRedisBindAddress
	}
	if err := configutil.ValidateBindAddress(bindAddress); err != nil {
		return err
	}
	daemonize := "yes"
	if runtime.GOOS == "windows" {
		daemonize = "no"
	}
	cfg.BindAddress = bindAddress
	content := renderRedisConf(port, filepath.ToSlash(dataDir), daemonize, cfg)
	if err := fileutil.WriteFileManage(confFile, content); err != nil {
		return fmt.Errorf("写入 redis.conf 失败: %w", err)
	}
	// The file now carries a plaintext password.
	_ = os.Chmod(confFile, 0600)
	log.WriteString("已生成配置: " + confFile + "\n")
	return nil
}

func renderRedisConf(port, dataDir, daemonize string, cfg configutil.RedisConfig) string {
	bindAddress := strings.TrimSpace(cfg.BindAddress)
	if bindAddress == "" {
		bindAddress = configutil.DefaultRedisBindAddress
	}
	return fmt.Sprintf(`bind %s
port %s
dir %s
daemonize %s
pidfile %s
appendonly yes
appendfsync everysec
%s`, bindAddress, port, filepath.ToSlash(dataDir), daemonize, filepath.ToSlash(filepath.Join(dataDir, "redis.pid")), authDirectives(cfg))
}

// authDirectives renders the authentication part of redis.conf. An empty
// password leaves the instance open, matching the previous behaviour. A named
// user gets an ACL entry alongside requirepass so the default user keeps
// working too, which avoids locking the operator out of their own instance.
func authDirectives(cfg configutil.RedisConfig) string {
	if cfg.Password == "" {
		return ""
	}
	directives := fmt.Sprintf("requirepass %s\n", cfg.Password)
	if user := strings.TrimSpace(cfg.User); user != "" && user != "default" {
		directives += fmt.Sprintf("user %s on >%s ~* &* +@all\n", user, cfg.Password)
	}
	return directives
}

// PlatformName returns the deploy platform identifier for status API.
func PlatformName() string {
	return platformutil.GetDepolyPlatform() + "/" + ArchName()
}
