package commands

import (
	"fmt"
	"io"
	"os"
	"strings"

	"jarmaster-go/cli/agentcli/client"
	"jarmaster-go/cli/agentcli/framework"
)

// postSpec defines a declarative POST JSON API command.
type postSpec struct {
	Path        string
	Aliases     []string
	Summary     string
	Description string
	Endpoint    string
	Dangerous   bool
	AllowBody   bool
	Args        []framework.ArgSpec
	ArgBodyKeys []string // Maps positional args[i] -> request body key when not already set
	Flags       []framework.FlagSpec
	Examples    []string
	QuietKey    string
	PostProcess func(data map[string]any) map[string]any
}

func registerPost(r *framework.Registry, spec postSpec) {
	r.Register(&framework.Command{
		Path:        spec.Path,
		Aliases:     spec.Aliases,
		Summary:     spec.Summary,
		Description: spec.Description,
		Dangerous:   spec.Dangerous,
		AllowBody:   spec.AllowBody,
		Args:        spec.Args,
		Flags:       spec.Flags,
		Examples:    spec.Examples,
		Endpoints: []framework.EndpointSpec{
			{Method: "POST", Path: spec.Endpoint, Transport: "json"},
		},
		Run: func(c *framework.Context) (*framework.CommandResult, error) {
			cl, err := client.FromContext(c, true)
			if err != nil {
				return nil, err
			}
			body := c.MergedBody()
			for i, key := range spec.ArgBodyKeys {
				if key != "" && i < len(c.Args) && c.Args[i] != "" {
					if _, exists := body[key]; !exists {
						body[key] = c.Args[i]
					}
				}
			}
			data, err := cl.PostJSON(c.Ctx, spec.Endpoint, body)
			if err != nil {
				return nil, err
			}
			if spec.PostProcess != nil {
				data = spec.PostProcess(data)
			}
			quietVal := ""
			if spec.QuietKey != "" {
				if v, ok := data[spec.QuietKey]; ok && v != nil {
					quietVal = fmt.Sprint(v)
				}
			}
			return &framework.CommandResult{Data: data, QuietValue: quietVal}, nil
		},
	})
}

func readPassword(c *framework.Context, flagName string) (string, error) {
	if c.Global.PasswordStdin || c.BoolFlag("password-stdin") {
		raw, err := io.ReadAll(c.Stdin)
		if err != nil {
			return "", framework.UsageError(fmt.Sprintf("从 stdin 读取密码失败: %v", err), "")
		}
		return strings.TrimRight(string(raw), "\r\n"), nil
	}
	if flagName != "" && c.FlagSet(flagName) {
		return c.StringFlag(flagName), nil
	}
	if c.Global.Password != "" {
		return c.Global.Password, nil
	}
	return "", nil
}

func readContentOrFile(c *framework.Context, contentFlag, fileFlag string) (string, bool, error) {
	if c.FlagSet(fileFlag) {
		p := c.StringFlag(fileFlag)
		var raw []byte
		var err error
		if p == "-" {
			raw, err = io.ReadAll(c.Stdin)
		} else {
			raw, err = os.ReadFile(p)
		}
		if err != nil {
			return "", false, framework.UsageError(fmt.Sprintf("读取文件 %s 失败: %v", p, err), "")
		}
		return string(raw), true, nil
	}
	if c.FlagSet(contentFlag) {
		return c.StringFlag(contentFlag), true, nil
	}
	return "", false, nil
}
