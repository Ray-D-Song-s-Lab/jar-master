package command

import (
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/stringutil"
)

type Command struct {
	CommandID      string
	ProjectID      string
	CommandName    string
	CommandContent string
}

func Insert(entity *Command) {
	if stringutil.IsEmpty(entity.CommandID) {
		entity.CommandID = commonutil.GetNewGuid()
	}
	databaseutil.Insert[Command]("ExecuteCommand", *entity)
	logutil.Info("Insert Command: %s", entity.CommandID)
}

func Delete(commandID string) {
	databaseutil.ExecuteSQL("delete from ExecuteCommand where CommandID='" + commandID + "'")
	logutil.Info("Delete Command: %s", commandID)
}

func DeleteByProjectID(projectID string) {
	databaseutil.ExecuteSQL("delete from ExecuteCommand where ProjectID='" + projectID + "'")
	logutil.Info("Delete Command by ProjectID: %s", projectID)
}

func Update(entity *Command) {
	databaseutil.Update[Command]("ExecuteCommand", *entity, "CommandID")
	logutil.Info("Update Command: %s", entity.CommandID)
}

func SelectOne(commandID string) (*Command, error) {
	result, err := databaseutil.SelectOne[Command]("ExecuteCommand", "CommandID", commandID)
	if err != nil {
		logutil.Error("SelectOne Command error: %v, CommandID: %s", err, commandID)
	}
	return result, err
}

func SelectList(where string) ([]Command, error) {
	result, err := databaseutil.SelectList[Command]("ExecuteCommand", where)
	if err != nil {
		logutil.Error("SelectList Command error: %v, where: %s", err, where)
	}
	return result, err
}
