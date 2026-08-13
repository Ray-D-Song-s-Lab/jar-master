package war

import (
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/logutil"
)

type War struct {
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
	InitMemorySize    string
	MaxMemorySize     string
	ContextPath       string
	WarPort           string
	SkipScan          string
}

func Insert(entity *War) {
	entity.ProjectID = commonutil.GetNewGuid()
	entity.CreateDate = commonutil.GetDateFormatToSecond()
	databaseutil.Insert[War]("DepolyProject", *entity)
	logutil.Info("Insert War: %s, ServiceName: %s", entity.ProjectID, entity.ServiceName)
}

func Delete(projectID string) {
	databaseutil.ExecuteSQL("delete from DepolyProject where ProjectID='" + projectID + "'")
	logutil.Info("Delete War: %s", projectID)
}

func Update(entity War) {
	databaseutil.Update[War]("DepolyProject", entity, "ProjectID")
	logutil.Info("Update War: %s", entity.ProjectID)
}

func SelectOne(projectID string) (*War, error) {
	result, err := databaseutil.SelectOne[War]("DepolyProject", "ProjectID", projectID)
	if err != nil {
		logutil.Error("SelectOne War error: %v, ProjectID: %s", err, projectID)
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
	sql := "select count(1) from DepolyProject where DepolyPort='" + depolyPort + "' or WarPort = '" + depolyPort + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func CheckExistDepolyPortExclude(depolyPort string, projectID string) bool {
	sql := "select count(1) from DepolyProject where (" + "DepolyPort='" + depolyPort + "' or " + "WarPort='" + depolyPort + "') and ProjectID !='" + projectID + "'"
	return databaseutil.ExecuteSQLForQueryInt(sql) > 0
}

func SelectList(where string) ([]War, error) {
	result, err := databaseutil.SelectListWithOrder[War]("DepolyProject", where, "SortNum desc,CreateDate")
	if err != nil {
		logutil.Error("SelectList War error: %v, where: %s", err, where)
	}
	return result, err
}
