package framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Registry holds all declarative commands and dispatches invocations.
type Registry struct {
	commands      map[string]*Command
	aliases       map[string]string
	groupSummary  map[string]string
	orderedPaths  []string
	topLevelNames map[string]bool
}

func NewRegistry() *Registry {
	return &Registry{
		commands:      make(map[string]*Command),
		aliases:       make(map[string]string),
		groupSummary:  make(map[string]string),
		topLevelNames: make(map[string]bool),
	}
}

// SetGroupSummary registers a human-readable summary for a top-level or nested command group.
func (r *Registry) SetGroupSummary(groupPath, summary string) {
	groupPath = normalizePath(groupPath)
	r.groupSummary[groupPath] = summary
	if parts := strings.Fields(groupPath); len(parts) > 0 {
		r.topLevelNames[parts[0]] = true
	}
}

// Register adds a command to the registry.
func (r *Registry) Register(cmd *Command) {
	cmd.Path = normalizePath(cmd.Path)
	if cmd.Group == "" {
		if parts := strings.Fields(cmd.Path); len(parts) > 0 {
			cmd.Group = parts[0]
		}
	}
	if _, exists := r.commands[cmd.Path]; !exists {
		r.orderedPaths = append(r.orderedPaths, cmd.Path)
	}
	r.commands[cmd.Path] = cmd
	if parts := strings.Fields(cmd.Path); len(parts) > 0 {
		r.topLevelNames[parts[0]] = true
	}
	for _, alias := range cmd.Aliases {
		a := normalizePath(alias)
		r.aliases[a] = cmd.Path
		if parts := strings.Fields(a); len(parts) > 0 {
			r.topLevelNames[parts[0]] = true
		}
	}
}

// HasTopLevel reports whether the first CLI token belongs to this registry.
func (r *Registry) HasTopLevel(token string) bool {
	return r.topLevelNames[token]
}

// AllCommands returns all registered commands in deterministic order.
func (r *Registry) AllCommands() []*Command {
	paths := append([]string(nil), r.orderedPaths...)
	sort.Strings(paths)
	out := make([]*Command, 0, len(paths))
	for _, p := range paths {
		out = append(out, r.commands[p])
	}
	return out
}

// Lookup finds a command by exact path or alias.
func (r *Registry) Lookup(path string) *Command {
	p := normalizePath(path)
	if target, ok := r.aliases[p]; ok {
		p = target
	}
	return r.commands[p]
}

// ChildrenOf returns all commands whose path starts with prefix + " ".
func (r *Registry) ChildrenOf(prefix string) []*Command {
	prefix = normalizePath(prefix)
	var out []*Command
	for _, cmd := range r.AllCommands() {
		if prefix == "" || cmd.Path == prefix || strings.HasPrefix(cmd.Path, prefix+" ") {
			out = append(out, cmd)
		}
	}
	return out
}

func normalizePath(p string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(p)), " ")
}

// Execute parses args, runs the matched command, and renders output.
func (r *Registry) Execute(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	started := time.Now()
	global, rest, helpRequested, parseErr := parseGlobalFlags(args)
	if !global.JSONExplicit {
		if f, ok := stdout.(*os.File); ok && !IsTTY(f) {
			global.JSON = true
		}
	}
	if parseErr != nil {
		return RenderError(stdout, stderr, global, "", parseErr, started)
	}

	if len(rest) == 0 || rest[0] == "help" {
		target := ""
		if len(rest) > 1 {
			target = strings.Join(rest[1:], " ")
		}
		r.RenderHelp(stdout, target)
		return ExitOK
	}

	cmd, cmdRest, prefixMatched := r.matchCommand(rest)
	if helpRequested {
		if cmd != nil {
			r.RenderCommandHelp(stdout, cmd)
		} else {
			r.RenderHelp(stdout, prefixMatched)
		}
		return ExitOK
	}
	if cmd == nil {
		if prefixMatched != "" && len(r.ChildrenOf(prefixMatched)) > 0 {
			// User typed a group name without subcommand.
			if global.JSON {
				return RenderError(stdout, stderr, global, prefixMatched,
					UsageError(fmt.Sprintf("请指定 `%s` 的子命令", prefixMatched),
						fmt.Sprintf("运行 `jarmaster %s --help` 或 `jarmaster schema %s` 查看可用子命令", prefixMatched, prefixMatched)),
					started)
			}
			r.RenderHelp(stdout, prefixMatched)
			return ExitUsage
		}
		return RenderError(stdout, stderr, global, strings.Join(rest, " "),
			UsageError(fmt.Sprintf("未知命令: %s", strings.Join(rest, " ")),
				"运行 `jarmaster --help` 或 `jarmaster schema` 查看全部命令"),
			started)
	}

	flags, posArgs, extraGlobal, cmdHelp, err := parseCommandFlags(cmd, cmdRest, global)
	if err != nil {
		return RenderError(stdout, stderr, extraGlobal, cmd.Path, err, started)
	}
	global = extraGlobal
	if cmdHelp {
		r.RenderCommandHelp(stdout, cmd)
		return ExitOK
	}

	bodyMap, err := loadBodyMap(global, stdin)
	if err != nil {
		return RenderError(stdout, stderr, global, cmd.Path, err, started)
	}

	if err := validateArgsAndFlags(cmd, posArgs, flags); err != nil {
		return RenderError(stdout, stderr, global, cmd.Path, err, started)
	}

	timeout := global.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	c := &Context{
		Ctx:      ctx,
		Command:  cmd,
		Registry: r,
		Global:   global,
		Args:     posArgs,
		Flags:    flags,
		BodyMap:  bodyMap,
		Stdin:    stdin,
		Stdout:   stdout,
		Stderr:   stderr,
		Started:  started,
	}

	// Dry-run guardrail: print planned call and exit 0 without executing.
	if global.DryRun {
		return RenderDryRun(stdout, c)
	}

	// Dangerous operation guardrail: require --yes (or JARMASTER_YES=1).
	if cmd.Dangerous && !global.Yes {
		return RenderError(stdout, stderr, global, cmd.Path, DangerError(cmd.Path), started)
	}

	res, runErr := cmd.Run(c)
	if runErr != nil {
		return RenderError(stdout, stderr, global, cmd.Path, runErr, started)
	}
	if res == nil {
		res = &CommandResult{Data: map[string]any{}}
	}
	if res.Target == nil {
		res.Target = c.Target
	}
	return RenderSuccess(stdout, global, cmd.Path, res, started)
}

func (r *Registry) matchCommand(tokens []string) (*Command, []string, string) {
	// Collect leading non-flag tokens (up to 4 levels deep).
	maxDepth := 0
	for i, tok := range tokens {
		if strings.HasPrefix(tok, "-") {
			break
		}
		maxDepth = i + 1
		if maxDepth >= 4 {
			break
		}
	}
	for depth := maxDepth; depth >= 1; depth-- {
		candidate := strings.Join(tokens[:depth], " ")
		if cmd := r.Lookup(candidate); cmd != nil {
			return cmd, tokens[depth:], cmd.Path
		}
	}
	for depth := maxDepth; depth >= 1; depth-- {
		candidate := strings.Join(tokens[:depth], " ")
		if len(r.ChildrenOf(candidate)) > 0 {
			return nil, tokens[depth:], candidate
		}
	}
	return nil, tokens, ""
}

func defaultGlobalOptions() GlobalOptions {
	g := GlobalOptions{
		URL:      strings.TrimSpace(os.Getenv("JARMASTER_URL")),
		Token:    strings.TrimSpace(os.Getenv("JARMASTER_TOKEN")),
		Username: strings.TrimSpace(os.Getenv("JARMASTER_USERNAME")),
		Password: os.Getenv("JARMASTER_PASSWORD"),
		Profile:  strings.TrimSpace(os.Getenv("JARMASTER_PROFILE")),
		Device:   strings.TrimSpace(os.Getenv("JARMASTER_DEVICE")),
		Yes:      envTruthy("JARMASTER_YES"),
		Insecure: envTruthy("JARMASTER_INSECURE"),
	}
	if rawTimeout := strings.TrimSpace(os.Getenv("JARMASTER_TIMEOUT")); rawTimeout != "" {
		if d, err := time.ParseDuration(rawTimeout); err == nil {
			g.Timeout = d
		} else if secs, err := strconv.Atoi(rawTimeout); err == nil && secs > 0 {
			g.Timeout = time.Duration(secs) * time.Second
		}
	}
	return g
}

func envTruthy(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// FirstCommandToken skips any leading global flags (including their values) and returns
// the first positional command token, or "" if none is found.
func FirstCommandToken(args []string) string {
	g := defaultGlobalOptions()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return ""
		}
		if arg == "-h" || arg == "--help" {
			return "help"
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			consumed, err := consumeGlobalFlag(&g, args, i)
			if err == nil && consumed > 0 {
				i += consumed - 1
				continue
			}
			return arg
		}
		return arg
	}
	return ""
}

func parseGlobalFlags(args []string) (GlobalOptions, []string, bool, error) {
	g := defaultGlobalOptions()
	var rest []string
	help := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			help = true
			continue
		}
		consumed, err := consumeGlobalFlag(&g, args, i)
		if err != nil {
			return g, nil, false, err
		}
		if consumed > 0 {
			i += consumed - 1
			continue
		}
		rest = append(rest, arg)
	}
	return g, rest, help, nil
}

func consumeGlobalFlag(g *GlobalOptions, args []string, idx int) (int, error) {
	arg := args[idx]
	if !strings.HasPrefix(arg, "-") || arg == "-" {
		return 0, nil
	}
	name, val, hasEq := splitFlag(arg)
	nextVal := func() (string, int, error) {
		if hasEq {
			return val, 1, nil
		}
		if idx+1 >= len(args) {
			return "", 0, UsageError(fmt.Sprintf("参数 %s 缺少值", name), "")
		}
		return args[idx+1], 2, nil
	}
	boolVal := func() (bool, int, error) {
		if !hasEq {
			return true, 1, nil
		}
		b, err := strconv.ParseBool(val)
		if err != nil {
			return false, 0, UsageError(fmt.Sprintf("参数 %s 需要布尔值: %s", name, val), "")
		}
		return b, 1, nil
	}

	switch name {
	case "--url":
		v, n, err := nextVal()
		g.URL = v
		return n, err
	case "--token":
		v, n, err := nextVal()
		g.Token = v
		return n, err
	case "--username":
		v, n, err := nextVal()
		g.Username = v
		return n, err
	case "--password":
		v, n, err := nextVal()
		g.Password = v
		return n, err
	case "--password-stdin":
		b, n, err := boolVal()
		g.PasswordStdin = b
		return n, err
	case "--profile":
		v, n, err := nextVal()
		g.Profile = v
		return n, err
	case "--device":
		v, n, err := nextVal()
		g.Device = v
		return n, err
	case "--timeout":
		v, n, err := nextVal()
		if err != nil {
			return 0, err
		}
		d, perr := time.ParseDuration(v)
		if perr != nil {
			if secs, serr := strconv.Atoi(v); serr == nil && secs > 0 {
				d = time.Duration(secs) * time.Second
			} else {
				return 0, UsageError(fmt.Sprintf("无效的 --timeout 值: %s", v), "示例: --timeout 30s 或 --timeout 5m")
			}
		}
		g.Timeout = d
		return n, nil
	case "--insecure":
		b, n, err := boolVal()
		g.Insecure = b
		return n, err
	case "--json":
		b, n, err := boolVal()
		g.JSON = b
		g.JSONExplicit = true
		return n, err
	case "--pretty":
		b, n, err := boolVal()
		g.Pretty = b
		return n, err
	case "--raw":
		b, n, err := boolVal()
		g.Raw = b
		return n, err
	case "--quiet", "-q":
		b, n, err := boolVal()
		g.Quiet = b
		return n, err
	case "--fields":
		v, n, err := nextVal()
		if err != nil {
			return 0, err
		}
		for _, part := range strings.Split(v, ",") {
			if s := strings.TrimSpace(part); s != "" {
				g.Fields = append(g.Fields, s)
			}
		}
		return n, nil
	case "--limit":
		v, n, err := nextVal()
		if err != nil {
			return 0, err
		}
		lim, perr := strconv.Atoi(v)
		if perr != nil || lim < 0 {
			return 0, UsageError(fmt.Sprintf("无效的 --limit 值: %s", v), "")
		}
		g.Limit = lim
		return n, nil
	case "--dry-run":
		b, n, err := boolVal()
		g.DryRun = b
		return n, err
	case "--yes", "-y":
		b, n, err := boolVal()
		g.Yes = b
		return n, err
	case "--stream-ndjson":
		b, n, err := boolVal()
		g.StreamNDJSON = b
		return n, err
	case "--body":
		v, n, err := nextVal()
		g.Body = v
		return n, err
	case "--body-file":
		v, n, err := nextVal()
		g.BodyFile = v
		return n, err
	default:
		return 0, nil
	}
}

func splitFlag(arg string) (string, string, bool) {
	if idx := strings.IndexByte(arg, '='); idx > 0 {
		return arg[:idx], arg[idx+1:], true
	}
	return arg, "", false
}

func parseCommandFlags(cmd *Command, args []string, global GlobalOptions) (map[string]any, []string, GlobalOptions, bool, error) {
	byName := make(map[string]FlagSpec, len(cmd.Flags))
	byShort := make(map[string]FlagSpec)
	for _, f := range cmd.Flags {
		byName["--"+f.Name] = f
		if f.Short != "" {
			byShort["-"+f.Short] = f
		}
	}

	parsed := make(map[string]any)
	var pos []string
	stopFlags := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if stopFlags {
			pos = append(pos, arg)
			continue
		}
		if arg == "--" {
			stopFlags = true
			continue
		}
		if arg == "-h" || arg == "--help" {
			return nil, nil, global, true, nil
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}

		name, val, hasEq := splitFlag(arg)
		spec, ok := byName[name]
		if !ok {
			spec, ok = byShort[name]
		}
		if !ok {
			// Allow global flags anywhere after the subcommand too.
			consumed, err := consumeGlobalFlag(&global, args, i)
			if err != nil {
				return nil, nil, global, false, err
			}
			if consumed > 0 {
				i += consumed - 1
				continue
			}
			return nil, nil, global, false, UsageError(
				fmt.Sprintf("命令 `%s` 不支持参数: %s", cmd.Path, name),
				fmt.Sprintf("运行 `jarmaster %s --help` 或 `jarmaster describe %s` 查看支持的参数", cmd.Path, cmd.Path),
			)
		}

		switch spec.Type {
		case FlagBool:
			if hasEq {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return nil, nil, global, false, UsageError(fmt.Sprintf("参数 --%s 需要布尔值: %s", spec.Name, val), "")
				}
				parsed[spec.Name] = b
			} else {
				parsed[spec.Name] = true
			}
		case FlagInt:
			raw := val
			if !hasEq {
				if i+1 >= len(args) {
					return nil, nil, global, false, UsageError(fmt.Sprintf("参数 --%s 缺少整数值", spec.Name), "")
				}
				i++
				raw = args[i]
			}
			n, err := strconv.Atoi(raw)
			if err != nil {
				return nil, nil, global, false, UsageError(fmt.Sprintf("参数 --%s 需要整数值: %s", spec.Name, raw), "")
			}
			parsed[spec.Name] = n
		case FlagStringSlice:
			raw := val
			if !hasEq {
				if i+1 >= len(args) {
					return nil, nil, global, false, UsageError(fmt.Sprintf("参数 --%s 缺少值", spec.Name), "")
				}
				i++
				raw = args[i]
			}
			existing, _ := parsed[spec.Name].([]string)
			parsed[spec.Name] = append(existing, raw)
		default:
			raw := val
			if !hasEq {
				if i+1 >= len(args) {
					return nil, nil, global, false, UsageError(fmt.Sprintf("参数 --%s 缺少值", spec.Name), "")
				}
				i++
				raw = args[i]
			}
			parsed[spec.Name] = raw
		}
	}

	// Fill defaults for unset flags.
	for _, f := range cmd.Flags {
		if _, set := parsed[f.Name]; set || f.Default == "" {
			continue
		}
		switch f.Type {
		case FlagBool:
			if b, err := strconv.ParseBool(f.Default); err == nil {
				parsed[f.Name] = b
			}
		case FlagInt:
			if n, err := strconv.Atoi(f.Default); err == nil {
				parsed[f.Name] = n
			}
		default:
			parsed[f.Name] = f.Default
		}
	}

	return parsed, pos, global, false, nil
}

func loadBodyMap(global GlobalOptions, stdin io.Reader) (map[string]any, error) {
	if global.Body == "" && global.BodyFile == "" {
		return nil, nil
	}
	var raw []byte
	var err error
	if global.BodyFile != "" {
		if global.BodyFile == "-" {
			raw, err = io.ReadAll(stdin)
		} else {
			raw, err = os.ReadFile(global.BodyFile)
		}
		if err != nil {
			return nil, UsageError(fmt.Sprintf("读取 --body-file 失败: %v", err), "")
		}
	} else {
		raw = []byte(global.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, UsageError(fmt.Sprintf("解析 JSON Body 失败: %v", err), "请确保 --body / --body-file 为合法 JSON 对象")
	}
	return m, nil
}

func validateArgsAndFlags(cmd *Command, posArgs []string, flags map[string]any) error {
	reqArgs := 0
	for _, a := range cmd.Args {
		if a.Required {
			reqArgs++
		}
	}
	if len(posArgs) < reqArgs {
		return UsageError(
			fmt.Sprintf("命令 `%s` 缺少必填位置参数（需要至少 %d 个）", cmd.Path, reqArgs),
			fmt.Sprintf("运行 `jarmaster %s --help` 查看用法", cmd.Path),
		)
	}
	for _, f := range cmd.Flags {
		val, set := flags[f.Name]
		if f.Required && (!set || val == "") {
			return UsageError(
				fmt.Sprintf("命令 `%s` 缺少必填参数 `--%s`", cmd.Path, f.Name),
				fmt.Sprintf("运行 `jarmaster describe %s` 查看参数定义", cmd.Path),
			)
		}
		if set && len(f.Enum) > 0 {
			s := fmt.Sprint(val)
			if !slices.Contains(f.Enum, s) {
				return UsageError(
					fmt.Sprintf("参数 `--%s` 的值 `%s` 不在允许范围内: %s", f.Name, s, strings.Join(f.Enum, ", ")),
					"",
				)
			}
		}
	}
	return nil
}
