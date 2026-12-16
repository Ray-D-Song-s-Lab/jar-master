package commands

import "jarmaster-go/cli/agentcli/framework"

func RegisterRedis(r *framework.Registry) {
	r.SetGroupSummary("redis", "Redis 安装、连接配置、服务控制与全量键值操作")

	registerPost(r, postSpec{Path: "redis status", Summary: "查询 Redis 状态", Endpoint: "/api/redis/status"})
	registerSSEInstall(r, sseInstallSpec{
		Path:           "redis install",
		Summary:        "安装 Redis（默认消费 SSE 进度）",
		Endpoint:       "/api/redis/install",
		StreamEndpoint: "/api/redis/install/stream",
		Flags: []framework.FlagSpec{
			{Name: "install-path", Type: framework.FlagString, BodyKey: "installPath", Description: "安装路径"},
			{Name: "data-path", Type: framework.FlagString, BodyKey: "dataPath", Description: "数据目录"},
			{Name: "port", Type: framework.FlagString, BodyKey: "port", Description: "端口"},
			{Name: "listen", Type: framework.FlagString, BodyKey: "listen", Description: "绑定地址"},
			{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "密码"},
			{Name: "no-stream", Type: framework.FlagBool, Description: "使用非流式安装"},
		},
	})
	registerPost(r, postSpec{Path: "redis credentials", Summary: "查看 Redis 连接凭据", Endpoint: "/api/redis/credentials"})
	registerPost(r, postSpec{
		Path:      "redis password",
		Summary:   "修改 Redis 密码",
		Endpoint:  "/api/redis/password",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "新密码"}},
	})
	registerServiceControl(r, "redis service", "/api/redis/service", "Redis")
	registerPost(r, postSpec{
		Path:      "redis connection-save",
		Summary:   "保存外部或本地 Redis 连接配置",
		Endpoint:  "/api/redis/connection/save",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "open", Type: framework.FlagBool, BodyKey: "open", Description: "是否启用"},
			{Name: "host", Type: framework.FlagString, BodyKey: "host", Description: "主机地址"},
			{Name: "port", Type: framework.FlagString, BodyKey: "port", Description: "端口"},
			{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "密码"},
		},
	})

	// Redis Data Operations
	registerPost(r, postSpec{Path: "redis db-info", Summary: "查询 Redis 各数据库键数量信息", Endpoint: "/api/redis/getDataBaseInfo"})
	registerPost(r, postSpec{
		Path:      "redis keys",
		Summary:   "列出指定 DB 的键列表",
		Endpoint:  "/api/redis/getDataBaseKeyList",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "pattern", Type: framework.FlagString, BodyKey: "key", Description: "匹配前缀或模式"},
		},
	})
	registerPost(r, postSpec{
		Path:      "redis key add",
		Summary:   "新增 Redis 键",
		Endpoint:  "/api/redis/addKey",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "type", Type: framework.FlagString, BodyKey: "type", Enum: []string{"string", "hash", "list", "set", "zset"}, Description: "数据类型"},
			{Name: "value", Type: framework.FlagString, BodyKey: "value", Description: "初始值"},
			{Name: "expire", Type: framework.FlagInt, BodyKey: "expire", Description: "过期秒数 (-1 永不过期)"},
		},
	})
	registerPost(r, postSpec{
		Path:        "redis key get",
		Summary:     "查询指定键的值与元数据详情",
		Endpoint:    "/api/redis/getValueDetail",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "key", Required: false, Description: "键名"}},
		ArgBodyKeys: []string{"key"},
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
		},
	})
	registerPost(r, postSpec{
		Path:        "redis key set-string",
		Summary:     "更新 String 类型键的值",
		Endpoint:    "/api/redis/updateStringValue",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "key", Required: false, Description: "键名"}},
		ArgBodyKeys: []string{"key"},
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "value", Type: framework.FlagString, BodyKey: "value", Description: "新值"},
		},
	})
	registerPost(r, postSpec{
		Path:        "redis key delete",
		Summary:     "删除指定 Redis 键",
		Endpoint:    "/api/redis/deleteKey",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "key", Required: false, Description: "键名"}},
		ArgBodyKeys: []string{"key"},
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
		},
	})
	registerPost(r, postSpec{
		Path:        "redis key expire",
		Summary:     "更新 Redis 键过期时间",
		Endpoint:    "/api/redis/updateExpire",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "key", Required: false, Description: "键名"}},
		ArgBodyKeys: []string{"key"},
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "expire", Type: framework.FlagInt, BodyKey: "expire", Description: "过期秒数"},
		},
	})
	registerPost(r, postSpec{
		Path:      "redis row add",
		Summary:   "向 Hash/List/Set/ZSet 键新增元素行",
		Endpoint:  "/api/redis/addRow",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "field", Type: framework.FlagString, BodyKey: "field", Description: "Hash 字段名"},
			{Name: "value", Type: framework.FlagString, BodyKey: "value", Description: "元素值"},
			{Name: "score", Type: framework.FlagString, BodyKey: "score", Description: "ZSet 分值"},
		},
	})
	registerPost(r, postSpec{
		Path:      "redis row update",
		Summary:   "更新 Hash/List/Set/ZSet 键的元素行",
		Endpoint:  "/api/redis/updateRow",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "field", Type: framework.FlagString, BodyKey: "field", Description: "Hash 字段名"},
			{Name: "value", Type: framework.FlagString, BodyKey: "value", Description: "元素值"},
		},
	})
	registerPost(r, postSpec{
		Path:      "redis row delete",
		Summary:   "删除 Hash/List/Set/ZSet 键的元素行",
		Endpoint:  "/api/redis/deleteRow",
		Dangerous: true,
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
			{Name: "key", Type: framework.FlagString, BodyKey: "key", Description: "键名"},
			{Name: "field", Type: framework.FlagString, BodyKey: "field", Description: "Hash 字段名"},
			{Name: "value", Type: framework.FlagString, BodyKey: "value", Description: "元素值"},
		},
	})
	registerPost(r, postSpec{
		Path:      "redis flush-db",
		Summary:   "清空指定 Redis 数据库所有键",
		Endpoint:  "/api/redis/flushDB",
		Dangerous: true,
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "db", Type: framework.FlagInt, Default: "0", BodyKey: "dbIndex", Description: "数据库索引"},
		},
	})
}
