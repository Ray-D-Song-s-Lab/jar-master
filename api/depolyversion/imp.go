package depolyversion

import (
	"jarmaster-go/api/common"
	"jarmaster-go/db/depolyuploadversion"
	dbproject "jarmaster-go/db/project"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// ListHandler 版本列表 - POST /api/depolyversion/list
func ListHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entityList, err := depolyuploadversion.SelectList(projectID)
	if err != nil {
		logutil.Error("DepolyVersionListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询版本列表失败").WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("obj", entityList)
	result.WriteJSON(c)
}

// DetailHandler 版本详情 - POST /api/depolyversion/detail
func DetailHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	versionID := common.GetString(paramMap, "versionID")
	if versionID == "" {
		resultutil.ErrorResultWithMsg("参数 versionID 不能为空").WriteJSON(c)
		return
	}
	entity, err := depolyuploadversion.SelectOne(versionID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("版本不存在").WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// UpdateHandler 更新版本备注 - POST /api/depolyversion/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[depolyuploadversion.DepolyUploadVersion](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	depolyuploadversion.Update(*entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除版本记录+文件 - POST /api/depolyversion/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	versionID := common.GetString(paramMap, "versionID")
	if versionID == "" {
		resultutil.ErrorResultWithMsg("参数 versionID 不能为空").WriteJSON(c)
		return
	}
	entity, err := depolyuploadversion.SelectOne(versionID)
	if err == nil && entity != nil {
		depolyuploadversion.Delete(versionID)
		// 删除磁盘上的版本文件
		if entity.VersionPath != "" {
			fileutil.Delete(entity.VersionPath)
		}
	}
	resultutil.OkResult().WriteJSON(c)
}

// RecoverHandler 从版本恢复文件 - POST /api/depolyversion/recover
func RecoverHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	versionID := common.GetString(paramMap, "versionID")
	if versionID == "" {
		resultutil.ErrorResultWithMsg("参数 versionID 不能为空").WriteJSON(c)
		return
	}

	versionEntity, err := depolyuploadversion.SelectOne(versionID)
	if err != nil || versionEntity == nil {
		resultutil.ErrorResultWithMsg("版本不存在").WriteJSON(c)
		return
	}

	projectEntity, err := dbproject.SelectOne(versionEntity.ProjectID)
	if err != nil || projectEntity == nil {
		resultutil.ErrorResultWithMsg("项目不存在").WriteJSON(c)
		return
	}

	// 确定目标路径
	var targetFile string
	if stringutil.IsEmpty(projectEntity.DepolyType) {
		targetFile = filepath.Join(projectEntity.JarPackagePath, projectEntity.ServiceName+".jar")
	} else {
		targetFile = filepath.Join(projectEntity.JarPackagePath, "webapps", projectEntity.ServiceName+".war")
	}

	// 删除当前文件，从版本路径复制
	os.Remove(targetFile)
	if err := fileutil.CopyFile(versionEntity.VersionPath, targetFile); err != nil {
		logutil.Error("DepolyVersionRecoverHandler error: %v", err)
		resultutil.ErrorResultWithMsg("恢复版本失败").WriteJSON(c)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
