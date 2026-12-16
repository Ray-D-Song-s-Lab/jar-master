package commands

import (
	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterNginx(r *framework.Registry) {
	r.SetGroupSummary("nginx", "Nginx 安装、启停、主配置与站点配置管理")

	registerPost(r, postSpec{Path: "nginx status", Summary: "查询 Nginx 安装与运行状态", Endpoint: "/api/nginx/status"})
	registerSSEInstall(r, sseInstallSpec{
		Path:           "nginx install",
		Summary:        "安装 Nginx（默认流式消费 SSE 安装进度）",
		Endpoint:       "/api/nginx/install",
		StreamEndpoint: "/api/nginx/install/stream",
		Flags: []framework.FlagSpec{
			{Name: "install-path", Type: framework.FlagString, BodyKey: "installPath", Description: "安装路径"},
			{Name: "conf-dir", Type: framework.FlagString, BodyKey: "confDir", Description: "配置目录"},
			{Name: "certs-dir", Type: framework.FlagString, BodyKey: "certsDir", Description: "证书目录"},
			{Name: "www-dir", Type: framework.FlagString, BodyKey: "wwwDir", Description: "站点目录"},
			{Name: "log-dir", Type: framework.FlagString, BodyKey: "logDir", Description: "日志目录"},
			{Name: "port", Type: framework.FlagString, BodyKey: "port", Description: "监听端口"},
			{Name: "no-stream", Type: framework.FlagBool, Description: "使用非流式同步安装接口"},
		},
	})
	registerServiceControl(r, "nginx service", "/api/nginx/service", "Nginx")

	registerPost(r, postSpec{Path: "nginx home-get", Summary: "读取 Nginx 主配置文件 (nginx.conf)", Endpoint: "/api/nginx/home/detail"})
	r.Register(&framework.Command{
		Path:      "nginx home-save",
		Summary:   "保存 Nginx 主配置文件",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "content", Type: framework.FlagString, BodyKey: "content", Description: "配置内容"},
			{Name: "content-file", Type: framework.FlagString, Description: "从本地文件读取配置（- 表示 stdin）"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/nginx/home/save", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			if content, ok, err := readContentOrFile(c, "content", "content-file"); err != nil {
				return nil, err
			} else if ok {
				body["content"] = content
			}
			data, err := cl.PostJSON(c.Ctx, "/api/nginx/home/save", body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	registerPost(r, postSpec{Path: "nginx conf list", Summary: "列出 Nginx 子配置文件", Endpoint: "/api/nginx/conf/list"})
	registerPost(r, postSpec{
		Path:        "nginx conf get",
		Summary:     "读取指定 Nginx 子配置文件",
		Endpoint:    "/api/nginx/conf/detail",
		Args:        []framework.ArgSpec{{Name: "fileName", Required: false, Description: "配置文件名"}},
		ArgBodyKeys: []string{"fileName"},
		Flags:       []framework.FlagSpec{{Name: "file-name", Type: framework.FlagString, BodyKey: "fileName", Description: "配置文件名"}},
	})
	r.Register(&framework.Command{
		Path:      "nginx conf save",
		Summary:   "保存 Nginx 子配置文件",
		AllowBody: true,
		Args:      []framework.ArgSpec{{Name: "fileName", Required: false, Description: "配置文件名"}},
		Flags: []framework.FlagSpec{
			{Name: "file-name", Type: framework.FlagString, BodyKey: "fileName", Description: "配置文件名"},
			{Name: "content", Type: framework.FlagString, BodyKey: "content", Description: "配置内容"},
			{Name: "content-file", Type: framework.FlagString, Description: "从本地文件读取配置（- 表示 stdin）"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/nginx/conf/save", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			if fn := firstNonEmpty(c.StringFlag("file-name"), argAt(c.Args, 0)); fn != "" {
				body["fileName"] = fn
			}
			if content, ok, err := readContentOrFile(c, "content", "content-file"); err != nil {
				return nil, err
			} else if ok {
				body["content"] = content
			}
			data, err := cl.PostJSON(c.Ctx, "/api/nginx/conf/save", body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:        "nginx conf delete",
		Summary:     "删除 Nginx 子配置文件",
		Endpoint:    "/api/nginx/conf/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "fileName", Required: false, Description: "配置文件名"}},
		ArgBodyKeys: []string{"fileName"},
		Flags:       []framework.FlagSpec{{Name: "file-name", Type: framework.FlagString, BodyKey: "fileName", Description: "配置文件名"}},
	})
	registerPost(r, postSpec{Path: "nginx conf test", Summary: "执行 nginx -t 校验配置语法", Endpoint: "/api/nginx/conf/test"})
}

type sseInstallSpec struct {
	Path           string
	Summary        string
	Endpoint       string
	StreamEndpoint string
	Flags          []framework.FlagSpec
}

func registerSSEInstall(r *framework.Registry, spec sseInstallSpec) {
	r.Register(&framework.Command{
		Path:      spec.Path,
		Summary:   spec.Summary,
		AllowBody: true,
		Flags:     spec.Flags,
		Endpoints: []framework.EndpointSpec{
			{Method: "POST", Path: spec.StreamEndpoint, Transport: "sse"},
			{Method: "POST", Path: spec.Endpoint, Transport: "json"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			if c.BoolFlag("no-stream") {
				data, err := cl.PostJSON(c.Ctx, spec.Endpoint, body)
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			}
			data, err := cl.PostSSE(c.Ctx, spec.StreamEndpoint, body, func(ev client.SSEEvent) {
				msg, _ := ev.Data["message"].(string)
				c.EmitProgress(ev.Event, msg, ev.Data)
			})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
}

func registerServiceControl(r *framework.Registry, path, endpoint, label string) {
	r.Register(&framework.Command{
		Path:      path,
		Summary:   "控制 " + label + " 系统服务 (start/stop/restart/reload)",
		AllowBody: true,
		Args:      []framework.ArgSpec{{Name: "action", Required: false, Description: "动作 (start/stop/restart/reload)"}},
		Flags: []framework.FlagSpec{
			{Name: "action", Type: framework.FlagString, BodyKey: "action", Enum: []string{"start", "stop", "restart", "reload"}, Description: "服务动作"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: endpoint, Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			act := firstNonEmpty(c.StringFlag("action"), argAt(c.Args, 0))
			if act == "" {
				return nil, framework.UsageError("缺少服务动作 action", "示例: --action restart")
			}
			if act == "stop" && !c.Global.Yes {
				return nil, framework.DangerError(path + " stop")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			body["action"] = act
			data, err := cl.PostJSON(c.Ctx, endpoint, body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
}
