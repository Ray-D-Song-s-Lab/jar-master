package commands

import (
	"time"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

func RegisterSSH(r *framework.Registry) {
	r.SetGroupSummary("ssh", "通过 JarMaster WebSSH 通道在远程主机执行非交互命令")

	r.Register(&framework.Command{
		Path:      "ssh exec",
		Summary:   "通过 /websocket/ssh 在远程主机执行单次非交互命令",
		Dangerous: true,
		Flags: []framework.FlagSpec{
			{Name: "host", Type: framework.FlagString, Required: true, Description: "SSH 主机地址"},
			{Name: "port", Type: framework.FlagInt, Default: "22", Description: "SSH 端口"},
			{Name: "user", Short: "u", Type: framework.FlagString, Required: true, Description: "SSH 用户名"},
			{Name: "pass", Short: "p", Type: framework.FlagString, Sensitive: true, Description: "SSH 密码（推荐 --password-stdin）"},
			{Name: "password-stdin", Type: framework.FlagBool, Description: "从 stdin 读取 SSH 密码"},
			{Name: "cmd", Short: "c", Type: framework.FlagString, Required: true, Description: "要执行的远程命令"},
			{Name: "idle-ms", Type: framework.FlagInt, Default: "1500", Description: "输出空闲判定结束毫秒数"},
		},
		Endpoints: []framework.EndpointSpec{{Method: "GET", Path: "/websocket/ssh", Transport: "websocket"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			pass, err := readPassword(c, "pass")
			if err != nil {
				return nil, err
			}
			idle := time.Duration(maxInt(c.IntFlag("idle-ms"), 300)) * time.Millisecond
			data, err := cl.ExecWebSocketSSH(c.Ctx, c.StringFlag("host"), c.IntFlag("port"), c.StringFlag("user"), pass, c.StringFlag("cmd"), idle)
			if err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: data}, nil
		},
	})
}
