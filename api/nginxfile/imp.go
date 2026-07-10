package nginxfile

import (
	"jarmanage-go/api/common"
	"jarmanage-go/db/config"
	"jarmanage-go/util/enviromentutil"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/stringutil"
	"jarmanage-go/util/ziputil"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// getNginxRootPath 获取Nginx安装根目录，对应Java的 NGINX_HOME 配置项
func getNginxRootPath() string {
	cfg, _ := config.SelectOne("NGINX_HOME")
	return cfg.ConfigValue
}

// getNginxCurrentPath 解析请求中的Nginx路径参数，对应Java的 prefix 参数
// Java: basePath = NGINX_HOME/html/, filePath = basePath + prefix + fileName
func getNginxCurrentPath(paramMap map[string]any) string {
	root := getNginxRootPath()
	prefix := stringutil.URLDecode(common.GetString(paramMap, "prefix"))
	// Nginx文件默认在 html/ 目录下
	basePath := filepath.Join(root, "html")
	if prefix == "" {
		return basePath
	}
	return filepath.Join(basePath, prefix)
}

// validateNginxPath 校验Nginx文件路径是否在允许的目录范围内，防止路径遍历攻击
func validateNginxPath(basePath, targetPath string) error {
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

// safeNginxJoin 安全拼接Nginx文件路径
func safeNginxJoin(basePath, fileName string) (string, error) {
	fullPath := filepath.Join(basePath, fileName)
	if err := validateNginxPath(basePath, fullPath); err != nil {
		return "", err
	}
	return fullPath, nil
}

// ListHandler Nginx文件列表 - POST /api/nginx/file/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileList := common.BuildFileInfoList(currentPath)
	result.Add("obj", fileList)
	result.WriteJSON(c)
}

// DetailHandler 读取Nginx文件内容 - POST /api/nginx/file/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if !common.IsFile(fullPath) {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	content, err := fileutil.ReadFileContentManage(fullPath)
	if err != nil {
		logutil.Error("NginxFileDetailHandler error: %v", err)
		resultutil.ErrorResultWithMsg("读取文件失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// UpdateHandler 修改Nginx文件 - POST /api/nginx/file/update
// 对应Java NginxFileUpdateServlet: 接受 prefix, fileName, fileContent
func UpdateHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	fileContent := common.GetString(paramMap, "fileContent")
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := fileutil.WriteFileManage(fullPath, fileContent); err != nil {
		logutil.Error("NginxFileUpdateHandler error: %v", err)
		resultutil.ErrorResultWithMsg("修改文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除Nginx文件/目录 - POST /api/nginx/file/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := fileutil.Delete(fullPath); err != nil {
		logutil.Error("NginxFileDeleteHandler error: %v", err)
		resultutil.ErrorResultWithMsg("删除失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DownloadHandler 下载Nginx文件 - GET /api/nginx/file/download
// 对应Java NginxFileDownLoadSerlvet: GET参数 prefix, fileName
func DownloadHandler(c *gin.Context) {
	downloadPrefix := stringutil.URLDecode(c.Query("prefix"))
	fileName := stringutil.URLDecode(c.Query("fileName"))
	root := getNginxRootPath()
	basePath := filepath.Join(root, "html")
	if downloadPrefix == "" {
		downloadPrefix = basePath
	} else {
		downloadPrefix = filepath.Join(basePath, downloadPrefix)
	}
	if fileName == "" {
		c.String(400, "参数 fileName 不能为空")
		return
	}
	fullPath, err := safeNginxJoin(downloadPrefix, fileName)
	if err != nil {
		c.String(403, "非法文件路径")
		return
	}
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		c.String(404, "文件不存在")
		return
	}
	c.FileAttachment(fullPath, fileName)
}

// UploadHandler 上传文件到Nginx目录 - POST /api/nginx/file/upload
// 对应Java NginxFileUploadServlet: multipart, prefix, autounzip参数
func UploadHandler(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取上传文件失败").WriteJSON(c)
		return
	}
	uploadPrefix := stringutil.URLDecode(c.PostForm("prefix"))
	autounzip := c.PostForm("autounzip") // 对应Java的autounzip参数，不为空则自动解压
	root := getNginxRootPath()
	basePath := filepath.Join(root, "html")
	if uploadPrefix == "" {
		uploadPrefix = basePath
	} else {
		uploadPrefix = filepath.Join(basePath, uploadPrefix)
	}
	if err := os.MkdirAll(uploadPrefix, os.ModePerm); err != nil {
		resultutil.ErrorResultWithMsg("创建目录失败").WriteJSON(c)
		return
	}
	targetPath, err := safeNginxJoin(uploadPrefix, file.Filename)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := c.SaveUploadedFile(file, targetPath); err != nil {
		logutil.Error("NginxFileUploadHandler error: %v", err)
		resultutil.ErrorResultWithMsg("上传文件失败").WriteJSON(c)
		return
	}
	// 如果传递了autounzip参数，自动解压ZIP文件
	if autounzip != "" {
		if err := ziputil.Unzip(targetPath, uploadPrefix); err != nil {
			logutil.Error("NginxFileUploadHandler autounzip error: %v", err)
			resultutil.ErrorResultWithMsg("自动解压失败").WriteJSON(c)
			return
		}
		// 解压后删除原始ZIP文件，与Java行为一致
		os.Remove(targetPath)
	}
	resultutil.OkResult().WriteJSON(c)
}

// ZipHandler 压缩Nginx文件 - POST /api/nginx/file/zip
func ZipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	zipGuid := common.GetString(paramMap, "zipGuid") // 对应Java的 zipGuid 参数，从前端获取
	if zipGuid == "" {
		zipGuid = uuid.New().String()
	}
	tag := time.Now().Format("[2006_01_02][150405]") // 对应Java SimpleDateFormat("[yyyy_MM_dd][HHmmss]")
	destZipPath := filepath.Join(currentPath, fileName+"_backup_"+tag+".zip")
	ziputil.AsyncZip(fullPath, destZipPath, zipGuid)
	result := resultutil.OkResult()
	result.Add("obj", zipGuid)
	result.WriteJSON(c)
}

// UnzipHandler 解压ZIP文件到Nginx目录 - POST /api/nginx/file/unzip
func UnzipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	guid := uuid.New().String()
	ziputil.AsyncUnzip(fullPath, currentPath, guid)
	result := resultutil.OkResult()
	result.Add("obj", guid)
	result.WriteJSON(c)
}

// ProgressHandler 查询压缩/解压进度 - POST /api/nginx/file/progress
// 对应Java NginxGetProgressSerlvet: 接受 POST JSON body 中的 pguid/guid
func ProgressHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	guid := common.GetString(paramMap, "pguid")
	percent := ziputil.GetProgress(guid)
	result := resultutil.OkResult()
	result.Add("obj", percent)
	result.WriteJSON(c)
}
