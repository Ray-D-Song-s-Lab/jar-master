package depolyuploadversion

import (
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
)

type DepolyUploadVersion struct {
	VersionID     string
	ProjectID     string
	VersionName   string
	VersionPath   string
	ForceKeep     string
	VersionRemark string
}

func Insert(entity DepolyUploadVersion) {
	databaseutil.Insert[DepolyUploadVersion]("DepolyUploadVersion", entity)
	logutil.Info("Insert DepolyUploadVersion: %s, ProjectID: %s", entity.VersionID, entity.ProjectID)
}

func Update(entity DepolyUploadVersion) {
	databaseutil.Update[DepolyUploadVersion]("DepolyUploadVersion", entity, "VersionID")
	logutil.Info("Update DepolyUploadVersion: %s", entity.VersionID)
}

func Delete(versionID string) {
	databaseutil.ExecuteSQL("delete from DepolyUploadVersion where VersionID='" + versionID + "'")
	logutil.Info("Delete DepolyUploadVersion: %s", versionID)
}

func SelectOne(versionID string) (*DepolyUploadVersion, error) {
	result, err := databaseutil.SelectOne[DepolyUploadVersion]("DepolyUploadVersion", "VersionID", versionID)
	if err != nil {
		logutil.Error("SelectOne DepolyUploadVersion error: %v, VersionID: %s", err, versionID)
	}
	return result, err
}

func SelectList(projectID string) ([]DepolyUploadVersion, error) {
	result, err := databaseutil.SelectListWithOrder[DepolyUploadVersion]("DepolyUploadVersion", "ProjectID='"+projectID+"'", "VersionName desc")
	if err != nil {
		logutil.Error("SelectList DepolyUploadVersion error: %v, ProjectID: %s", err, projectID)
	}
	return result, err
}

func SelectRollList(projectID string) ([]DepolyUploadVersion, error) {
	result, err := databaseutil.SelectListWithOrder[DepolyUploadVersion]("DepolyUploadVersion", "ProjectID='"+projectID+"' and ForceKeep='0'", "VersionName desc")
	if err != nil {
		logutil.Error("SelectRollList DepolyUploadVersion error: %v, ProjectID: %s", err, projectID)
	}
	return result, err
}
