package appconfig

import (
	"jarmanage-go/api/common"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// DetailHandler 读取应用配置 - POST /api/app/config/detail
// 对应Java ApplicaitonConfigDetailServlet: 接受 type 参数(base/custom)
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	configType := common.GetString(paramMap, "type")

	var targetPath string
	if configType == "custom" {
		targetPath = filepath.Join("run", "resources", "application-custom.yml")
	} else {
		// type == "base" 或为空时读基础配置
		targetPath = filepath.Join("run", "resources", "application.yml")
	}
	// 如果指定类型文件不存在，回退
	if configType == "" {
		// 兼容旧行为：优先读 custom，不存在则读 base
		customPath := filepath.Join("run", "resources", "application-custom.yml")
		if _, err := os.Stat(customPath); err == nil {
			targetPath = customPath
		}
	}
	if _, err := os.Stat(targetPath); os.IsNotExist(err) {
		resultutil.ErrorResultWithMsg("配置文件不存在").WriteJSON(c)
		return
	}
	content, err := fileutil.ReadFileContentManage(targetPath)
	if err != nil {
		logutil.Error("AppConfigDetailHandler error: %v", err)
		resultutil.ErrorResultWithMsg("读取配置文件失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// UpdateHandler 修改应用配置 - POST /api/app/config/update
// 对应Java ApplicaitonConfigUpdateServlet: 接受 type 和 fileContent 参数
func UpdateHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	configType := common.GetString(paramMap, "type")
	fileContent := common.GetString(paramMap, "fileContent")
	if fileContent == "" {
		resultutil.ErrorResultWithMsg("参数 fileContent 不能为空").WriteJSON(c)
		return
	}

	var targetPath string
	if configType == "custom" {
		targetPath = filepath.Join("run", "resources", "application-custom.yml")
	} else {
		// type == "base" 或为空时写入基础配置
		targetPath = filepath.Join("run", "resources", "application.yml")
	}

	configPath := filepath.Join("run", "resources")
	if err := os.MkdirAll(configPath, os.ModePerm); err != nil {
		resultutil.ErrorResultWithMsg("创建目录失败").WriteJSON(c)
		return
	}
	if err := fileutil.WriteFileManage(targetPath, fileContent); err != nil {
		logutil.Error("AppConfigUpdateHandler error: %v", err)
		resultutil.ErrorResultWithMsg("保存配置失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
