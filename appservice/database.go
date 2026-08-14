package appservice

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/pathutil"
)

type DatabaseRequest struct {
	InstallPath, DataPath, Port, Listen, Password string
}

var databaseGates sync.Map

func databaseGate(name string) chan struct{} {
	gate, _ := databaseGates.LoadOrStore(name, make(chan struct{}, 1))
	return gate.(chan struct{})
}

func engineOf(k chrootdb.Kind) dbutil.Engine {
	if k.Name == chrootdb.MySQL.Name {
		return dbutil.EngineMySQL
	}
	return dbutil.EnginePostgres
}

// DatabaseTarget builds the connection descriptor from stored configuration.
func DatabaseTarget(k chrootdb.Kind) dbutil.Target {
	cfg := configutil.GetDatabaseConfig(k.Section)
	return dbutil.Target{
		Engine:   engineOf(k),
		Host:     cfg.HostOrDefault(),
		Port:     cfg.PortOrDefault(k.DefaultPort),
		User:     cfg.UserOrDefault(k.DefaultUser),
		Password: cfg.Password,
	}
}

// ResolveDatabaseInstallRequest validates install options and persists paths
// before the chroot installer runs.
func ResolveDatabaseInstallRequest(k chrootdb.Kind, request DatabaseRequest) (chrootdb.InstallOptions, string, error) {
	installPath := strings.TrimSpace(request.InstallPath)
	if installPath != "" {
		resolved, err := pathutil.ValidateInstallPath(k.Label+" ", installPath)
		if err != nil {
			return chrootdb.InstallOptions{}, "", err
		}
		installPath = resolved
	}
	dataPath := strings.TrimSpace(request.DataPath)
	if dataPath != "" {
		resolved, err := pathutil.ValidateInstallPath(k.Label+"数据", dataPath)
		if err != nil {
			return chrootdb.InstallOptions{}, "", err
		}
		dataPath = resolved
	}
	port := strings.TrimSpace(request.Port)
	if port == "" {
		port = k.DefaultPort
	}
	if !validDatabasePort(port) {
		return chrootdb.InstallOptions{}, "", errors.New("端口必须是 1-65535 之间的数字")
	}
	listen := strings.TrimSpace(request.Listen)
	if err := validateDatabaseListen(listen); err != nil {
		return chrootdb.InstallOptions{}, "", err
	}
	password := request.Password
	if password != "" {
		if err := dbutil.ValidatePassword(password); err != nil {
			return chrootdb.InstallOptions{}, "", err
		}
	}
	if err := configutil.UpdateDatabaseInstall(k.Section, installPath, dataPath, port); err != nil {
		return chrootdb.InstallOptions{}, "", fmt.Errorf("保存安装配置失败: %w", err)
	}
	return chrootdb.InstallOptions{
		InstallPath: installPath,
		DataPath:    dataPath,
		Port:        port,
		Listen:      listen,
	}, password, nil
}

func validDatabasePort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value > 0 && value <= 65535
}

func validateDatabaseListen(listen string) error {
	if listen == "" {
		return nil
	}
	for _, r := range listen {
		isAllowed := r == '.' || r == ',' || r == ':' || r == '*' || r == '_' || r == '-' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAllowed {
			return errors.New("监听地址只能包含字母、数字与 . , : * _ - 字符")
		}
	}
	return nil
}

func waitForDatabasePing(target dbutil.Target, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		lastErr = dbutil.Ping(target)
		if lastErr == nil {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return lastErr
}

// FinishDatabaseInstall applies an optional custom password and stores connection settings.
func FinishDatabaseInstall(k chrootdb.Kind, result chrootdb.Result, password string) (chrootdb.Result, error) {
	connection := dbutil.Target{
		Engine:   engineOf(k),
		Host:     result.Host,
		Port:     result.Port,
		User:     result.User,
		Password: result.Password,
	}
	if err := waitForDatabasePing(connection, 120*time.Second); err != nil {
		return result, fmt.Errorf("数据库未就绪: %w", err)
	}
	if password != "" {
		if err := dbutil.ChangePassword(connection, password); err != nil {
			return result, err
		}
		result.Password = password
		if err := k.WriteCredentials(chrootdb.Credentials{
			User:     result.User,
			Password: result.Password,
			Port:     result.Port,
		}); err != nil {
			return result, err
		}
	}

	cfg := configutil.GetDatabaseConfig(k.Section)
	cfg.Host = result.Host
	cfg.Port = result.Port
	cfg.User = result.User
	cfg.Password = result.Password
	if err := configutil.UpdateDatabaseConnection(k.Section, cfg); err != nil {
		return result, fmt.Errorf("保存连接配置失败: %w", err)
	}
	return result, nil
}

// InstallDatabase unpacks and starts a chroot-packaged MySQL or PostgreSQL instance.
func InstallDatabase(k chrootdb.Kind, request DatabaseRequest, progress Progress) (Result, error) {
	cfg := configutil.GetDatabaseConfig(k.Section)
	if !cfg.Open {
		return Result{}, errors.New(k.Label + "管理未开启")
	}
	if !chrootdb.CanInstall() {
		return Result{}, fmt.Errorf("当前系统不支持自动安装 %s（%s），仅支持 linux-amd64", k.Label, chrootdb.TargetName())
	}

	gate := databaseGate(k.Name)
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	default:
		return Result{}, errors.New(k.Label + " 正在安装，请勿重复提交")
	}

	options, password, err := ResolveDatabaseInstallRequest(k, request)
	if err != nil {
		return Result{}, err
	}

	var output strings.Builder
	emit := func(text string) {
		output.WriteString(text)
		output.WriteByte('\n')
		if progress != nil {
			progress(text)
		}
	}
	emit("已接收安装请求，开始准备 " + k.Label + "...")
	result, err := k.Install(options, emit)
	if err != nil {
		return Result{Output: output.String(), Host: result.Host, Port: result.Port}, err
	}

	emit("保存连接配置并验证...")
	result, err = FinishDatabaseInstall(k, result, password)
	if err != nil {
		return Result{Output: output.String(), Host: result.Host, Port: result.Port}, err
	}
	if err := dbutil.Ping(DatabaseTarget(k)); err != nil {
		return Result{
			Output: output.String(), Host: result.Host, Port: result.Port,
		}, fmt.Errorf("安装完成但连接失败: %w", err)
	}
	return Result{
		Output:    output.String(),
		Host:      result.Host,
		Port:      result.Port,
		Available: true,
	}, nil
}
