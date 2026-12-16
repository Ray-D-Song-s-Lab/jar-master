package commands

import (
	"fmt"
	"strings"
	"time"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterDatabases(r *framework.Registry) {
	r.SetGroupSummary("mysql", "MySQL 安装、服务控制、连接配置与物理/逻辑备份恢复")
	r.SetGroupSummary("postgres", "PostgreSQL 安装、服务控制、连接配置与物理备份恢复")

	registerDBEngine(r, "mysql", "MySQL", false)
	registerDBEngine(r, "postgres", "PostgreSQL", true)
}

func registerDBEngine(r *framework.Registry, engine, label string, hasBundle bool) {
	apiBase := "/api/" + engine
	backupBase := apiBase + "/backup"

	registerPost(r, postSpec{Path: engine + " status", Summary: "查询 " + label + " 状态", Endpoint: apiBase + "/status"})
	registerSSEInstall(r, sseInstallSpec{
		Path:           engine + " install",
		Summary:        "安装 " + label + "（默认流式消费 SSE 安装进度）",
		Endpoint:       apiBase + "/install",
		StreamEndpoint: apiBase + "/install/stream",
		Flags: []framework.FlagSpec{
			{Name: "install-path", Type: framework.FlagString, BodyKey: "installPath", Description: "安装路径"},
			{Name: "data-path", Type: framework.FlagString, BodyKey: "dataPath", Description: "数据目录"},
			{Name: "port", Type: framework.FlagString, BodyKey: "port", Description: "端口"},
			{Name: "listen", Type: framework.FlagString, BodyKey: "listen", Description: "绑定地址"},
			{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "管理员密码"},
			{Name: "no-stream", Type: framework.FlagBool, Description: "使用非流式安装"},
		},
	})
	registerPost(r, postSpec{Path: engine + " credentials", Summary: "查看 " + label + " 连接凭据", Endpoint: apiBase + "/credentials"})
	registerPost(r, postSpec{
		Path:      engine + " password",
		Summary:   "修改 " + label + " 密码",
		Endpoint:  apiBase + "/password",
		AllowBody: true,
		Flags:     []framework.FlagSpec{{Name: "password", Type: framework.FlagString, Sensitive: true, BodyKey: "password", Description: "新密码"}},
	})
	registerPost(r, postSpec{
		Path:      engine + " connection-save",
		Summary:   "保存 " + label + " 连接配置",
		Endpoint:  apiBase + "/connection/save",
		AllowBody: true,
	})
	registerServiceControl(r, engine+" service", apiBase+"/service", label)

	// Backup subcommands
	registerPost(r, postSpec{Path: engine + " backup status", Summary: "查看 " + label + " 备份状态与当前任务", Endpoint: backupBase + "/status"})
	registerPost(r, postSpec{
		Path:      engine + " backup config-save",
		Summary:   "保存 " + label + " 备份策略配置",
		Endpoint:  backupBase + "/config/save",
		AllowBody: true,
	})
	registerPost(r, postSpec{Path: engine + " backup list", Summary: "列出 " + label + " 历史备份集", Endpoint: backupBase + "/list"})

	// Backup run (with --wait)
	r.Register(&framework.Command{
		Path:      engine + " backup run",
		Summary:   "触发 " + label + " 备份任务（支持 --wait 轮询直至完成）",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "type", Type: framework.FlagString, Default: "full", BodyKey: "type", Enum: []string{"full", "incremental"}, Description: "备份类型 (full/incremental)"},
			{Name: "wait", Type: framework.FlagBool, Description: "轮询等待异步备份任务结束"},
			{Name: "wait-timeout", Type: framework.FlagInt, Default: "600", Description: "等待超时秒数"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: backupBase + "/run", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.PostJSON(c.Ctx, backupBase+"/run", c.MergedBody())
			if err != nil {
				return nil, err
			}
			if c.BoolFlag("wait") {
				taskID := extractTaskID(data)
				finalTask, werr := waitBackupTask(c, cl, backupBase+"/task", taskID, c.IntFlag("wait-timeout"))
				if werr != nil {
					return nil, werr
				}
				data["task"] = finalTask
			}
			return &framework.CommandResult{Data: data, QuietValue: extractTaskID(data)}, nil
		},
	})

	registerPost(r, postSpec{
		Path:        engine + " backup task",
		Summary:     "查询 " + label + " 备份/恢复异步任务状态",
		Endpoint:    backupBase + "/task",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "taskId", Required: false, Description: "任务 ID"}},
		ArgBodyKeys: []string{"taskId"},
		Flags:       []framework.FlagSpec{{Name: "task-id", Type: framework.FlagString, BodyKey: "taskId", Description: "任务 ID"}},
	})
	registerPost(r, postSpec{
		Path:      engine + " backup recovery-ack",
		Summary:   "确认并清理 " + label + " 恢复中断状态",
		Endpoint:  backupBase + "/recovery/acknowledge",
		AllowBody: true,
	})
	registerPost(r, postSpec{
		Path:      engine + " backup recovery-retry",
		Summary:   "重试被中断的 " + label + " 恢复任务",
		Endpoint:  backupBase + "/recovery/retry",
		Dangerous: true,
		AllowBody: true,
	})

	// Backup restore (with --wait, Dangerous)
	r.Register(&framework.Command{
		Path:      engine + " backup restore",
		Summary:   "从指定备份集恢复 " + label + " 数据（高危，支持 --wait）",
		Dangerous: true,
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "set-id", Type: framework.FlagString, BodyKey: "setId", Description: "备份集 ID"},
			{Name: "target-time", Type: framework.FlagString, BodyKey: "targetTime", Description: "时间点恢复目标时间 (PITR)"},
			{Name: "wait", Type: framework.FlagBool, Description: "轮询等待恢复任务完成"},
			{Name: "wait-timeout", Type: framework.FlagInt, Default: "600", Description: "等待超时秒数"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: backupBase + "/restore", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.PostJSON(c.Ctx, backupBase+"/restore", c.MergedBody())
			if err != nil {
				return nil, err
			}
			if c.BoolFlag("wait") {
				taskID := extractTaskID(data)
				finalTask, werr := waitBackupTask(c, cl, backupBase+"/task", taskID, c.IntFlag("wait-timeout"))
				if werr != nil {
					return nil, werr
				}
				data["task"] = finalTask
			}
			return &framework.CommandResult{Data: data, QuietValue: extractTaskID(data)}, nil
		},
	})

	registerPost(r, postSpec{
		Path:        engine + " backup delete",
		Summary:     "删除指定 " + label + " 备份集",
		Endpoint:    backupBase + "/delete",
		Dangerous:   true,
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "setId", Required: false, Description: "备份集 ID"}},
		ArgBodyKeys: []string{"setId"},
		Flags:       []framework.FlagSpec{{Name: "set-id", Type: framework.FlagString, BodyKey: "setId", Description: "备份集 ID"}},
	})

	// Backup download
	dlEndpoints := []framework.EndpointSpec{{Method: "POST", Path: backupBase + "/download", Transport: "download"}}
	if hasBundle {
		dlEndpoints = append(dlEndpoints, framework.EndpointSpec{Method: "GET", Path: backupBase + "/download", Transport: "download"})
	}
	r.Register(&framework.Command{
		Path:      engine + " backup download",
		Summary:   "下载 " + label + " 备份文件到本地",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "set-id", Type: framework.FlagString, BodyKey: "setId", Description: "备份集 ID"},
			{Name: "path", Type: framework.FlagString, BodyKey: "path", Description: "备份集内文件相对路径"},
			{Name: "out", Short: "o", Type: framework.FlagString, Required: true, Description: "本地保存路径"},
		},
		Endpoints: dlEndpoints,
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.Download(c.Ctx, "POST", backupBase+"/download", nil, c.MergedBody(), c.StringFlag("out"))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})

	if hasBundle {
		r.Register(&framework.Command{
			Path:    engine + " backup bundle",
			Summary: "下载 PostgreSQL 便携恢复包 (bundle)",
			Flags: []framework.FlagSpec{
				{Name: "set-id", Type: framework.FlagString, Required: true, Description: "备份集 ID"},
				{Name: "out", Short: "o", Type: framework.FlagString, Required: true, Description: "本地保存路径"},
			},
			Endpoints: []framework.EndpointSpec{{Method: "GET", Path: backupBase + "/bundle", Transport: "download"}},
			Run: func(c *framework.Context) (*framework.CommandResult, error) {
				cl, err := client.FromContext(c, true)
				if err != nil {
					return nil, err
				}
				data, err := cl.Download(c.Ctx, "GET", backupBase+"/bundle", map[string]string{
					"setId": c.StringFlag("set-id"),
				}, nil, c.StringFlag("out"))
				if err != nil {
					return nil, err
				}
				return &framework.CommandResult{Data: data}, nil
			},
		})
	}
}

func extractTaskID(data map[string]any) string {
	if id, ok := data["taskId"].(string); ok && id != "" {
		return id
	}
	if task, ok := data["task"].(map[string]any); ok {
		if id, ok := task["id"].(string); ok && id != "" {
			return id
		}
		if id, ok := task["taskId"].(string); ok && id != "" {
			return id
		}
	}
	return ""
}

func waitBackupTask(c *framework.Context, cl *client.Client, taskPath, taskID string, timeoutSecs int) (map[string]any, error) {
	if taskID == "" {
		return nil, nil
	}
	deadline := time.Now().Add(time.Duration(maxInt(timeoutSecs, 30)) * time.Second)
	for time.Now().Before(deadline) {
		resp, err := cl.PostJSON(c.Ctx, taskPath, map[string]any{"taskId": taskID})
		if err != nil {
			return nil, err
		}
		task, _ := resp["task"].(map[string]any)
		if task == nil {
			task = resp
		}
		status := strings.ToLower(fmt.Sprint(task["status"]))
		msg, _ := task["message"].(string)
		c.EmitProgress("task", fmt.Sprintf("task=%s status=%s %s", taskID, status, msg), task)
		switch status {
		case "succeeded", "success", "completed", "done":
			return task, nil
		case "failed", "error", "cancelled", "canceled":
			errMsg, _ := task["error"].(string)
			if errMsg == "" {
				errMsg = msg
			}
			return nil, framework.APIError(200, -1, "备份/恢复任务失败: "+errMsg, "")
		}
		select {
		case <-c.Ctx.Done():
			return nil, framework.TimeoutError("等待备份任务超时", "")
		case <-time.After(2 * time.Second):
		}
	}
	return nil, framework.TimeoutError("等待备份任务超时", fmt.Sprintf("可运行 `jarmaster ... backup task %s` 继续追踪", taskID))
}
