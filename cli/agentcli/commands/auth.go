package commands

import (
	"fmt"
	"sort"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterAuth(r *framework.Registry) {
	r.SetGroupSummary("auth", "登录、登出与当前会话查询")
	r.SetGroupSummary("profile", "管理多环境 JarMaster 连接配置")

	r.Register(&framework.Command{
		Path:    "auth login",
		Aliases: []string{"login"},
		Summary: "登录 JarMaster 并保存会话 Token",
		Flags: []framework.FlagSpec{
			{Name: "username", Short: "u", Type: framework.FlagString, Description: "登录用户名（也可用 JARMASTER_USERNAME）"},
			{Name: "password", Short: "p", Type: framework.FlagString, Sensitive: true, Description: "登录密码（推荐改用 --password-stdin 或 JARMASTER_PASSWORD）"},
			{Name: "password-stdin", Type: framework.FlagBool, Description: "从标准输入读取密码"},
			{Name: "save-password", Type: framework.FlagBool, Description: "显式保存密码到 0600 权限的 Profile 文件以支持过期自动重登"},
			{Name: "profile-name", Type: framework.FlagString, Default: "default", Description: "保存到的 Profile 名称"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/auth/login", Transport: "json"}},
		Examples: []string{
			"echo 'admin' | jarmaster auth login --url http://127.0.0.1:8080 -u admin --password-stdin",
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, false)
			if err != nil {
				return nil, err
			}
			username := c.StringFlag("username")
			if username == "" {
				username = cl.Username
			}
			password, err := readPassword(c, "password")
			if err != nil {
				return nil, err
			}
			if username == "" || password == "" {
				return nil, framework.UsageError("用户名或密码不能为空", "通过 -u <user> --password-stdin 或环境变量提供凭据")
			}
			data, err := cl.Login(c.Ctx, username, password)
			if err != nil {
				return nil, err
			}

			profName := c.Global.Profile
			if profName == "" {
				profName = c.StringFlag("profile-name")
			}
			if profName == "" {
				profName = "default"
			}
			store, _ := client.LoadProfileStore()
			prof := store.Profiles[profName]
			if prof == nil {
				prof = &client.Profile{Name: profName}
			}
			prof.URL = cl.BaseURL
			prof.Username = username
			prof.SessionID = cl.Token
			if c.BoolFlag("save-password") {
				prof.Password = password
			}
			store.Profiles[profName] = prof
			store.ActiveProfile = profName
			if err := client.SaveProfileStore(store); err != nil {
				return nil, err
			}
			out := map[string]any{
				"profile":   profName,
				"url":       cl.BaseURL,
				"username":  username,
				"sessionId": data["sessionId"],
			}
			return &framework.CommandResult{Data: out, QuietValue: cl.Token}, nil
		},
	})

	r.Register(&framework.Command{
		Path:      "auth logout",
		Aliases:   []string{"logout"},
		Summary:   "登出当前会话并清除本地缓存 Token",
		Endpoints: []framework.EndpointSpec{{Method: "POST", Path: "/api/auth/logout", Transport: "json"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, false)
			if err != nil {
				return nil, err
			}
			if cl.Token != "" {
				_, _ = cl.PostJSON(c.Ctx, "/api/auth/logout", map[string]any{})
			}
			if cl.Store != nil && cl.ProfileName != "" {
				if prof := cl.Store.Profiles[cl.ProfileName]; prof != nil {
					prof.SessionID = ""
					_ = client.SaveProfileStore(cl.Store)
				}
			}
			return &framework.CommandResult{Data: map[string]any{"loggedOut": true, "profile": cl.ProfileName}}, nil
		},
	})

	registerPost(r, postSpec{
		Path:     "auth me",
		Summary:  "查询当前登录用户信息",
		Endpoint: "/api/auth/me",
		QuietKey: "username",
	})

	// Profile management commands
	r.Register(&framework.Command{
		Path:    "profile list",
		Summary: "列出所有已保存的环境 Profile",
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			store, err := client.LoadProfileStore()
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(store.Profiles))
			for k := range store.Profiles {
				names = append(names, k)
			}
			sort.Strings(names)
			rows := make([]map[string]any, 0, len(names))
			for _, name := range names {
				p := store.Profiles[name]
				rows = append(rows, map[string]any{
					"name":        p.Name,
					"url":         p.URL,
					"username":    p.Username,
					"active":      name == store.ActiveProfile,
					"hasSession":  p.SessionID != "",
					"hasPassword": p.Password != "",
				})
			}
			return &framework.CommandResult{Data: map[string]any{"activeProfile": store.ActiveProfile, "items": rows}}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "profile add",
		Summary: "新增或更新环境 Profile",
		Args:    []framework.ArgSpec{{Name: "name", Required: true, Description: "Profile 名称"}},
		Flags: []framework.FlagSpec{
			{Name: "server-url", Type: framework.FlagString, Required: true, Description: "JarMaster 服务地址"},
			{Name: "username", Short: "u", Type: framework.FlagString, Description: "默认用户名"},
			{Name: "use", Type: framework.FlagBool, Description: "创建后立即设为当前活动 Profile"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			name := c.Args[0]
			u, err := client.NormalizeBaseURL(c.StringFlag("server-url"))
			if err != nil {
				return nil, framework.UsageError(err.Error(), "")
			}
			store, _ := client.LoadProfileStore()
			prof := store.Profiles[name]
			if prof == nil {
				prof = &client.Profile{Name: name}
			}
			prof.URL = u
			if uName := c.StringFlag("username"); uName != "" {
				prof.Username = uName
			}
			store.Profiles[name] = prof
			if c.BoolFlag("use") || store.ActiveProfile == "" {
				store.ActiveProfile = name
			}
			if err := client.SaveProfileStore(store); err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: map[string]any{"name": name, "url": u, "active": store.ActiveProfile == name}}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "profile use",
		Summary: "切换当前活动 Profile",
		Args:    []framework.ArgSpec{{Name: "name", Required: true, Description: "Profile 名称"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			name := c.Args[0]
			store, err := client.LoadProfileStore()
			if err != nil {
				return nil, err
			}
			if _, ok := store.Profiles[name]; !ok {
				return nil, framework.UsageError(fmt.Sprintf("Profile 不存在: %s", name), "运行 `jarmaster profile list` 查看已有配置")
			}
			store.ActiveProfile = name
			if err := client.SaveProfileStore(store); err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: map[string]any{"activeProfile": name}}, nil
		},
	})

	r.Register(&framework.Command{
		Path:      "profile remove",
		Summary:   "删除指定 Profile",
		Dangerous: true,
		Args:      []framework.ArgSpec{{Name: "name", Required: true, Description: "Profile 名称"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			name := c.Args[0]
			store, err := client.LoadProfileStore()
			if err != nil {
				return nil, err
			}
			delete(store.Profiles, name)
			if store.ActiveProfile == name {
				store.ActiveProfile = ""
			}
			if err := client.SaveProfileStore(store); err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: map[string]any{"removed": name}}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "profile show",
		Summary: "查看当前生效的连接目标（含自动发现结果）",
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, false)
			if err != nil {
				return nil, err
			}
			cfgPath, _ := client.ConfigFilePath()
			return &framework.CommandResult{Data: map[string]any{
				"configFile": cfgPath,
				"profile":    cl.ProfileName,
				"url":        cl.BaseURL,
				"device":     cl.DeviceName,
				"username":   cl.Username,
				"hasToken":   cl.Token != "",
			}}, nil
		},
	})
}
