package devicemanage

import (
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
)

type DeviceManage struct {
	DeviceID           string
	DeviceName         string
	DeviceVisitAddress string
	DeviceUserName     string
	DevicePassword     string
}

func Insert(entity *DeviceManage) {
	entity.DeviceID = commonutil.GetNewGuid()
	databaseutil.Insert[DeviceManage]("DeviceManage", *entity)
	logutil.Info("Insert DeviceManage: %s", entity.DeviceID)
}

func Delete(deviceID string) {
	databaseutil.ExecuteSQL("delete from DeviceManage where DeviceID='" + deviceID + "'")
	logutil.Info("Delete DeviceManage: %s", deviceID)
}

func Update(entity DeviceManage) {
	databaseutil.Update[DeviceManage]("DeviceManage", entity, "DeviceID")
	logutil.Info("Update DeviceManage: %s", entity.DeviceID)
}

func SelectOne(deviceID string) (*DeviceManage, error) {
	result, err := databaseutil.SelectOne[DeviceManage]("DeviceManage", "DeviceID", deviceID)
	if err != nil {
		logutil.Error("SelectOne DeviceManage error: %v, DeviceID: %s", err, deviceID)
	}
	return result, err
}

func SelectList(where string) ([]DeviceManage, error) {
	result, err := databaseutil.SelectList[DeviceManage]("DeviceManage", where)
	if err != nil {
		logutil.Error("SelectList DeviceManage error: %v, where: %s", err, where)
	}
	return result, err
}
