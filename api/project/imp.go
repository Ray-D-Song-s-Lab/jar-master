package project

import (
	"jarmaster-go/api/common"
	"jarmaster-go/db/command"
	dbproject "jarmaster-go/db/project"
	"jarmaster-go/db/servicemetric"
	"jarmaster-go/depoly"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/procutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// projectModel 项目展示模型，包含数据库字段 + 计算字段
type projectModel struct {
	ProjectID         string                  `json:"projectID"`
	ProjectName       string                  `json:"projectName"`
	ServiceName       string                  `json:"serviceName"`
	JarPackagePath    string                  `json:"jarPackagePath"`
	DepolyPort        string                  `json:"depolyPort"`
	DepolyBeforeParam string                  `json:"depolyBeforeParam"`
	DepolyAfterParam  string                  `json:"depolyAfterParam"`
	CreateDate        string                  `json:"createDate"`
	LastDepolyDate    string                  `json:"lastDepolyDate"`
	DependService     string                  `json:"dependService"`
	DepolyRemark      string                  `json:"depolyRemark"`
	DepolyType        string                  `json:"depolyType"`
	SortNum           string                  `json:"sortNum"`
	GroupGuid         string                  `json:"groupGuid"`
	JavaHome          string                  `json:"javaHome"`
	JavaRuntime       string                  `json:"javaRuntime"`
	NeedWatch         string                  `json:"needWatch"`
	ProjectStatus     string                  `json:"projectStatus"`
	ConfigFileCount   int                     `json:"configFileCount"`
	CommandCount      int                     `json:"commandCount"`
	GroupName         string                  `json:"groupName"`
	CPUPercent        float64                 `json:"cpuPercent"`
	MemoryBytes       uint64                  `json:"memoryBytes"`
	MetricPreview     []servicemetric.Preview `json:"metricPreview,omitempty"`
}

// toProjectModel 将DB实体转换为展示模型
func toProjectModel(entity dbproject.Project, getSnap func() *procutil.Snapshot) projectModel {
	model := projectModel{
		ProjectID:         entity.ProjectID,
		ProjectName:       entity.ProjectName,
		ServiceName:       entity.ServiceName,
		JarPackagePath:    entity.JarPackagePath,
		DepolyPort:        entity.DepolyPort,
		DepolyBeforeParam: entity.DepolyBeforeParam,
		DepolyAfterParam:  entity.DepolyAfterParam,
		CreateDate:        entity.CreateDate,
		LastDepolyDate:    entity.LastDepolyDate,
		DependService:     entity.DependService,
		DepolyRemark:      entity.DepolyRemark,
		DepolyType:        entity.DepolyType,
		SortNum:           entity.SortNum,
		GroupGuid:         entity.GroupGuid,
		JavaHome:          entity.JavaHome,
		JavaRuntime:       entity.JavaRuntime,
		NeedWatch:         entity.NeedWatch,
	}
	// 检查 jar 文件是否存在 → 获取部署状态
	depolySvc := depoly.NewDepolyService()
	filePath := filepath.Join(entity.JarPackagePath, entity.ServiceName+".jar")
	if _, err := os.Stat(filePath); err == nil {
		model.ProjectStatus = depolySvc.GetStatus(model.ServiceName)
	} else {
		model.ProjectStatus = depoly.UnUpload
	}
	model.CPUPercent, model.MemoryBytes, model.MetricPreview = common.ResolveServiceMetrics(
		servicemetric.ServiceJar,
		model.ProjectID,
		model.ServiceName,
		model.ProjectStatus,
		depolySvc,
		getSnap,
	)
	// 配置文件数量
	configFileList := common.GetConfigFileList(entity.JarPackagePath, entity.DepolyType, entity.ServiceName)
	model.ConfigFileCount = len(configFileList)
	// 命令数量
	model.CommandCount = len(common.GetCommandList(entity.ProjectID))
	// 解析分组名称
	model.GroupName = common.ResolveGroupNames(entity.GroupGuid)
	return model
}

// ListHandler 项目列表 - POST /api/project/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)

	// 构建 WHERE 条件：仅查询 JAR 类型项目
	sql := "1=1 and (DepolyType is null or DepolyType='')"

	projectName := common.GetString(paramMap, "projectName")
	if !stringutil.IsEmpty(projectName) {
		sql += " and projectName like '%" + projectName + "%'"
	}

	groupGuid := common.GetString(paramMap, "groupGuid")
	if !stringutil.IsEmpty(groupGuid) {
		groupList := strings.Split(groupGuid, "|")
		groupsql := "and ( "
		for _, g := range groupList {
			if g != "" {
				groupsql += " groupGuid like '%" + g + "%'  or"
			}
		}
		groupsql = strings.TrimSuffix(groupsql, "or")
		groupsql += " ) "
		sql += groupsql
	}

	entityList, err := dbproject.SelectList(sql)
	if err != nil {
		logutil.Error("ProjectListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询项目列表失败").WriteJSON(c)
		return
	}

	// 转换为展示模型
	var snap *procutil.Snapshot
	var snapReady bool
	getSnap := func() *procutil.Snapshot {
		if !snapReady {
			snap, _ = procutil.NewSnapshot()
			snapReady = true
		}
		return snap
	}
	modelList := make([]projectModel, 0, len(entityList))
	for _, entity := range entityList {
		modelList = append(modelList, toProjectModel(entity, getSnap))
	}

	// 按 projectStatus 过滤
	projectStatus := common.GetString(paramMap, "projectStatus")
	if !stringutil.IsEmpty(projectStatus) && len(modelList) > 0 {
		var filtered []projectModel
		for _, m := range modelList {
			if m.ProjectStatus == projectStatus {
				filtered = append(filtered, m)
			}
		}
		modelList = filtered
	}

	result.Add("obj", modelList)
	result.WriteJSON(c)
}

// DetailHandler 项目详情 - POST /api/project/detail
func DetailHandler(c *gin.Context) {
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
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// InsertHandler 新增项目 - POST /api/project/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[dbproject.Project](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	// 校验
	if stringutil.IsEmpty(strings.TrimSpace(entity.ProjectName)) {
		resultutil.ErrorResultWithMsg("项目名称不能为空").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ServiceName)) {
		resultutil.ErrorResultWithMsg("服务名称不能为空").WriteJSON(c)
		return
	}
	if dbproject.CheckExistServiceName(entity.ServiceName) {
		resultutil.ErrorResultWithMsg("服务名称重复").WriteJSON(c)
		return
	}
	if !stringutil.IsEmpty(entity.DepolyPort) && dbproject.CheckExistDepolyPort(entity.DepolyPort) {
		resultutil.ErrorResultWithMsg("部署端口重复").WriteJSON(c)
		return
	}
	// 初始化目录
	jarPath := filepath.Join("run/depoly", strings.TrimSpace(entity.ServiceName))
	fileutil.InitFolderPath(jarPath)
	entity.JarPackagePath = jarPath
	// 非Windows平台添加 headless 参数
	depolyBeforeParam := entity.DepolyBeforeParam
	if enviromentutil.GetDepolyPlatform() != enviromentutil.Windows && !strings.Contains(depolyBeforeParam, "-Djava.awt.headless=true") {
		depolyBeforeParam += " -Djava.awt.headless=true"
	}
	entity.DepolyBeforeParam = depolyBeforeParam
	dbproject.Insert(entity)
	resultutil.OkResult().WriteJSON(c)
}

// UpdateHandler 更新项目 - POST /api/project/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[dbproject.Project](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	// 校验
	if stringutil.IsEmpty(strings.TrimSpace(entity.ProjectName)) {
		resultutil.ErrorResultWithMsg("项目名称不能为空").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ServiceName)) {
		resultutil.ErrorResultWithMsg("服务名称不能为空").WriteJSON(c)
		return
	}
	if dbproject.CheckExistServiceNameExclude(entity.ServiceName, entity.ProjectID) {
		resultutil.ErrorResultWithMsg("服务名称重复").WriteJSON(c)
		return
	}
	if !stringutil.IsEmpty(entity.DepolyPort) && dbproject.CheckExistDepolyPortExclude(entity.DepolyPort, entity.ProjectID) {
		resultutil.ErrorResultWithMsg("部署端口重复").WriteJSON(c)
		return
	}
	// 初始化目录
	jarPath := filepath.Join("run/depoly", strings.TrimSpace(entity.ServiceName))
	fileutil.InitFolderPath(jarPath)
	entity.JarPackagePath = jarPath
	// 非Windows平台添加 headless 参数
	depolyBeforeParam := entity.DepolyBeforeParam
	if enviromentutil.GetDepolyPlatform() != enviromentutil.Windows && !strings.Contains(depolyBeforeParam, "-Djava.awt.headless=true") {
		depolyBeforeParam += " -Djava.awt.headless=true"
	}
	entity.DepolyBeforeParam = depolyBeforeParam
	dbproject.Update(*entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除项目 - POST /api/project/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbproject.SelectOne(projectID)
	if err == nil && entity != nil {
		dbproject.Delete(projectID)
		command.DeleteByProjectID(projectID)
		_ = fileutil.Delete(filepath.Join("run/depoly", strings.TrimSpace(entity.ServiceName)))
	}
	resultutil.OkResult().WriteJSON(c)
}
