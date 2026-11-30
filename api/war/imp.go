package war

import (
	"jarmaster-go/api/common"
	"jarmaster-go/db/command"
	"jarmaster-go/db/servicemetric"
	dbwar "jarmaster-go/db/war"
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

// warModel WAR项目展示模型
type warModel struct {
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
	InitMemorySize    string                  `json:"initMemorySize"`
	MaxMemorySize     string                  `json:"maxMemorySize"`
	ContextPath       string                  `json:"contextPath"`
	WarPort           string                  `json:"warPort"`
	SkipScan          string                  `json:"skipScan"`
	ProjectStatus     string                  `json:"projectStatus"`
	ConfigFileCount   int                     `json:"configFileCount"`
	CommandCount      int                     `json:"commandCount"`
	GroupName         string                  `json:"groupName"`
	CPUPercent        float64                 `json:"cpuPercent"`
	MemoryBytes       uint64                  `json:"memoryBytes"`
	MetricPreview     []servicemetric.Preview `json:"metricPreview,omitempty"`
}

// toWarModel 将DB实体转换为WAR展示模型
func toWarModel(entity dbwar.War, getSnap func() *procutil.Snapshot) warModel {
	model := warModel{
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
		InitMemorySize:    entity.InitMemorySize,
		MaxMemorySize:     entity.MaxMemorySize,
		ContextPath:       entity.ContextPath,
		WarPort:           entity.WarPort,
		SkipScan:          entity.SkipScan,
	}
	// 检查 war 文件是否存在
	depolySvc := depoly.NewDepolyService()
	filePath := filepath.Join(entity.JarPackagePath, "webapps", entity.ServiceName+".war")
	if _, err := os.Stat(filePath); err == nil {
		model.ProjectStatus = depolySvc.GetStatus(model.ServiceName)
	} else {
		model.ProjectStatus = depoly.UnUpload
	}
	model.CPUPercent, model.MemoryBytes, model.MetricPreview = common.ResolveServiceMetrics(
		servicemetric.ServiceWar,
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

// ListHandler WAR项目列表 - POST /api/war/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)

	sql := "1=1 and DepolyType='war'"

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

	entityList, err := dbwar.SelectList(sql)
	if err != nil {
		logutil.Error("WarListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询WAR项目列表失败").WriteJSON(c)
		return
	}

	var snap *procutil.Snapshot
	var snapReady bool
	getSnap := func() *procutil.Snapshot {
		if !snapReady {
			snap, _ = procutil.NewSnapshot()
			snapReady = true
		}
		return snap
	}
	modelList := make([]warModel, 0, len(entityList))
	for _, entity := range entityList {
		modelList = append(modelList, toWarModel(entity, getSnap))
	}

	// 按 projectStatus 过滤
	projectStatus := common.GetString(paramMap, "projectStatus")
	if !stringutil.IsEmpty(projectStatus) && len(modelList) > 0 {
		var filtered []warModel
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

// DetailHandler WAR项目详情 - POST /api/war/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbwar.SelectOne(projectID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("WAR项目不存在").WriteJSON(c)
		return
	}
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// InsertHandler 新增WAR项目 - POST /api/war/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[dbwar.War](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ProjectName)) {
		resultutil.ErrorResultWithMsg("项目名称不能为空").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ServiceName)) {
		resultutil.ErrorResultWithMsg("服务名称不能为空").WriteJSON(c)
		return
	}
	entity.DepolyType = "war"
	if dbwar.CheckExistServiceName(entity.ServiceName) {
		resultutil.ErrorResultWithMsg("服务名称重复").WriteJSON(c)
		return
	}
	if dbwar.CheckExistDepolyPort(entity.WarPort) {
		resultutil.ErrorResultWithMsg("部署端口重复").WriteJSON(c)
		return
	}
	// 初始化目录
	jarPath := filepath.Join("run/depoly-war", strings.TrimSpace(entity.ServiceName))
	fileutil.InitFolderPath(jarPath)
	webappsPath := filepath.Join(jarPath, "webapps")
	fileutil.InitFolderPath(webappsPath)
	entity.JarPackagePath = jarPath
	// 构建启动参数
	depolyBeforeParam := "-Dfile.encoding=UTF-8 "
	if enviromentutil.GetDepolyPlatform() != enviromentutil.Windows {
		depolyBeforeParam += " -Djava.awt.headless=true"
	}
	if !stringutil.IsEmpty(entity.InitMemorySize) {
		depolyBeforeParam += " -Xms" + entity.InitMemorySize + "m"
	}
	if !stringutil.IsEmpty(entity.MaxMemorySize) {
		depolyBeforeParam += " -Xmx" + entity.MaxMemorySize + "m"
	}
	entity.DepolyBeforeParam = depolyBeforeParam
	// 构建 deployAfterParam（用 ★ 分隔）
	absJarPath, _ := filepath.Abs(jarPath)
	param := "\"" + entity.ServiceName + "★" + absJarPath + "★" + entity.WarPort + "★" + entity.ContextPath + "★" + entity.ServiceName + "★" + entity.SkipScan + "\""
	entity.DepolyAfterParam = param
	dbwar.Insert(entity)
	resultutil.OkResult().WriteJSON(c)
}

// UpdateHandler 更新WAR项目 - POST /api/war/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[dbwar.War](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ProjectName)) {
		resultutil.ErrorResultWithMsg("项目名称不能为空").WriteJSON(c)
		return
	}
	if stringutil.IsEmpty(strings.TrimSpace(entity.ServiceName)) {
		resultutil.ErrorResultWithMsg("服务名称不能为空").WriteJSON(c)
		return
	}
	entity.DepolyType = "war"
	if dbwar.CheckExistServiceNameExclude(entity.ServiceName, entity.ProjectID) {
		resultutil.ErrorResultWithMsg("服务名称重复").WriteJSON(c)
		return
	}
	if dbwar.CheckExistDepolyPortExclude(entity.WarPort, entity.ProjectID) {
		resultutil.ErrorResultWithMsg("部署端口重复").WriteJSON(c)
		return
	}
	// 初始化目录
	jarPath := filepath.Join("run/depoly-war", strings.TrimSpace(entity.ServiceName))
	fileutil.InitFolderPath(jarPath)
	webappsPath := filepath.Join(jarPath, "webapps")
	fileutil.InitFolderPath(webappsPath)
	entity.JarPackagePath = jarPath
	// 构建启动参数
	depolyBeforeParam := "-Dfile.encoding=UTF-8 "
	if enviromentutil.GetDepolyPlatform() != enviromentutil.Windows {
		depolyBeforeParam += " -Djava.awt.headless=true"
	}
	if !stringutil.IsEmpty(entity.InitMemorySize) {
		depolyBeforeParam += " -Xms" + entity.InitMemorySize + "m"
	}
	if !stringutil.IsEmpty(entity.MaxMemorySize) {
		depolyBeforeParam += " -Xmx" + entity.MaxMemorySize + "m"
	}
	entity.DepolyBeforeParam = depolyBeforeParam
	// 构建 deployAfterParam
	absJarPath, _ := filepath.Abs(jarPath)
	param := "\"" + entity.ServiceName + "★" + absJarPath + "★" + entity.WarPort + "★" + entity.ContextPath + "★" + entity.ServiceName + "★" + entity.SkipScan + "\""
	entity.DepolyAfterParam = param
	dbwar.Update(*entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除WAR项目 - POST /api/war/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	if projectID == "" {
		resultutil.ErrorResultWithMsg("参数 projectID 不能为空").WriteJSON(c)
		return
	}
	entity, err := dbwar.SelectOne(projectID)
	if err == nil && entity != nil {
		dbwar.Delete(projectID)
		command.DeleteByProjectID(projectID)
		_ = fileutil.Delete(filepath.Join("run/depoly-war", strings.TrimSpace(entity.ServiceName)))
	}
	resultutil.OkResult().WriteJSON(c)
}
