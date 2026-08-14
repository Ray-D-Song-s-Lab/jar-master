// Package nginx manages the Nginx instance JarMaster talks to: the one it
// installed itself (the Linux chroot bundle or the Windows package) or an
// external one the operator pointed it at. component/nginxsvc decides which of
// those is active and where its files live; the handlers here only translate
// that into the HTTP surface.
package nginx

import (
	"jarmaster-go/api/common"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/nginxinstall"
	"jarmaster-go/component/nginxsvc"
	"jarmaster-go/db/config"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// homeConfigID is where the directory of an external Nginx is kept. It predates
// the installer and stays in the deploy config table rather than moving into
// application.yml, so existing installations keep working.
const homeConfigID = "NGINX_HOME"

// ExternalHome returns the configured directory of an external Nginx.
func ExternalHome() string {
	cfg, err := config.SelectOne(homeConfigID)
	if err != nil || cfg == nil {
		return ""
	}
	return cfg.ConfigValue
}

// Layout resolves the instance the handlers act on.
func Layout() nginxsvc.Layout {
	return nginxsvc.Resolve(ExternalHome())
}

// StatusHandler POST /api/nginx/status reports the installer, the service and
// the directory layout the editors work on.
func StatusHandler(c *gin.Context) {
	layout := Layout()
	home := ExternalHome()
	externalCheck := false
	if home != "" {
		if _, err := os.Stat(home); err == nil {
			externalCheck = true
		}
	}

	result := resultutil.OkResult()
	result.Add("installer", layout.Installer)
	result.Add("mode", layout.Mode)
	result.Add("canInstall", layout.CanInstall)
	result.Add("installed", layout.Installed)
	result.Add("serviceActive", layout.ServiceActive)
	result.Add("serviceName", layout.ServiceName)
	result.Add("target", layout.Target)
	result.Add("platform", layout.Platform)
	result.Add("installPath", layout.InstallPath)
	result.Add("confDir", layout.ConfDir)
	result.Add("certsDir", layout.CertsDir)
	result.Add("wwwDir", layout.WwwDir)
	result.Add("logDir", layout.LogDir)
	result.Add("port", layout.Port)
	result.Add("confMode", layout.ConfMode)
	result.Add("editable", nginxsvc.Editable(layout))
	result.Add("bundleVersion", layout.BundleVersion)
	result.Add("engineVersion", layout.EngineVersion)
	result.Add("nginxHome", home)
	result.Add("check", externalCheck)
	addDefaults(result, layout.Installer)
	result.WriteJSON(c)
}

// addDefaults publishes the placeholders of the install dialog, which differ
// between the chroot bundle and the Windows package.
func addDefaults(result *resultutil.Result, installer string) {
	if installer == nginxsvc.InstallerChroot {
		defaults := chrootnginx.Kind.Defaults()
		result.Add("defaultInstallPath", defaults.InstallPath)
		result.Add("defaultConfDir", defaults.ConfDir)
		result.Add("defaultCertsDir", defaults.CertsDir)
		result.Add("defaultWwwDir", defaults.WwwDir)
		result.Add("defaultLogDir", defaults.LogDir)
		result.Add("defaultPort", defaults.Port)
		return
	}
	prefix := nginxinstall.DefaultInstallPath()
	result.Add("defaultInstallPath", prefix)
	result.Add("defaultConfDir", nginxinstall.ConfDirOf(prefix))
	result.Add("defaultCertsDir", nginxinstall.CertsDirOf(prefix))
	result.Add("defaultWwwDir", nginxinstall.WwwDirOf(prefix))
	result.Add("defaultLogDir", nginxinstall.LogDirOf(prefix))
	result.Add("defaultPort", nginxinstall.DefaultPort)
}

// HomeDetailHandler POST /api/nginx/home/detail returns the external directory.
func HomeDetailHandler(c *gin.Context) {
	home := ExternalHome()
	check := false
	if home != "" {
		if _, err := os.Stat(home); err == nil {
			check = true
		}
	}
	result := resultutil.OkResult()
	result.Add("nginxHome", home)
	result.Add("check", check)
	result.WriteJSON(c)
}

// HomeSaveHandler POST /api/nginx/home/save records the external directory.
func HomeSaveHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	nginxHome := strings.TrimSpace(common.GetString(paramMap, "nginxHome"))
	if nginxHome == "" {
		resultutil.ErrorResultWithMsg("参数 nginxHome 不能为空").WriteJSON(c)
		return
	}
	cfg, err := config.SelectOne(homeConfigID)
	if err != nil || cfg == nil {
		config.Insert(config.Config{ConfigID: homeConfigID, ConfigValue: nginxHome})
	} else {
		cfg.ConfigValue = nginxHome
		config.Update(*cfg)
	}
	resultutil.OkResult().WriteJSON(c)
}

// ConfListHandler POST /api/nginx/conf/list lists the editable configuration.
func ConfListHandler(c *gin.Context) {
	layout := Layout()
	files, err := nginxsvc.ConfFiles(layout)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("obj", files)
	result.Add("confDir", layout.ConfDir)
	result.Add("confMode", layout.ConfMode)
	result.Add("editable", nginxsvc.Editable(layout))
	result.WriteJSON(c)
}

// ConfDetailHandler POST /api/nginx/conf/detail reads one configuration file.
func ConfDetailHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	layout := Layout()
	path, err := nginxsvc.ConfPath(layout, common.GetString(paramMap, "name"))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	content, err := fileutil.ReadFileContentManage(path)
	if err != nil {
		logutil.Error("NginxConfDetail error: %v", err)
		resultutil.ErrorResultWithMsg("读取配置文件失败").WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("obj", content)
	result.WriteJSON(c)
}

// ConfSaveHandler POST /api/nginx/conf/save writes a configuration file and,
// when asked, reloads the server. A configuration that fails the syntax check
// is rolled back, so a typo can never leave the instance unable to restart.
func ConfSaveHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	layout := Layout()
	name := common.GetString(paramMap, "name")
	path, err := nginxsvc.ConfPath(layout, name)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	previous, existed := readIfPresent(path)
	if !existed && !nginxsvc.Editable(layout) {
		resultutil.ErrorResultWithMsg("外部 Nginx 不支持新建配置文件").WriteJSON(c)
		return
	}
	if err := fileutil.InitFolderPath(filepath.Dir(path)); err != nil {
		resultutil.ErrorResultWithMsg("创建配置目录失败").WriteJSON(c)
		return
	}
	if err := fileutil.WriteFileManage(path, common.GetString(paramMap, "fileContent")); err != nil {
		logutil.Error("NginxConfSave error: %v", err)
		resultutil.ErrorResultWithMsg("保存配置文件失败").WriteJSON(c)
		return
	}

	if common.GetString(paramMap, "reload") != "1" {
		resultutil.OkResult().WriteJSON(c)
		return
	}
	output, err := nginxsvc.TestConfig(layout)
	if err != nil {
		restore(path, previous, existed)
		failure := resultutil.ErrorResultWithMsg("配置检查失败，已回滚本次修改")
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}
	reloadOutput, err := nginxsvc.Reload(layout)
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", strings.TrimSpace(output+"\n"+reloadOutput))
		failure.WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("output", strings.TrimSpace(output+"\n"+reloadOutput))
	result.WriteJSON(c)
}

// ConfDeleteHandler POST /api/nginx/conf/delete removes a configuration file.
func ConfDeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	layout := Layout()
	if !nginxsvc.Editable(layout) {
		resultutil.ErrorResultWithMsg("外部 Nginx 不支持删除配置文件").WriteJSON(c)
		return
	}
	path, err := nginxsvc.ConfPath(layout, common.GetString(paramMap, "name"))
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	if err := fileutil.Delete(path); err != nil {
		logutil.Error("NginxConfDelete error: %v", err)
		resultutil.ErrorResultWithMsg("删除配置文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ConfTestHandler POST /api/nginx/conf/test runs the nginx syntax check.
func ConfTestHandler(c *gin.Context) {
	output, err := nginxsvc.TestConfig(Layout())
	if err != nil {
		failure := resultutil.ErrorResultWithMsg("配置检查未通过")
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("output", output)
	result.WriteJSON(c)
}

// ServiceHandler POST /api/nginx/service runs start/stop/restart/reload against
// the managed instance.
func ServiceHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	action := strings.TrimSpace(common.GetString(paramMap, "action"))
	layout := Layout()
	if !layout.Installed {
		resultutil.ErrorResultWithMsg("Nginx 尚未通过 JarMaster 安装").WriteJSON(c)
		return
	}
	output, err := nginxsvc.ControlService(layout, action)
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("output", output)
	result.WriteJSON(c)
}

func readIfPresent(path string) (string, bool) {
	content, err := fileutil.ReadFileContentManage(path)
	if err != nil {
		return "", false
	}
	return content, true
}

// restore puts back the previous content after a failed syntax check. A file
// that did not exist before is removed again rather than left empty.
func restore(path, previous string, existed bool) {
	if !existed {
		_ = os.Remove(path)
		return
	}
	if err := fileutil.WriteFileManage(path, previous); err != nil {
		logutil.Error("NginxConfSave rollback error: %v", err)
	}
}
