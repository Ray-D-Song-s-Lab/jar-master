package redis

import (
	"fmt"
	"jarmanage-go/api/common"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/redisutil"
	"jarmanage-go/util/resultutil"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// getDB 从参数中获取 dbIndex，对应Java的 dbIndex 参数
func getDB(paramMap map[string]any) int {
	if v, err := strconv.Atoi(common.GetString(paramMap, "dbIndex")); err == nil {
		return v
	}
	return 0
}

// GetDataBaseInfoHandler 获取16个DB的key数量
// 对应Java GetDataBaseInfoServlet: 返回 RedisDataBaseInfo 列表 {dbIndex, dbName, keyCount}
func GetDataBaseInfoHandler(c *gin.Context) {
	result := resultutil.OkResult()
	var dbInfos []map[string]any
	for i := 0; i < 16; i++ {
		c2 := redisutil.GetClientByDB(i)
		keys := redisutil.GetKeys("*", c2)
		dbInfos = append(dbInfos, map[string]any{
			"dbIndex":  i,
			"dbName":   fmt.Sprintf("db%d", i),
			"keyCount": len(keys),
		})
	}
	result.Add("obj", dbInfos)
	result.WriteJSON(c)
}

// GetDataBaseKeyListHandler 获取指定DB的key列表
// 对应Java GetDataBaseKeyListServlet: 接受 dbIndex, pageIndex, pageSize, pattern
func GetDataBaseKeyListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	keyPattern := common.GetString(paramMap, "pattern")
	if keyPattern == "" {
		keyPattern = "*"
	}
	c2 := redisutil.GetClientByDB(db)
	allKeys := redisutil.GetKeys(keyPattern, c2)
	pageIndex, _ := strconv.Atoi(common.GetString(paramMap, "pageIndex"))
	pageSize, _ := strconv.Atoi(common.GetString(paramMap, "pageSize"))
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	total := len(allKeys)
	start := (pageIndex - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	result.Add("total", total)
	// 构造 rows，每项包含 key/keyType/keyExpire，与Java RedisKeyInfo 一致
	rows := make([]map[string]any, 0, end-start)
	for _, k := range allKeys[start:end] {
		keyType := redisutil.GetKeyType(c2, k)
		keyExpire := redisutil.GetKeyExpire(c2, k)
		rows = append(rows, map[string]any{
			"key":       k,
			"keyType":   keyType,
			"keyExpire": keyExpire,
		})
	}
	result.Add("rows", rows)
	result.WriteJSON(c)
}

// AddKeyHandler 添加key，支持多种数据类型
// 对应Java AddKeyServlet: 接受 dbIndex, key, keyType, keyExpire, value, score, hashKey
func AddKeyHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	keyType := common.GetString(paramMap, "keyType")
	keyExpire, _ := strconv.ParseInt(common.GetString(paramMap, "keyExpire"), 10, 64)
	value := common.GetString(paramMap, "value")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}

	c2 := redisutil.GetClientByDB(db)
	switch keyType {
	case "string":
		redisutil.SetString(key, value, c2)
	case "list":
		redisutil.SetListPush(key, value, c2)
	case "set":
		redisutil.SetSetAdd(key, value, c2)
	case "zset":
		score, _ := strconv.ParseFloat(common.GetString(paramMap, "score"), 64)
		redisutil.SetZset(key, value, score, c2)
	case "hash":
		hashKey := common.GetString(paramMap, "hashKey")
		redisutil.SetHashField(key, hashKey, value, c2)
	default:
		redisutil.SetString(key, value, c2)
	}

	// 设置过期时间
	if keyExpire != -1 {
		redisutil.SetExpire(key, c2, keyExpire)
	} else {
		redisutil.SetPersist(key, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// GetValueDetailHandler 获取key详情
// 对应Java GetValueDetailServlet: result.add("key",...); result.add("keyExpire",...); result.add("keyType",...); result.add("value",...)
func GetValueDetailHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	keyType := redisutil.GetKeyType(c2, key)
	ttl := redisutil.GetTtl(key, c2)

	result := resultutil.OkResult()
	result.Add("key", key)
	result.Add("keyExpire", ttl)
	result.Add("keyType", keyType)

	switch keyType {
	case "string":
		result.Add("value", redisutil.GetString(key, c2))
	case "hash":
		hashVal := redisutil.GetHashAll(key, c2)
		hashArr := make([]map[string]any, 0, len(hashVal))
		for k, v := range hashVal {
			hashArr = append(hashArr, map[string]any{"key": k, "value": v})
		}
		result.Add("value", hashArr)
	case "list":
		listVal := redisutil.GetList(key, c2)
		listArr := make([]map[string]any, 0, len(listVal))
		for i, v := range listVal {
			listArr = append(listArr, map[string]any{"index": i, "value": v})
		}
		result.Add("value", listArr)
	case "set":
		setVal := redisutil.GetSet(key, c2)
		setArr := make([]map[string]any, 0, len(setVal))
		for _, v := range setVal {
			setArr = append(setArr, map[string]any{"value": v})
		}
		result.Add("value", setArr)
	case "zset":
		zsetVal := redisutil.GetZset(key, c2)
		zsetArr := make([]map[string]any, 0, len(zsetVal))
		for _, z := range zsetVal {
			zsetArr = append(zsetArr, map[string]any{"value": z.Member, "score": z.Score})
		}
		result.Add("value", zsetArr)
	}
	result.WriteJSON(c)
}

// UpdateStringValueHandler 更新String值
// 对应Java UpdateStringValueServlet: 接受 dbIndex, key, keyExpire, value
func UpdateStringValueHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	keyExpire, _ := strconv.ParseInt(common.GetString(paramMap, "keyExpire"), 10, 64)
	value := common.GetString(paramMap, "value")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	redisutil.SetString(key, value, c2)
	if keyExpire != -1 {
		redisutil.SetExpire(key, c2, keyExpire)
	} else {
		redisutil.SetPersist(key, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// AddRowHandler 向已有key添加元素/字段（自动检测key类型）
// 对应Java AddRowServlet: 接受 dbIndex, key, value, score(zset), hashKey(hash)
func AddRowHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	value := common.GetString(paramMap, "value")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	keyType := redisutil.GetKeyType(c2, key)
	switch keyType {
	case "list":
		redisutil.SetListPush(key, value, c2)
	case "set":
		redisutil.SetSetAdd(key, value, c2)
	case "zset":
		score, _ := strconv.ParseFloat(common.GetString(paramMap, "score"), 64)
		redisutil.SetZset(key, value, score, c2)
	case "hash":
		hashKey := common.GetString(paramMap, "hashKey")
		redisutil.SetHashField(key, hashKey, value, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// DeleteRowHandler 删除key中的元素/字段（自动检测key类型）
// 对应Java DeleteRowServlet: 接受 dbIndex, key, value(list/set/zset), hashKey(hash)
func DeleteRowHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	keyType := redisutil.GetKeyType(c2, key)
	switch keyType {
	case "list":
		value := common.GetString(paramMap, "value")
		redisutil.DelList(key, value, c2)
	case "set":
		value := common.GetString(paramMap, "value")
		redisutil.DelSet(key, value, c2)
	case "zset":
		value := common.GetString(paramMap, "value")
		redisutil.DelScoreSet(key, value, c2)
	case "hash":
		hashKey := common.GetString(paramMap, "hashKey")
		redisutil.DelHashField(key, hashKey, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// UpdateRowHandler 更新key中的元素/字段（自动检测key类型）
// 对应Java UpdateRowServlet: 接受 dbIndex, key,
//   list: index, value
//   set: value, newValue
//   zset: value, newValue, newScore
//   hash: hashKey, newHashKey, newValue
func UpdateRowHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	keyType := redisutil.GetKeyType(c2, key)
	switch keyType {
	case "list":
		index, _ := strconv.Atoi(common.GetString(paramMap, "index"))
		value := common.GetString(paramMap, "value")
		redisutil.SetListIndex(key, int64(index), value, c2)
	case "set":
		value := common.GetString(paramMap, "value")
		newValue := common.GetString(paramMap, "newValue")
		redisutil.DelSet(key, value, c2)
		redisutil.SetSetAdd(key, newValue, c2)
	case "zset":
		value := common.GetString(paramMap, "value")
		newValue := common.GetString(paramMap, "newValue")
		newScore, _ := strconv.ParseFloat(common.GetString(paramMap, "newScore"), 64)
		redisutil.DelScoreSet(key, value, c2)
		redisutil.AddScoreSet(key, newValue, newScore, c2)
	case "hash":
		hashKey := common.GetString(paramMap, "hashKey")
		newHashKey := common.GetString(paramMap, "newHashKey")
		newValue := common.GetString(paramMap, "newValue")
		redisutil.DelHashField(key, hashKey, c2)
		redisutil.SetHashField(key, newHashKey, newValue, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// DeleteKeyHandler 删除key
func DeleteKeyHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	redisutil.DeleteKey(key, redisutil.GetClientByDB(db))
	resultutil.OkResult().WriteJSON(c)
}

// UpdateExpireHandler 更新过期时间
// 对应Java UpdateExpireServlet: 接受 dbIndex, key, keyExpire
func UpdateExpireHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	key := common.GetString(paramMap, "key")
	keyExpire, _ := strconv.ParseInt(common.GetString(paramMap, "keyExpire"), 10, 64)
	if key == "" {
		resultutil.ErrorResultWithMsg("参数 key 不能为空").WriteJSON(c)
		return
	}
	c2 := redisutil.GetClientByDB(db)
	if keyExpire != -1 {
		redisutil.SetExpire(key, c2, keyExpire)
	} else {
		redisutil.SetPersist(key, c2)
	}
	resultutil.OkResult().WriteJSON(c)
}

// FlushDBHandler 清空当前DB
func FlushDBHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	redisutil.FlushDB(redisutil.GetClientByDB(db))
	resultutil.OkResult().WriteJSON(c)
}

var _ = strings.TrimSpace
var _ = logutil.Error
var _ = configutil.GetConfigValue
