package pfmanage

import (
	"io"
	"jarmaster-go/api/common"
	dbproject "jarmaster-go/db/project"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"jarmaster-go/util/configutil"
	convertutil "jarmaster-go/util/converutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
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

// resolvePfDir 解析项目目录并确保其仍位于项目根目录内。
func resolvePfRoot(projectRoot string) (string, error) {
	root, err := filepath.Abs(filepath.Clean(projectRoot))
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	return filepath.Abs(root)
}

func resolvePfDir(projectRoot, prefix string) (string, error) {
	root, err := resolvePfRoot(projectRoot)
	if err != nil {
		return "", err
	}
	prefix = stringutil.URLDecode(prefix)
	dirPath := root
	if !stringutil.IsEmpty(prefix) {
		dirPath = filepath.Join(root, prefix)
	}
	if err := validatePfPath(root, dirPath); err != nil {
		return "", err
	}
	info, err := os.Stat(dirPath)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", os.ErrInvalid
	}
	realDirPath, err := filepath.EvalSymlinks(dirPath)
	if err != nil {
		return "", err
	}
	if err := validatePfPath(root, realDirPath); err != nil {
		return "", err
	}
	return realDirPath, nil
}

// validatePfFileName 项目文件操作只允许处理当前目录的直接子项。
func validatePfFileName(fileName string) error {
	fileName = stringutil.URLDecode(fileName)
	if fileName == "" || fileName == "." || fileName == ".." || strings.ContainsAny(fileName, `/\\`) {
		return os.ErrInvalid
	}
	return nil
}

// resolvePfTarget 解析当前项目目录下的文件或目录。
func resolvePfTarget(projectRoot, prefix, fileName string) (string, error) {
	if err := validatePfFileName(fileName); err != nil {
		return "", err
	}
	dirPath, err := resolvePfDir(projectRoot, prefix)
	if err != nil {
		return "", err
	}
	targetPath, err := safePfJoin(dirPath, stringutil.URLDecode(fileName))
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(targetPath); err == nil {
		realTargetPath, err := filepath.EvalSymlinks(targetPath)
		if err != nil {
			return "", err
		}
		root, err := resolvePfRoot(projectRoot)
		if err != nil {
			return "", err
		}
		if err := validatePfPath(root, realTargetPath); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return targetPath, nil
}

func savePfFile(targetPath string, source io.Reader) (bool, error) {
	overwritten := false
	if info, err := os.Stat(targetPath); err == nil {
		if info.IsDir() {
			return false, os.ErrInvalid
		}
		overwritten = true
	} else if !os.IsNotExist(err) {
		return false, err
	}
	file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return false, err
	}
	defer file.Close()
	if _, err := io.Copy(file, source); err != nil {
		return false, err
	}
	return overwritten, nil
}

func deletePfPath(projectRoot, prefix, fileName string) error {
	fullPath, err := resolvePfTarget(projectRoot, prefix, fileName)
	if err != nil {
		return err
	}
	return fileutil.Delete(fullPath)
}

// ListHandler 项目文件列表 - POST /api/pfmanage/list
func ListHandler(c *gin.Context) {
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
	HandleListRoot(c, entity.JarPackagePath, common.GetString(paramMap, "prefix"), common.GetString(paramMap, "search"))
}

// HandleListRoot 列出指定根目录下的项目文件，供 Jar 项目与独立二进制服务共用。
func HandleListRoot(c *gin.Context, rootDir, prefix, search string) {
	result := resultutil.OkResult()
	dirPath, err := resolvePfDir(rootDir, prefix)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法项目文件目录").WriteJSON(c)
		return
	}
	fileList := common.BuildFileInfoList(dirPath)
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
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	prefix := common.GetString(paramMap, "prefix")
	fileName := common.GetString(paramMap, "fileName")
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	HandleDetailRoot(c, entity.JarPackagePath, prefix, fileName)
}

// HandleDetailRoot 读取指定根目录下的文本文件内容，供 Jar 项目与独立二进制服务共用。
func HandleDetailRoot(c *gin.Context, rootDir, prefix, fileName string) {
	result := resultutil.OkResult()
	fullPath, err := resolvePfTarget(rootDir, prefix, fileName)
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
	prefix := c.Query("prefix")
	fileName := c.Query("fileName")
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
	HandleDownloadRoot(c, entity.JarPackagePath, prefix, fileName)
}

// HandleDownloadRoot 下载指定根目录下的单个文件，供 Jar 项目与独立二进制服务共用。
func HandleDownloadRoot(c *gin.Context, rootDir, prefix, fileName string) {
	fullPath, err := resolvePfTarget(rootDir, prefix, fileName)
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

// UploadHandler 上传文件到项目文件目录 - POST /api/pfmanage/upload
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
	HandleUploadRoot(c, entity.JarPackagePath, c.PostForm("prefix"), nil)
}

// HandleUploadRoot 上传文件到指定根目录下的子目录，供 Jar 项目与独立二进制服务共用。
func HandleUploadRoot(c *gin.Context, rootDir, prefix string, postSave func(targetPath string) error) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取上传文件失败").WriteJSON(c)
		return
	}
	if err := validatePfFileName(file.Filename); err != nil {
		resultutil.ErrorResultWithMsg("非法文件名").WriteJSON(c)
		return
	}
	dirPath, err := resolvePfDir(rootDir, prefix)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法项目文件目录").WriteJSON(c)
		return
	}
	targetPath, err := safePfJoin(dirPath, file.Filename)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	source, err := file.Open()
	if err != nil {
		resultutil.ErrorResultWithMsg("读取上传文件失败").WriteJSON(c)
		return
	}
	defer source.Close()
	overwritten, err := savePfFile(targetPath, source)
	if err != nil {
		logutil.Error("PfmanageUploadHandler error: %v", err)
		resultutil.ErrorResultWithMsg("上传文件失败").WriteJSON(c)
		return
	}
	if postSave != nil {
		if err := postSave(targetPath); err != nil {
			logutil.Error("PfmanageUploadHandler postSave error: %v", err)
			resultutil.ErrorResultWithMsg("设置文件权限失败").WriteJSON(c)
			return
		}
	}
	resultutil.OkResult().Add("overwritten", overwritten).WriteJSON(c)
}

// DeleteHandler 删除项目文件或目录 - POST /api/pfmanage/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	prefix := common.GetString(paramMap, "prefix")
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
	HandleDeleteRoot(c, entity.JarPackagePath, prefix, fileName)
}

// HandleDeleteRoot 删除指定根目录下的文件或目录，供 Jar 项目与独立二进制服务共用。
func HandleDeleteRoot(c *gin.Context, rootDir, prefix, fileName string) {
	if err := deletePfPath(rootDir, prefix, fileName); err != nil {
		logutil.Error("PfmanageDeleteHandler error: %v", err)
		resultutil.ErrorResultWithMsg("删除文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
