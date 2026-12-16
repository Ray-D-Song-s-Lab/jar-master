package commands

import (
	"fmt"
	"net/http"
	"strings"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterAPI(r *framework.Registry) {
	r.SetGroupSummary("api", "通用底层 HTTP/SSE/上传/下载兜底调用")

	r.Register(&framework.Command{
		Path:        "api call",
		Summary:     "直接调用任意 JarMaster 后端 API 端点（兜底能力）",
		Description: "用于调用未来新增或特殊参数的后端端点，自动复用认证、多环境 Profile 与 --device 节点切换。",
		AllowBody:   true,
		Args: []framework.ArgSpec{
			{Name: "method", Required: true, Description: "HTTP 方法 (GET / POST)"},
			{Name: "path", Required: true, Description: "API 路径，如 /api/machine/detail"},
		},
		Flags: []framework.FlagSpec{
			{Name: "query", Type: framework.FlagStringSlice, Description: "Query 参数，格式 key=value（可重复）"},
			{Name: "form", Type: framework.FlagStringSlice, Description: "Multipart 表单字段，格式 key=value（可重复）"},
			{Name: "upload", Type: framework.FlagString, Description: "以 multipart 上传本地文件"},
			{Name: "file-field", Type: framework.FlagString, Default: "file", Description: "multipart 文件字段名"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "将响应流式下载到本地文件"},
			{Name: "sse", Type: framework.FlagBool, Description: "以 SSE 流式消费事件"},
		},
		Examples: []string{
			"jarmaster api call POST /api/machine/detail",
			"jarmaster api call POST /api/project/detail --body '{\"projectID\":\"...\"}'",
			"jarmaster api call GET /api/pfmanage/download --query projectID=1 --query fileName=app.yml -o ./app.yml",
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			method := strings.ToUpper(strings.TrimSpace(c.Args[0]))
			path := strings.TrimSpace(c.Args[1])
			if method != http.MethodGet && method != http.MethodPost {
				return nil, framework.UsageError("仅支持 GET 或 POST 方法: "+method, "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}

			query := parseKVPairs(c.StringSliceFlag("query"))
			body := c.MergedBody()

			if uploadPath := c.StringFlag("upload"); uploadPath != "" {
				fields := parseKVPairs(c.StringSliceFlag("form"))
				data, err := cl.UploadMultipart(c.Ctx, path, c.StringFlag("file-field"), uploadPath, fields)
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			}
			if outPath := c.StringFlag("out"); outPath != "" {
				var reqBody any
				if method == http.MethodPost {
					reqBody = body
				}
				data, err := cl.Download(c.Ctx, method, path, query, reqBody, outPath)
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			}
			if c.BoolFlag("sse") {
				data, err := cl.PostSSE(c.Ctx, path, body, func(ev client.SSEEvent) {
					msg, _ := ev.Data["message"].(string)
					c.EmitProgress(ev.Event, msg, ev.Data)
				})
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			}
			if method == http.MethodGet {
				data, err := cl.GetJSON(c.Ctx, path, query)
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			}
			data, err := cl.PostJSON(c.Ctx, path, body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
}

func parseKVPairs(pairs []string) map[string]string {
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		if idx := strings.IndexByte(p, '='); idx > 0 {
			out[p[:idx]] = p[idx+1:]
		} else if p != "" {
			out[fmt.Sprint(p)] = ""
		}
	}
	return out
}
