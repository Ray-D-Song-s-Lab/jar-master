// Package appservice contains use-case services shared by the HTTP API and
// headless commands.  It deliberately owns validation, config persistence and
// post-install verification; transports only map their inputs and outputs.
package appservice

import (
	"errors"
	"fmt"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/chrootrabbitmq"
	"jarmaster-go/component/chrootredis"
	"jarmaster-go/component/nginxinstall"
	"jarmaster-go/component/nginxsvc"
	"jarmaster-go/component/rabbitmqinstall"
	"jarmaster-go/component/redisinstall"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/rabbitmqutil"
	"jarmaster-go/util/redisutil"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Progress func(string)

type Result struct {
	Output               string
	Host                 string
	Port                 string
	Available            bool
	DelayedPluginEnabled bool
}

type RabbitMQRequest struct{ InstallPath, DataPath, ConfPath, LogPath, Port, ManagementPort, BindAddress, User, Password string }
type NginxRequest struct{ InstallPath, ConfDir, CertsDir, WwwDir, LogDir, Port string }
type RedisRequest struct{ InstallPath, DataPath, Port, Listen, User, Password string }

var rabbitMQGate, nginxGate, redisGate sync.Mutex

func InstallRabbitMQ(request RabbitMQRequest, progress Progress) (Result, error) {
	rabbitMQGate.Lock()
	defer rabbitMQGate.Unlock()
	if !configutil.GetRabbitMQConfig().Open {
		return Result{}, errors.New("rabbitmq 管理未开启")
	}
	if runtime.GOOS == "linux" {
		return installChrootRabbitMQ(request, progress)
	}
	if !rabbitmqinstall.CanInstall() {
		return Result{}, fmt.Errorf("当前系统不支持自动安装 RabbitMQ（%s）", rabbitmqinstall.TargetName())
	}
	cfg := configutil.GetRabbitMQConfig()
	path := first(request.InstallPath, cfg.InstallPath)
	if path != "" {
		var err error
		path, err = pathutil.ValidateInstallPath("RabbitMQ ", path)
		if err != nil {
			return Result{}, err
		}
	}
	if err := configutil.UpdateRabbitMQInstall(path, first(request.User, cfg.User), first(request.Password, cfg.Password)); err != nil {
		return Result{}, fmt.Errorf("保存安装配置失败: %w", err)
	}
	var output strings.Builder
	message := func(text string) {
		output.WriteString(text)
		output.WriteByte('\n')
		if progress != nil {
			progress(text)
		}
	}
	message("已接收安装请求，开始准备 RabbitMQ...")
	_, err := rabbitmqinstall.InstallWithUserProgress(message)
	result := Result{Output: output.String()}
	if err != nil {
		return result, err
	}
	finish, err := rabbitmqinstall.FinishInstall(configutil.GetRabbitMQConfig())
	result.Host, result.Port, result.Available, result.DelayedPluginEnabled = finish.Host, finish.Port, finish.Available, finish.DelayedPluginEnabled
	if err != nil {
		return result, err
	}
	return result, nil
}

func installChrootRabbitMQ(request RabbitMQRequest, progress Progress) (Result, error) {
	cfg := configutil.GetRabbitMQConfig()
	password := chrootRabbitMQInstallPassword(request.Password, cfg.Password)
	options, err := chrootrabbitmq.ResolveOptions(chrootrabbitmq.Options{
		InstallPath: first(request.InstallPath, cfg.InstallPath), DataPath: first(request.DataPath, cfg.DataPath), ConfPath: first(request.ConfPath, cfg.ConfPath), LogPath: first(request.LogPath, cfg.LogPath), Port: first(request.Port, cfg.Port), ManagementPort: first(request.ManagementPort, cfg.ManagementPort), BindAddress: first(request.BindAddress, cfg.BindAddress), Password: password,
	})
	if err != nil {
		return Result{}, err
	}
	if err := chrootrabbitmq.CheckPortConflicts(options.Port, options.ManagementPort); err != nil {
		return Result{}, err
	}
	// The upstream chroot bundle always provisions admin; the request's user is
	// intentionally ignored so Linux and Windows keep their distinct contracts.
	cfg.InstallPath, cfg.DataPath, cfg.ConfPath, cfg.LogPath, cfg.BindAddress = options.InstallPath, options.DataPath, options.ConfPath, options.LogPath, options.BindAddress
	cfg.Port, cfg.ManagementPort, cfg.User = options.Port, options.ManagementPort, chrootrabbitmq.DefaultUser
	cfg.Password = password
	if err := configutil.UpdateRabbitMQInstallOptions(cfg); err != nil {
		return Result{}, fmt.Errorf("保存安装配置失败: %w", err)
	}
	var output strings.Builder
	emit := func(text string) {
		output.WriteString(text)
		output.WriteByte('\n')
		if progress != nil {
			progress(text)
		}
	}
	emit("已接收安装请求，开始准备 chroot RabbitMQ...")
	installed, err := chrootrabbitmq.Install(options, emit)
	result := Result{Output: output.String(), Host: installed.Host, Port: installed.Port}
	if err != nil {
		return result, err
	}
	if err := chrootrabbitmq.WaitReady(installed.Port, installed.ManagementPort, emit); err != nil {
		return result, err
	}
	cfg = configutil.GetRabbitMQConfig()
	cfg.Host, cfg.Port, cfg.ManagementPort, cfg.User, cfg.Password = installed.Host, installed.Port, installed.ManagementPort, installed.User, installed.Password
	if err := configutil.UpdateRabbitMQInstallOptions(cfg); err != nil {
		return result, fmt.Errorf("保存 RabbitMQ 凭据失败: %w", err)
	}
	emit("等待 RabbitMQ 管理接口完成初始化...")
	if !waitForRabbitMQManagement(rabbitmqutil.CheckManagement, 60*time.Second, time.Second) {
		return result, errors.New("安装完成但管理接口未在 60s 内就绪，请查看 chroot-rabbitmq 服务日志")
	}
	result.Available = rabbitmqutil.CheckConnect()
	result.DelayedPluginEnabled = result.Available && rabbitmqutil.IsDelayedPluginEnabled()
	if !result.Available {
		return result, errors.New("安装完成但连接失败，请查看 chroot-rabbitmq 服务日志")
	}
	if !result.DelayedPluginEnabled {
		return result, errors.New("安装完成但延时消息插件未启用")
	}
	return result, nil
}

func waitForRabbitMQManagement(check func() bool, timeout, interval time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return true
		}
		time.Sleep(interval)
	}
	return check()
}

func InstallNginx(request NginxRequest, progress Progress) (Result, error) {
	nginxGate.Lock()
	defer nginxGate.Unlock()
	if nginxsvc.Installer() == nginxsvc.InstallerNone {
		return Result{}, fmt.Errorf("当前系统不支持自动安装 Nginx（%s）", nginxsvc.TargetName())
	}
	var output strings.Builder
	emit := func(text string) {
		output.WriteString(text)
		output.WriteByte('\n')
		if progress != nil {
			progress(text)
		}
	}
	emit("已接收安装请求，开始准备 Nginx...")
	if nginxsvc.Installer() == nginxsvc.InstallerChroot {
		current := chrootnginx.Kind.Current()
		options, err := chrootnginx.Kind.ResolveOptions(chrootnginx.Options{InstallPath: first(request.InstallPath, current.InstallPath), ConfDir: first(request.ConfDir, current.ConfDir), CertsDir: first(request.CertsDir, current.CertsDir), WwwDir: first(request.WwwDir, current.WwwDir), LogDir: first(request.LogDir, current.LogDir), Port: first(request.Port, current.Port)})
		if err != nil {
			return Result{Output: output.String()}, err
		}
		if err := saveNginx(options); err != nil {
			return Result{Output: output.String()}, err
		}
		_, err = chrootnginx.Kind.Install(options, emit)
		return Result{Output: output.String()}, err
	}
	cfg := configutil.GetNginxConfig()
	options, err := nginxinstall.ResolveOptions(nginxinstall.Options{InstallPath: first(request.InstallPath, cfg.InstallPath), Port: first(request.Port, cfg.Port)})
	if err != nil {
		return Result{Output: output.String()}, err
	}
	if err := configutil.UpdateNginxInstall(configutil.NginxConfig{InstallPath: options.InstallPath, ConfPath: nginxinstall.ConfDirOf(options.InstallPath), CertsPath: nginxinstall.CertsDirOf(options.InstallPath), WwwPath: nginxinstall.WwwDirOf(options.InstallPath), LogPath: nginxinstall.LogDirOf(options.InstallPath), Port: options.Port}); err != nil {
		return Result{Output: output.String()}, fmt.Errorf("保存安装配置失败: %w", err)
	}
	_, err = nginxinstall.Install(options, emit)
	return Result{Output: output.String()}, err
}

func saveNginx(options chrootnginx.Options) error {
	if err := configutil.UpdateNginxInstall(configutil.NginxConfig{InstallPath: options.InstallPath, ConfPath: options.ConfDir, CertsPath: options.CertsDir, WwwPath: options.WwwDir, LogPath: options.LogDir, Port: options.Port}); err != nil {
		return fmt.Errorf("保存安装配置失败: %w", err)
	}
	return nil
}

func InstallRedis(request RedisRequest, progress Progress) (Result, error) {
	redisGate.Lock()
	defer redisGate.Unlock()
	if !configutil.GetRedisConfig().Open {
		return Result{}, errors.New("redis管理未开启")
	}
	if runtime.GOOS == "linux" {
		return installChrootRedis(request, progress)
	}
	if !redisinstall.CanInstall() {
		return Result{}, fmt.Errorf("当前系统不支持自动安装 Redis（%s）", redisinstall.TargetName())
	}
	cfg := configutil.GetRedisConfig()
	path := first(request.InstallPath, cfg.InstallPath)
	if path != "" {
		var err error
		path, err = pathutil.ValidateInstallPath("Redis ", path)
		if err != nil {
			return Result{}, err
		}
	}
	if strings.TrimSpace(request.User) != "" && request.Password == "" {
		return Result{}, errors.New("指定 Redis 用户名时必须同时设置密码")
	}
	bindAddress, err := resolveRedisBindAddress(request.Listen, cfg.BindAddress)
	if err != nil {
		return Result{}, err
	}
	if port := strings.TrimSpace(request.Port); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return Result{}, errors.New("端口必须是 1-65535 之间的数字")
		}
		cfg.Port = port
	}
	cfg.InstallPath = path
	cfg.BindAddress = bindAddress
	cfg.User = first(request.User, cfg.User)
	cfg.Password = installPassword(request.Password, cfg.Password)
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		return Result{}, fmt.Errorf("保存安装配置失败: %w", err)
	}
	if progress != nil {
		progress("已接收安装请求，开始准备 Redis...")
	}
	output, err := redisinstall.Install()
	result := Result{Output: output}
	if err != nil {
		return result, err
	}
	cfg = configutil.GetRedisConfig()
	cfg.Host = "127.0.0.1"
	if cfg.Port == "" {
		cfg.Port = "6379"
	}
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		return result, fmt.Errorf("保存配置失败: %w", err)
	}
	redisutil.ResetClients()
	result.Host, result.Port, result.Available = cfg.Host, cfg.Port, redisutil.CheckConnect()
	if !result.Available {
		return result, errors.New("安装完成但连接失败，请查看安装日志")
	}
	return result, nil
}

func installChrootRedis(request RedisRequest, progress Progress) (Result, error) {
	cfg := configutil.GetRedisConfig()
	password := installPassword(request.Password, cfg.Password)
	path, data, port := first(request.InstallPath, cfg.InstallPath), first(request.DataPath, cfg.DataPath), first(request.Port, cfg.Port)
	listen, err := resolveRedisBindAddress(request.Listen, cfg.BindAddress)
	if err != nil {
		return Result{}, err
	}
	if path != "" {
		path, err = pathutil.ValidateInstallPath("Redis ", path)
		if err != nil {
			return Result{}, err
		}
	}
	if data != "" {
		data, err = pathutil.ValidateInstallPath("Redis 数据", data)
		if err != nil {
			return Result{}, err
		}
	}
	if port == "" {
		port = "6379"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return Result{}, errors.New("端口必须是 1-65535 之间的数字")
	}
	if password != "" {
		if err := chrootredis.ValidatePassword(password); err != nil {
			return Result{}, err
		}
	}
	cfg.InstallPath, cfg.DataPath, cfg.Port, cfg.BindAddress, cfg.Password = path, data, port, listen, password
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		return Result{}, fmt.Errorf("保存安装配置失败: %w", err)
	}
	var output strings.Builder
	emit := func(text string) {
		output.WriteString(text)
		output.WriteByte('\n')
		if progress != nil {
			progress(text)
		}
	}
	emit("已接收安装请求，开始准备 Redis...")
	chrootredis.StopLegacyService(emit)
	installed, err := chrootredis.Kind.Install(chrootdb.InstallOptions{
		InstallPath: path,
		DataPath:    data,
		Port:        port,
		Listen:      listen,
		Password:    password,
	}, emit)
	result := Result{Output: output.String(), Host: installed.Host, Port: installed.Port}
	if err != nil {
		return result, err
	}
	cfg = configutil.GetRedisConfig()
	cfg.Host, cfg.Port, cfg.User, cfg.Password = installed.Host, installed.Port, "", installed.Password
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		return result, fmt.Errorf("保存连接配置失败: %w", err)
	}
	redisutil.ResetClients()
	result.Available = redisutil.CheckConnect()
	if !result.Available {
		return result, errors.New("安装完成但连接失败，请查看安装日志")
	}
	return result, nil
}

func resolveRedisBindAddress(request, configured string) (string, error) {
	bindAddress := first(request, configured)
	if bindAddress == "" {
		bindAddress = configutil.DefaultRedisBindAddress
	}
	if err := configutil.ValidateBindAddress(bindAddress); err != nil {
		return "", err
	}
	return bindAddress, nil
}

func first(value, fallback string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return fallback
}

func installPassword(request, configured string) string {
	return first(request, configured)
}

func chrootRabbitMQInstallPassword(request, configured string) string {
	if password := strings.TrimSpace(request); password != "" {
		return password
	}
	configured = strings.TrimSpace(configured)
	if chrootrabbitmq.ValidatePassword(configured) == nil {
		return configured
	}
	return ""
}
