package commands

import (
	"strings"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterOps(r *framework.Registry) {
	r.SetGroupSummary("command", "自定义运维命令管理与执行")
	r.SetGroupSummary("device", "多机远程设备节点管理")
	r.SetGroupSummary("firewall", "系统防火墙端口规则管理")
	r.SetGroupSummary("proxy", "HTTP 反向代理规则管理")
	r.SetGroupSummary("machine", "服务器硬件与资源监控")
	r.SetGroupSummary("metrics", "服务历史 CPU/内存指标查询")
	r.SetGroupSummary("service", "宿主机系统服务列表与启停")
	r.SetGroupSummary("manage", "配置数据 XML 导入与导出")

	// Command
	registerPost(r, postSpec{
		Path:     "command list",
		Summary:  "列出自定义命令",
		Endpoint: "/api/command/list",
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "按项目 ID 过滤"},
		},
	})
	registerPost(r, postSpec{
		Path:        "command get",
		Summary:     "查询命令详情",
		Endpoint:    "/api/command/detail",
		Args:        []framework.ArgSpec{{Name: "commandID", Required: false, Description: "命令 ID"}},
		ArgBodyKeys: []string{"commandID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "commandID", Description: "命令 ID"}},
	})
	registerPost(r, postSpec{
		Path:      "command create",
		Summary:   "新增自定义命令",
		Endpoint:  "/api/command/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "关联项目 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "commandName", Description: "命令名称"},
			{Name: "content", Type: framework.FlagString, BodyKey: "commandContent", Description: "命令内容"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "remark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "command update",
		Summary:     "更新自定义命令",
		Endpoint:    "/api/command/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "commandID", Required: false, Description: "命令 ID"}},
		ArgBodyKeys: []string{"commandID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "commandID", Description: "命令 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "commandName", Description: "命令名称"},
			{Name: "content", Type: framework.FlagString, BodyKey: "commandContent", Description: "命令内容"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "remark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "command delete",
		Summary:     "删除自定义命令",
		Endpoint:    "/api/command/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "commandID", Required: false, Description: "命令 ID"}},
		ArgBodyKeys: []string{"commandID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "commandID", Description: "命令 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "command exec",
		Summary:     "执行自定义命令并返回换行还原后的输出",
		Endpoint:    "/api/command/execute",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "commandID", Required: false, Description: "命令 ID"}},
		ArgBodyKeys: []string{"commandID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "commandID", Description: "命令 ID"}},
		PostProcess: func(data map[string]any) map[string]any {
			if raw, ok := data["obj"].(string); ok {
				data["rawObj"] = raw
				data["output"] = strings.ReplaceAll(raw, "</br>", "\n")
			}
			return data
		},
	})

	// Device
	registerPost(r, postSpec{Path: "device list", Summary: "列出受管远程设备节点", Endpoint: "/api/device/list"})
	registerPost(r, postSpec{
		Path:        "device get",
		Summary:     "查询远程设备详情",
		Endpoint:    "/api/device/detail",
		Args:        []framework.ArgSpec{{Name: "deviceID", Required: false, Description: "设备 ID"}},
		ArgBodyKeys: []string{"deviceID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "deviceID", Description: "设备 ID"}},
	})
	registerPost(r, postSpec{
		Path:      "device create",
		Summary:   "新增远程设备节点",
		Endpoint:  "/api/device/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "deviceName", Description: "设备名称"},
			{Name: "address", Type: framework.FlagString, BodyKey: "deviceVisitAddress", Description: "访问地址，如 http://10.0.0.2:8080"},
			{Name: "user", Type: framework.FlagString, BodyKey: "deviceUserName", Description: "登录用户名"},
			{Name: "pass", Type: framework.FlagString, Sensitive: true, BodyKey: "devicePassword", Description: "登录密码"},
		},
	})
	registerPost(r, postSpec{
		Path:        "device update",
		Summary:     "更新远程设备节点",
		Endpoint:    "/api/device/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "deviceID", Required: false, Description: "设备 ID"}},
		ArgBodyKeys: []string{"deviceID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "deviceID", Description: "设备 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "deviceName", Description: "设备名称"},
			{Name: "address", Type: framework.FlagString, BodyKey: "deviceVisitAddress", Description: "访问地址"},
			{Name: "user", Type: framework.FlagString, BodyKey: "deviceUserName", Description: "登录用户名"},
			{Name: "pass", Type: framework.FlagString, Sensitive: true, BodyKey: "devicePassword", Description: "登录密码"},
		},
	})
	registerPost(r, postSpec{
		Path:        "device delete",
		Summary:     "删除远程设备节点",
		Endpoint:    "/api/device/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "deviceID", Required: false, Description: "设备 ID"}},
		ArgBodyKeys: []string{"deviceID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "deviceID", Description: "设备 ID"}},
	})
	r.Register(&framework.Command{
		Path:      "device check",
		Summary:   "心跳检测目标节点连通性",
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/sp/device/check", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.GetJSON(c.Ctx, "/sp/device/check", nil)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	// Firewall
	registerPost(r, postSpec{
		Path:      "firewall list",
		Summary:   "列出防火墙规则",
		Endpoint:  "/api/firewall/list",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "port", Type: framework.FlagString, BodyKey: "rulePort", Description: "按端口过滤"}},
	})
	registerPost(r, postSpec{
		Path:      "firewall add",
		Summary:   "新增防火墙放行规则",
		Endpoint:  "/api/firewall/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "ruleName", Description: "规则名称"},
			{Name: "port", Type: framework.FlagString, BodyKey: "rulePort", Description: "端口号"},
			{Name: "protocol", Type: framework.FlagString, BodyKey: "ruleProtocol", Default: "tcp", Description: "协议 (tcp/udp)"},
			{Name: "action", Type: framework.FlagString, BodyKey: "ruleAction", Default: "allow", Description: "动作"},
		},
	})
	registerPost(r, postSpec{
		Path:        "firewall delete",
		Summary:     "删除防火墙规则",
		Endpoint:    "/api/firewall/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "ruleID", Required: false, Description: "规则 ID"}},
		ArgBodyKeys: []string{"ruleID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "ruleID", Description: "规则 ID"}},
	})

	// Proxy
	registerPost(r, postSpec{
		Path:      "proxy list",
		Summary:   "列出反向代理规则",
		Endpoint:  "/api/proxy/list",
		AllowBody: true,
	})
	registerPost(r, postSpec{
		Path:        "proxy get",
		Summary:     "查询反向代理规则详情",
		Endpoint:    "/api/proxy/detail",
		Args:        []framework.ArgSpec{{Name: "proxyID", Required: false, Description: "代理 ID"}},
		ArgBodyKeys: []string{"proxyID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "proxyID", Description: "代理 ID"}},
	})
	registerPost(r, postSpec{
		Path:      "proxy create",
		Summary:   "创建反向代理规则",
		Endpoint:  "/api/proxy/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "proxyName", Description: "代理名称"},
			{Name: "route", Type: framework.FlagString, BodyKey: "proxyRoutePattern", Description: "匹配路由前缀"},
			{Name: "target", Type: framework.FlagString, BodyKey: "proxyTargetUrl", Description: "目标上游地址"},
		},
	})
	registerPost(r, postSpec{
		Path:        "proxy update",
		Summary:     "更新反向代理规则",
		Endpoint:    "/api/proxy/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "proxyID", Required: false, Description: "代理 ID"}},
		ArgBodyKeys: []string{"proxyID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "proxyID", Description: "代理 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "proxyName", Description: "代理名称"},
			{Name: "route", Type: framework.FlagString, BodyKey: "proxyRoutePattern", Description: "匹配路由前缀"},
			{Name: "target", Type: framework.FlagString, BodyKey: "proxyTargetUrl", Description: "目标上游地址"},
		},
	})
	registerPost(r, postSpec{
		Path:        "proxy delete",
		Summary:     "删除反向代理规则",
		Endpoint:    "/api/proxy/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "proxyID", Required: false, Description: "代理 ID"}},
		ArgBodyKeys: []string{"proxyID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "proxyID", Description: "代理 ID"}},
	})

	// Machine & Metrics
	registerPost(r, postSpec{Path: "machine detail", Summary: "查看服务器 CPU/内存/磁盘/OS 监控详情", Endpoint: "/api/machine/detail"})
	registerPost(r, postSpec{Path: "machine refresh", Summary: "立即刷新服务器硬件与资源监控数据", Endpoint: "/api/machine/refresh"})
	registerPost(r, postSpec{
		Path:      "metrics history",
		Summary:   "查询服务历史监控指标曲线",
		Endpoint:  "/api/metrics/history",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "service-type", Type: framework.FlagString, BodyKey: "serviceType", Description: "服务类型 (jar/war/native)"},
			{Name: "service-id", Type: framework.FlagString, BodyKey: "serviceID", Description: "服务 ID"},
			{Name: "range", Type: framework.FlagString, BodyKey: "range", Description: "时间窗口，如 1h / 6h / 24h / 7d"},
		},
	})

	// System Services
	registerPost(r, postSpec{
		Path:      "service list",
		Summary:   "列出宿主机系统服务",
		Endpoint:  "/api/service/list",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "search", Type: framework.FlagString, BodyKey: "search", Description: "按服务名过滤"}},
	})
	registerPost(r, postSpec{
		Path:        "service start",
		Summary:     "启动指定系统服务",
		Endpoint:    "/api/service/start",
		Args:        []framework.ArgSpec{{Name: "serviceName", Required: false, Description: "系统服务名"}},
		ArgBodyKeys: []string{"serviceName"},
		Flags:       []framework.FlagSpec{{Name: "name", Type: framework.FlagString, BodyKey: "serviceName", Description: "系统服务名"}},
	})
	registerPost(r, postSpec{
		Path:        "service stop",
		Summary:     "停止指定系统服务",
		Endpoint:    "/api/service/stop",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "serviceName", Required: false, Description: "系统服务名"}},
		ArgBodyKeys: []string{"serviceName"},
		Flags:       []framework.FlagSpec{{Name: "name", Type: framework.FlagString, BodyKey: "serviceName", Description: "系统服务名"}},
	})

	// Manage Export / Import / Read
	r.Register(&framework.Command{
		Path:      "manage export",
		Summary:   "导出 JarMaster 配置数据（传 --out 自动下载 XML）",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "导出后自动下载保存到本地 XML 文件"},
		},
		Endpoints: []framework.EndpointSpec{
			{Method: "POST", Path: "/api/manage/export", Transport: "json"},
			{Method: "GET", Path: "/api/manage/read", Transport: "download"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.PostJSON(c.Ctx, "/api/manage/export", c.MergedBody())
			if err != nil {
				return nil, err
			}
			if outPath := c.StringFlag("out"); outPath != "" {
				fileID, _ := data["obj"].(string)
				if fileID != "" {
					dl, derr := cl.Download(c.Ctx, "GET", "/api/manage/read", map[string]string{"fileid": fileID}, nil, outPath)
					if derr != nil {
						return nil, derr
					}
					data["download"] = dl
				}
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:    "manage read",
		Summary: "按 fileid 下载已导出的配置 XML 文件",
		Args:    []framework.ArgSpec{{Name: "fileid", Required: false, Description: "导出文件 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "fileid", Type: framework.FlagString, Description: "导出文件 ID"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "保存路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/api/manage/read", Transport: "download"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			fileID := firstNonEmpty(c.StringFlag("fileid"), argAt(c.Args, 0))
			if fileID == "" {
				return nil, framework.UsageError("缺少 fileid 参数", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.Download(c.Ctx, "GET", "/api/manage/read", map[string]string{"fileid": fileID}, nil, c.StringFlag("out"))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:      "manage import",
		Summary:   "上传并导入 JarMaster 配置 XML 文件",
		Dangerous: true,
		Flags: []framework.FlagSpec{
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地 XML 文件路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/manage/import", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.UploadMultipart(c.Ctx, "/api/manage/import", "file", c.StringFlag("file"), nil)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
}
