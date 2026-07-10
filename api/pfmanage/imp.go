package pfmanage

import (
	"jarmanage-go/api/common"
	dbproject "jarmanage-go/db/project"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"jarmanage-go/util/configutil"
	"jarmanage-go/util/enviromentutil"
	convertutil "jarmanage-go/util/converutil"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/stringutil"
	"github.com/gin-gonic/gin"
)

// validatePfPath 校验项目文件路径是否在允许的目录范围内，防止路径遍历攻击
func validatePfPath(basePath, targetPath string) error {
	absBase, err := filepath.Abs(basePath)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows {
		if !strings.EqualFold(absTarget, absBase) && !strings.HasPrefix(strings.ToLower(absTarget)+"\\", strings.ToLower(absBase)+"\\") {
			return os.ErrPermission
		}
	} else {
		if !strings.HasPrefix(absTarget, absBase) || (absTarget != absBase && absTarget[len(absBase)] != '/') {
			return os.ErrPermission
		}
	}
	return nil
}

// safePfJoin 安全拼接项目文件路径
func safePfJoin(basePath, fileName string) (string, error) {
	fullPath := filepath.Join(basePath, fileName)
	if err := validatePfPath(basePath, fullPath); err != nil {
		return "", err
	}
	return fullPath, nil
}

// ListHandler 项目文件列表 - POST /api/pfmanage/list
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
	prefix := stringutil.URLDecode(common.GetString(paramMap, "prefix"))
	dirPath := entity.JarPackagePath
	if !stringutil.IsEmpty(prefix) {
		dirPath = filepath.Join(dirPath, prefix)
	}
	fileList := common.BuildFileInfoList(dirPath)
	search := common.GetString(paramMap, "search")
	if !stringutil.IsEmpty(search) {
		var filtered []map[string]any
		for _, f := range fileList {
			name := f["fileName"].(string)
			if strings.Contains(strings.ToLower(name), strings.ToLower(search)) {
				filtered = append(filtered, f)
			}
		}
		fileList = filtered
	}
	result.Add("obj", fileList)
	result.WriteJSON(c)
}

// DetailHandler 读取项目文件内容 - POST /api/pfmanage/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	prefix := stringutil.URLDecode(common.GetString(paramMap, "prefix"))
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	var fullPath string
	if !stringutil.IsEmpty(prefix) {
		fullPath, err = safePfJoin(filepath.Join(entity.JarPackagePath, prefix), fileName)
	} else {
		fullPath, err = safePfJoin(entity.JarPackagePath, fileName)
	}
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if !common.IsFile(fullPath) {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	maxFileSize := convertutil.Convert2Int(configutil.GetConfigValue("watchFileMaxSize"))
	if maxFileSize > 0 {
		info, err := os.Stat(fullPath)
		if err == nil {
			totalSpaceMB := info.Size() / (1024 * 1024)
			if totalSpaceMB > int64(maxFileSize) {
				result = resultutil.ErrorResult()
				result.SetMsg("文件超过" + strconv.Itoa(maxFileSize) + "M，请下载查看")
				result.WriteJSON(c)
				return
			}
		}
	}
	content, err := fileutil.ReadFileContentManage(fullPath)
	if err != nil {
		logutil.Error("PfmanageDetailHandler error: %v", err)
		resultutil.ErrorResultWithMsg("读取文件失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// DownloadHandler 下载项目文件 - GET /api/pfmanage/download
func DownloadHandler(c *gin.Context) {
	projectID := c.Query("projectID")
	prefix := stringutil.URLDecode(c.Query("prefix"))
	fileName := stringutil.URLDecode(c.Query("fileName"))
	if projectID == "" {
		c.String(400, "参数 projectID 不能为空")
		return
	}
	if fileName == "" {
		c.String(400, "参数 fileName 不能为空")
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		c.String(404, "项目不存在")
		return
	}
	var fullPath string
	if !stringutil.IsEmpty(prefix) {
		fullPath, err = safePfJoin(filepath.Join(entity.JarPackagePath, prefix), fileName)
	} else {
		fullPath, err = safePfJoin(entity.JarPackagePath, fileName)
	}
	if err != nil {
		c.String(403, "非法文件路径")
		return
	}
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		c.String(404, "文件不存在")
		return
	}
	c.FileAttachment(fullPath, filepath.Base(fullPath))
}
