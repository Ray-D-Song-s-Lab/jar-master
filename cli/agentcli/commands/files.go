package commands

import (
	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterFilesAndConfigs(r *framework.Registry) {
	r.SetGroupSummary("file", "项目文件、独立二进制服务文件、系统文件、Nginx 文件与静态站点文件管理")
	r.SetGroupSummary("config", "Jar/War 项目配置文件管理")
	r.SetGroupSummary("app-config", "JarMaster 全局应用配置管理")

	// ---- 1. Project Files (/api/pfmanage/*) ----
	registerPost(r, postSpec{
		Path:        "file project list",
		Summary:     "列出 Jar/War 项目目录文件",
		Endpoint:    "/api/pfmanage/list",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "子目录前缀"},
			{Name: "search", Type: framework.FlagString, BodyKey: "search", Description: "搜索关键词"},
		},
	})
	registerPost(r, postSpec{
		Path:        "file project get",
		Summary:     "读取 Jar/War 项目文件内容",
		Endpoint:    "/api/pfmanage/detail",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "子目录前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
		},
	})
	r.Register(&framework.Command{
		Path:    "file project download",
		Summary: "下载 Jar/War 项目文件",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "prefix", Type: framework.FlagString, Description: "子目录前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, Description: "文件名"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "本地保存路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/api/pfmanage/download", Transport: "download"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			pid := firstNonEmpty(c.StringFlag("project-id"), argAt(c.Args, 0))
			if pid == "" {
				return nil, framework.UsageError("缺少 projectID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.Download(c.Ctx, "GET", "/api/pfmanage/download", map[string]string{
				"projectID": pid,
				"prefix":    c.StringFlag("prefix"),
				"fileName":  c.StringFlag("file-name"),
			}, nil, firstNonEmpty(c.StringFlag("out"), c.StringFlag("file-name")))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:    "file project upload",
		Summary: "上传文件到 Jar/War 项目目录",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "prefix", Type: framework.FlagString, Description: "子目录前缀"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地文件路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/pfmanage/upload", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			pid := firstNonEmpty(c.StringFlag("project-id"), argAt(c.Args, 0))
			if pid == "" {
				return nil, framework.UsageError("缺少 projectID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.UploadMultipart(c.Ctx, "/api/pfmanage/upload", "file", c.StringFlag("file"), map[string]string{
				"projectID": pid,
				"prefix":    c.StringFlag("prefix"),
			})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:        "file project delete",
		Summary:     "删除 Jar/War 项目文件或目录",
		Endpoint:    "/api/pfmanage/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "子目录前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
		},
	})

	// ---- 2. System Files (/api/system/file/*) ----
	registerFileSuite(r, "file system", "/api/system/file", "系统文件", true, false, false)

	// ---- 3. Nginx Files (/api/nginx/file/*) ----
	registerFileSuite(r, "file nginx", "/api/nginx/file", "Nginx 文件", true, true, true)

	// ---- 4. Static Files (/api/static/file/*) ----
	registerFileSuite(r, "file static", "/api/static/file", "静态站点文件", false, false, false)

	// ---- 5. Project Configs (/api/config/*) ----
	registerPost(r, postSpec{
		Path:        "config list",
		Summary:     "列出项目配置文件",
		Endpoint:    "/api/config/list",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags:       []framework.FlagSpec{{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"}},
	})
	registerPost(r, postSpec{
		Path:        "config get",
		Summary:     "读取项目配置文件内容",
		Endpoint:    "/api/config/detail",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "配置文件名"},
		},
	})
	r.Register(&framework.Command{
		Path:      "config update",
		Summary:   "保存项目配置文件内容",
		AllowBody: true,
		Args:      []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "配置文件名"},
			{Name: "content", Type: framework.FlagString, BodyKey: "fileContent", Description: "文件内容"},
			{Name: "content-file", Type: framework.FlagString, Description: "从本地文件读取内容（- 表示 stdin）"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/config/update", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			if pid := firstNonEmpty(c.StringFlag("project-id"), argAt(c.Args, 0)); pid != "" {
				body["projectID"] = pid
			}
			if content, ok, err := readContentOrFile(c, "content", "content-file"); err != nil {
				return nil, err
			} else if ok {
				body["fileContent"] = content
			}
			data, err := cl.PostJSON(c.Ctx, "/api/config/update", body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:        "config delete",
		Summary:     "删除项目配置文件",
		Endpoint:    "/api/config/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "配置文件名"},
		},
	})
	r.Register(&framework.Command{
		Path:    "config download",
		Summary: "下载项目配置文件",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "file-name", Type: framework.FlagString, Required: true, Description: "配置文件名"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "保存路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/api/config/download", Transport: "download"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			pid := firstNonEmpty(c.StringFlag("project-id"), argAt(c.Args, 0))
			if pid == "" {
				return nil, framework.UsageError("缺少 projectID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.Download(c.Ctx, "GET", "/api/config/download", map[string]string{
				"projectID": pid,
				"fileName":  c.StringFlag("file-name"),
			}, nil, firstNonEmpty(c.StringFlag("out"), c.StringFlag("file-name")))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:    "config upload",
		Summary: "上传项目配置文件",
		Args:    []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		Flags: []framework.FlagSpec{
			{Name: "project-id", Type: framework.FlagString, Description: "项目 ID"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地文件路径"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/config/upload", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			pid := firstNonEmpty(c.StringFlag("project-id"), argAt(c.Args, 0))
			if pid == "" {
				return nil, framework.UsageError("缺少 projectID", "")
			}
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			data, err := cl.UploadMultipart(c.Ctx, "/api/config/upload", "file", c.StringFlag("file"), map[string]string{"projectID": pid})
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:     "config system",
		Summary:  "查询 JarMaster 系统运行环境与配置摘要",
		Endpoint: "/api/config/system",
	})

	// ---- 6. App Config (/api/app/config/*) ----
	registerPost(r, postSpec{
		Path:     "app-config get",
		Summary:  "读取 JarMaster 全局应用配置",
		Endpoint: "/api/app/config/detail",
	})
	registerPost(r, postSpec{
		Path:      "app-config update",
		Summary:   "更新 JarMaster 全局应用配置（通过 --body 或 --body-file）",
		Endpoint:  "/api/app/config/update",
		AllowBody: true,
	})
}

func registerFileSuite(r *framework.Registry, cmdPrefix, apiPrefix, label string, hasRename, hasRoot, hasProgress bool) {
	rootFlag := func(flags []framework.FlagSpec) []framework.FlagSpec {
		if hasRoot {
			return append(flags, framework.FlagSpec{Name: "root", Type: framework.FlagString, BodyKey: "root", Description: "根目录类型 (如 www / certs / conf)"})
		}
		return flags
	}

	registerPost(r, postSpec{
		Path:      cmdPrefix + " list",
		Summary:   "列出" + label + "目录",
		Endpoint:  apiPrefix + "/list",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "search", Type: framework.FlagString, BodyKey: "search", Description: "搜索关键词"},
		}),
	})
	registerPost(r, postSpec{
		Path:      cmdPrefix + " get",
		Summary:   "读取" + label + "内容",
		Endpoint:  apiPrefix + "/detail",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
		}),
	})
	r.Register(&framework.Command{
		Path:      cmdPrefix + " update",
		Summary:   "更新" + label + "文本内容",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
			{Name: "content", Type: framework.FlagString, BodyKey: "fileContent", Description: "文件内容"},
			{Name: "content-file", Type: framework.FlagString, Description: "从本地文件读取内容（- 表示 stdin）"},
		}),
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: apiPrefix + "/update", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			if content, ok, err := readContentOrFile(c, "content", "content-file"); err != nil {
				return nil, err
			} else if ok {
				body["fileContent"] = content
			}
			data, err := cl.PostJSON(c.Ctx, apiPrefix+"/update", body)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:      cmdPrefix + " add",
		Summary:   "在" + label + "目录新建文件或文件夹",
		Endpoint:  apiPrefix + "/add",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "新文件/目录名"},
			{Name: "is-dir", Type: framework.FlagBool, BodyKey: "checkDir", Description: "是否创建目录"},
		}),
	})
	if hasRename {
		registerPost(r, postSpec{
			Path:      cmdPrefix + " rename",
			Summary:   "重命名" + label,
			Endpoint:  apiPrefix + "/rename",
			AllowBody: true,
			Flags: rootFlag([]framework.FlagSpec{
				{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
				{Name: "old-name", Type: framework.FlagString, BodyKey: "oldName", Description: "原文件名"},
				{Name: "new-name", Type: framework.FlagString, BodyKey: "newName", Description: "新文件名"},
			}),
		})
	}
	registerPost(r, postSpec{
		Path:      cmdPrefix + " delete",
		Summary:   "删除" + label + "或目录",
		Endpoint:  apiPrefix + "/delete",
		Dangerous: true,
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, BodyKey: "fileName", Description: "文件名"},
		}),
	})
	r.Register(&framework.Command{
		Path:    cmdPrefix + " download",
		Summary: "下载" + label,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, Required: true, Description: "文件名"},
			{Name: "out", Short: "o", Type: framework.FlagString, Description: "本地保存路径"},
		}),
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: apiPrefix + "/download", Transport: "download"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			q := map[string]string{
				"prefix":   c.StringFlag("prefix"),
				"fileName": c.StringFlag("file-name"),
			}
			if hasRoot {
				q["root"] = c.StringFlag("root")
			}
			data, err := cl.Download(c.Ctx, "GET", apiPrefix+"/download", q, nil, firstNonEmpty(c.StringFlag("out"), c.StringFlag("file-name")))
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	r.Register(&framework.Command{
		Path:    cmdPrefix + " upload",
		Summary: "上传文件到" + label + "目录",
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, Description: "目录路径前缀"},
			{Name: "file", Short: "f", Type: framework.FlagString, Required: true, Description: "本地文件路径"},
		}),
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: apiPrefix + "/upload", Transport: "multipart"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			fields := map[string]string{"prefix": c.StringFlag("prefix")}
			if hasRoot {
				fields["root"] = c.StringFlag("root")
			}
			data, err := cl.UploadMultipart(c.Ctx, apiPrefix+"/upload", "file", c.StringFlag("file"), fields)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
	registerPost(r, postSpec{
		Path:      cmdPrefix + " zip",
		Summary:   "压缩" + label + "目录或文件",
		Endpoint:  apiPrefix + "/zip",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, BodyKey: "fileName", Description: "目标文件/目录名"},
		}),
	})
	registerPost(r, postSpec{
		Path:      cmdPrefix + " unzip",
		Summary:   "解压" + label + "压缩包",
		Endpoint:  apiPrefix + "/unzip",
		AllowBody: true,
		Flags: rootFlag([]framework.FlagSpec{
			{Name: "prefix", Type: framework.FlagString, BodyKey: "prefix", Description: "目录路径前缀"},
			{Name: "file-name", Type: framework.FlagString, BodyKey: "fileName", Description: "压缩包文件名"},
		}),
	})
	if hasProgress {
		registerPost(r, postSpec{
			Path:      cmdPrefix + " progress",
			Summary:   "查询 Nginx 文件压缩/解压异步任务进度",
			Endpoint:  apiPrefix + "/progress",
			AllowBody: true,
			Flags: []framework.FlagSpec{
				{Name: "task-id", Type: framework.FlagString, BodyKey: "taskId", Description: "任务 ID"},
			},
		})
	}
}
