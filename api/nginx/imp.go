package nginx

import (
	"jarmaster-go/api/common"
	"jarmaster-go/db/config"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// HomeDetailHandler 获取Nginx安装目录 - POST /api/nginx/home/detail
func HomeDetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	nginxHome := ""
	check := false
	cfg, err := config.SelectOne("NGINX_HOME")
	if err == nil && cfg != nil {
		nginxHome = cfg.ConfigValue
		if _, statErr := os.Stat(nginxHome); statErr == nil {
			check = true
		}
	}
	result.Add("nginxHome", nginxHome)
	result.Add("check", check)
	result.WriteJSON(c)
}

// HomeSaveHandler 保存Nginx安装目录 - POST /api/nginx/home/save
func HomeSaveHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	nginxHome := common.GetString(paramMap, "nginxHome")
	if nginxHome == "" {
		resultutil.ErrorResultWithMsg("参数 nginxHome 不能为空").WriteJSON(c)
		return
	}
	cfg, err := config.SelectOne("NGINX_HOME")
	if err != nil || cfg == nil {
		config.Insert(config.Config{ConfigID: "NGINX_HOME", ConfigValue: nginxHome})
	} else {
		cfg.ConfigValue = nginxHome
		config.Update(*cfg)
	}
	resultutil.OkResult().WriteJSON(c)
}

// ConfigDetailHandler 读取nginx.conf - POST /api/nginx/config/detail
func ConfigDetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	cfg, err := config.SelectOne("NGINX_HOME")
	if err != nil || cfg == nil {
		resultutil.ErrorResultWithMsg("Nginx安装目录未配置").WriteJSON(c)
		return
	}
	confPath := filepath.Join(cfg.ConfigValue, "conf", "nginx.conf")
	content, err := fileutil.ReadFileContentManage(confPath)
	if err != nil {
		logutil.Error("NginxConfigDetail error: %v", err)
		resultutil.ErrorResultWithMsg("读取nginx.conf失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// ConfigUpdateHandler 保存nginx.conf - POST /api/nginx/config/update
func ConfigUpdateHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	fileContent := common.GetString(paramMap, "fileContent")
	reloadService := common.GetString(paramMap, "reloadService")

	cfg, err := config.SelectOne("NGINX_HOME")
	if err != nil || cfg == nil {
		resultutil.ErrorResultWithMsg("Nginx安装目录未配置").WriteJSON(c)
		return
	}
	confPath := filepath.Join(cfg.ConfigValue, "conf", "nginx.conf")
	if err := fileutil.WriteFileManage(confPath, fileContent); err != nil {
		logutil.Error("NginxConfigUpdate error: %v", err)
		resultutil.ErrorResultWithMsg("保存nginx.conf失败").WriteJSON(c)
		return
	}

	// 可选重载
	if reloadService == "1" {
		platform := enviromentutil.GetDepolyPlatform()
		if platform == enviromentutil.Windows {
			cmdutil.ExecuteCommandKeepLine("taskkill /f /t /im nginx.exe & start nginx")
		} else {
			cmdutil.ExecuteCommandKeepLine("cd " + cfg.ConfigValue + "/sbin/;./nginx -s reload")
		}
	}
	resultutil.OkResult().WriteJSON(c)
}
