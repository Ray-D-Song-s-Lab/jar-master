package commands

import (
	"fmt"
	"strings"
	"time"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterDeployAndVersions(r *framework.Registry) {
	r.SetGroupSummary("deploy", "Jar/War 上传、安装、启停、日志、备份与一键发布")
	r.SetGroupSummary("version", "部署上传历史版本管理与回滚")

	r.Register(&framework.Command{
		Path:    "deploy upload",
		Summary: "自动分片上传 Jar/War 包到指定项目",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地 Jar/War 文件路径"},
			{Name: "chunk-size-mb", Type: framework.FlagInt, Default: "5", Description: "分片大小 (MiB)"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/depoly/upload", Transport: "chunked"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			projectID := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if projectID == "" {
				return nil, framework.UsageError("缺少项目 ID", "通过位置参数或 --id 指定 projectID")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			chunkMB := c.IntFlag("chunk-size-mb")
			if chunkMB <= 0 {
				chunkMB = 5
			}
			data, err := cl.UploadChunked(c.Ctx, "/api/depoly/upload", projectID, c.StringFlag("file"), int64(chunkMB)<<20, func(idx, total int) {
				c.EmitProgress("upload", fmt.Sprintf("分片 %d/%d 已上传", idx, total), map[string]any{"chunk": idx, "total": total})
			})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "deploy upload-pre",
		Summary: "预上传分片（用于替换启动前准备包）",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地 Jar/War 文件路径"},
			{Name: "chunk-size-mb", Type: framework.FlagInt, Default: "5", Description: "分片大小 (MiB)"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/depoly/uploadpre", Transport: "chunked"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			projectID := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if projectID == "" {
				return nil, framework.UsageError("缺少项目 ID", "通过位置参数或 --id 指定 projectID")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			chunkMB := c.IntFlag("chunk-size-mb")
			if chunkMB <= 0 {
				chunkMB = 5
			}
			data, err := cl.UploadChunked(c.Ctx, "/api/depoly/uploadpre", projectID, c.StringFlag("file"), int64(chunkMB)<<20, func(idx, total int) {
				c.EmitProgress("uploadpre", fmt.Sprintf("预上传分片 %d/%d 已完成", idx, total), map[string]any{"chunk": idx, "total": total})
			})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	registerPost(r, postSpec{
		Path:        "deploy install",
		Summary:     "将项目安装为系统服务",
		Endpoint:    "/api/depoly/install",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy start",
		Summary:     "启动项目服务",
		Endpoint:    "/api/depoly/start",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy stop",
		Summary:     "停止项目服务",
		Endpoint:    "/api/depoly/stop",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy uninstall",
		Summary:     "卸载项目系统服务",
		Endpoint:    "/api/depoly/uninstall",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy replace-start",
		Summary:     "使用预上传包替换并重启项目",
		Endpoint:    "/api/depoly/replaceStart",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy info",
		Summary:     "获取项目部署与运行状态详情",
		Endpoint:    "/api/depoly/getProjectInfo",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy logs",
		Summary:     "获取项目实时运行日志",
		Endpoint:    "/api/depoly/getRunningLog",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "lines", Type: framework.FlagInt, BodyKey: "lineCount", Description: "读取行数"},
		},
	})
	registerPost(r, postSpec{
		Path:        "deploy backups",
		Summary:     "列出项目历史备份包",
		Endpoint:    "/api/depoly/getBackUpList",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "deploy recover-backup",
		Summary:     "从指定备份文件恢复项目包",
		Endpoint:    "/api/depoly/recoverBackUp",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "备份文件名"},
		},
	})
	registerPost(r, postSpec{
		Path:        "deploy check-lock",
		Summary:     "检查项目是否正处于部署锁状态",
		Endpoint:    "/api/depoly/checkLock",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})

	// High-level workflow: deploy release
	r.Register(&framework.Command{
		Path:        "deploy release",
		Summary:     "高层工作流：查锁 → 预上传分片 → 替换启动 → 等待就绪",
		Description: "一键完成 Jar/War 发布，适合 AI Agent 自动化发布场景。",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地 Jar/War 文件路径"},
			{Name: "wait", Type: framework.FlagBool, Default: "true", Description: "发布后轮询项目状态直至 Running"},
			{Name: "wait-timeout", Type: framework.FlagInt, Default: "60", Description: "等待就绪超时秒数"},
		},
		Endpoints: []framework.EndpointSpec{
			{Method: "POST", Path: "/api/depoly/checkLock", Transport: "json"},
			{Method: "POST", Path: "/api/depoly/uploadpre", Transport: "chunked"},
			{Method: "POST", Path: "/api/depoly/replaceStart", Transport: "json"},
			{Method: "POST", Path: "/api/depoly/getProjectInfo", Transport: "json"},
		},
		Examples: []string{
			"jarmaster deploy release my-proj-id -f ./target/app.jar --wait",
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			projectID := firstNonEmpty(c.StringFlag("id"), argAt(c.Args, 0))
			if projectID == "" {
				return nil, framework.UsageError("缺少项目 ID", "通过位置参数或 --id 指定 projectID")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			c.EmitProgress("step", "检查部署锁...", nil)
			if _, err := cl.PostJSON(c.Ctx, "/api/depoly/checkLock", map[string]any{"projectID": projectID}); err != nil {
				return nil, err
			}
			c.EmitProgress("step", "开始预上传安装包...", nil)
			uploadData, err := cl.UploadChunked(c.Ctx, "/api/depoly/uploadpre", projectID, c.StringFlag("file"), client.DefaultChunkSize, func(idx, total int) {
				c.EmitProgress("upload", fmt.Sprintf("分片 %d/%d", idx, total), map[string]any{"chunk": idx, "total": total})
			})
			if err != nil {
				return nil, err
			}
			c.EmitProgress("step", "执行替换并启动...", nil)
			startData, err := cl.PostJSON(c.Ctx, "/api/depoly/replaceStart", map[string]any{"projectID": projectID})
			if err != nil {
				return nil, err
			}
			var infoData map[string]any
			if c.BoolFlag("wait") {
				deadline := time.Now().Add(time.Duration(maxInt(c.IntFlag("wait-timeout"), 10)) * time.Second)
				for time.Now().Before(deadline) {
					infoData, err = cl.PostJSON(c.Ctx, "/api/depoly/getProjectInfo", map[string]any{"projectID": projectID})
					if err == nil {
						if st := extractStatus(infoData); strings.EqualFold(st, "Running") {
							break
						}
					}
					select {
					case <-c.Ctx.Done():
						return nil, framework.TimeoutError("等待项目启动超时", "")
					case <-time.After(2 * time.Second):
					}
				}
			}
			return &framework.CommandResult{Data: map[string]any{
				"projectID": projectID,
				"upload":    uploadData,
				"start":     startData,
				"info":      infoData,
			}}, nil
		},
	})

	// Deploy versions
	registerPost(r, postSpec{
		Path:        "version list",
		Summary:     "列出项目的历史上传版本",
		Endpoint:    "/api/depolyversion/list",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "version get",
		Summary:     "查询单个部署版本详情",
		Endpoint:    "/api/depolyversion/detail",
		Args:        []framework.ArgSpec{{Name: "versionID", Required: false, Description: "版本 ID"}},
		ArgBodyKeys: []string{"versionID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "versionID", Description: "版本 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "version update",
		Summary:     "更新版本备注或保留标记",
		Endpoint:    "/api/depolyversion/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "versionID", Required: false, Description: "版本 ID"}},
		ArgBodyKeys: []string{"versionID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "versionID", Description: "版本 ID"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "remark", Description: "备注"},
			{Name: "force-keep", Type: framework.FlagString, Enum: []string{"0", "1"}, BodyKey: "forceKeep", Description: "是否强制保留 (0/1)"},
		},
	})
	registerPost(r, postSpec{
		Path:        "version delete",
		Summary:     "删除部署版本记录及磁盘文件",
		Endpoint:    "/api/depolyversion/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "versionID", Required: false, Description: "版本 ID"}},
		ArgBodyKeys: []string{"versionID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "versionID", Description: "版本 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "version recover",
		Summary:     "将项目文件回滚到指定部署版本",
		Endpoint:    "/api/depolyversion/recover",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "versionID", Required: false, Description: "版本 ID"}},
		ArgBodyKeys: []string{"versionID"},
		Flags:       []framework.FlagSpec{{Name: "id", Type: framework.FlagString, BodyKey: "versionID", Description: "版本 ID"}},
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func argAt(args []string, idx int) string {
	if idx >= 0 && idx < len(args) {
		return args[idx]
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func extractStatus(info map[string]any) string {
	if s, ok := info["projectStatus"].(string); ok {
		return s
	}
	if obj, ok := info["obj"].(map[string]any); ok {
		if s, ok := obj["projectStatus"].(string); ok {
			return s
		}
	}
	return ""
}
