package nginxfile

import (
	"errors"
	"fmt"
	"jarmaster-go/api/common"
	"jarmaster-go/api/nginx"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/nginxsvc"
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

// rootNames select which directory of the instance is browsed. The site
// content is the default; the certificate directory is exposed so TLS material
// can be uploaded without a shell.
const (
	rootWww   = "www"
	rootCerts = "certs"
)

// getNginxRootPath returns the base directory of the requested root. Which
// directories exist depends on the installer, so the layout comes from
// component/nginxsvc rather than being derived from a single home directory.
func getNginxRootPath(root string) string {
	layout := nginx.Layout()
	switch root {
	case rootCerts:
		return layout.CertsDir
	case rootWww, "":
		return layout.WwwDir
	}
	return layout.WwwDir
}

// resolvePrefix joins the browsed subdirectory onto the root, clamping anything
// that would climb out of it back to the root itself.
func resolvePrefix(basePath, prefix string) string {
	if prefix == "" {
		return basePath
	}
	joined := filepath.Join(basePath, prefix)
	if validateNginxPath(basePath, joined) != nil {
		return basePath
	}
	return joined
}

// getNginxCurrentPath 解析请求中的Nginx路径参数，对应Java的 prefix 参数
func getNginxCurrentPath(paramMap map[string]any) string {
	basePath := getNginxRootPath(common.GetString(paramMap, "root"))
	return resolvePrefix(basePath, stringutil.URLDecode(common.GetString(paramMap, "prefix")))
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

func createNginxDirectory(currentPath, fileName string) (string, error) {
	fileName = strings.TrimSpace(fileName)
	if fileName == "" || fileName == "." || fileName == ".." || strings.ContainsAny(fileName, `/\\`) {
		return "", os.ErrInvalid
	}
	fullPath, err := safeNginxJoin(currentPath, fileName)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(fullPath, os.ModePerm); err != nil {
		return "", err
	}
	return fullPath, nil
}

func ensureNginxContentReadable(root, targetPath string) error {
	return ensureNginxContentReadableForLayout(root, nginx.Layout(), targetPath)
}

func ensureNginxContentReadableForLayout(root string, layout nginxsvc.Layout, targetPath string) error {
	if root == rootCerts || layout.Mode != nginxsvc.ModeChroot {
		return nil
	}
	resolvedRoot, err := filepath.EvalSymlinks(layout.WwwDir)
	if err != nil {
		return err
	}
	resolvedTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return err
	}
	if err := validateNginxPath(resolvedRoot, resolvedTarget); err != nil {
		return err
	}
	if err := chrootnginx.MakePublicReadable(targetPath); err != nil {
		return fmt.Errorf("设置 Nginx 资源权限 %s: %w", targetPath, err)
	}
	return nil
}

func writeNginxPermissionError(c *gin.Context, err error) {
	logutil.Error("Nginx content permission repair failed: %v", err)
	resultutil.ErrorResultWithMsg("文件已写入，但设置 Nginx 读取权限失败").WriteJSON(c)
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
	root := common.GetString(paramMap, "root")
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
	if err := ensureNginxContentReadable(root, fullPath); err != nil {
		writeNginxPermissionError(c, err)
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

// RenameHandler 重命名Nginx文件/目录 - POST /api/nginx/file/rename
func RenameHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	currentPath := getNginxCurrentPath(paramMap)
	oldName := stringutil.URLDecode(common.GetString(paramMap, "fileName"))
	newName := strings.TrimSpace(stringutil.URLDecode(common.GetString(paramMap, "newName")))
	if oldName == "" || newName == "" {
		resultutil.ErrorResultWithMsg("文件名不能为空").WriteJSON(c)
		return
	}
	if newName == "." || newName == ".." || strings.ContainsAny(newName, `/\\`) {
		resultutil.ErrorResultWithMsg("非法文件名称").WriteJSON(c)
		return
	}
	oldPath, err := safeNginxJoin(currentPath, oldName)
	if err != nil || oldPath == currentPath {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	newPath, err := safeNginxJoin(currentPath, newName)
	if err != nil {
		resultutil.ErrorResultWithMsg("非法文件路径").WriteJSON(c)
		return
	}
	if _, err := os.Lstat(oldPath); err != nil {
		resultutil.ErrorResultWithMsg("文件不存在").WriteJSON(c)
		return
	}
	if oldPath == newPath {
		resultutil.OkResult().WriteJSON(c)
		return
	}
	if _, err := os.Lstat(newPath); err == nil {
		resultutil.ErrorResultWithMsg("目标名称已存在").WriteJSON(c)
		return
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		logutil.Error("NginxFileRenameHandler error: %v", err)
		resultutil.ErrorResultWithMsg("重命名失败").WriteJSON(c)
		return
	}
	if err := ensureNginxContentReadable(common.GetString(paramMap, "root"), newPath); err != nil {
		writeNginxPermissionError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// DownloadHandler 下载Nginx文件 - GET /api/nginx/file/download
// 对应Java NginxFileDownLoadSerlvet: GET参数 prefix, fileName
func DownloadHandler(c *gin.Context) {
	downloadPrefix := stringutil.URLDecode(c.Query("prefix"))
	fileName := stringutil.URLDecode(c.Query("fileName"))
	downloadPrefix = resolvePrefix(getNginxRootPath(c.Query("root")), downloadPrefix)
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
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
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
	root := c.PostForm("root")
	uploadPrefix := stringutil.URLDecode(c.PostForm("prefix"))
	autounzip := c.PostForm("autounzip") // 对应Java的autounzip参数，不为空则自动解压
	uploadPrefix = resolvePrefix(getNginxRootPath(root), uploadPrefix)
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
	permissionTarget := targetPath
	// 如果传递了autounzip参数，自动解压ZIP文件
	if autounzip != "" {
		if err := ziputil.Unzip(targetPath, uploadPrefix); err != nil {
			logutil.Error("NginxFileUploadHandler autounzip error: %v", err)
			resultutil.ErrorResultWithMsg("自动解压失败").WriteJSON(c)
			return
		}
		// 解压后删除原始ZIP文件，与Java行为一致
		os.Remove(targetPath)
		permissionTarget = uploadPrefix
	}
	if err := ensureNginxContentReadable(root, permissionTarget); err != nil {
		writeNginxPermissionError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// AddHandler 新建 Nginx 文件目录 - POST /api/nginx/file/add
func AddHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	if common.GetString(paramMap, "type") != "dir" {
		resultutil.ErrorResultWithMsg("仅支持创建文件夹").WriteJSON(c)
		return
	}
	createdPath, err := createNginxDirectory(getNginxCurrentPath(paramMap), stringutil.URLDecode(common.GetString(paramMap, "fileName")))
	if err != nil {
		if errors.Is(err, os.ErrInvalid) {
			resultutil.ErrorResultWithMsg("非法文件夹名称").WriteJSON(c)
		} else {
			logutil.Error("NginxFileAddHandler mkdir error: %v", err)
			resultutil.ErrorResultWithMsg("创建文件夹失败").WriteJSON(c)
		}
		return
	}
	if err := ensureNginxContentReadable(common.GetString(paramMap, "root"), createdPath); err != nil {
		writeNginxPermissionError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ZipHandler 压缩Nginx文件 - POST /api/nginx/file/zip
func ZipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	root := common.GetString(paramMap, "root")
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
	ziputil.AsyncZipWithFinalizer(fullPath, destZipPath, zipGuid, func() error {
		return ensureNginxContentReadable(root, destZipPath)
	})
	result := resultutil.OkResult()
	result.Add("obj", zipGuid)
	result.WriteJSON(c)
}

// UnzipHandler 解压ZIP文件到Nginx目录 - POST /api/nginx/file/unzip
func UnzipHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	root := common.GetString(paramMap, "root")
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
	ziputil.AsyncUnzipWithFinalizer(fullPath, currentPath, guid, func() error {
		return ensureNginxContentReadable(root, currentPath)
	})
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
