package project

import (
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/stringutil"
)

type Project struct {
	ProjectID         string
	ProjectName       string
	ServiceName       string
	JarPackagePath    string
	DepolyPort        string
	DepolyBeforeParam string
	DepolyAfterParam  string
	CreateDate        string
	LastDepolyDate    string
	DependService     string
	DepolyRemark      string
	DepolyType        string
	SortNum           string
	GroupGuid         string
	JavaHome          string
	JavaRuntime       string
	NeedWatch         string
}

func Insert(entity *Project) {
	if stringutil.IsEmpty(entity.ProjectID) {
		entity.ProjectID = commonutil.GetNewGuid()
	}
	entity.CreateDate = commonutil.GetDateFormatToSecond()
	entity.LastDepolyDate = ""
	databaseutil.Insert[Project]("DepolyProject", *entity)
	logutil.Info("Insert Project: %s, ServiceName: %s", entity.ProjectID, entity.ServiceName)
}

func Delete(projectID string) {
	databaseutil.ExecuteSQL("delete from DepolyProject where ProjectID='" + projectID + "'")
	logutil.Info("Delete Project: %s", projectID)
}

func Update(entity Project) {
	databaseutil.Update[Project]("DepolyProject", entity, "ProjectID")
	logutil.Info("Update Project: %s", entity.ProjectID)
}

func SelectOne(projectID string) (*Project, error) {
	result, err := databaseutil.SelectOne[Project]("DepolyProject", "ProjectID", projectID)
	if err != nil {
		logutil.Error("SelectOne Project error: %v, ProjectID: %s", err, projectID)
	}
	return result, err
}

func CheckExistServiceName(serviceName string) bool {
	sql := "select count(1) from DepolyProject where ServiceName='" + serviceName + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func CheckExistServiceNameExclude(serviceName string, projectID string) bool {
	sql := "select count(1) from DepolyProject where ServiceName='" + serviceName + "' and ProjectID !='" + projectID + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func CheckExistDepolyPort(depolyPort string) bool {
	sql := "select count(1) from DepolyProject where DepolyPort='" + depolyPort + "' or warPort = '" + depolyPort + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func CheckExistDepolyPortExclude(depolyPort string, projectID string) bool {
	sql := "select count(1) from DepolyProject where (" + "DepolyPort='" + depolyPort + "' or " + "warPort='" + depolyPort + "') and ProjectID !='" + projectID + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func SelectList(where string) ([]Project, error) {
	result, err := databaseutil.SelectListWithOrder[Project]("DepolyProject", where, "SortNum desc,CreateDate")
	if err != nil {
		logutil.Error("SelectList Project error: %v, where: %s", err, where)
	}
	return result, err
}
