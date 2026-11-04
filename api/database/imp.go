// Package database exposes the chroot-packaged MySQL and PostgreSQL
// components. Both are driven by identical handlers, so every handler is a
// factory taking the chrootdb.Kind it should act on.
package database

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/appservice"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// target builds the connection descriptor from the stored configuration.
func target(k chrootdb.Kind) dbutil.Target {
	return appservice.DatabaseTarget(k)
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
		if k.Name == chrootdb.MySQL.Name {
			tlsMode := cfg.TLSMode
			if tlsMode == "" {
				tlsMode = "disabled"
			}
			result.Add("tlsMode", tlsMode)
			result.Add("tlsCAFile", cfg.TLSCAFile)
		}
		result.Add("canInstall", chrootdb.CanInstall())
		result.Add("installed", k.IsInstalled())
		result.Add("serviceActive", k.ServiceActive())
		result.Add("serviceName", k.EffectiveServiceName())
		result.Add("platform", chrootdb.PlatformName())
		result.Add("arch", chrootdb.ArchName())
		result.Add("target", chrootdb.TargetName())
		result.Add("installPath", k.InstallPath())
		result.Add("dataPath", k.DataPath())
		result.Add("defaultInstallPath", k.DefaultInstallPath())
		result.Add("defaultDataPath", k.DefaultDataPath())
		result.Add("credentialsPath", k.CredentialsFile())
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
		result.Add("credentialsPath", k.CredentialsFile())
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
		tlsMode := strings.TrimSpace(common.GetString(paramMap, "tlsMode"))
		tlsCAFile := strings.TrimSpace(common.GetString(paramMap, "tlsCAFile"))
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
		if k.Name == chrootdb.MySQL.Name || k.Name == chrootdb.Postgres.Name {
			if err := configutil.ValidateDatabaseTLS(k.Label, tlsMode, tlsCAFile); err != nil {
				resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
				return
			}
			if tlsMode == "" {
				tlsMode = "disabled"
			}
			updated.TLSMode = tlsMode
			updated.TLSCAFile = tlsCAFile
		}
		// An empty password means "keep the stored one", so the form does not
		// have to echo the secret back.
		if password != "" {
			updated.Password = password
		}
		if k.Name == chrootdb.Postgres.Name && runtime.GOOS == "windows" {
			if _, present := paramMap["serviceName"]; present {
				serviceName := strings.TrimSpace(common.GetString(paramMap, "serviceName"))
				if strings.ContainsAny(serviceName, "/\\\r\n\x00") {
					resultutil.ErrorResultWithMsg("PostgreSQL Windows 服务名包含非法字符").WriteJSON(c)
					return
				}
				updated.ServiceName = serviceName
			}
			if _, present := paramMap["dataPath"]; present {
				dataPath := strings.TrimSpace(common.GetString(paramMap, "dataPath"))
				if dataPath != "" && !filepath.IsAbs(dataPath) {
					resultutil.ErrorResultWithMsg(fmt.Sprintf("PostgreSQL Windows 数据目录必须是绝对路径: %s", dataPath)).WriteJSON(c)
					return
				}
				updated.DataPath = dataPath
			}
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
