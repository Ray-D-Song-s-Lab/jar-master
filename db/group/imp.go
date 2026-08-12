package group

import (
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/stringutil"
)

type Group struct {
	GroupID   string
	GroupName string
	SortNum   string
}

func Insert(entity *Group) {
	if stringutil.IsEmpty(entity.GroupID) {
		entity.GroupID = commonutil.GetNewGuid()
	}
	databaseutil.Insert[Group]("DepolyGroup", *entity)
	logutil.Info("Insert Group: %s", entity.GroupID)
}

func Delete(groupID string) {
	databaseutil.ExecuteSQL("delete from DepolyGroup where GroupID='" + groupID + "'")
	logutil.Info("Delete Group: %s", groupID)
}

func Update(entity Group) {
	databaseutil.Update[Group]("DepolyGroup", entity, "GroupID")
	logutil.Info("Update Group: %s", entity.GroupID)
}

func SelectOne(groupID string) (*Group, error) {
	result, err := databaseutil.SelectOne[Group]("DepolyGroup", "GroupID", groupID)
	if err != nil {
		logutil.Error("SelectOne Group error: %v, GroupID: %s", err, groupID)
	}
	return result, err
}

func SelectList(where string) ([]Group, error) {
	result, err := databaseutil.SelectListWithOrder[Group]("DepolyGroup", where, "SortNum desc")
	if err != nil {
		logutil.Error("SelectList Group error: %v, where: %s", err, where)
	}
	return result, err
}
