package firewallrule

import (
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
)

type FireWallRule struct {
	RuleID       string
	RuleName     string
	RuleProtocol string
	RulePort     string
	RuleAction   string
}

func Insert(entity *FireWallRule) {
	entity.RuleID = commonutil.GetNewGuid()
	databaseutil.Insert[FireWallRule]("FireWallRule", *entity)
	logutil.Info("Insert FireWallRule: %s", entity.RuleID)
}

func Delete(ruleID string) {
	databaseutil.ExecuteSQL("delete from FireWallRule where RuleID='" + ruleID + "'")
	logutil.Info("Delete FireWallRule: %s", ruleID)
}

func Update(entity FireWallRule) {
	databaseutil.Update[FireWallRule]("FireWallRule", entity, "RuleID")
	logutil.Info("Update FireWallRule: %s", entity.RuleID)
}

func SelectOne(ruleID string) (*FireWallRule, error) {
	result, err := databaseutil.SelectOne[FireWallRule]("FireWallRule", "RuleID", ruleID)
	if err != nil {
		logutil.Error("SelectOne FireWallRule error: %v, RuleID: %s", err, ruleID)
	}
	return result, err
}

func SelectList(where string) ([]FireWallRule, error) {
	result, err := databaseutil.SelectList[FireWallRule]("FireWallRule", where)
	if err != nil {
		logutil.Error("SelectList FireWallRule error: %v, where: %s", err, where)
	}
	return result, err
}
