package commands

import (
	"fmt"
	"time"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterNativeServices(r *framework.Registry) {
	r.SetGroupSummary("native-service", "独立二进制服务部署、版本管理、启停与项目文件管理")

	registerPost(r, postSpec{
		Path:     "native-service list",
		Summary:  "列出所有独立二进制服务",
		Endpoint: "/api/native-services/list",
	})
	registerPost(r, postSpec{
		Path:        "native-service get",
		Summary:     "查询独立二进制服务详情与版本列表",
		Endpoint:    "/api/native-services/detail",
		Args:        []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		ArgBodyKeys: []string{"id"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"}},
	})
	registerPost(r, postSpec{
		Path:      "native-service save",
		Summary:   "创建或更新独立二进制服务配置",
		Endpoint:  "/api/native-services/save",
		AllowBody: true,
		QuietKey:  "id",
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID（留空则新建）"},
			{Name: "name", Type: framework.FlagString, BodyKey: "name", Description: "服务名称"},
			{Name: "args", Type: framework.FlagStringSlice, BodyKey: "args", Description: "启动参数（可重复）"},
			{Name: "auto-start", Type: framework.FlagBool, BodyKey: "autoStart", Description: "是否开机自启"},
			{Name: "health-url", Type: framework.FlagString, BodyKey: "healthURL", Description: "健康检查 URL"},
		},
	})
	registerPost(r, postSpec{
		Path:        "native-service logs",
		Summary:     "获取独立二进制服务运行日志",
		Endpoint:    "/api/native-services/logs",
		Args:        []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		ArgBodyKeys: []string{"id"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"}},
	})

	r.Register(&framework.Command{
		Path:    "native-service upload",
		Summary: "上传二进制可执行文件到指定独立二进制服务",
		Args:    []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "服务 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地二进制文件路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/native-services/upload/:id", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			id := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if id == "" {
				return nil, framework.UsageError("缺少服务 ID", "通过位置参数或 --id 指定 id")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.UploadMultipart(c.Ctx, "/api/native-services/upload/"+id, "file", c.StringFlag("file"), nil)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "native-service action",
		Summary: "执行独立二进制服务操作（deploy/start/stop/restart/rollback/uninstall/recover）",
		Args:    []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"},
			{Name: "action", Type: framework.FlagString, Required: true, BodyKey: "action", Enum: []string{"deploy", "start", "stop", "restart", "rollback", "uninstall", "recover"}, Description: "操作类型"},
			{Name: "version", Type: framework.FlagString, BodyKey: "version", Description: "目标版本 ID（deploy/rollback 时可选）"},
			{Name: "wait", Type: framework.FlagBool, Default: "true", Description: "等待异步操作执行完成"},
			{Name: "wait-timeout", Type: framework.FlagInt, Default: "90", Description: "等待超时秒数"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/native-services/action", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			id := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if id == "" {
				return nil, framework.UsageError("缺少服务 ID", "")
			}
			act := c.StringFlag("action")
			if (act == "stop" || act == "uninstall") && !c.Global.Yes {
				return nil, framework.DangerError("native-service action --action " + act)
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := map[string]any{"id": id, "action": act}
			if v := c.StringFlag("version"); v != "" {
				body["version"] = v
			}
			data, err := cl.PostJSON(c.Ctx, "/api/native-services/action", body)
			if err != nil {
				return nil, err
			}
			if c.BoolFlag("wait") {
				detail, werr := waitNativeServiceIdle(c, cl, id, c.IntFlag("wait-timeout"))
				if werr != nil {
					return nil, werr
				}
				data["detail"] = detail
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	// High-level workflow: native-service release
	r.Register(&framework.Command{
		Path:    "native-service release",
		Summary: "高层工作流：上传二进制新版本并自动部署等待完成",
		Args:    []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "服务 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地二进制文件路径"},
			{Name: "wait-timeout", Type: framework.FlagInt, Default: "90", Description: "等待部署完成超时秒数"},
		},
		Endpoints: []framework.EndpointSpec{
			{Method: "POST", Path: "/api/native-services/upload/:id", Transport: "multipart"},
			{Method: "POST", Path: "/api/native-services/action", Transport: "json"},
			{Method: "POST", Path: "/api/native-services/detail", Transport: "json"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			id := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if id == "" {
				return nil, framework.UsageError("缺少服务 ID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			c.EmitProgress("step", "上传二进制文件...", nil)
			up, err := cl.UploadMultipart(c.Ctx, "/api/native-services/upload/"+id, "file", c.StringFlag("file"), nil)
			if err != nil {
				return nil, err
			}
			verID := ""
			if ver, ok := up["version"].(map[string]any); ok {
				verID, _ = ver["id"].(string)
			}
			c.EmitProgress("step", fmt.Sprintf("触发部署 version=%s ...", verID), nil)
			act, err := cl.PostJSON(c.Ctx, "/api/native-services/action", map[string]any{
				"id":      id,
				"action":  "deploy",
				"version": verID,
			})
			if err != nil {
				return nil, err
			}
			detail, err := waitNativeServiceIdle(c, cl, id, c.IntFlag("wait-timeout"))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: map[string]any{
				"id":      id,
				"upload":  up,
				"action":  act,
				"service": detail,
			}}, nil
		},
	})

	// Native Service Project File Management (5 endpoints, also aliased under `file native-service`)
	registerPost(r, postSpec{
		Path:        "native-service files list",
		Aliases:     []string{"file native-service list"},
		Summary:     "列出独立二进制服务工作目录(DataDir)下的项目文件",
		Endpoint:    "/api/native-services/files/list",
		Args:        []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		ArgBodyKeys: []string{"id"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "相对子目录路径"},
			{Name: "search", Type: framework.FlagString, BodyKey: "search", Description: "文件名模糊搜索"},
		},
	})
	registerPost(r, postSpec{
		Path:        "native-service files get",
		Aliases:     []string{"file native-service get"},
		Summary:     "读取独立二进制服务工作目录下的文本文件内容",
		Endpoint:    "/api/native-services/files/detail",
		Args:        []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		ArgBodyKeys: []string{"id"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "相对子目录路径"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
		},
	})
	r.Register(&framework.Command{
		Path:    "native-service files download",
		Aliases: []string{"file native-service download"},
		Summary: "下载独立二进制服务工作目录下的文件",
		Args:    []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "服务 ID"},
			{Name: "prefix", Type: framework.FlagString, Description: "相对子目录路径"},
			{Name: "file-name", Type: framework.FlagString, Required: true, Description: "文件名"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "本地保存路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/api/native-services/files/download", Transport: "download"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			id := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if id == "" {
				return nil, framework.UsageError("缺少服务 ID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			out := firstNonEmpty(c.StringFlag("out"), c.StringFlag("file-name"))
			data, err := cl.Download(c.Ctx, "GET", "/api/native-services/files/download", map[string]string{
				"id":       id,
				"prefix":   c.StringFlag("prefix"),
				"fileName": c.StringFlag("file-name"),
			}, nil, out)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:    "native-service files upload",
		Aliases: []string{"file native-service upload"},
		Summary: "上传文件到独立二进制服务工作目录(DataDir)",
		Args:    []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "服务 ID"},
			{Name: "prefix", Type: framework.FlagString, Description: "相对子目录路径"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地文件路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/native-services/files/upload", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			id := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if id == "" {
				return nil, framework.UsageError("缺少服务 ID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.UploadMultipart(c.Ctx, "/api/native-services/files/upload", "file", c.StringFlag("file"), map[string]string{
				"id":     id,
				"prefix": c.StringFlag("prefix"),
			})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:        "native-service files delete",
		Aliases:     []string{"file native-service delete"},
		Summary:     "删除独立二进制服务工作目录下的文件或目录",
		Endpoint:    "/api/native-services/files/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "id", Required: false, Description: "服务 ID"}},
		ArgBodyKeys: []string{"id"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "id", Description: "服务 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "相对子目录路径"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件或目录名"},
		},
	})
}

func waitNativeServiceIdle(c *framework.Context, cl *client.Client, id string, timeoutSecs int) (map[string]any, error) {
	deadline := time.Now().Add(time.Duration(maxInt(timeoutSecs, 15)) * time.Second)
	for time.Now().Before(deadline) {
		detail, err := cl.PostJSON(c.Ctx, "/api/native-services/detail", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		svc, _ := detail["service"].(map[string]any)
		last, _ := svc["last"].(map[string]any)
		busy, _ := last["busy"].(bool)
		if !busy {
			if errMsg, _ := last["error"].(string); errMsg != "" {
				return nil, framework.APIError(200, -1, "服务操作失败: "+errMsg, "")
			}
			return detail, nil
		}
		select {
		case <-c.Ctx.Done():
			return nil, framework.TimeoutError("等待独立二进制服务操作超时", "")
		case <-time.After(1500 * time.Millisecond):
		}
	}
	return nil, framework.TimeoutError("等待独立二进制服务操作超时", "运行 `jarmaster native-service get "+id+"` 查看当前状态")
}
