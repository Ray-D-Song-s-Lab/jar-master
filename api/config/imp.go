package config

import (
	"jarmanage-go/api/common"
	dbproject "jarmanage-go/db/project"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/stringutil"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// ListHandler 配置文件列表 - POST /api/config/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	// 调用 BizLogic 获取配置文件列表
	configFileList := common.GetConfigFileList(entity.JarPackagePath, entity.DepolyType, entity.ServiceName)
	fileExt := configutil.GetConfigValue("configFileExt")
	result.Add("obj", configFileList)
	result.Add("fileExt", fileExt)
	result.WriteJSON(c)
}

// DetailHandler 读取配置文件内容 - POST /api/config/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	fileID := common.GetString(paramMap, "fileID")
	fileName := common.GetString(paramMap, "fileName")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	// 构建文件路径
	var filePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		filePath = entity.JarPackagePath
	} else {
		filePath = filepath.Join(entity.JarPackagePath, "webapps")
	}
	fullPath := filepath.Join(filePath, fileName)
	_ = fileID // fileID 通过 MD5(fileName) 计算，前端用于标识
	content, err := fileutil.ReadFileContentManage(fullPath)
	if err != nil {
		logutil.Error("ConfigDetailHandler error: %v", err)
		resultutil.ErrorResultWithMsg("读取配置文件失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// UpdateHandler 修改配置文件 - POST /api/config/update
func UpdateHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	fileName := common.GetString(paramMap, "fileName")
	fileContent := common.GetString(paramMap, "fileContent")
	if projectID == "" || fileName == "" {
		resultutil.ErrorResultWithMsg("参数不完整").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	var filePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		filePath = entity.JarPackagePath
	} else {
		filePath = filepath.Join(entity.JarPackagePath, "webapps")
	}
	fullPath := filepath.Join(filePath, fileName)
	if err := fileutil.WriteFileManage(fullPath, fileContent); err != nil {
		logutil.Error("ConfigUpdateHandler error: %v", err)
		resultutil.ErrorResultWithMsg("修改配置文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除配置文件 - POST /api/config/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	fileName := common.GetString(paramMap, "fileName")
	if projectID == "" || fileName == "" {
		resultutil.ErrorResultWithMsg("参数不完整").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	var filePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		filePath = entity.JarPackagePath
	} else {
		filePath = filepath.Join(entity.JarPackagePath, "webapps")
	}
	fullPath := filepath.Join(filePath, fileName)
	if err := fileutil.Delete(fullPath); err != nil {
		logutil.Error("ConfigDeleteHandler error: %v", err)
		resultutil.ErrorResultWithMsg("删除配置文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DownloadHandler 下载配置文件 - GET /api/config/download
func DownloadHandler(c *gin.Context) {
	projectID := c.Query("projectID")
	fileName := c.Query("fileName")
	if projectID == "" || fileName == "" {
		c.String(400, "参数不完整")
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		c.String(404, "项目不存在")
		return
	}
	var filePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		filePath = entity.JarPackagePath
	} else {
		filePath = filepath.Join(entity.JarPackagePath, "webapps")
	}
	fullPath := filepath.Join(filePath, fileName)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		c.String(404, "文件不存在")
		return
	}
	c.FileAttachment(fullPath, fileName)
}

// UploadHandler 上传配置文件到项目目录 - POST /api/config/upload
func UploadHandler(c *gin.Context) {
	projectID := c.PostForm("projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	// 获取上传文件
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取上传文件失败").WriteJSON(c)
		return
	}
	var basePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		basePath = entity.JarPackagePath
	} else {
		basePath = filepath.Join(entity.JarPackagePath, "webapps")
	}
	if err := os.MkdirAll(basePath, os.ModePerm); err != nil {
		resultutil.ErrorResultWithMsg("创建目录失败").WriteJSON(c)
		return
	}
	savePath := filepath.Join(basePath, file.Filename)
	if err := c.SaveUploadedFile(file, savePath); err != nil {
		logutil.Error("ConfigUploadHandler error: %v", err)
		resultutil.ErrorResultWithMsg("保存文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// SystemHandler 获取系统配置 - POST /api/config/system
func SystemHandler(c *gin.Context) {
	result := resultutil.OkResult()
	menuList := configutil.GetConfigValue("menuList")
	version := "go-1.0.0"
	result.Add("menuList", menuList)
	result.Add("version", version)
	result.WriteJSON(c)
}
