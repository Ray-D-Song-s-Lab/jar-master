// Package database exposes the chroot-packaged MySQL and PostgreSQL
// components. Both are driven by identical handlers, so every handler is a
// factory taking the chrootdb.Kind it should act on.
package database

import (
	"errors"
	"strconv"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// engines maps a component onto its driver. Kept here so chrootdb stays free of
// database client concerns.
func engineOf(k chrootdb.Kind) dbutil.Engine {
	if k.Name == chrootdb.MySQL.Name {
		return dbutil.EngineMySQL
	}
	return dbutil.EnginePostgres
}

// target builds the connection descriptor from the stored configuration.
func target(k chrootdb.Kind) dbutil.Target {
	cfg := configutil.GetDatabaseConfig(k.Section)
	return dbutil.Target{
		Engine:   engineOf(k),
		Host:     cfg.HostOrDefault(),
		Port:     cfg.PortOrDefault(k.DefaultPort),
		User:     cfg.UserOrDefault(k.DefaultUser),
		Password: cfg.Password,
	}
}

// StatusHandler POST /api/{mysql,postgres}/status
func StatusHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		manifest := k.ReadManifest()
		result := resultutil.OkResult()
		result.Add("open", cfg.Open)
		result.Add("available", cfg.Open && cfg.Password != "" && dbutil.Available(target(k)))
		result.Add("host", cfg.HostOrDefault())
		result.Add("port", cfg.PortOrDefault(k.DefaultPort))
		result.Add("user", cfg.UserOrDefault(k.DefaultUser))
		result.Add("canInstall", chrootdb.CanInstall())
		result.Add("installed", k.IsInstalled())
		result.Add("serviceActive", k.ServiceActive())
		result.Add("serviceName", k.ServiceName)
		result.Add("platform", chrootdb.PlatformName())
		result.Add("arch", chrootdb.ArchName())
		result.Add("target", chrootdb.TargetName())
		result.Add("installPath", k.InstallPath())
		result.Add("dataPath", k.DataPath())
		result.Add("defaultInstallPath", k.DefaultPrefix)
		result.Add("defaultDataPath", k.DefaultDataDir)
		result.Add("credentialsPath", k.CredentialsPath)
		result.Add("bundleVersion", manifest.BundleVersion)
		result.Add("engineVersion", manifest.EngineVersion)
		result.WriteJSON(c)
	}
}

// CredentialsHandler POST /api/{mysql,postgres}/credentials returns the
// superuser password. The file itself is root-only; this endpoint sits behind
// the console login.
func CredentialsHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			resultutil.ErrorResultWithMsg(k.Label + "管理未开启").WriteJSON(c)
			return
		}
		credentials, err := k.ReadCredentials()
		if err != nil {
			// The configuration keeps its own copy, which also covers instances
			// that were not installed by JarMaster.
			if cfg.Password == "" {
				resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
				return
			}
			credentials = chrootdb.Credentials{
				User:     cfg.UserOrDefault(k.DefaultUser),
				Password: cfg.Password,
				Port:     cfg.PortOrDefault(k.DefaultPort),
			}
		}
		result := resultutil.OkResult()
		result.Add("user", credentials.User)
		result.Add("password", credentials.Password)
		result.Add("port", credentials.Port)
		result.Add("credentialsPath", k.CredentialsPath)
		result.WriteJSON(c)
	}
}

// PasswordHandler POST /api/{mysql,postgres}/password rotates the superuser
// password and keeps the credentials file and configuration in sync.
func PasswordHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			resultutil.ErrorResultWithMsg(k.Label + "管理未开启").WriteJSON(c)
			return
		}
		paramMap := resultutil.GetParamMap(c)
		password := common.GetString(paramMap, "password")
		if err := dbutil.ValidatePassword(password); err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		if err := dbutil.ChangePassword(target(k), password); err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}

		updated := cfg
		updated.Password = password
		if err := configutil.UpdateDatabaseConnection(k.Section, updated); err != nil {
			resultutil.ErrorResultWithMsg("密码已修改，但保存配置失败: " + err.Error()).WriteJSON(c)
			return
		}
		// A reinstall on top of an existing data directory refuses to run without
		// a credentials file matching the live password.
		writeErr := k.WriteCredentials(chrootdb.Credentials{
			User:     updated.UserOrDefault(k.DefaultUser),
			Password: password,
			Port:     updated.PortOrDefault(k.DefaultPort),
		})
		result := resultutil.OkResult()
		if writeErr != nil {
			result.Add("warning", writeErr.Error())
		}
		result.WriteJSON(c)
	}
}

// ConnectionSaveHandler POST /api/{mysql,postgres}/connection/save points the
// console at an instance, which may be one JarMaster did not install.
func ConnectionSaveHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			resultutil.ErrorResultWithMsg(k.Label + "管理未开启").WriteJSON(c)
			return
		}
		paramMap := resultutil.GetParamMap(c)
		host := strings.TrimSpace(common.GetString(paramMap, "host"))
		port := strings.TrimSpace(common.GetString(paramMap, "port"))
		user := strings.TrimSpace(common.GetString(paramMap, "user"))
		password := common.GetString(paramMap, "password")
		if host == "" {
			resultutil.ErrorResultWithMsg("请填写主机地址").WriteJSON(c)
			return
		}
		if !validPort(port) {
			resultutil.ErrorResultWithMsg("端口必须是 1-65535 之间的数字").WriteJSON(c)
			return
		}

		updated := cfg
		updated.Host = host
		updated.Port = port
		updated.User = user
		// An empty password means "keep the stored one", so the form does not
		// have to echo the secret back.
		if password != "" {
			updated.Password = password
		}
		if err := configutil.UpdateDatabaseConnection(k.Section, updated); err != nil {
			resultutil.ErrorResultWithMsg("保存配置失败: " + err.Error()).WriteJSON(c)
			return
		}
		result := resultutil.OkResult()
		result.Add("available", dbutil.Available(target(k)))
		result.WriteJSON(c)
	}
}

// ServiceHandler POST /api/{mysql,postgres}/service runs start, stop or restart
// against the systemd unit registered by the bundle.
func ServiceHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			resultutil.ErrorResultWithMsg(k.Label + "管理未开启").WriteJSON(c)
			return
		}
		paramMap := resultutil.GetParamMap(c)
		action := strings.TrimSpace(common.GetString(paramMap, "action"))
		output, err := k.ControlService(action)
		if err != nil {
			result := resultutil.ErrorResultWithMsg(err.Error())
			result.Add("output", output)
			result.WriteJSON(c)
			return
		}
		result := resultutil.OkResult()
		result.Add("output", output)
		result.Add("serviceActive", k.ServiceActive())
		result.WriteJSON(c)
	}
}

func validPort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value > 0 && value <= 65535
}

// installRequest is the validated form of the install dialog.
type installRequest struct {
	options  chrootdb.InstallOptions
	password string
}

// parseInstallRequest validates the install options and persists the locations
// before the installer runs, mirroring how the Redis and RabbitMQ installs
// treat the configuration as the source of truth for paths.
func parseInstallRequest(c *gin.Context, k chrootdb.Kind) (installRequest, error) {
	paramMap := resultutil.GetParamMap(c)
	request := installRequest{}

	installPath := strings.TrimSpace(common.GetString(paramMap, "installPath"))
	if installPath != "" {
		resolved, err := pathutil.ValidateInstallPath(k.Label+" ", installPath)
		if err != nil {
			return request, err
		}
		installPath = resolved
	}
	dataPath := strings.TrimSpace(common.GetString(paramMap, "dataPath"))
	if dataPath != "" {
		resolved, err := pathutil.ValidateInstallPath(k.Label+"数据", dataPath)
		if err != nil {
			return request, err
		}
		dataPath = resolved
	}
	port := strings.TrimSpace(common.GetString(paramMap, "port"))
	if port == "" {
		port = k.DefaultPort
	}
	if !validPort(port) {
		return request, errors.New("端口必须是 1-65535 之间的数字")
	}
	listen := strings.TrimSpace(common.GetString(paramMap, "listen"))
	if err := validateListen(listen); err != nil {
		return request, err
	}
	password := common.GetString(paramMap, "password")
	if password != "" {
		if err := dbutil.ValidatePassword(password); err != nil {
			return request, err
		}
	}

	if err := configutil.UpdateDatabaseInstall(k.Section, installPath, dataPath, port); err != nil {
		return request, errors.New("保存安装配置失败: " + err.Error())
	}
	request.options = chrootdb.InstallOptions{
		InstallPath: installPath,
		DataPath:    dataPath,
		Port:        port,
		Listen:      listen,
	}
	request.password = password
	return request, nil
}

// validateListen mirrors the character set both install scripts accept, so a
// typo fails before the rootfs is unpacked.
func validateListen(listen string) error {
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

// finishInstall applies the optional custom password and stores the resulting
// connection settings.
func finishInstall(k chrootdb.Kind, result chrootdb.Result, password string) (chrootdb.Result, error) {
	if password != "" {
		connection := dbutil.Target{
			Engine:   engineOf(k),
			Host:     result.Host,
			Port:     result.Port,
			User:     result.User,
			Password: result.Password,
		}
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
		return result, errors.New("保存连接配置失败: " + err.Error())
	}
	return result, nil
}
