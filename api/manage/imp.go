package manage

import (
	"encoding/xml"
	"jarmaster-go/api/common"
	"jarmaster-go/db/command"
	dbgroup "jarmaster-go/db/group"
	dbproject "jarmaster-go/db/project"
	dbwar "jarmaster-go/db/war"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// ExportData XML root node
type ExportData struct {
	XMLName         xml.Name         `xml:"ExportData"`
	Filetype        string           `xml:"filetype"`
	DataEntityLists []DataEntityList `xml:"DataEntityList"`
}

// DataEntityList entity list
type DataEntityList struct {
	Entities []DataEntity `xml:"DataEntity"`
}

// DataEntity single entity with dynamic key-value fields
type DataEntity struct {
	TableName string            `xml:"tableName,attr"`
	Fields    []DataEntityField `xml:",any"`
}

// DataEntityField dynamic field like <projectID>xxx</projectID>
type DataEntityField struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
}

// goExportRow internal export row structure
type goExportRow struct {
	TableName string
	Fields    map[string]string
}

// appendEntityList serializes entity list into DataEntityList
func appendEntityList(root *ExportData, rows []goExportRow) {
	if len(rows) == 0 {
		return
	}
	entityList := DataEntityList{}
	for _, row := range rows {
		entity := DataEntity{TableName: row.TableName}
		for k, v := range row.Fields {
			entity.Fields = append(entity.Fields, DataEntityField{
				XMLName: xml.Name{Local: k},
				Value:   v,
			})
		}
		entityList.Entities = append(entityList.Entities, entity)
	}
	root.DataEntityLists = append(root.DataEntityLists, entityList)
}

// projectFieldsToRow converts Project entity to generic row (all fields)
func projectFieldsToRow(entity dbproject.Project) goExportRow {
	return goExportRow{
		TableName: "DepolyProject",
		Fields: map[string]string{
			"projectID":         entity.ProjectID,
			"projectName":       entity.ProjectName,
			"serviceName":       entity.ServiceName,
			"jarPackagePath":    entity.JarPackagePath,
			"depolyPort":        entity.DepolyPort,
			"depolyBeforeParam": entity.DepolyBeforeParam,
			"depolyAfterParam":  entity.DepolyAfterParam,
			"createDate":        entity.CreateDate,
			"lastDepolyDate":    entity.LastDepolyDate,
			"dependService":     entity.DependService,
			"depolyRemark":      entity.DepolyRemark,
			"depolyType":        entity.DepolyType,
			"sortNum":           entity.SortNum,
			"groupGuid":         entity.GroupGuid,
			"javaHome":          entity.JavaHome,
			"needWatch":         entity.NeedWatch,
		},
	}
}

// warFieldsToRow converts War entity to generic row
func warFieldsToRow(entity dbwar.War) goExportRow {
	return goExportRow{
		TableName: "DepolyProject",
		Fields: map[string]string{
			"projectID":         entity.ProjectID,
			"projectName":       entity.ProjectName,
			"serviceName":       entity.ServiceName,
			"jarPackagePath":    entity.JarPackagePath,
			"depolyPort":        entity.DepolyPort,
			"depolyBeforeParam": entity.DepolyBeforeParam,
			"depolyAfterParam":  entity.DepolyAfterParam,
			"createDate":        entity.CreateDate,
			"lastDepolyDate":    entity.LastDepolyDate,
			"dependService":     entity.DependService,
			"depolyRemark":      entity.DepolyRemark,
			"depolyType":        entity.DepolyType,
			"sortNum":           entity.SortNum,
			"groupGuid":         entity.GroupGuid,
			"javaHome":          entity.JavaHome,
			"initMemorySize":    entity.InitMemorySize,
			"maxMemorySize":     entity.MaxMemorySize,
			"contextPath":       entity.ContextPath,
			"warPort":           entity.WarPort,
			"skipScan":          entity.SkipScan,
		},
	}
}

// groupFieldsToRow converts Group entity to generic row
func groupFieldsToRow(entity dbgroup.Group) goExportRow {
	return goExportRow{
		TableName: "DepolyGroup",
		Fields: map[string]string{
			"groupID":   entity.GroupID,
			"groupName": entity.GroupName,
			"sortNum":   entity.SortNum,
		},
	}
}

// commandFieldsToRow converts Command entity to generic row
func commandFieldsToRow(entity command.Command) goExportRow {
	return goExportRow{
		TableName: "ExecuteCommand",
		Fields: map[string]string{
			"commandID":      entity.CommandID,
			"projectID":      entity.ProjectID,
			"commandName":    entity.CommandName,
			"commandContent": entity.CommandContent,
		},
	}
}

// ExportHandler exports project config as XML - POST /api/manage/export
func ExportHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	projectIDList := common.GetString(paramMap, "projectIDList")
	exportType := common.GetString(paramMap, "type") // jar or war

	if projectIDList == "" {
		resultutil.ErrorResultWithMsg("parameter projectIDList required").WriteJSON(c)
		return
	}

	var exportData ExportData

	groupGuidSet := make(map[string]bool)
	var projectRows []goExportRow
	var warRows []goExportRow
	var groupRows []goExportRow
	var commandRows []goExportRow

	projectIDArray := strings.Split(projectIDList, ";")
	for _, projectID := range projectIDArray {
		if projectID == "" {
			continue
		}
		var groupGuid string

		if exportType == "jar" {
			exportData.Filetype = "jarconfig"
			entity, err := dbproject.SelectOne(projectID)
			if err != nil || entity == nil {
				continue
			}
			projectRows = append(projectRows, projectFieldsToRow(*entity))
			groupGuid = entity.GroupGuid
		} else if exportType == "war" {
			exportData.Filetype = "warconfig"
			entity, err := dbwar.SelectOne(projectID)
			if err != nil || entity == nil {
				continue
			}
			warRows = append(warRows, warFieldsToRow(*entity))
			groupGuid = entity.GroupGuid
		}

		if !stringutil.IsEmpty(groupGuid) && !groupGuidSet[groupGuid] {
			groupGuidSet[groupGuid] = true
			g, err := dbgroup.SelectOne(groupGuid)
			if err == nil && g != nil {
				groupRows = append(groupRows, groupFieldsToRow(*g))
			}
		}

		cmdList := common.GetCommandList(projectID)
		for _, cmd := range cmdList {
			commandRows = append(commandRows, commandFieldsToRow(cmd))
		}
	}

	if exportType == "jar" {
		appendEntityList(&exportData, projectRows)
	} else if exportType == "war" {
		appendEntityList(&exportData, warRows)
	}
	appendEntityList(&exportData, groupRows)
	appendEntityList(&exportData, commandRows)

	xmlBytes, _ := xml.MarshalIndent(exportData, "", "  ")
	xmlContent := xml.Header + string(xmlBytes)

	exportDir := filepath.Join("run/tempfiles", "exportmanage")
	fileutil.InitFolderPath(exportDir)
	tag := commonutil.GetDateTagToSecond()
	filePath := filepath.Join(exportDir, "jarmaster-export-"+tag+".xml")
	_ = fileutil.WriteFileManageWithEncoding(filePath, xmlContent, "UTF-8")

	result := resultutil.OkResult()
	result.Add("fileid", tag)
	result.WriteJSON(c)
}

// ReadHandler downloads exported XML - GET /api/manage/read
func ReadHandler(c *gin.Context) {
	fileID := c.Query("fileid")
	if fileID == "" {
		c.String(400, "parameter fileid required")
		return
	}
	filePath := filepath.Join("run/tempfiles", "exportmanage", "jarmaster-export-"+fileID+".xml")
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(404, "file not found")
		return
	}
	c.FileAttachment(filePath, "jarmaster-export-"+fileID+".xml")
}

// dataEntityFieldValue gets field value from DataEntity by name
func dataEntityFieldValue(entity DataEntity, fieldName string) string {
	for _, f := range entity.Fields {
		if f.XMLName.Local == fieldName {
			return f.Value
		}
	}
	return ""
}

// dataEntityAllFields gets all KV fields from DataEntity
func dataEntityAllFields(entity DataEntity) map[string]string {
	result := make(map[string]string)
	for _, f := range entity.Fields {
		result[f.XMLName.Local] = f.Value
	}
	return result
}

// ImportHandler imports project config from XML - POST /api/manage/import
func ImportHandler(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		resultutil.ErrorResultWithMsg("failed to get upload file").WriteJSON(c)
		return
	}
	importType := c.PostForm("type") // jar or war
	if importType == "" {
		importType = "jar"
	}

	f, err := file.Open()
	if err != nil {
		resultutil.ErrorResultWithMsg("failed to open file").WriteJSON(c)
		return
	}
	defer f.Close()

	decoder := xml.NewDecoder(f)
	var exportData ExportData
	if err := decoder.Decode(&exportData); err != nil {
		resultutil.ErrorResultWithMsg("XML parse error: " + err.Error()).WriteJSON(c)
		return
	}

	expectedFiletype := importType + "config"
	if exportData.Filetype != expectedFiletype {
		resultutil.ErrorResult().SetMsg("xml filetype mismatch").WriteJSON(c)
		return
	}

	var projectDOList []dbproject.Project
	var warDOList []dbwar.War
	var groupDOList []dbgroup.Group
	var commandDOList []command.Command

	for _, entityList := range exportData.DataEntityLists {
		for _, entity := range entityList.Entities {
			tableName := entity.TableName
			switch tableName {
			case "DepolyProject":
				if importType == "jar" {
					proj := dbproject.Project{
						ProjectID:         dataEntityFieldValue(entity, "projectID"),
						ProjectName:       dataEntityFieldValue(entity, "projectName"),
						ServiceName:       dataEntityFieldValue(entity, "serviceName"),
						DepolyPort:        dataEntityFieldValue(entity, "depolyPort"),
						DepolyBeforeParam: dataEntityFieldValue(entity, "depolyBeforeParam"),
						DepolyAfterParam:  dataEntityFieldValue(entity, "depolyAfterParam"),
						DependService:     dataEntityFieldValue(entity, "dependService"),
						DepolyRemark:      dataEntityFieldValue(entity, "depolyRemark"),
						DepolyType:        dataEntityFieldValue(entity, "depolyType"),
						SortNum:           dataEntityFieldValue(entity, "sortNum"),
						GroupGuid:         dataEntityFieldValue(entity, "groupGuid"),
						JavaHome:          dataEntityFieldValue(entity, "javaHome"),
						NeedWatch:         dataEntityFieldValue(entity, "needWatch"),
					}
					if dbproject.CheckExistServiceName(proj.ServiceName) {
						continue
					}
					if !stringutil.IsEmpty(proj.DepolyPort) && dbproject.CheckExistDepolyPort(proj.DepolyPort) {
						continue
					}
					projectDOList = append(projectDOList, proj)
				} else if importType == "war" {
					warDO := dbwar.War{
						ProjectID:         dataEntityFieldValue(entity, "projectID"),
						ProjectName:       dataEntityFieldValue(entity, "projectName"),
						ServiceName:       dataEntityFieldValue(entity, "serviceName"),
						DepolyPort:        dataEntityFieldValue(entity, "depolyPort"),
						DepolyBeforeParam: dataEntityFieldValue(entity, "depolyBeforeParam"),
						DepolyAfterParam:  dataEntityFieldValue(entity, "depolyAfterParam"),
						DependService:     dataEntityFieldValue(entity, "dependService"),
						DepolyRemark:      dataEntityFieldValue(entity, "depolyRemark"),
						DepolyType:        dataEntityFieldValue(entity, "depolyType"),
						SortNum:           dataEntityFieldValue(entity, "sortNum"),
						GroupGuid:         dataEntityFieldValue(entity, "groupGuid"),
						JavaHome:          dataEntityFieldValue(entity, "javaHome"),
						InitMemorySize:    dataEntityFieldValue(entity, "initMemorySize"),
						MaxMemorySize:     dataEntityFieldValue(entity, "maxMemorySize"),
						ContextPath:       dataEntityFieldValue(entity, "contextPath"),
						WarPort:           dataEntityFieldValue(entity, "warPort"),
						SkipScan:          dataEntityFieldValue(entity, "skipScan"),
					}
					if dbwar.CheckExistServiceName(warDO.ServiceName) {
						continue
					}
					if !stringutil.IsEmpty(warDO.WarPort) && dbwar.CheckExistDepolyPort(warDO.WarPort) {
						continue
					}
					warDOList = append(warDOList, warDO)
				}
			case "DepolyGroup":
				g := dbgroup.Group{
					GroupID:   dataEntityFieldValue(entity, "groupID"),
					GroupName: dataEntityFieldValue(entity, "groupName"),
					SortNum:   dataEntityFieldValue(entity, "sortNum"),
				}
				existing, _ := dbgroup.SelectOne(g.GroupID)
				if existing == nil {
					groupDOList = append(groupDOList, g)
				}
			case "ExecuteCommand":
				cmd := command.Command{
					CommandID:      dataEntityFieldValue(entity, "commandID"),
					ProjectID:      dataEntityFieldValue(entity, "projectID"),
					CommandName:    dataEntityFieldValue(entity, "commandName"),
					CommandContent: dataEntityFieldValue(entity, "commandContent"),
				}
				existing, _ := command.SelectOne(cmd.CommandID)
				if existing == nil {
					commandDOList = append(commandDOList, cmd)
				}
			}
		}
	}

	projectIDList := make([]string, 0)
	groupIDList := make([]string, 0)

	if importType == "jar" {
		for _, entity := range projectDOList {
			jarPath := filepath.Join("run/depoly", strings.TrimSpace(entity.ServiceName))
			fileutil.InitFolderPath(jarPath)
			entity.JarPackagePath = jarPath
			depolyBeforeParam := entity.DepolyBeforeParam
			if enviromentutil.GetDepolyPlatform() != enviromentutil.Windows && !strings.Contains(depolyBeforeParam, "-Djava.awt.headless=true") {
				depolyBeforeParam += " -Djava.awt.headless=true"
			}
			entity.DepolyBeforeParam = depolyBeforeParam
			dbproject.Insert(&entity)
			projectIDList = append(projectIDList, entity.ProjectID)
			if !stringutil.IsEmpty(entity.GroupGuid) {
				groupIDList = append(groupIDList, entity.GroupGuid)
			}
		}
	} else if importType == "war" {
		for _, entity := range warDOList {
			jarPath := filepath.Join("run/depoly-war", strings.TrimSpace(entity.ServiceName))
			fileutil.InitFolderPath(jarPath)
			webappsPath := filepath.Join(jarPath, "webapps")
			fileutil.InitFolderPath(webappsPath)
			entity.JarPackagePath = jarPath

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

			absJarPath, _ := filepath.Abs(jarPath)
			param := "\"" + entity.ServiceName + "\" \"" + absJarPath + "\" \"" + entity.WarPort + "\" \"" + entity.ContextPath + "\" \"" + entity.ServiceName + "\" \"" + entity.SkipScan + "\""
			entity.DepolyAfterParam = param

			dbwar.Insert(&entity)
			projectIDList = append(projectIDList, entity.ProjectID)
			if !stringutil.IsEmpty(entity.GroupGuid) {
				groupIDList = append(groupIDList, entity.GroupGuid)
			}
		}
	}

	for _, cmd := range commandDOList {
		for _, pid := range projectIDList {
			if cmd.ProjectID == pid {
				command.Insert(&cmd)
				break
			}
		}
	}

	for _, g := range groupDOList {
		for _, gid := range groupIDList {
			if g.GroupID == gid {
				dbgroup.Insert(&g)
				break
			}
		}
	}

	resultutil.OkResult().WriteJSON(c)
}
