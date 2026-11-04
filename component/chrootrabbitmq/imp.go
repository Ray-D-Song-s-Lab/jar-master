// Package chrootrabbitmq installs the Debian chroot RabbitMQ distribution.
package chrootrabbitmq

import (
	"bufio"
	"fmt"
	"jarmaster-go/component/chrootbundle"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/pathutil"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPrefix         = "/opt/chroot-rabbitmq"
	DefaultDataDir        = "/var/lib/chroot-rabbitmq/data"
	DefaultConfDir        = "/etc/chroot-rabbitmq/conf"
	DefaultLogDir         = "/var/log/chroot-rabbitmq"
	CredentialsPath       = "/etc/chroot-rabbitmq/credentials"
	DefaultPort           = "5672"
	DefaultManagementPort = "15672"
	DefaultBindAddress    = "0.0.0.0"
	DefaultUser           = "admin"
)

var Bundle = chrootbundle.Bundle{Name: "rabbitmq", Label: "RabbitMQ", ServiceName: "chroot-rabbitmq", EngineVersionKey: "rabbitmq_package_version"}

type Options struct{ InstallPath, DataPath, ConfPath, LogPath, Port, ManagementPort, BindAddress, Password string }
type Credentials struct{ User, Password, Port, ManagementPort string }
type Result struct{ Host, Port, ManagementPort, User, Password string }

func CanInstall() bool     { return chrootbundle.CanInstall() }
func ArchName() string     { return chrootbundle.ArchName() }
func TargetName() string   { return chrootbundle.TargetName() }
func PlatformName() string { return chrootbundle.PlatformName() }
func IsInstalled(path string) bool {
	return Bundle.RootfsInstalled(resolve(path, Defaults().InstallPath), "usr/sbin/rabbitmq-server")
}

func Defaults() Options {
	return Options{
		InstallPath: installlayout.Path(DefaultPrefix, "components", "rabbitmq"),
		DataPath:    installlayout.Path(DefaultDataDir, "data", "rabbitmq"),
		ConfPath:    installlayout.Path(DefaultConfDir, "conf", "rabbitmq", "conf"),
		LogPath:     installlayout.Path(DefaultLogDir, "logs", "rabbitmq"),
	}
}
func ServiceActive() bool                          { return Bundle.ServiceActive() }
func ControlService(action string) (string, error) { return Bundle.ControlService(action) }

func resolve(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func ResolveOptions(input Options) (Options, error) {
	d := Defaults()
	o := Options{InstallPath: resolve(input.InstallPath, d.InstallPath), DataPath: resolve(input.DataPath, d.DataPath), ConfPath: resolve(input.ConfPath, d.ConfPath), LogPath: resolve(input.LogPath, d.LogPath), Port: resolve(input.Port, DefaultPort), ManagementPort: resolve(input.ManagementPort, DefaultManagementPort), BindAddress: resolve(input.BindAddress, DefaultBindAddress), Password: input.Password}
	var err error
	if o.InstallPath, err = pathutil.ValidateInstallPath("RabbitMQ ", o.InstallPath); err != nil {
		return o, err
	}
	for label, value := range map[string]*string{"RabbitMQ 数据": &o.DataPath, "RabbitMQ 配置": &o.ConfPath, "RabbitMQ 日志": &o.LogPath} {
		if *value, err = pathutil.ValidateInstallPath(label, *value); err != nil {
			return o, err
		}
	}
	for label, value := range map[string]string{"AMQP 端口": o.Port, "管理端口": o.ManagementPort} {
		n, parseErr := strconv.Atoi(value)
		if parseErr != nil || n < 1 || n > 65535 {
			return o, fmt.Errorf("%s必须为 1-65535 之间的数字", label)
		}
	}
	if !validBindAddress(o.BindAddress) {
		return o, fmt.Errorf("绑定地址只能包含字母、数字与 . : _ - 字符")
	}
	if o.Password != "" {
		if err := ValidatePassword(o.Password); err != nil {
			return o, err
		}
	}
	return o, nil
}

func validBindAddress(value string) bool {
	for _, r := range value {
		if !(r == '.' || r == ':' || r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return value != ""
}
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("密码长度至少 8 位")
	}
	if strings.ContainsAny(password, "\r\n\x00") {
		return fmt.Errorf("密码不能包含换行或控制字符")
	}
	return nil
}

func Install(input Options, emit func(string)) (Result, error) {
	o, err := ResolveOptions(input)
	if err != nil {
		return Result{}, err
	}
	if emit != nil {
		emit(fmt.Sprintf("安装目录: %s，数据目录: %s，AMQP 端口: %s，管理端口: %s", o.InstallPath, o.DataPath, o.Port, o.ManagementPort))
	}
	args := func(script string) []string { return installArgs(script, o) }
	env := []string{}
	if o.Password != "" {
		env = append(env, "CHROOT_RABBITMQ_PASSWORD="+o.Password)
	}
	if err := Bundle.RunInstall(args, env, emit); err != nil {
		return Result{}, err
	}
	c, err := readCredentials(CredentialsPathForConf(o.ConfPath))
	if err != nil {
		return Result{}, err
	}
	return Result{Host: "127.0.0.1", Port: resolve(c.Port, o.Port), ManagementPort: resolve(c.ManagementPort, o.ManagementPort), User: c.User, Password: c.Password}, nil
}

func ReadCredentials() (Credentials, error) {
	return readCredentials(CredentialsFile())
}

func ReadCredentialsForConf(confPath string) (Credentials, error) {
	return readCredentials(CredentialsPathForConf(confPath))
}

// CredentialsPathForConf keeps credentials beside a custom configuration
// directory. This prevents one custom instance from reusing the default
// instance's credentials and skipping its first-boot user initialization.
func CredentialsPathForConf(confPath string) string {
	confPath = resolve(confPath, Defaults().ConfPath)
	if confPath == DefaultConfDir {
		return CredentialsPath
	}
	return filepath.Join(filepath.Dir(confPath), "credentials")
}

func installArgs(script string, o Options) []string {
	return []string{script, "--prefix", o.InstallPath, "--data-dir", o.DataPath, "--conf-dir", o.ConfPath, "--log-dir", o.LogPath, "--port", o.Port, "--mgmt-port", o.ManagementPort, "--bind-address", o.BindAddress, "--service-name", Bundle.ServiceName, "--credentials-file", CredentialsPathForConf(o.ConfPath)}
}

func readCredentials(path string) (Credentials, error) {
	f, err := os.Open(path)
	if err != nil {
		return Credentials{}, fmt.Errorf("读取 RabbitMQ 凭据失败: %w", err)
	}
	defer f.Close()
	c := Credentials{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if !ok {
			continue
		}
		switch key {
		case "RABBITMQ_USER":
			c.User = value
		case "RABBITMQ_PASSWORD":
			c.Password = value
		case "RABBITMQ_AMQP_PORT":
			c.Port = value
		case "RABBITMQ_MGMT_PORT":
			c.ManagementPort = value
		}
	}
	if err := scanner.Err(); err != nil {
		return Credentials{}, err
	}
	if c.User == "" || c.Password == "" {
		return Credentials{}, fmt.Errorf("RabbitMQ 凭据文件缺少账号或密码: %s", path)
	}
	return c, nil
}

func CredentialsFile() string { return CredentialsPathForConf(configutil.GetRabbitMQConfig().ConfPath) }
func RootfsPath(prefix string) string {
	return filepath.Join(resolve(prefix, Defaults().InstallPath), "rootfs")
}

// DelayedPluginEnabled reports the enabled_plugins file bind-mounted into the
// chroot. The headless test separately verifies the capability through API.
func DelayedPluginEnabled(confPath string) bool {
	data, err := os.ReadFile(filepath.Join(resolve(confPath, Defaults().ConfPath), "enabled_plugins"))
	return err == nil && strings.Contains(string(data), "rabbitmq_delayed_message_exchange")
}

// CheckPortConflicts refuses to overwrite a running legacy instance or any
// local listener. chroot-rabbitmq never migrates old Mnesia data implicitly.
func CheckPortConflicts(port, managementPort string) error {
	// A reinstall is supported: install.sh stops this exact service before it
	// swaps the rootfs, so its existing listeners are not a legacy conflict.
	if Bundle.ServiceActive() {
		return nil
	}
	for _, item := range []struct{ label, port string }{{"AMQP", port}, {"管理", managementPort}} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", item.port), 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return fmt.Errorf("%s端口 %s 已被占用；不会自动停止或迁移旧 jarmaster-rabbitmq，请先备份并手动处理后重试", item.label, item.port)
		}
	}
	return nil
}

// WaitReady waits for both the AMQP and Management listeners after systemd
// accepts the start request. RabbitMQ starts asynchronously, especially on a
// fresh Mnesia directory, so probing immediately is a startup race.
func WaitReady(port, managementPort string, emit func(string)) error {
	return waitReady(port, managementPort, 60*time.Second, emit)
}

func waitReady(port, managementPort string, timeout time.Duration, emit func(string)) error {
	deadline := time.Now().Add(timeout)
	for _, item := range []struct{ label, port string }{{"AMQP", port}, {"管理", managementPort}} {
		if emit != nil {
			emit(fmt.Sprintf("等待 RabbitMQ %s 端口 %s 就绪...", item.label, item.port))
		}
		for time.Now().Before(deadline) {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", item.port), 2*time.Second)
			if err == nil {
				_ = conn.Close()
				break
			}
			time.Sleep(time.Second)
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", item.port), 2*time.Second)
		if err != nil {
			return fmt.Errorf("RabbitMQ %s端口 %s 未在 %s 内就绪", item.label, item.port, timeout)
		}
		_ = conn.Close()
	}
	return nil
}
