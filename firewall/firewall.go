package firewall

// FireWallService 防火墙服务接口（对应 Java FireWallService 接口）
type FireWallService interface {
	// AddRule 添加防火墙规则
	// name: 规则名称
	// protocol: 协议类型（tcp/udp）
	// port: 端口号
	// action: 动作（allow/deny）
	// 返回值：添加成功返回 true，否则返回 false
	AddRule(name, protocol, port, action string) bool

	// DeleteRule 删除防火墙规则
	// name: 规则名称
	// protocol: 协议类型（tcp/udp）
	// port: 端口号
	// action: 动作（allow/deny）
	// 返回值：删除成功返回 true，否则返回 false
	DeleteRule(name, protocol, port, action string) bool
}
