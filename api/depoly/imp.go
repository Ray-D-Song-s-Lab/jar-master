package depoly

import (
	"crypto/md5"
	"fmt"
	"jarmaster-go/api/common"
	"jarmaster-go/appservice"
	"jarmaster-go/component/jreinstall"
	dbdepolyversion "jarmaster-go/db/depolyuploadversion"
	dbproject "jarmaster-go/db/project"
	"jarmaster-go/depoly"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// UploadHandler 分片上传 JAR/WAR - POST /api/depoly/upload
func UploadHandler(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取文件失败").WriteJSON(c)
		return
	}
	projectID := c.PostForm("projectID")
	chunkCount, _ := strconv.Atoi(c.PostForm("chunkCount"))
	chunkIndex, _ := strconv.Atoi(c.PostForm("chunkIndex"))

	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 存到 run/tempfiles/chunk/ 目录
	chunkDir := ""
	if stringutil.IsEmpty(entity.DepolyType) {
		chunkDir = filepath.Join(entity.JarPackagePath, "chunk")
	} else {
		chunkDir = filepath.Join(entity.JarPackagePath, "webapps", "chunk")
	}
	fileutil.InitFolderPath(chunkDir)

	chunkKey := fmt.Sprintf("%d_%d", chunkCount, chunkIndex)
	hash := md5.Sum([]byte(chunkKey))
	chunkName := fmt.Sprintf("%x", hash)
	chunkPath := filepath.Join(chunkDir, chunkName)

	if err := c.SaveUploadedFile(file, chunkPath); err != nil {
		logutil.Error("UploadHandler save chunk error: %v", err)
		resultutil.ErrorResultWithMsg("保存分片失败").WriteJSON(c)
		return
	}

	// 最后一片到达时合并
	if chunkIndex == chunkCount-1 {
		var chunkFiles []string
		for i := 0; i < chunkCount; i++ {
			key := fmt.Sprintf("%d_%d", chunkCount, i)
			h := md5.Sum([]byte(key))
			chunkFiles = append(chunkFiles, filepath.Join(chunkDir, fmt.Sprintf("%x", h)))
		}

		// 确定目标路径和备份路径
		var targetPath, backupPath, versionPath, versionName string
		if stringutil.IsEmpty(entity.DepolyType) {
			targetPath = filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
			backupPath = filepath.Join(entity.JarPackagePath, "backup-"+commonutil.GetDateTagToSecond2()+".jar")
			versionName = "upload-" + commonutil.GetDateTagToSecond2()
			versionPath = filepath.Join(entity.JarPackagePath, "depolyversion", versionName+".jar")
			fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "depolyversion"))
		} else {
			targetPath = filepath.Join(entity.JarPackagePath, "webapps", entity.ServiceName+".war")
			backupPath = filepath.Join(entity.JarPackagePath, "webapps", "backup-"+commonutil.GetDateTagToSecond2()+".war")
			versionName = "upload-" + commonutil.GetDateTagToSecond2()
			versionPath = filepath.Join(entity.JarPackagePath, "webapps", "depolyversion", versionName+".war")
			fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "webapps", "depolyversion"))
		}

		// 备份旧文件
		if _, err := os.Stat(targetPath); err == nil {
			fileutil.CopyFile(targetPath, backupPath)
			os.Remove(targetPath)
		}

		// 合并分片
		if err := fileutil.MergeFiles(chunkFiles, targetPath); err != nil {
			logutil.Error("UploadHandler merge error: %v", err)
			resultutil.ErrorResultWithMsg("合并文件失败").WriteJSON(c)
			return
		}

		//删除分片
		fileutil.Delete(chunkDir)

		// 记录版本
		version := dbdepolyversion.DepolyUploadVersion{
			VersionID:   commonutil.GetNewGuid(),
			ProjectID:   entity.ProjectID,
			VersionName: versionName,
			VersionPath: versionPath,
			ForceKeep:   "0",
		}
		dbdepolyversion.Insert(version)
		fileutil.CopyFile(targetPath, versionPath)

		// 清理旧备份
		cleanOldBackups(entity)

		// 清理旧部署版本记录和文件（与 Java UploadServlet 版本清理一致）
		versionDOList, _ := dbdepolyversion.SelectRollList(projectID)
		uploadCount := 5
		if cfg := configutil.GetConfigValue("uploadcount"); cfg != "" {
			if n, err := strconv.Atoi(cfg); err == nil && n > 0 {
				uploadCount = n
			}
		}
		for i, v := range versionDOList {
			if i > uploadCount-1 {
				os.Remove(v.VersionPath)
				dbdepolyversion.Delete(v.VersionID)
			}
		}
	}

	resultutil.OkResult().WriteJSON(c)
}

// InstallHandler 安装服务 - POST /api/depoly/install
func InstallHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	if _, err := jreinstall.ResolveJava(entity.JavaRuntime, entity.JavaHome); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(entity.DepolyType) {
		if _, err := appservice.InstallProject(projectID); err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		resultutil.OkResult().WriteJSON(c)
		return
	}
	// WAR项目需要复制 waragent
	if !stringutil.IsEmpty(entity.DepolyType) {
		fileutil.CopyFile(filepath.Join("run/resources", "waragent", "waragent.jar"),
			filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar"))
		// 复制 lib 目录
		srcLibDir := filepath.Join("run/resources", "waragent", "lib")
		dstLibDir := filepath.Join(entity.JarPackagePath, "lib")
		fileutil.InitFolderPath(dstLibDir)
		entries, _ := os.ReadDir(srcLibDir)
		for _, entry := range entries {
			src := filepath.Join(srcLibDir, entry.Name())
			dst := filepath.Join(dstLibDir, entry.Name())
			if entry.IsDir() {
				fileutil.InitFolderPath(dst)
			} else {
				fileutil.CopyFile(src, dst)
			}
		}
	}
	depoly.NewDepolyService().Install(entity)
	resultutil.OkResult().WriteJSON(c)
}

// StartHandler 启动服务 - POST /api/depoly/start
func StartHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	// The headless use case is intentionally Jar-only. Keep the established WAR
	// route behavior intact while Jar projects go through the shared use case.
	if !stringutil.IsEmpty(entity.DepolyType) {
		depoly.NewDepolyService().Start(entity)
		for i := 0; i < 30; i++ {
			if depoly.NewDepolyService().GetStatus(entity.ServiceName) == depoly.Running {
				break
			}
			time.Sleep(time.Second)
		}
		entity.LastDepolyDate = commonutil.GetDateFormatToSecond()
		dbproject.Update(*entity)
		resultutil.OkResult().WriteJSON(c)
		return
	}
	if _, err := appservice.StartProject(projectID, nil); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// StopHandler 停止服务 - POST /api/depoly/stop
func StopHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	depoly.NewDepolyService().Stop(entity)
	// 轮询等待服务停止（最多10秒），对应Java的循环等待
	for i := 0; i < 10; i++ {
		serviceStatus := depoly.NewDepolyService().GetStatus(entity.ServiceName)
		if serviceStatus == depoly.Stopped {
			break
		}
		time.Sleep(1 * time.Second)
	}
	resultutil.OkResult().WriteJSON(c)
}

// UninstallHandler 卸载服务 - POST /api/depoly/uninstall
func UninstallHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}
	depoly.NewDepolyService().UnInstall(entity)
	resultutil.OkResult().WriteJSON(c)
}

// ReplaceStartHandler 替换并启动 - POST /api/depoly/replaceStart
// 与 Java ReplaceStartServlet 完全对齐
func ReplaceStartHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	var previewUploadPath, previewUploadFileName string
	var filePath, backUpFilePath, versionName, versionFilePath string

	if stringutil.IsEmpty(entity.DepolyType) {
		// jar
		previewUploadPath = filepath.Join(entity.JarPackagePath, "preupload")
		previewUploadFileName = entity.ServiceName + "_replace.jar"
		filePath = filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
		backUpFilePath = filepath.Join(entity.JarPackagePath, "backup-"+commonutil.GetDateTagToSecond2()+".jar")
		versionName = "upload-" + commonutil.GetDateTagToSecond2()
		versionFilePath = filepath.Join(entity.JarPackagePath, "depolyversion", versionName+".jar")
		fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "depolyversion"))
	} else {
		// war
		previewUploadPath = filepath.Join(entity.JarPackagePath, "webapps", "preupload")
		previewUploadFileName = entity.ServiceName + "_replace.war"
		filePath = filepath.Join(entity.JarPackagePath, "webapps", entity.ServiceName+".war")
		backUpFilePath = filepath.Join(entity.JarPackagePath, "webapps", "backup-"+commonutil.GetDateTagToSecond2()+".war")
		versionName = "upload-" + commonutil.GetDateTagToSecond2()
		versionFilePath = filepath.Join(entity.JarPackagePath, "webapps", "depolyversion", versionName+".war")
		fileutil.InitFolderPath(filepath.Join(entity.JarPackagePath, "webapps", "depolyversion"))
	}

	fileutil.InitFolderPath(previewUploadPath)
	replaceFilePath := filepath.Join(previewUploadPath, previewUploadFileName)

	// 备份当前文件
	if _, err := os.Stat(filePath); err == nil {
		fileutil.CopyFile(filePath, backUpFilePath)
		os.Remove(filePath)
	}

	// 用预上传文件替换
	fileutil.CopyFile(replaceFilePath, filePath)

	// 记录版本（与 Java 一致：ForceKeep="0", VersionRemark=""）
	version := dbdepolyversion.DepolyUploadVersion{
		VersionID:   commonutil.GetNewGuid(),
		ProjectID:   entity.ProjectID,
		VersionName: versionName,
		VersionPath: versionFilePath,
		ForceKeep:   "0",
	}
	dbdepolyversion.Insert(version)
	fileutil.CopyFile(filePath, versionFilePath)

	// 清理旧备份（与 Java 内联逻辑一致：在部署目录中筛选 backup-* 并删除超出数量的）
	cleanOldBackups(entity)

	// 清理旧部署版本记录和文件（与 Java 版本清理一致）
	versionDOList, _ := dbdepolyversion.SelectRollList(projectID)
	uploadCount := 5
	if cfg := configutil.GetConfigValue("uploadcount"); cfg != "" {
		if n, err := strconv.Atoi(cfg); err == nil && n > 0 {
			uploadCount = n
		}
	}
	for i, v := range versionDOList {
		if i > uploadCount-1 {
			os.Remove(v.VersionPath)
			dbdepolyversion.Delete(v.VersionID)
		}
	}

	// 更新最后部署时间
	entity.LastDepolyDate = commonutil.GetDateFormatToSecond()
	dbproject.Update(*entity)

	// 启动服务
	depoly.NewDepolyService().Start(entity)

	// 删除预上传文件（与 Java FileUtil.delete(replaceFilePath) 一致）
	os.Remove(replaceFilePath)

	resultutil.OkResult().WriteJSON(c)
}

// GetProjectInfoHandler 获取项目部署信息 - POST /api/depoly/getProjectInfo
// 对应Java GetProjectInfoServlet: result.add("preFilePath", ...); result.add("status", ...)
func GetProjectInfoHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 预上传目录和文件路径
	preuploadDir := filepath.Join(entity.JarPackagePath, "preupload")
	if entity.DepolyType != "" {
		preuploadDir = filepath.Join(entity.JarPackagePath, "webapps", "preupload")
	}
	var preFileName string
	if entity.DepolyType == "" {
		preFileName = entity.ServiceName + "_replace.jar"
	} else {
		preFileName = entity.ServiceName + "_replace.war"
	}
	fileutil.InitFolderPath(preuploadDir)
	preFilePath := filepath.Join(preuploadDir, preFileName)
	if _, err := os.Stat(preFilePath); os.IsNotExist(err) {
		preFilePath = "未上传"
	}
	status := depoly.NewDepolyService().GetStatus(entity.ServiceName)

	result.Add("preFilePath", preFilePath)
	result.Add("status", status)
	result.WriteJSON(c)
}

// GetRunningLogHandler 获取运行日志 - POST /api/depoly/getRunningLog
func GetRunningLogHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	logPath := filepath.Join(entity.JarPackagePath, "deploylog", entity.ServiceName+".out.log")
	logContent, err := fileutil.ReadLastLines(logPath, 500)
	if err != nil {
		logutil.Error("GetRunningLogHandler ReadLastLines error: %v", err)
	}
	result.Add("obj", logContent)
	result.WriteJSON(c)
}

// GetBackUpListHandler 获取备份列表 - POST /api/depoly/getBackUpList
// 对应Java GetBackUpListServlet: result.add("obj", backUpList); result.add("backupcount", count)
func GetBackUpListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 备份目录与 Java 一致：部署目录下筛选 backup-* 文件
	backupDir := getDeployBasePath(entity)
	entries, _ := os.ReadDir(backupDir)

	// 筛选 backup- 前缀文件，与 Java FilenameFilter name.startsWith("backup-") 一致
	var backUpFiles []os.DirEntry
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "backup-") {
			backUpFiles = append(backUpFiles, entry)
		}
	}

	// 按修改时间降序排序（新的在前），与 Java creationTime desc 排序一致
	sort.Slice(backUpFiles, func(i, j int) bool {
		infoI, _ := backUpFiles[i].Info()
		infoJ, _ := backUpFiles[j].Info()
		return infoI.ModTime().After(infoJ.ModTime())
	})

	// 构建备份列表，包含文件名、大小、修改时间
	backups := []string{}
	for _, entry := range backUpFiles {
		info, _ := entry.Info()
		backups = append(backups, info.Name())
	}
	result.Add("obj", backups)
	result.Add("backupcount", configutil.GetConfigValue("backupcount")) // 对应Java的 ConfigUtil.getConfigValue("backupcount")
	result.WriteJSON(c)
}

// RecoverBackUpHandler 恢复备份 - POST /api/depoly/recoverBackUp
// 对应Java RecoverBackUpServlet: 接受 projectID, backUpFileName
func RecoverBackUpHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	backUpFileName := common.GetString(paramMap, "backUpFileName")

	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 备份文件在部署目录下，与 Java 一致
	backupPath := filepath.Join(getDeployBasePath(entity), backUpFileName)

	var targetFile string
	if stringutil.IsEmpty(entity.DepolyType) {
		targetFile = filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
	} else {
		targetFile = filepath.Join(entity.JarPackagePath, "webapps", entity.ServiceName+".war")
	}

	// 删除当前文件，复制备份
	os.Remove(targetFile)
	if err := fileutil.CopyFile(backupPath, targetFile); err != nil {
		logutil.Error("RecoverBackUpHandler error: %v", err)
		resultutil.ErrorResultWithMsg("恢复备份失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// CheckLockHandler 检查文件占用 - POST /api/depoly/checkLock
// 对应Java CheckLockServlet: 仅返回 ok/error result，不添加额外data字段
func CheckLockHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	var checkFile string
	if stringutil.IsEmpty(entity.DepolyType) {
		checkFile = filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
	} else {
		checkFile = filepath.Join(entity.JarPackagePath, "webapps", entity.ServiceName+".war")
	}

	if _, err := os.Stat(checkFile); err == nil {
		if fileutil.CheckFileInUse(checkFile) {
			resultutil.ErrorResult().WriteJSON(c)
			return
		}
	}
	resultutil.OkResult().WriteJSON(c)
}

// UploadPreHandler 预上传分片 - POST /api/depoly/uploadPre
// 与 Java UploadPreServlet 对齐：分片存储在部署目录 prechunk/，合并后存到 preupload/
func UploadPreHandler(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("获取文件失败").WriteJSON(c)
		return
	}
	projectID := c.PostForm("projectID")
	chunkCount, _ := strconv.Atoi(c.PostForm("chunkCount"))
	chunkIndex, _ := strconv.Atoi(c.PostForm("chunkIndex"))

	entity, err := dbproject.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 分片目录和合并文件路径与 Java 一致：部署目录下的 prechunk/ 和 preupload/
	var chunkPath, filePath string
	if stringutil.IsEmpty(entity.DepolyType) {
		// jar
		chunkPath = filepath.Join(entity.JarPackagePath, "prechunk")
		filePath = filepath.Join(entity.JarPackagePath, "preupload", entity.ServiceName+"_replace.jar")
	} else {
		// war
		chunkPath = filepath.Join(entity.JarPackagePath, "webapps", "prechunk")
		filePath = filepath.Join(entity.JarPackagePath, "webapps", "preupload", entity.ServiceName+"_replace.war")
	}

	fileutil.InitFolderPath(chunkPath)

	chunkFilePath := filepath.Join(chunkPath, "chunk-"+strconv.Itoa(chunkIndex))
	if err := c.SaveUploadedFile(file, chunkFilePath); err != nil {
		logutil.Error("UploadPreHandler save error: %v", err)
		resultutil.ErrorResultWithMsg("保存分片失败").WriteJSON(c)
		return
	}

	// 最后一片到达合并
	if chunkIndex == chunkCount-1 {
		// 删除旧的预上传文件
		if _, err := os.Stat(filePath); err == nil {
			os.Remove(filePath)
		}

		// 收集所有分片，按索引排序
		var chunkFiles []os.DirEntry
		entries, _ := os.ReadDir(chunkPath)
		for _, entry := range entries {
			chunkFiles = append(chunkFiles, entry)
		}
		sort.Slice(chunkFiles, func(i, j int) bool {
			idxI, _ := strconv.Atoi(strings.TrimPrefix(chunkFiles[i].Name(), "chunk-"))
			idxJ, _ := strconv.Atoi(strings.TrimPrefix(chunkFiles[j].Name(), "chunk-"))
			return idxI < idxJ
		})

		var chunkFilePaths []string
		for _, f := range chunkFiles {
			chunkFilePaths = append(chunkFilePaths, filepath.Join(chunkPath, f.Name()))
		}

		if err := fileutil.MergeFiles(chunkFilePaths, filePath); err != nil {
			logutil.Error("UploadPreHandler merge error: %v", err)
			resultutil.ErrorResultWithMsg("合并预上传文件失败").WriteJSON(c)
			return
		}

		// 清理分片目录
		os.RemoveAll(chunkPath)
	}

	resultutil.OkResult().WriteJSON(c)
}

// getDeployBasePath 获取部署目录基路径，与 Java 行为一致：
// jar 项目返回 {JarPackagePath}，war 项目返回 {JarPackagePath}/webapps
func getDeployBasePath(entity *dbproject.Project) string {
	if stringutil.IsEmpty(entity.DepolyType) {
		return entity.JarPackagePath
	}
	return filepath.Join(entity.JarPackagePath, "webapps")
}

// cleanOldBackups 清理超过配置数量的旧备份（从部署目录中清理 backup-* 文件，与 Java ReplaceStartServlet 末尾逻辑一致）
func cleanOldBackups(entity *dbproject.Project) {
	backupCount := 5
	if cfg := configutil.GetConfigValue("backupcount"); cfg != "" {
		if n, err := strconv.Atoi(cfg); err == nil && n > 0 {
			backupCount = n
		}
	}
	backupDir := getDeployBasePath(entity)
	entries, _ := os.ReadDir(backupDir)

	// 只筛选 backup- 前缀的文件，与 Java FilenameFilter name.startsWith("backup-") 一致
	var files []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "backup-") {
			files = append(files, e)
		}
	}

	if len(files) > backupCount {
		// 按修改时间降序（新的在前），与 Java sort(creationTime desc) 一致
		sort.Slice(files, func(i, j int) bool {
			infoI, _ := files[i].Info()
			infoJ, _ := files[j].Info()
			return infoI.ModTime().After(infoJ.ModTime())
		})
		// 删除超出数量的旧备份
		for i := backupCount; i < len(files); i++ {
			os.Remove(filepath.Join(backupDir, files[i].Name()))
		}
	}
}

var _ = fmt.Sprintf
