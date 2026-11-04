package redis

import (
	"fmt"
	"jarmaster-go/api/common"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/component/chrootredis"
	"jarmaster-go/component/redisinstall"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/redisutil"
	"jarmaster-go/util/resultutil"
	"runtime"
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

func ensureRedisAvailable(c *gin.Context) bool {
	cfg := configutil.GetRedisConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("redis管理未开启").WriteJSON(c)
		return false
	}
	if !redisutil.CheckConnect() {
		resultutil.ErrorResultWithMsg("未侦测到可用 redis 服务").WriteJSON(c)
		return false
	}
	return true
}

// defaultPort is the port used when the configuration does not set one.
const defaultPort = "6379"

// Names of the installers the status API reports, so the console can render the
// matching install dialog.
const (
	installerChroot = "chroot"
	installerBundle = "zip"
	installerNone   = "none"
)

// useChroot reports whether Redis is installed from the chroot bundle. Linux
// uses it exclusively; Windows keeps the zip installer.
func useChroot() bool {
	return runtime.GOOS == "linux"
}

func installerName() string {
	if useChroot() {
		if chrootdb.CanInstall() {
			return installerChroot
		}
		return installerNone
	}
	if redisinstall.CanInstall() {
		return installerBundle
	}
	return installerNone
}

func targetName() string {
	if useChroot() {
		return chrootdb.TargetName()
	}
	return redisinstall.TargetName()
}

// StatusHandler 获取 Redis 连接状态 - POST /api/redis/status
func StatusHandler(c *gin.Context) {
	cfg := configutil.GetRedisConfig()
	available := cfg.Open && redisutil.CheckConnect()
	result := resultutil.OkResult()
	result.Add("open", cfg.Open)
	result.Add("available", available)
	result.Add("host", cfg.Host)
	result.Add("port", cfg.Port)
	result.Add("user", cfg.User)
	bindAddress := strings.TrimSpace(cfg.BindAddress)
	if bindAddress == "" {
		bindAddress = configutil.DefaultRedisBindAddress
	}
	result.Add("bindAddress", bindAddress)
	result.Add("installer", installerName())
	result.Add("target", targetName())

	if useChroot() {
		kind := chrootredis.Kind
		manifest := kind.ReadManifest()
		result.Add("canInstall", chrootdb.CanInstall())
		result.Add("installed", kind.IsInstalled())
		result.Add("serviceActive", kind.ServiceActive())
		result.Add("serviceName", kind.ServiceName)
		result.Add("platform", chrootdb.PlatformName())
		result.Add("arch", chrootdb.ArchName())
		result.Add("installPath", kind.InstallPath())
		result.Add("dataPath", kind.DataPath())
		result.Add("defaultInstallPath", kind.DefaultInstallPath())
		result.Add("defaultDataPath", kind.DefaultDataPath())
		result.Add("credentialsPath", kind.CredentialsFile())
		result.Add("bundleVersion", manifest.BundleVersion)
		result.Add("engineVersion", manifest.EngineVersion)
	} else {
		result.Add("canInstall", redisinstall.CanInstall())
		result.Add("installed", redisinstall.IsInstalled())
		result.Add("serviceActive", false)
		result.Add("serviceName", redisinstall.ServiceName)
		result.Add("platform", redisinstall.PlatformName())
		result.Add("arch", redisinstall.ArchName())
		result.Add("installPath", redisinstall.InstallPath())
		result.Add("dataPath", "")
		result.Add("defaultInstallPath", redisinstall.DefaultInstallPath())
		result.Add("defaultDataPath", "")
		result.Add("credentialsPath", "")
		result.Add("bundleVersion", "")
		result.Add("engineVersion", "")
	}
	result.WriteJSON(c)
}

// CredentialsHandler POST /api/redis/credentials returns the password of the
// installed instance. The credentials file itself is root-only; this endpoint
// sits behind the console login.
func CredentialsHandler(c *gin.Context) {
	cfg := configutil.GetRedisConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("redis管理未开启").WriteJSON(c)
		return
	}
	if !useChroot() {
		resultutil.ErrorResultWithMsg("当前系统的 Redis 安装不提供凭据文件").WriteJSON(c)
		return
	}
	kind := chrootredis.Kind
	credentials, err := kind.ReadCredentials()
	if err != nil {
		// The configuration keeps its own copy, which also covers instances
		// that were not installed by JarMaster.
		if cfg.Password == "" {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		credentials = chrootdb.Credentials{
			User:     kind.DefaultUser,
			Password: cfg.Password,
			Port:     cfg.PortOrDefault(defaultPort),
		}
	}
	result := resultutil.OkResult()
	result.Add("user", credentials.User)
	result.Add("password", credentials.Password)
	result.Add("port", credentials.Port)
	result.Add("credentialsPath", kind.CredentialsFile())
	result.WriteJSON(c)
}

// PasswordHandler POST /api/redis/password rotates requirepass and keeps
// redis.conf, the credentials file and the configuration in sync.
func PasswordHandler(c *gin.Context) {
	cfg := configutil.GetRedisConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("redis管理未开启").WriteJSON(c)
		return
	}
	if !useChroot() {
		resultutil.ErrorResultWithMsg("仅 Linux 的 chroot 安装支持在线修改 Redis 密码").WriteJSON(c)
		return
	}
	paramMap := resultutil.GetParamMap(c)
	password := common.GetString(paramMap, "password")
	if err := chrootredis.ValidatePassword(password); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	host := cfg.HostOrDefault()
	port := cfg.PortOrDefault(defaultPort)
	if err := redisutil.SetRequirePass(host, port, cfg.User, cfg.Password, password); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}

	updated := cfg
	updated.Password = password
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, updated); err != nil {
		resultutil.ErrorResultWithMsg("密码已修改，但保存配置失败: " + err.Error()).WriteJSON(c)
		return
	}
	redisutil.ResetClients()

	result := resultutil.OkResult()
	// Persisting is best effort: the running instance already uses the new
	// password, and the console must say so even if a file could not be written.
	if err := chrootredis.RewriteRequirePass(password); err != nil {
		result.Add("warning", err.Error())
	} else if err := chrootredis.Kind.WriteCredentials(chrootdb.Credentials{
		Password: password,
		Port:     port,
	}); err != nil {
		result.Add("warning", err.Error())
	}
	result.WriteJSON(c)
}

// ServiceHandler POST /api/redis/service runs start, stop or restart against
// the systemd unit registered by the bundle.
func ServiceHandler(c *gin.Context) {
	cfg := configutil.GetRedisConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("redis管理未开启").WriteJSON(c)
		return
	}
	if !useChroot() {
		resultutil.ErrorResultWithMsg("当前系统不支持管理 Redis 服务").WriteJSON(c)
		return
	}
	paramMap := resultutil.GetParamMap(c)
	action := strings.TrimSpace(common.GetString(paramMap, "action"))
	output, err := chrootredis.Kind.ControlService(action)
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}
	redisutil.ResetClients()
	result := resultutil.OkResult()
	result.Add("output", output)
	result.Add("serviceActive", chrootredis.Kind.ServiceActive())
	result.WriteJSON(c)
}

// ConnectionSaveHandler 保存 Redis 侦测地址并重新连接 - POST /api/redis/connection/save
func ConnectionSaveHandler(c *gin.Context) {
	cfg := configutil.GetRedisConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("redis管理未开启").WriteJSON(c)
		return
	}
	paramMap := resultutil.GetParamMap(c)
	host := strings.TrimSpace(common.GetString(paramMap, "host"))
	port := strings.TrimSpace(common.GetString(paramMap, "port"))
	if host == "" {
		resultutil.ErrorResultWithMsg("参数 host 不能为空").WriteJSON(c)
		return
	}
	if port == "" {
		resultutil.ErrorResultWithMsg("参数 port 不能为空").WriteJSON(c)
		return
	}
	if !validPort(port) {
		resultutil.ErrorResultWithMsg("端口必须为 1-65535 之间的数字").WriteJSON(c)
		return
	}

	updated := cfg
	updated.Host = host
	updated.Port = port
	updated.User = strings.TrimSpace(common.GetString(paramMap, "user"))
	// An empty password means "keep the stored one", so the form does not have
	// to echo the secret back.
	if password := common.GetString(paramMap, "password"); password != "" {
		updated.Password = password
	}
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, updated); err != nil {
		resultutil.ErrorResultWithMsg("保存配置失败").WriteJSON(c)
		return
	}
	redisutil.ResetClients()
	if !redisutil.CheckConnect() {
		resultutil.ErrorResultWithMsg("连接失败，请检查地址、端口与密码是否正确").WriteJSON(c)
		return
	}
	result := resultutil.OkResult()
	result.Add("available", true)
	result.Add("host", host)
	result.Add("port", port)
	result.WriteJSON(c)
}

// GetDataBaseInfoHandler 获取16个DB的key数量
// 对应Java GetDataBaseInfoServlet: 返回 RedisDataBaseInfo 列表 {dbIndex, dbName, keyCount}
func GetDataBaseInfoHandler(c *gin.Context) {
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
//
//	list: index, value
//	set: value, newValue
//	zset: value, newValue, newScore
//	hash: hashKey, newHashKey, newValue
func UpdateRowHandler(c *gin.Context) {
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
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
	if !ensureRedisAvailable(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	db := getDB(paramMap)
	redisutil.FlushDB(redisutil.GetClientByDB(db))
	resultutil.OkResult().WriteJSON(c)
}

var _ = strings.TrimSpace
var _ = logutil.Error
var _ = configutil.GetConfigValue
