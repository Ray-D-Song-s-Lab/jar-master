package config

import (
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
)

type Config struct {
	ConfigID    string
	ConfigValue string
}

func Insert(entity Config) {
	databaseutil.Insert[Config]("DepolyConfig", entity)
	logutil.Info("Insert Config: %s", entity.ConfigID)
}

func Delete(configID string) {
	databaseutil.ExecuteSQL("delete from DepolyConfig where ConfigID='" + configID + "'")
	logutil.Info("Delete Config: %s", configID)
}

func Update(entity Config) {
	databaseutil.Update[Config]("DepolyConfig", entity, "ConfigID")
	logutil.Info("Update Config: %s", entity.ConfigID)
}

func SelectOne(configID string) (*Config, error) {
	result, err := databaseutil.SelectOne[Config]("DepolyConfig", "ConfigID", configID)
	if err != nil {
		logutil.Error("SelectOne Config error: %v, ConfigID: %s", err, configID)
	}
	return result, err
}

func SelectList(where string) ([]Config, error) {
	result, err := databaseutil.SelectList[Config]("DepolyConfig", where)
	if err != nil {
		logutil.Error("SelectList Config error: %v, where: %s", err, where)
	}
	return result, err
}
