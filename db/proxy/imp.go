package proxy

import (
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
)

type Proxy struct {
	ProxyID           string
	ProxyName         string
	ProxyRoutePattern string
	ProxyTargetUrl    string
	ProxyRemark       string
}

func Insert(entity *Proxy) {
	entity.ProxyID = commonutil.GetNewGuid()
	databaseutil.Insert[Proxy]("DepolyProxy", *entity)
	logutil.Info("Insert Proxy: %s", entity.ProxyID)
}

func Delete(proxyID string) {
	databaseutil.ExecuteSQL("delete from DepolyProxy where ProxyID='" + proxyID + "'")
	logutil.Info("Delete Proxy: %s", proxyID)
}

func Update(entity Proxy) {
	databaseutil.Update[Proxy]("DepolyProxy", entity, "ProxyID")
	logutil.Info("Update Proxy: %s", entity.ProxyID)
}

func SelectOne(proxyID string) (*Proxy, error) {
	result, err := databaseutil.SelectOne[Proxy]("DepolyProxy", "ProxyID", proxyID)
	if err != nil {
		logutil.Error("SelectOne Proxy error: %v, ProxyID: %s", err, proxyID)
	}
	return result, err
}

func SelectList(where string) ([]Proxy, error) {
	result, err := databaseutil.SelectList[Proxy]("DepolyProxy", where)
	if err != nil {
		logutil.Error("SelectList Proxy error: %v, where: %s", err, where)
	}
	return result, err
}
