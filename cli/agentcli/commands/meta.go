package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jarmaster-go/cli/agentcli/framework"
	"jarmaster-go/util/versionutil"
)

var embeddedSkillMarkdown string

// SetSkillMarkdown injects the embedded SKILL.md content from the root package.
func SetSkillMarkdown(content string) {
	embeddedSkillMarkdown = content
}

func RegisterMeta(r *framework.Registry) {
	r.SetGroupSummary("schema", "面向 AI Agent 的命令树自省")
	r.SetGroupSummary("describe", "查看单条命令的详细 JSON Schema")
	r.SetGroupSummary("skill", "打印或安装内置 JarMaster Agent Skill (SKILL.md)")
	r.SetGroupSummary("cli-version", "查看 JarMaster CLI 版本信息")

	r.Register(&framework.Command{
		Path:    "schema",
		Summary: "输出全部命令或指定命令组的机器可读 Schema 索引",
		Args:    []framework.ArgSpec{{Name: "prefix", Required: false, Description: "可选命令前缀，如 deploy / mysql"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			prefix := strings.Join(c.Args, " ")
			return &framework.CommandResult{Data: c.Registry.BuildSchema(prefix)}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "describe",
		Summary: "输出单条命令的详细参数 JSON Schema、端点和示例",
		Args:    []framework.ArgSpec{{Name: "command", Required: true, Description: "完整命令路径，如 deploy release"}},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			target := strings.Join(c.Args, " ")
			cmd := c.Registry.Lookup(target)
			if cmd == nil {
				return nil, framework.UsageError(fmt.Sprintf("未找到命令: %s", target), "运行 `jarmaster schema` 查看全部命令")
			}
			return &framework.CommandResult{Data: c.Registry.BuildDescribe(cmd)}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "skill print",
		Summary: "打印内置 JarMaster Agent Skill (SKILL.md) 内容",
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			if embeddedSkillMarkdown == "" {
				return nil, framework.APIError(500, -1, "未嵌入 SKILL.md 内容", "")
			}
			return &framework.CommandResult{Data: embeddedSkillMarkdown, RawOutput: true}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "skill install",
		Summary: "将内置 JarMaster Agent Skill 安装到指定目录",
		Flags: []framework.FlagSpec{
			{Name: "dir", Type: framework.FlagString, Description: "目标 skills 根目录（默认 ~/.agents/skills/jarmaster-cli）"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			if embeddedSkillMarkdown == "" {
				return nil, framework.APIError(500, -1, "未嵌入 SKILL.md 内容", "")
			}
			dir := c.StringFlag("dir")
			if dir == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return nil, err
				}
				dir = filepath.Join(home, ".agents", "skills", "jarmaster-cli")
			}
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, err
			}
			dest := filepath.Join(dir, "SKILL.md")
			if err := os.WriteFile(dest, []byte(embeddedSkillMarkdown), 0644); err != nil {
				return nil, err
			}
			return &framework.CommandResult{Data: map[string]any{"installedTo": dest}, QuietValue: dest}, nil
		},
	})

	r.Register(&framework.Command{
		Path:    "cli-version",
		Aliases: []string{"--version", "-v"},
		Summary: "输出 JarMaster 版本信息",
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			return &framework.CommandResult{
				Data:       map[string]any{"version": versionutil.Current()},
				QuietValue: versionutil.Current(),
			}, nil
		},
	})
}
