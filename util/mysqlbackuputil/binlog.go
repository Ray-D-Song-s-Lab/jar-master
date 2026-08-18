package mysqlbackuputil

import (
	"jarmaster-go/util/dbutil"
)

func QueryBinlogStatus(target dbutil.Target) (BinlogInfo, error) {
	file, position, err := dbutil.BinlogStatus(target)
	if err != nil {
		return BinlogInfo{}, err
	}
	return BinlogInfo{File: file, Position: position}, nil
}

func QueryVariable(target dbutil.Target, name string) (string, error) {
	return dbutil.ServerVariable(target, name)
}
