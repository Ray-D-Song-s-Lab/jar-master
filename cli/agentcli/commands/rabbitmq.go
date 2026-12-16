package commands

import "jarmaster-go/cli/agentcli/framework"

func RegisterRabbitMQ(r *framework.Registry) {
	r.SetGroupSummary("rabbitmq", "RabbitMQ 安装、连接配置与 VHost/Queue/Exchange/Binding 管理")

	registerPost(r, postSpec{Path: "rabbitmq status", Summary: "查询 RabbitMQ 状态", Endpoint: "/api/rabbitmq/status"})
	registerSSEInstall(r, sseInstallSpec{
		Path:           "rabbitmq install",
		Summary:        "安装 RabbitMQ（默认消费 SSE 进度）",
		Endpoint:       "/api/rabbitmq/install",
		StreamEndpoint: "/api/rabbitmq/install/stream",
		Flags: []framework.FlagSpec{
			{Name: "install-path", Type: framework.FlagString, BodyKey: "installPath", Description: "安装路径"},
			{Name: "data-path", Type: framework.FlagString, BodyKey: "dataPath", Description: "数据路径"},
			{Name: "conf-path", Type: framework.FlagString, BodyKey: "confPath", Description: "配置路径"},
			{Name: "log-path", Type: framework.FlagString, BodyKey: "logPath", Description: "日志路径"},
			{Name: "port", Type: framework.FlagString, BodyKey: "port", Description: "AMQP 端口"},
			{Name: "management-port", Type: framework.FlagString, BodyKey: "managementPort", Description: "管理端口"},
			{Name: "bind-address", Type: framework.FlagString, BodyKey: "bindAddress", Description: "绑定地址"},
			{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "密码"},
			{Name: "no-stream", Type: framework.FlagBool, Description: "使用非流式安装"},
		},
	})
	registerPost(r, postSpec{Path: "rabbitmq credentials", Summary: "查看 RabbitMQ 连接凭据", Endpoint: "/api/rabbitmq/credentials"})
	registerPost(r, postSpec{
		Path:      "rabbitmq connection-save",
		Summary:   "保存 RabbitMQ 连接配置",
		Endpoint:  "/api/rabbitmq/connection/save",
		AllowBody: true,
	})
	registerPost(r, postSpec{Path: "rabbitmq overview", Summary: "查询 RabbitMQ 集群概览", Endpoint: "/api/rabbitmq/overview"})

	// VHosts
	registerPost(r, postSpec{Path: "rabbitmq vhost list", Summary: "列出所有 VHost", Endpoint: "/api/rabbitmq/vhosts"})
	registerPost(r, postSpec{
		Path:        "rabbitmq vhost save",
		Summary:     "创建或更新 VHost",
		Endpoint:    "/api/rabbitmq/vhosts/save",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "VHost 名称"}},
		ArgBodyKeys: []string{"name"},
		Flags:       []framework.FlagSpec{{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "VHost 名称"}},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq vhost delete",
		Summary:     "删除指定 VHost",
		Endpoint:    "/api/rabbitmq/vhosts/delete",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "VHost 名称"}},
		ArgBodyKeys: []string{"name"},
		Flags:       []framework.FlagSpec{{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "VHost 名称"}},
	})

	// Queues
	registerPost(r, postSpec{
		Path:      "rabbitmq queue list",
		Summary:   "列出队列",
		Endpoint:  "/api/rabbitmq/queues/list",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"}},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq queue get",
		Summary:     "查询队列详情",
		Endpoint:    "/api/rabbitmq/queues/detail",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "队列名"}},
		ArgBodyKeys: []string{"name"},
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "队列名"},
		},
	})
	registerPost(r, postSpec{
		Path:      "rabbitmq queue save",
		Summary:   "创建或更新队列",
		Endpoint:  "/api/rabbitmq/queues/save",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "队列名"},
			{Name: "durable", Type: framework.FlagBool, Default: "true", BodyKey: "durable", Description: "是否持久化"},
		},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq queue delete",
		Summary:     "删除队列",
		Endpoint:    "/api/rabbitmq/queues/delete",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "队列名"}},
		ArgBodyKeys: []string{"name"},
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "队列名"},
		},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq queue purge",
		Summary:     "清空队列中所有消息",
		Endpoint:    "/api/rabbitmq/queues/purge",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "队列名"}},
		ArgBodyKeys: []string{"name"},
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "队列名"},
		},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq queue messages",
		Summary:     "拉取/预览队列中的消息",
		Endpoint:    "/api/rabbitmq/queues/messages",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "队列名"}},
		ArgBodyKeys: []string{"name"},
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "队列名"},
			{Name: "count", Type: framework.FlagInt, Default: "10", BodyKey: "count", Description: "拉取条数"},
		},
	})

	// Exchanges
	registerPost(r, postSpec{
		Path:      "rabbitmq exchange list",
		Summary:   "列出交换机",
		Endpoint:  "/api/rabbitmq/exchanges/list",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"}},
	})
	registerPost(r, postSpec{
		Path:      "rabbitmq exchange save",
		Summary:   "创建或更新交换机",
		Endpoint:  "/api/rabbitmq/exchanges/save",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "交换机名"},
			{Name: "type", Type: framework.FlagString, Default: "direct", BodyKey: "type", Description: "类型 (direct/topic/fanout/headers/x-delayed-message)"},
			{Name: "durable", Type: framework.FlagBool, Default: "true", BodyKey: "durable", Description: "是否持久化"},
		},
	})
	registerPost(r, postSpec{
		Path:        "rabbitmq exchange delete",
		Summary:     "删除交换机",
		Endpoint:    "/api/rabbitmq/exchanges/delete",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "name", Required: false, Description: "交换机名"}},
		ArgBodyKeys: []string{"name"},
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "交换机名"},
		},
	})
	registerPost(r, postSpec{
		Path:      "rabbitmq exchange publish",
		Summary:   "向交换机发布测试消息",
		Endpoint:  "/api/rabbitmq/exchanges/publish",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "exchange", Type: framework.FlagString, BodyKey: "exchange", Description: "交换机名"},
			{Name: "routing-key", Type: framework.FlagString, BodyKey: "routingKey", Description: "路由键"},
			{Name: "payload", Type: framework.FlagString, BodyKey: "payload", Description: "消息内容"},
		},
	})

	// Bindings
	registerPost(r, postSpec{
		Path:      "rabbitmq binding list",
		Summary:   "列出绑定关系",
		Endpoint:  "/api/rabbitmq/bindings/list",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"}},
	})
	registerPost(r, postSpec{
		Path:      "rabbitmq binding save",
		Summary:   "新增交换机到队列/交换机的绑定关系",
		Endpoint:  "/api/rabbitmq/bindings/save",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "vhost", Type: framework.FlagString, BodyKey: "vhost", Description: "VHost 名称"},
			{Name: "source", Type: framework.FlagString, BodyKey: "source", Description: "源交换机"},
			{Name: "destination", Type: framework.FlagString, BodyKey: "destination", Description: "目标队列/交换机"},
			{Name: "routing-key", Type: framework.FlagString, BodyKey: "routingKey", Description: "路由键"},
		},
	})
	registerPost(r, postSpec{
		Path:      "rabbitmq binding delete",
		Summary:   "删除绑定关系",
		Endpoint:  "/api/rabbitmq/bindings/delete",
		Dangerous: true,
		AllowBody: true,
	})
}
