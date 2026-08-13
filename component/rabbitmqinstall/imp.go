package rabbitmqinstall

import (
	"errors"
	"fmt"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/platformutil"
	"jarmaster-go/util/ziputil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const ServiceName = "jarmaster-rabbitmq"

const defaultInstallRoot = "run/components/rabbitmq"

const serverDirPrefix = "rabbitmq_server-"
const delayedPluginName = "rabbitmq_delayed_message_exchange"

type installer struct {
	log           strings.Builder
	onProgress    func(string)
	onTrace       func(string)
	startedAt     time.Time
	stepStartedAt time.Time
	stepName      string
	traceFile     *os.File
}

// progress records an installation step in the API result, server log, and,
// when configured, the streaming response.
func (i *installer) progress(format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	i.log.WriteString(message + "\n")
	logutil.Info("[RabbitMQ install] %s", message)
	if i.onProgress != nil {
		i.onProgress(message)
	}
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
func CanInstall() bool {
	switch TargetName() {
	case "linux-amd64", "linux-arm64", "windows-amd64":
		return true
	default:
		return false
	}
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

// InstallPath returns the RabbitMQ component install directory. A custom path
// from the configuration wins over the default under run/components, and every
// other path in this package derives from it.
func InstallPath() string {
	root := configutil.GetRabbitMQConfig().InstallRootOrDefault(defaultInstallRoot)
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

// ServerHome returns the RabbitMQ server base directory after install.
func ServerHome() string {
	return findServerHome(InstallPath())
}

func confPath() string {
	return filepath.Join(InstallPath(), "conf", "rabbitmq.conf")
}

func erlangHome() string {
	return filepath.Join(InstallPath(), "erlang")
}

// ErlangHome returns bundled Erlang path (Linux).
func ErlangHome() string {
	return erlangHome()
}

// IsInstalled reports whether RabbitMQ has been extracted.
func IsInstalled() bool {
	home := ServerHome()
	if home == "" {
		return false
	}
	name := "rabbitmq-server"
	if runtime.GOOS == "windows" {
		name = "rabbitmq-server.bat"
	}
	for _, sub := range []string{"sbin", "escript"} {
		if _, err := os.Stat(filepath.Join(home, sub, name)); err == nil {
			return true
		}
	}
	_, err := os.Stat(filepath.Join(home, "sbin", "rabbitmq-server"))
	if runtime.GOOS == "windows" {
		_, err = os.Stat(filepath.Join(home, "sbin", "rabbitmq-server.bat"))
	}
	return err == nil
}

// Install extracts RabbitMQ, writes config, registers service, enables delayed plugin.
func Install() (string, error) {
	return install(nil, nil)
}

// InstallWithProgress installs RabbitMQ and reports progress + trace to the callback (CLI).
func InstallWithProgress(onProgress func(string)) (string, error) {
	return install(onProgress, onProgress)
}

// InstallWithUserProgress installs RabbitMQ and reports only user-facing steps (Web SSE).
func InstallWithUserProgress(onProgress func(string)) (string, error) {
	return install(onProgress, nil)
}

func install(onProgress, onTrace func(string)) (string, error) {
	if !CanInstall() {
		return "", fmt.Errorf("当前系统不支持自动安装 RabbitMQ（%s）", TargetName())
	}
	// Guard before opening the trace log, which would otherwise create the
	// rejected directory. Checking here rather than only in the API layer also
	// covers CLI installs and paths edited straight into the YAML.
	if _, err := pathutil.ValidateInstallPath("RabbitMQ ", InstallPath()); err != nil {
		return "", err
	}

	i := &installer{
		onProgress: onProgress,
		onTrace:    onTrace,
		startedAt:  time.Now(),
	}
	i.stepStartedAt = i.startedAt
	i.openTraceLog()
	defer i.closeTraceLog()

	cfg := configutil.GetRabbitMQConfig()
	i.progress("开始安装，目标平台: %s", TargetName())
	i.trace("目标平台=%s 安装根目录=%s", TargetName(), InstallPath())

	i.beginStep("ensureLayout")
	if err := ensureLayout(i); err != nil {
		logutil.Error("[RabbitMQ install] 创建安装目录失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("ensureLayout")

	i.beginStep("extractIfNeeded")
	if err := extractIfNeeded(i); err != nil {
		logutil.Error("[RabbitMQ install] 解压组件失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("extractIfNeeded")

	i.beginStep("installDelayedPlugin")
	if err := installDelayedPlugin(i); err != nil {
		logutil.Error("[RabbitMQ install] 安装延时插件失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("installDelayedPlugin")

	i.beginStep("writeRabbitMQConf")
	if err := writeRabbitMQConf(cfg, i); err != nil {
		logutil.Error("[RabbitMQ install] 写入配置失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("writeRabbitMQConf")

	i.beginStep("writeEnabledPlugins")
	if err := writeEnabledPlugins(i); err != nil {
		logutil.Error("[RabbitMQ install] 写入 enabled_plugins 失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("writeEnabledPlugins")

	i.beginStep("registerAndStart")
	out, err := registerAndStart(i)
	if out != "" {
		i.log.WriteString(out)
	}
	if err != nil {
		logutil.Error("[RabbitMQ install] 注册或启动 systemd 服务失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("registerAndStart")

	i.beginStep("waitForBrokerReady")
	if err := waitForBrokerReady(i, cfg.Port); err != nil {
		logutil.Error("[RabbitMQ install] 等待 RabbitMQ 就绪失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("waitForBrokerReady")

	i.beginStep("provisionUser")
	provisionUser(i, cfg)
	i.endStep("provisionUser")

	i.beginStep("verifyDelayedPlugin")
	if err := verifyDelayedPlugin(i); err != nil {
		logutil.Error("[RabbitMQ install] 验证延时插件失败: %v", err)
		return i.log.String(), err
	}
	i.endStep("verifyDelayedPlugin")

	i.progress("安装完成，耗时 %s", time.Since(i.startedAt).Round(time.Second))
	i.trace("安装总耗时 %s", time.Since(i.startedAt).Round(time.Millisecond))
	return i.log.String(), nil
}

func ensureLayout(i *installer) error {
	dirs := []string{
		filepath.Join(InstallPath(), "conf"),
		filepath.Join(InstallPath(), "data"),
		filepath.Join(InstallPath(), "log"),
	}
	for _, dir := range dirs {
		if err := fileutil.InitFolderPath(dir); err != nil {
			return fmt.Errorf("创建目录失败: %s", dir)
		}
	}
	i.progress("安装目录已就绪: %s", InstallPath())
	return nil
}

func bundleFileName() string {
	return TargetName() + ".zip"
}

func bundlePath() (string, error) {
	name := bundleFileName()
	candidates := []string{
		filepath.Join("run", "resources", "rabbitmq", name),
		filepath.Join("resources", "rabbitmq", name),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("安装包不存在，请将 %s 放入 resources/rabbitmq/ 目录（当前平台 %s）", name, TargetName())
}

func findServerHome(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var best string
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), serverDirPrefix) {
			continue
		}
		candidate := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(candidate, "sbin")); err == nil {
			best = candidate
		}
	}
	return best
}

func extractIfNeeded(i *installer) error {
	zipPath, err := bundlePath()
	if err != nil {
		return err
	}
	if IsInstalled() {
		i.progress("检测到已有 RabbitMQ 组件，将按当前架构 %s 覆盖安装", TargetName())
	}
	i.progress("使用安装包: %s", zipPath)
	if info, err := os.Stat(zipPath); err == nil {
		i.trace("安装包路径=%s 大小=%.1fMB", zipPath, float64(info.Size())/(1<<20))
	}

	extractDir := filepath.Join(InstallPath(), "_extract")
	_ = os.RemoveAll(extractDir)
	i.progress("开始解压安装包...")
	extractStarted := time.Now()
	if err := extractBundle(zipPath, extractDir); err != nil {
		return fmt.Errorf("解压失败: %w", err)
	}
	i.trace("解压完成，耗时 %s", time.Since(extractStarted).Round(time.Millisecond))
	i.progress("安装包解压完成，开始复制组件...")
	defer os.RemoveAll(extractDir)

	// Copy erlang/ (Linux) and rabbitmq_server-*/
	entries, _ := os.ReadDir(extractDir)
	for _, entry := range entries {
		src := filepath.Join(extractDir, entry.Name())
		dst := filepath.Join(InstallPath(), entry.Name())
		if entry.IsDir() && (entry.Name() == "erlang" || strings.HasPrefix(entry.Name(), serverDirPrefix)) {
			_ = os.RemoveAll(dst)
			if err := moveDir(src, dst); err != nil {
				return fmt.Errorf("复制 %s 失败: %w", entry.Name(), err)
			}
			i.progress("已解压: %s", dst)
			i.trace("组件 %s 大小=%s", entry.Name(), dirSizeHuman(dst))
		}
	}
	if !IsInstalled() {
		return errors.New("压缩包中未找到 rabbitmq_server 目录")
	}
	if err := ensureBinariesExecutable(i); err != nil {
		return err
	}
	return nil
}

// moveDir relocates an extracted component. Source and destination share the
// install root, so rename normally succeeds and avoids rewriting ~100MB; the
// copy path only matters when the tree spans filesystems (e.g. bind mounts).
func moveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return fileutil.CopyFolder(src, dst)
}

func ensureBinariesExecutable(i *installer) error {
	dirs := []string{
		filepath.Join(InstallPath(), "erlang", "bin"),
	}
	if home := ServerHome(); home != "" {
		dirs = append(dirs, filepath.Join(home, "sbin"), filepath.Join(home, "escript"))
	}
	// erlang erts-*/bin
	if entries, err := os.ReadDir(filepath.Join(InstallPath(), "erlang")); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "erts-") {
				dirs = append(dirs, filepath.Join(InstallPath(), "erlang", e.Name(), "bin"))
			}
		}
	}
	for _, dir := range dirs {
		if err := chmodExecutableDir(dir); err != nil {
			return err
		}
	}
	i.progress("已设置二进制执行权限")
	return nil
}

func chmodExecutableDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.Walk(dir, func(path string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil || fi.IsDir() {
			return nil
		}
		if fi.Mode()&0111 != 0 {
			return nil
		}
		return os.Chmod(path, 0755)
	})
}

func pluginBundleDir(extractRoot string) string {
	return filepath.Join(extractRoot, "plugins")
}

func installDelayedPlugin(i *installer) error {
	home := ServerHome()
	if home == "" {
		return errors.New("未找到 RabbitMQ 安装目录")
	}
	pluginsDir := filepath.Join(home, "plugins")
	if err := fileutil.InitFolderPath(pluginsDir); err != nil {
		return err
	}

	sources := []string{
		filepath.Join("run", "resources", "rabbitmq", "plugins"),
		filepath.Join("resources", "rabbitmq", "plugins"),
		filepath.Join(InstallPath(), "plugins"),
	}
	var copied bool
	for _, srcDir := range sources {
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ez") {
				continue
			}
			if !strings.Contains(entry.Name(), "delayed_message_exchange") {
				continue
			}
			dst := filepath.Join(pluginsDir, entry.Name())
			if err := fileutil.CopyFile(filepath.Join(srcDir, entry.Name()), dst); err != nil {
				return fmt.Errorf("复制插件失败: %w", err)
			}
			i.progress("已安装插件: %s", dst)
			copied = true
		}
	}
	if !copied {
		// Also try from last extract plugins folder via bundle re-read
		zipPath, err := bundlePath()
		if err != nil {
			return errors.New("未找到延时消息插件 .ez 文件")
		}
		tmp := filepath.Join(InstallPath(), "_plugin_extract")
		_ = os.RemoveAll(tmp)
		if err := ziputil.Unzip(zipPath, tmp); err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		pdir := pluginBundleDir(tmp)
		entries, _ := os.ReadDir(pdir)
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".ez") {
				dst := filepath.Join(pluginsDir, entry.Name())
				if err := fileutil.CopyFile(filepath.Join(pdir, entry.Name()), dst); err != nil {
					return err
				}
				i.progress("已安装插件: %s", dst)
				copied = true
			}
		}
	}
	if !copied {
		return errors.New("未找到 rabbitmq_delayed_message_exchange 插件")
	}
	return nil
}

func writeRabbitMQConf(cfg configutil.RabbitMQConfig, i *installer) error {
	home := ServerHome()
	if home == "" {
		return errors.New("未找到 RabbitMQ 安装目录")
	}
	dataDir, err := filepath.Abs(filepath.Join(InstallPath(), "data"))
	if err != nil {
		return err
	}
	logDir, err := filepath.Abs(filepath.Join(InstallPath(), "log"))
	if err != nil {
		return err
	}
	_ = fileutil.InitFolderPath(dataDir)
	serverConfDir := filepath.Join(home, "etc", "rabbitmq")
	_ = fileutil.InitFolderPath(serverConfDir)

	// default_user and default_pass only take effect on the very first boot of
	// an empty mnesia database; provisionUser covers reinstalls over existing
	// data.
	content := fmt.Sprintf(`listeners.tcp.default = %s
management.tcp.port = %s
default_user = %s
default_pass = %s
default_vhost = %s
log.dir = %s
vm_memory_high_watermark.relative = 0.6
disk_free_limit.absolute = 50MB
`, cfg.PortOrDefault(), cfg.ManagementPortOrDefault(), cfg.UserOrDefault(), cfg.PasswordOrDefault(),
		cfg.VHostOrDefault(), filepath.ToSlash(logDir))

	confFile := confPath()
	serverConf := filepath.Join(serverConfDir, "rabbitmq.conf")
	for _, target := range []string{confFile, serverConf} {
		if err := fileutil.WriteFileManage(target, content); err != nil {
			return fmt.Errorf("写入 rabbitmq.conf 失败: %w", err)
		}
		// The file now carries a plaintext password.
		_ = os.Chmod(target, 0600)
	}
	i.progress("已生成配置: %s", confFile)
	return nil
}

// PlatformName returns the deploy platform identifier for status API.
func PlatformName() string {
	return platformutil.GetDepolyPlatform() + "/" + ArchName()
}

// PluginsBin returns path to rabbitmq-plugins CLI.
func PluginsBin() string {
	home := ServerHome()
	if home == "" {
		return ""
	}
	name := "rabbitmq-plugins"
	if runtime.GOOS == "windows" {
		name = "rabbitmq-plugins.bat"
	}
	return filepath.Join(home, "sbin", name)
}

// DelayedPluginID is the plugin name checked/enabled at install time.
func DelayedPluginID() string {
	return delayedPluginName
}
