package framework

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// Envelope is the unified JSON output structure for agent consumption.
type Envelope struct {
	OK      bool        `json:"ok"`
	Command string      `json:"command,omitempty"`
	Target  *TargetInfo `json:"target,omitempty"`
	Data    any         `json:"data,omitempty"`
	Meta    *MetaInfo   `json:"meta,omitempty"`
	Error   *CLIError   `json:"error,omitempty"`
}

// MetaInfo holds timing and truncation metadata.
type MetaInfo struct {
	DurationMS int64 `json:"durationMs"`
	Truncated  bool  `json:"truncated,omitempty"`
	Total      int   `json:"total,omitempty"`
}

// IsTTY returns true when f is an interactive terminal.
func IsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// RenderSuccess writes a successful command result and returns ExitOK.
func RenderSuccess(stdout io.Writer, global GlobalOptions, cmdPath string, res *CommandResult, started time.Time) int {
	if global.Quiet {
		if res.QuietValue != "" {
			_, _ = fmt.Fprintln(stdout, res.QuietValue)
		}
		return ExitOK
	}

	data, truncated, total := applyProjection(res.Data, global.Fields, global.Limit)

	if global.Raw {
		writeJSON(stdout, data, global.Pretty)
		return ExitOK
	}
	if global.JSON {
		env := Envelope{
			OK:      true,
			Command: cmdPath,
			Target:  res.Target,
			Data:    data,
			Meta: &MetaInfo{
				DurationMS: time.Since(started).Milliseconds(),
				Truncated:  truncated,
				Total:      total,
			},
		}
		writeJSON(stdout, env, global.Pretty)
		return ExitOK
	}

	if res.RawOutput {
		if s, ok := data.(string); ok {
			_, _ = fmt.Fprint(stdout, s)
			if !strings.HasSuffix(s, "\n") {
				_, _ = fmt.Fprintln(stdout)
			}
			return ExitOK
		}
	}
	renderHuman(stdout, data)
	if truncated {
		_, _ = fmt.Fprintf(stdout, "... (已截断，共 %d 条，可用 --limit 调整)\n", total)
	}
	return ExitOK
}

// RenderError writes a structured error and returns its semantic exit code.
func RenderError(stdout, stderr io.Writer, global GlobalOptions, cmdPath string, err error, started time.Time) int {
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		cliErr = &CLIError{
			Code:     "INTERNAL_ERROR",
			ExitCode: ExitAPI,
			Message:  err.Error(),
		}
	}
	if cliErr.ExitCode == 0 {
		cliErr.ExitCode = ExitAPI
	}
	if global.JSON || global.Raw {
		env := Envelope{
			OK:      false,
			Command: cmdPath,
			Meta:    &MetaInfo{DurationMS: time.Since(started).Milliseconds()},
			Error:   cliErr,
		}
		writeJSON(stdout, env, global.Pretty)
	} else {
		_, _ = fmt.Fprintf(stderr, "错误 [%s]: %s\n", cliErr.Code, cliErr.Message)
		if cliErr.Hint != "" {
			_, _ = fmt.Fprintf(stderr, "提示: %s\n", cliErr.Hint)
		}
	}
	return cliErr.ExitCode
}

// RenderDryRun outputs the planned operation without executing it.
func RenderDryRun(stdout io.Writer, c *Context) int {
	maskedFlags := make(map[string]any, len(c.Flags))
	sensitive := make(map[string]bool)
	for _, f := range c.Command.Flags {
		if f.Sensitive {
			sensitive[f.Name] = true
		}
	}
	for k, v := range c.Flags {
		if sensitive[k] {
			maskedFlags[k] = "***"
		} else {
			maskedFlags[k] = v
		}
	}
	plan := map[string]any{
		"dryRun":    true,
		"command":   c.Command.Path,
		"dangerous": c.Command.Dangerous,
		"endpoints": c.Command.Endpoints,
		"args":      c.Args,
		"flags":     maskedFlags,
		"body":      maskBody(c.MergedBody()),
	}
	return RenderSuccess(stdout, c.Global, c.Command.Path, &CommandResult{Data: plan}, c.Started)
}

func maskBody(m map[string]any) map[string]any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") {
			out[k] = "***"
		} else {
			out[k] = v
		}
	}
	return out
}

func writeJSON(w io.Writer, v any, pretty bool) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	_ = enc.Encode(v)
}

func applyProjection(data any, fields []string, limit int) (any, bool, int) {
	if len(fields) == 0 && limit <= 0 {
		return data, false, 0
	}
	// Normalize via JSON round-trip so structs become map[string]any / []any.
	b, err := json.Marshal(data)
	if err != nil {
		return data, false, 0
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		return data, false, 0
	}
	return projectAny(generic, fields, limit)
}

func projectAny(v any, fields []string, limit int) (any, bool, int) {
	switch val := v.(type) {
	case []any:
		total := len(val)
		truncated := false
		if limit > 0 && len(val) > limit {
			val = val[:limit]
			truncated = true
		}
		if len(fields) > 0 {
			for i, item := range val {
				if m, ok := item.(map[string]any); ok {
					val[i] = pickFields(m, fields)
				}
			}
		}
		return val, truncated, total
	case map[string]any:
		// If the map wraps a standard list field (obj, services, rows, items, list), apply limit/fields to it.
		for _, key := range []string{"obj", "services", "rows", "items", "list", "backups", "points", "keys"} {
			if sub, ok := val[key].([]any); ok {
				projected, truncated, total := projectAny(sub, fields, limit)
				cp := make(map[string]any, len(val))
				for k, orig := range val {
					cp[k] = orig
				}
				cp[key] = projected
				return cp, truncated, total
			}
		}
		if len(fields) > 0 {
			return pickFields(val, fields), false, 0
		}
		return val, false, 0
	case string:
		if limit > 0 {
			lines := strings.Split(val, "\n")
			if len(lines) > limit {
				return strings.Join(lines[len(lines)-limit:], "\n"), true, len(lines)
			}
		}
		return val, false, 0
	default:
		return v, false, 0
	}
}

func pickFields(m map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		if v, ok := m[f]; ok {
			out[f] = v
		}
	}
	return out
}

func renderHuman(w io.Writer, data any) {
	if data == nil {
		_, _ = fmt.Fprintln(w, "OK")
		return
	}
	if s, ok := data.(string); ok {
		_, _ = fmt.Fprintln(w, s)
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		_, _ = fmt.Fprintln(w, data)
		return
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		_, _ = fmt.Fprintln(w, string(b))
		return
	}
	if m, ok := generic.(map[string]any); ok {
		for _, key := range []string{"obj", "services", "rows", "items", "list"} {
			if list, ok := m[key].([]any); ok {
				if renderTable(w, list) {
					return
				}
			}
		}
	}
	if list, ok := generic.([]any); ok {
		if renderTable(w, list) {
			return
		}
	}
	writeJSON(w, generic, true)
}

func renderTable(w io.Writer, items []any) bool {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(w, "(空列表)")
		return true
	}
	first, ok := items[0].(map[string]any)
	if !ok {
		return false
	}
	cols := chooseColumns(first)
	if len(cols) == 0 {
		return false
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(cols, "\t"))
	for _, raw := range items {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		vals := make([]string, len(cols))
		for i, col := range cols {
			vals[i] = formatCell(row[col])
		}
		_, _ = fmt.Fprintln(tw, strings.Join(vals, "\t"))
	}
	_ = tw.Flush()
	return true
}

func chooseColumns(sample map[string]any) []string {
	preferred := []string{
		"projectID", "projectName", "serviceName", "projectStatus", "depolyPort",
		"id", "name", "status", "version", "versionID", "versionName",
		"groupGuid", "groupName", "commandID", "commandName", "deviceID", "deviceName",
		"fileName", "checkDir", "lastModifyDate", "path", "port", "protocol",
		"vhost", "queue", "exchange", "key", "type", "setId", "createdAt",
	}
	var cols []string
	seen := make(map[string]bool)
	for _, k := range preferred {
		if _, ok := sample[k]; ok {
			cols = append(cols, k)
			seen[k] = true
			if len(cols) >= 6 {
				return cols
			}
		}
	}
	keys := make([]string, 0, len(sample))
	for k := range sample {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch sample[k].(type) {
		case map[string]any, []any:
			continue
		}
		cols = append(cols, k)
		if len(cols) >= 6 {
			break
		}
	}
	return cols
}

func formatCell(v any) string {
	if v == nil {
		return "-"
	}
	switch val := v.(type) {
	case string:
		if len(val) > 48 {
			return val[:45] + "..."
		}
		return strings.ReplaceAll(val, "\n", " ")
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%.2f", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(val)
		s := string(b)
		if len(s) > 48 {
			return s[:45] + "..."
		}
		return s
	}
}

// RenderHelp prints top-level or group-level usage help.
func (r *Registry) RenderHelp(w io.Writer, group string) {
	group = normalizePath(group)
	if group == "" {
		_, _ = fmt.Fprintln(w, "JarMaster CLI — 面向 AI Agent 与自动化运维的完整命令行工具")
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "用法:")
		_, _ = fmt.Fprintln(w, "  jarmaster <command> [subcommand] [args] [flags]")
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "业务命令组 (通过 HTTP API 操作本机或远程 JarMaster，无需 root/UAC):")
		groups := make([]string, 0, len(r.groupSummary))
		for g := range r.groupSummary {
			if !strings.Contains(g, " ") {
				groups = append(groups, g)
			}
		}
		sort.Strings(groups)
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		for _, g := range groups {
			_, _ = fmt.Fprintf(tw, "  %s\t%s\n", g, r.groupSummary[g])
		}
		_ = tw.Flush()
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "全局参数:")
		_, _ = fmt.Fprintln(w, "  --url <addr>            JarMaster 服务地址 (或 JARMASTER_URL)")
		_, _ = fmt.Fprintln(w, "  --profile <name>        使用已保存的环境配置 (或 JARMASTER_PROFILE)")
		_, _ = fmt.Fprintln(w, "  --device <id|name>      切换目标远程节点设备 (或 JARMASTER_DEVICE)")
		_, _ = fmt.Fprintln(w, "  --token <sessionId>     指定会话 Bearer Token (或 JARMASTER_TOKEN)")
		_, _ = fmt.Fprintln(w, "  --json / --pretty       结构化 JSON 输出 (非 TTY 自动启用 --json)")
		_, _ = fmt.Fprintln(w, "  --raw / -q,--quiet      原始 data JSON / 仅输出关键值")
		_, _ = fmt.Fprintln(w, "  --fields <a,b>          裁剪输出字段以节省上下文")
		_, _ = fmt.Fprintln(w, "  --limit <n>             限制列表或日志输出条数")
		_, _ = fmt.Fprintln(w, "  --body / --body-file    直接传入 JSON 请求体")
		_, _ = fmt.Fprintln(w, "  --dry-run               预演请求而不实际执行")
		_, _ = fmt.Fprintln(w, "  --yes / -y              确认执行高危操作 (或 JARMASTER_YES=1)")
		_, _ = fmt.Fprintln(w, "  --timeout <dur>         请求超时时间，默认 60s")
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "本机服务端与无头命令 (保留原有行为):")
		_, _ = fmt.Fprintln(w, "  init | install | uninstall | start | stop | restart | migrate | backup-service")
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "提示: AI Agent 可运行 `jarmaster schema` 或 `jarmaster describe <cmd>` 获取完整 JSON Schema。")
		return
	}

	if cmd := r.Lookup(group); cmd != nil {
		r.RenderCommandHelp(w, cmd)
		return
	}

	children := r.ChildrenOf(group)
	_, _ = fmt.Fprintf(w, "命令组: jarmaster %s\n", group)
	if sum := r.groupSummary[group]; sum != "" {
		_, _ = fmt.Fprintf(w, "%s\n", sum)
	}
	_, _ = fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	for _, cmd := range children {
		danger := ""
		if cmd.Dangerous {
			danger = " [高危]"
		}
		_, _ = fmt.Fprintf(tw, "  jarmaster %s\t%s%s\n", cmd.Path, cmd.Summary, danger)
	}
	_ = tw.Flush()
}

// RenderCommandHelp prints detailed help for a single command.
func (r *Registry) RenderCommandHelp(w io.Writer, cmd *Command) {
	_, _ = fmt.Fprintf(w, "jarmaster %s — %s\n", cmd.Path, cmd.Summary)
	if cmd.Description != "" {
		_, _ = fmt.Fprintf(w, "\n%s\n", cmd.Description)
	}
	if cmd.Dangerous {
		_, _ = fmt.Fprintln(w, "\n[高危操作] 执行需附加 --yes（可先使用 --dry-run 预演）。")
	}
	if len(cmd.Args) > 0 {
		_, _ = fmt.Fprintln(w, "\n位置参数:")
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		for _, a := range cmd.Args {
			req := "可选"
			if a.Required {
				req = "必填"
			}
			_, _ = fmt.Fprintf(tw, "  <%s>\t(%s) %s\n", a.Name, req, a.Description)
		}
		_ = tw.Flush()
	}
	if len(cmd.Flags) > 0 {
		_, _ = fmt.Fprintln(w, "\n参数:")
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		for _, f := range cmd.Flags {
			flagLabel := "--" + f.Name
			if f.Short != "" {
				flagLabel = "-" + f.Short + ", " + flagLabel
			}
			meta := string(f.Type)
			if f.Required {
				meta += ", 必填"
			}
			if f.Default != "" {
				meta += ", 默认=" + f.Default
			}
			if len(f.Enum) > 0 {
				meta += ", 可选=" + strings.Join(f.Enum, "|")
			}
			_, _ = fmt.Fprintf(tw, "  %s\t(%s) %s\n", flagLabel, meta, f.Description)
		}
		_ = tw.Flush()
	}
	if len(cmd.Endpoints) > 0 {
		_, _ = fmt.Fprintln(w, "\n对应后端端点:")
		for _, ep := range cmd.Endpoints {
			_, _ = fmt.Fprintf(w, "  %s %s\n", ep.Method, ep.Path)
		}
	}
	if len(cmd.Examples) > 0 {
		_, _ = fmt.Fprintln(w, "\n示例:")
		for _, ex := range cmd.Examples {
			_, _ = fmt.Fprintf(w, "  %s\n", ex)
		}
	}
}

// BuildSchema returns machine-readable schema metadata for all commands or a prefix.
func (r *Registry) BuildSchema(prefix string) map[string]any {
	cmds := r.ChildrenOf(prefix)
	items := make([]map[string]any, 0, len(cmds))
	for _, cmd := range cmds {
		items = append(items, map[string]any{
			"path":      cmd.Path,
			"group":     cmd.Group,
			"summary":   cmd.Summary,
			"dangerous": cmd.Dangerous,
			"endpoints": cmd.Endpoints,
		})
	}
	return map[string]any{
		"prefix":   prefix,
		"count":    len(items),
		"commands": items,
	}
}

// BuildDescribe returns a detailed JSON Schema description for a single command.
func (r *Registry) BuildDescribe(cmd *Command) map[string]any {
	props := make(map[string]any, len(cmd.Flags))
	var required []string
	for _, f := range cmd.Flags {
		prop := map[string]any{
			"type":        string(f.Type),
			"description": f.Description,
		}
		if f.Default != "" {
			prop["default"] = f.Default
		}
		if len(f.Enum) > 0 {
			prop["enum"] = f.Enum
		}
		if f.BodyKey != "" {
			prop["bodyKey"] = f.BodyKey
		}
		if f.Sensitive {
			prop["sensitive"] = true
		}
		props[f.Name] = prop
		if f.Required {
			required = append(required, f.Name)
		}
	}
	return map[string]any{
		"path":        cmd.Path,
		"aliases":     cmd.Aliases,
		"group":       cmd.Group,
		"summary":     cmd.Summary,
		"description": cmd.Description,
		"dangerous":   cmd.Dangerous,
		"allowBody":   cmd.AllowBody,
		"endpoints":   cmd.Endpoints,
		"args":        cmd.Args,
		"examples":    cmd.Examples,
		"flagsSchema": map[string]any{
			"type":       "object",
			"properties": props,
			"required":   required,
		},
	}
}
