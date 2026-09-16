package systemfile

import (
	"crypto/md5"
	"encoding/hex"
	"strconv"

	"jarmaster-go/api/common"
	"jarmaster-go/util/configutil"
	convertutil "jarmaster-go/util/converutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"jarmaster-go/util/ziputil"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// getFileRootPath 获取文件系统根路径，对应Java的 EnviromentUtil.getFileRootHomePath()
func getFileRootPath() string {
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows {
		return ""
	}
	return "/"
}

// getWindowsDrives 返回Windows盘符列表，对应Java中 SystemFileListServlet 的特殊处理
func getWindowsDrives() []map[string]any {
	drives := make([]map[string]any, 0)
	for c := 'A'; c <= 'Z'; c++ {
		drive := string(c) + ":\\"
		if _, err := os.Stat(drive); err == nil {
			hash := md5.Sum([]byte(drive))
			fileID := hex.EncodeToString(hash[:])
			drives = append(drives, map[string]any{
				"fileName":       drive,
				"fileID":         fileID,
				"checkDir":       true,
				"isHidden":       false,
				"createDate":     "",
				"lastModifyDate": "",
				"fileSize":       0,
			})
		}
	}
	return drives
}

// normalizeWindowsDrivePrefix 兼容前端从根目录进入盘符时产生的 /C:\... 路径。
// UNC 和普通 Unix 路径不在这里改写。
func normalizeWindowsDrivePrefix(prefix string) string {
	candidate := strings.TrimLeft(prefix, `/\`)
	if len(candidate) >= 2 && candidate[1] == ':' && ((candidate[0] >= 'A' && candidate[0] <= 'Z') || (candidate[0] >= 'a' && candidate[0] <= 'z')) {
		return candidate
	}
	return prefix
}

func normalizePrefix(prefix string) string {
	root := getFileRootPath()
	prefix = stringutil.URLDecode(prefix)
	if prefix == "" {
		return root
	}
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows {
		prefix = normalizeWindowsDrivePrefix(prefix)
	} else if !strings.HasPrefix(prefix, root) {
		prefix = root + prefix
	}
	return filepath.Clean(prefix)
}

func isWindowsPathWithin(basePath, targetPath string) bool {
	basePath = strings.TrimRight(strings.ToLower(basePath), `/\`) + `\`
	targetPath = strings.TrimRight(strings.ToLower(targetPath), `/\`) + `\`
	return strings.HasPrefix(targetPath, basePath)
}

// getCurrentPath 解析请求中的路径参数，对应Java的 prefix 参数
// Java使用 basePath + prefix，Go端统一在内部拼接 basePath
func getCurrentPath(paramMap map[string]any) string {
	return normalizePrefix(common.GetString(paramMap, "prefix"))
}

// validatePath 校验完整路径是否在允许的目录范围内，防止路径遍历攻击
func validatePath(basePath, targetPath string) error {
	absBase, err := filepath.Abs(basePath)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	// Windows 盘符根路径适配（如 C:\ 不能作为子路径前缀）
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows {
		if !isWindowsPathWithin(absBase, absTarget) {
			return os.ErrPermission
		}
	} else {
		if !strings.HasPrefix(absTarget, absBase) || (absTarget != absBase && absTarget[len(absBase)] != '/') {
			return os.ErrPermission
		}
	}
	return nil
}

// safeJoinPath 安全地拼接路径并校验防止遍历
func safeJoinPath(basePath, fileName string) (string, error) {
	fullPath := filepath.Join(basePath, fileName)
	if err := validatePath(basePath, fullPath); err != nil {
		return "", err
	}
	return fullPath, nil
}

// ========== Handlers ==========

// ListHandler 系统文件列表 - POST /api/system/file/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)

	// Windows 根目录特殊处理
	if enviromentutil.GetDepolyPlatform() == enviromentutil.Windows && (currentPath == "" || currentPath == "\\") {
		result.Add("obj", getWindowsDrives())
		result.WriteJSON(c)
		return
	}

	fileList := common.BuildFileInfoList(currentPath)
	result.Add("obj", fileList)
	result.WriteJSON(c)
}

// DetailHandler 读取文件内容 - POST /api/system/file/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if !common.IsFile(fullPath) {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	// 对应Java SystemFileDetailServlet: watchFileMaxSize 文件大小检查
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
		logutil.Error("SystemFileDetailHandler error: %v", err)
		resultutil.ErrorResultWithMsg("读取文件失败").WriteJSON(c)
		return
	}
	result.Add("obj", content)
	result.WriteJSON(c)
}

// UpdateHandler 修改文件内容 - POST /api/system/file/update
// 对应Java SystemFileUpdateServlet: 接受 prefix, fileName, fileContent
func UpdateHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	fileContent := common.GetString(paramMap, "fileContent")
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := fileutil.WriteFileManage(fullPath, fileContent); err != nil {
		logutil.Error("SystemFileUpdateHandler error: %v", err)
		resultutil.ErrorResultWithMsg("修改文件失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除文件/目录 - POST /api/system/file/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := fileutil.Delete(fullPath); err != nil {
		logutil.Error("SystemFileDeleteHandler error: %v", err)
		resultutil.ErrorResultWithMsg("删除失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DownloadHandler 下载文件 - GET /api/system/file/download
// 对应Java SystemFileDownLoadSerlvet: GET参数 prefix, fileName
func DownloadHandler(c *gin.Context) {
	downloadPrefix := normalizePrefix(c.Query("prefix"))
	fileName := stringutil.URLDecode(c.Query("fileName"))
	if fileName == "" {
		c.String(400, "参数 fileName 不能为空")
		return
	}
	fullPath, err := safeJoinPath(downloadPrefix, fileName)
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

// UploadHandler 上传文件到系统目录 - POST /api/system/file/upload
// 对应Java SystemFileUploadServlet: multipart, prefix, autounzip参数
func UploadHandler(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取上传文件失败").WriteJSON(c)
		return
	}
	uploadPrefix := normalizePrefix(c.PostForm("prefix"))
	autounzip := c.PostForm("autounzip") // 对应Java的autounzip参数，不为空则自动解压
	if err := os.MkdirAll(uploadPrefix, os.ModePerm); err != nil {
		resultutil.ErrorResultWithMsg("创建目录失败").WriteJSON(c)
		return
	}
	targetPath, err := safeJoinPath(uploadPrefix, file.Filename)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if err := c.SaveUploadedFile(file, targetPath); err != nil {
		logutil.Error("SystemFileUploadHandler error: %v", err)
		resultutil.ErrorResultWithMsg("上传文件失败").WriteJSON(c)
		return
	}
	// 如果传递了autounzip参数，自动解压ZIP文件
	if autounzip != "" {
		if err := ziputil.Unzip(targetPath, uploadPrefix); err != nil {
			logutil.Error("SystemFileUploadHandler autounzip error: %v", err)
			resultutil.ErrorResultWithMsg("自动解压失败").WriteJSON(c)
			return
		}
		// 解压后删除原始ZIP文件，与Java行为一致
		os.Remove(targetPath)
	}
	resultutil.OkResult().WriteJSON(c)
}

// AddHandler 新建文件/目录 - POST /api/system/file/add
// 对应Java SystemFileAddServlet: 接受 prefix, fileName, type(file/dir)
func AddHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	fileType := common.GetString(paramMap, "type")
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if fileType == "dir" {
		if err := os.MkdirAll(fullPath, os.ModePerm); err != nil {
			logutil.Error("SystemFileAddHandler mkdir error: %v", err)
			resultutil.ErrorResultWithMsg("创建目录失败").WriteJSON(c)
			return
		}
	} else {
		if err := fileutil.WriteFileManage(fullPath, ""); err != nil {
			logutil.Error("SystemFileAddHandler create file error: %v", err)
			resultutil.ErrorResultWithMsg("创建文件失败").WriteJSON(c)
			return
		}
	}
	resultutil.OkResult().WriteJSON(c)
}

// RenameHandler 重命名文件/目录 - POST /api/system/file/rename
// 对应Java SystemFileRenameServlet: 接受 prefix, oldName, newName
func RenameHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	oldName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	newName := stringutil.URLDecode(common.GetString(paramMap, "newfileName"))
	if oldName == "" || newName == "" {
		resultutil.ErrorResultWithMsg("参数不完整").WriteJSON(c)
		return
	}
	oldPath, err := safeJoinPath(currentPath, oldName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	newPath, err := safeJoinPath(currentPath, newName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		resultutil.ErrorResultWithMsg("原文件不存在").WriteJSON(c)
		return
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		logutil.Error("SystemFileRenameHandler error: %v", err)
		resultutil.ErrorResultWithMsg("重命名失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ZipHandler 压缩文件/目录 - POST /api/system/file/zip
// 对应Java SystemFileZipServlet: 接受 prefix, fileName
func ZipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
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
	tag := time.Now().Format("[2006_01_02][150405]")
	destZipPath := filepath.Join(currentPath, fileName+"_backup_"+tag+".zip")
	ziputil.AsyncZip(fullPath, destZipPath, zipGuid)
	result := resultutil.OkResult()
	result.Add("obj", zipGuid)
	result.WriteJSON(c)
}

// UnzipHandler 解压ZIP文件 - POST /api/system/file/unzip
// 对应Java SystemFileUnZipServlet: 接受 prefix, fileName
func UnzipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getCurrentPath(paramMap)
	fileName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	if fileName == "" {
		resultutil.ErrorResultWithMsg("参数 fileName 不能为空").WriteJSON(c)
		return
	}
	fullPath, err := safeJoinPath(currentPath, fileName)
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
