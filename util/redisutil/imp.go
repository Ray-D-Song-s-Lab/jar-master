package redisutil

import (
	"context"
	"fmt"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/stringutil"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	client   *redis.Client
	redisTag string
	mu       sync.Mutex
	ctx      = context.Background()
)

// getConnect 创建Redis连接池，对应Java的 getConnect
func getConnect(host string, port int, user string, password string) *redis.Client {
	opts := &redis.Options{
		Addr:     fmt.Sprintf("%s:%d", host, port),
		Username: user,
		Password: password,
		DB:       0,
		PoolSize: 20,
	}
	return redis.NewClient(opts)
}

// GetClient 获取Redis客户端（单例模式），对应Java的 getClient
func GetClient() *redis.Client {
	mu.Lock()
	defer mu.Unlock()

	cfg := configutil.GetRedisConfig()
	host := cfg.Host
	port, _ := strconv.Atoi(cfg.Port)
	user := cfg.User
	password := cfg.Password

	tag := fmt.Sprintf("%s|%d|%s|%s", host, port, user, password)

	if stringutil.IsEmpty(redisTag) {
		client = getConnect(host, port, user, password)
		redisTag = tag
		return client
	}

	check := fmt.Sprintf("%s|%d|%s|%s", host, port, user, password)
	if redisTag == check {
		return client
	}

	client = getConnect(host, port, user, password)
	redisTag = tag
	return client
}

// ResetClients 关闭并清空所有缓存的 Redis 客户端，配置变更后需调用
func ResetClients() {
	mu.Lock()
	if client != nil {
		_ = client.Close()
	}
	client = nil
	redisTag = ""
	mu.Unlock()

	clientsMu.Lock()
	for _, c := range clientsByDB {
		if c != nil {
			_ = c.Close()
		}
	}
	clientsByDB = make(map[int]*redis.Client)
	clientsMu.Unlock()
}

// CheckConnect 检查Redis连接是否正常，对应Java的 checkConnect
func CheckConnect() bool {
	c := GetClient()
	if c == nil {
		return false
	}
	_, err := c.Ping(ctx).Result()
	if err != nil {
		logutil.Error("redis checkConnect failed: %v", err)
		return false
	}
	return true
}

// SetRequirePass applies a new password to a running instance with CONFIG SET.
// The connection is passed explicitly rather than taken from the configuration
// because the caller may be rotating a password that is not stored yet, such as
// the one a fresh install generated.
func SetRequirePass(host, port, user, currentPassword, newPassword string) error {
	portNum, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("端口无效: %s", port)
	}
	c := getConnect(host, portNum, user, currentPassword)
	defer c.Close()
	if err := c.ConfigSet(ctx, "requirepass", newPassword).Err(); err != nil {
		return fmt.Errorf("修改 Redis 密码失败: %w", err)
	}
	return nil
}

// clientsByDB 按DB索引缓存的Redis客户端（每个DB独立的连接池，彻底消除SELECT竞态）
var (
	clientsByDB = make(map[int]*redis.Client)
	clientsMu   sync.RWMutex
)

// GetClientByDB 获取指定DB的Redis客户端（独立连接池，Options.DB直接指定）
func GetClientByDB(db int) *redis.Client {
	clientsMu.RLock()
	if c, ok := clientsByDB[db]; ok {
		clientsMu.RUnlock()
		return c
	}
	clientsMu.RUnlock()

	clientsMu.Lock()
	defer clientsMu.Unlock()
	if c, ok := clientsByDB[db]; ok {
		return c
	}
	cfg := configutil.GetRedisConfig()
	host := cfg.Host
	port, _ := strconv.Atoi(cfg.Port)
	opts := &redis.Options{
		Addr:     fmt.Sprintf("%s:%d", host, port),
		Username: cfg.User,
		Password: cfg.Password,
		DB:       db,
		PoolSize: 5,
	}
	c := redis.NewClient(opts)
	clientsByDB[db] = c
	return c
}

// ==================== String 操作 ====================

// SetString 设置字符串值，对应Java的 setString
func SetString(key string, value string, c *redis.Client) bool {
	err := c.Set(ctx, key, value, 0).Err()
	if err != nil {
		logutil.Error("setString() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetString 获取字符串值，对应Java的 getString
func GetString(key string, c *redis.Client) string {
	val, err := c.Get(ctx, key).Result()
	if err != nil {
		logutil.Error("getString() key %s throws:%v", key, err)
		return ""
	}
	return val
}

// DelString 删除字符串键，对应Java的 delString
func DelString(key string, c *redis.Client) bool {
	err := c.Del(ctx, key).Err()
	if err != nil {
		logutil.Error("delString() key %s throws:%v", key, err)
		return false
	}
	return true
}

// ==================== Hash 操作 ====================

// SetHashField 设置Hash单个字段，对应Java的 setHash(String key, String mKey, String mVal, Jedis jedis, Integer db)
func SetHashField(key string, mKey string, mVal string, c *redis.Client) bool {
	err := c.HSet(ctx, key, mKey, mVal).Err()
	if err != nil {
		logutil.Error("setHash() key %s throws:%v", key, err)
		return false
	}
	return true
}

// SetHashAll 批量设置Hash字段，对应Java的 setHash(String key, HashMap<String, String> hashMap, Jedis jedis, Integer db)
func SetHashAll(key string, hashMap map[string]string, c *redis.Client) bool {
	err := c.HSet(ctx, key, hashMap).Err()
	if err != nil {
		logutil.Error("setHash() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetHashField 获取Hash单个字段值，对应Java的 getHash(String key, String mKey, Jedis jedis, Integer db)
func GetHashField(key string, mKey string, c *redis.Client) string {
	val, err := c.HGet(ctx, key, mKey).Result()
	if err != nil {
		logutil.Error("getHash() key %s throws:%v", key, err)
		return ""
	}
	return val
}

// DelHashField 删除Hash字段，对应Java的 delHash
func DelHashField(key string, mKey string, c *redis.Client) bool {
	err := c.HDel(ctx, key, mKey).Err()
	if err != nil {
		logutil.Error("delHash() key %s throws:%v", key, err)
		return false
	}
	return true
}

// SetHashMulti 批量设置Hash多个字段，对应Java的 setHashMulti
func SetHashMulti(key string, m map[string]interface{}, c *redis.Client) bool {
	err := c.HMSet(ctx, key, m).Err()
	if err != nil {
		logutil.Error("setHashMulti() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetHashMulti 批量获取Hash多个字段值，对应Java的 getHashMulti
func GetHashMulti(key string, members []string, c *redis.Client) []string {
	vals, err := c.HMGet(ctx, key, members...).Result()
	if err != nil {
		logutil.Error("getHashMulti() key %s throws:%v", key, err)
		return nil
	}
	result := make([]string, len(vals))
	for i, v := range vals {
		if v != nil {
			result[i] = fmt.Sprint(v)
		}
	}
	return result
}

// GetHashValsAll 获取Hash所有值，对应Java的 getHashValsAll
func GetHashValsAll(key string, c *redis.Client) []string {
	vals, err := c.HVals(ctx, key).Result()
	if err != nil {
		logutil.Error("getHashValsAll() key %s throws:%v", key, err)
		return nil
	}
	return vals
}

// GetHashKeysAll 获取Hash所有键，对应Java的 getHashKeysAll
func GetHashKeysAll(key string, c *redis.Client) []string {
	keys, err := c.HKeys(ctx, key).Result()
	if err != nil {
		logutil.Error("getHashKeysAll() key %s throws:%v", key, err)
		return nil
	}
	return keys
}

// GetHashAll 获取Hash所有字段和值，对应Java的 getHash(String key, Jedis jedis, Integer db)
func GetHashAll(key string, c *redis.Client) map[string]string {
	m, err := c.HGetAll(ctx, key).Result()
	if err != nil {
		logutil.Error("getHash() key %s throws:%v", key, err)
		return nil
	}
	return m
}

// ==================== Sorted Set 操作 ====================

// AddScoreSet 向有序集合添加成员，对应Java的 addScoreSet
func AddScoreSet(key string, mKey string, score float64, c *redis.Client) bool {
	err := c.ZAdd(ctx, key, redis.Z{Score: score, Member: mKey}).Err()
	if err != nil {
		logutil.Error("addScoreSet() key %s throws:%v", key, err)
		return false
	}
	return true
}

// DelScoreSet 从有序集合删除成员，对应Java的 delScoreSet
func DelScoreSet(key string, mKey string, c *redis.Client) bool {
	err := c.ZRem(ctx, key, mKey).Err()
	if err != nil {
		logutil.Error("delScoreSet() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetZset 获取有序集合所有成员及分数，对应Java的 getZset
func GetZset(key string, c *redis.Client) []redis.Z {
	result, err := c.ZRangeWithScores(ctx, key, 0, -1).Result()
	if err != nil {
		logutil.Error("getZset() key %s throws:%v", key, err)
		return nil
	}
	return result
}

// SetZset 向有序集合设置成员分数，对应Java的 setZset
func SetZset(key string, value string, score float64, c *redis.Client) {
	err := c.ZAdd(ctx, key, redis.Z{Score: score, Member: value}).Err()
	if err != nil {
		logutil.Error("setZset() key %s throws:%v", key, err)
	}
}

// ==================== List 操作 ====================

// SetListPush 向列表尾部添加值（支持字符串），对应Java的 setList(String key, Object value, Jedis jedis, Integer db)
func SetListPush(key string, value string, c *redis.Client) bool {
	err := c.RPush(ctx, key, value).Err()
	if err != nil {
		logutil.Error("setList() key %s throws:%v", key, err)
		return false
	}
	return true
}

// SetListIndex 设置列表指定索引的值，对应Java的 setList(String key, long index, String value, Jedis jedis, Integer db)
func SetListIndex(key string, index int64, value string, c *redis.Client) bool {
	err := c.LSet(ctx, key, index, value).Err()
	if err != nil {
		logutil.Error("setList() key %s throws:%v", key, err)
		return false
	}
	return true
}

// SetListAll 批量设置列表值，对应Java的 setList(String key, List<String> list, Jedis jedis, Integer db)
func SetListAll(key string, list []string, c *redis.Client) bool {
	// 先删除旧列表
	c.Del(ctx, key)
	// 批量添加
	values := make([]interface{}, len(list))
	for i, v := range list {
		values[i] = v
	}
	err := c.RPush(ctx, key, values...).Err()
	if err != nil {
		logutil.Error("setList() key %s throws:%v", key, err)
		return false
	}
	return true
}

// DelList 删除列表中匹配的值，对应Java的 delList
func DelList(key string, value string, c *redis.Client) bool {
	err := c.LRem(ctx, key, 0, value).Err()
	if err != nil {
		logutil.Error("delList() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetList 获取列表所有值，对应Java的 getList
func GetList(key string, c *redis.Client) []string {
	vals, err := c.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		logutil.Error("getList() key %s throws:%v", key, err)
		return nil
	}
	return vals
}

// ==================== Set 操作 ====================

// SetSetAdd 向集合添加成员，对应Java的 setSet
func SetSetAdd(key string, value string, c *redis.Client) bool {
	err := c.SAdd(ctx, key, value).Err()
	if err != nil {
		logutil.Error("setSet() key %s throws:%v", key, err)
		return false
	}
	return true
}

// DelSet 从集合删除成员，对应Java的 delSet
func DelSet(key string, value string, c *redis.Client) bool {
	err := c.SRem(ctx, key, value).Err()
	if err != nil {
		logutil.Error("delSet() key %s throws:%v", key, err)
		return false
	}
	return true
}

// GetSet 获取集合所有成员，对应Java的 getSet
func GetSet(key string, c *redis.Client) []string {
	members, err := c.SMembers(ctx, key).Result()
	if err != nil {
		logutil.Error("getSet() key %s throws:%v", key, err)
		return nil
	}
	return members
}

// ==================== 通用操作 ====================

// IsExist 检查键是否存在，对应Java的 isExist
func IsExist(key string, c *redis.Client) bool {
	n, err := c.Exists(ctx, key).Result()
	if err != nil {
		logutil.Error("isExist() key %s throws:%v", key, err)
		return false
	}
	return n > 0
}

// SetExpire 设置键的过期时间（秒），对应Java的 setExpire
func SetExpire(key string, c *redis.Client, expire int64) {
	err := c.Expire(ctx, key, time.Duration(expire)*time.Second).Err()
	if err != nil {
		logutil.Error("setExpire() key %s throws:%v", key, err)
	}
}

// SetPersist 移除键的过期时间，对应Java的 setPersist
func SetPersist(key string, c *redis.Client) {
	err := c.Persist(ctx, key).Err()
	if err != nil {
		logutil.Error("setPersist() key %s throws:%v", key, err)
	}
}

// SetExpireAt 设置键在指定时间戳过期，对应Java的 setExpireAt
func SetExpireAt(key string, c *redis.Client, expire int64) {
	err := c.ExpireAt(ctx, key, time.Unix(expire, 0)).Err()
	if err != nil {
		logutil.Error("setExpireAt() key %s throws:%v", key, err)
	}
}

// GetExpire 获取键的过期时间（秒），对应Java的 getExpire
func GetExpire(key string, c *redis.Client) int64 {
	d, err := c.TTL(ctx, key).Result()
	if err != nil {
		logutil.Error("getExpire() key %s throws:%v", key, err)
		return 0
	}
	// go-redis v9.19+ 对永久键返回 -1ns，不存在返回 -2ns
	// Seconds()/Milliseconds()均为0(int64截断)，直接用底层int64
	if d < 0 {
		return int64(d) // -1(永久) / -2(不存在)
	}
	return int64(d.Seconds())
}

// GetTtl 获取键的TTL（秒），对应Java的 getTtl
func GetTtl(key string, c *redis.Client) int64 {
	d, err := c.TTL(ctx, key).Result()
	if err != nil {
		logutil.Error("getTtl() key %s throws:%v", key, err)
		return 0
	}
	// go-redis v9.19+ 对永久键返回 -1ns，不存在返回 -2ns
	// Seconds()/Milliseconds()均为0(int64截断)，直接用底层int64
	if d < 0 {
		return int64(d) // -1(永久) / -2(不存在)
	}
	return int64(d.Seconds())
}

// GetType 获取键的类型，对应Java的 getType
func GetType(key string, c *redis.Client) string {
	t, err := c.Type(ctx, key).Result()
	if err != nil {
		logutil.Error("getType() key %s throws:%v", key, err)
		return ""
	}
	return t
}

// UpdateKeys 重命名键，对应Java的 updateKeys
func UpdateKeys(c *redis.Client, key string, newKey string) bool {
	err := c.Rename(ctx, key, newKey).Err()
	if err != nil {
		logutil.Error("updateKeys() key %s throws:%v", key, err)
		return false
	}
	return true
}

// DeleteKey 删除键，对应Java的 deleteKey
func DeleteKey(key string, c *redis.Client) {
	err := c.Del(ctx, key).Err()
	if err != nil {
		logutil.Error("deleteKey() key %s throws:%v", key, err)
	}
}

// GetKeys 使用SCAN模式匹配获取键列表，对应Java的 getKeys
func GetKeys(pattern string, c *redis.Client) []string {
	var keys []string
	var cursor uint64 = 0
	for {
		scanKeys, nextCursor, scanErr := c.Scan(ctx, cursor, pattern, 10000).Result()
		if scanErr != nil {
			logutil.Error("getKeys() pattern %s throws:%v", pattern, scanErr)
			return nil
		}
		keys = append(keys, scanKeys...)
		if nextCursor == 0 {
			break
		}
		cursor = nextCursor
	}
	return keys
}

// GetKeyType 获取键类型，对应Java的 getKeyType
func GetKeyType(c *redis.Client, key string) string {
	t, err := c.Type(ctx, key).Result()
	if err != nil {
		logutil.Error("getKeyType() key %s throws:%v", key, err)
		return ""
	}
	return t
}

// GetKeyExpire 获取键过期时间，对应Java的 getKeyExpire
func GetKeyExpire(c *redis.Client, key string) int64 {
	d, err := c.TTL(ctx, key).Result()
	if err != nil {
		logutil.Error("getKeyExpire() key %s throws:%v", key, err)
		return 0
	}
	// go-redis v9.19+ 对永久键返回 -1ns，不存在返回 -2ns
	// Seconds()/Milliseconds()均为0(int64截断)，直接用底层int64
	if d < 0 {
		return int64(d) // -1(永久) / -2(不存在)
	}
	return int64(d.Seconds())
}

// FlushDB 清空当前数据库，对应Java的 flushDB
func FlushDB(c *redis.Client) {
	err := c.FlushDB(ctx).Err()
	if err != nil {
		logutil.Error("flushDB() throws:%v", err)
	}
}
