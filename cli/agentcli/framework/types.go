package framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Semantic exit codes for AI agents and scripts.
const (
	ExitOK        = 0
	ExitAPI       = 1
	ExitUsage     = 2
	ExitAuth      = 3
	ExitNetwork   = 4
	ExitDangerous = 5
	ExitTimeout   = 6
	ExitConflict  = 7
)

// CLIError represents a structured CLI error with a stable machine-readable code and exit code.
type CLIError struct {
	Code       string         `json:"code"`
	ExitCode   int            `json:"exitCode"`
	HTTPStatus int            `json:"httpStatus,omitempty"`
	APICode    int            `json:"apiCode,omitempty"`
	Message    string         `json:"message"`
	Hint       string         `json:"hint,omitempty"`
	Details    map[string]any `json:"details,omitempty"`
}

func (e *CLIError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func UsageError(msg, hint string) *CLIError {
	return &CLIError{Code: "USAGE_ERROR", ExitCode: ExitUsage, Message: msg, Hint: hint}
}

func AuthError(msg, hint string) *CLIError {
	return &CLIError{Code: "AUTH_ERROR", ExitCode: ExitAuth, HTTPStatus: 401, Message: msg, Hint: hint}
}

func NetworkError(msg, hint string) *CLIError {
	return &CLIError{Code: "NETWORK_ERROR", ExitCode: ExitNetwork, Message: msg, Hint: hint}
}

func DangerError(cmdPath string) *CLIError {
	return &CLIError{
		Code:     "DANGEROUS_OPERATION_BLOCKED",
		ExitCode: ExitDangerous,
		Message:  fmt.Sprintf("拒绝执行高危命令 `%s`：缺少 `--yes` 确认参数", cmdPath),
		Hint:     "可先附加 `--dry-run` 预演请求，确认无误后再附加 `--yes`（或设置环境变量 JARMASTER_YES=1）执行",
	}
}

func APIError(httpStatus, apiCode int, msg, hint string) *CLIError {
	exitCode := ExitAPI
	code := "API_ERROR"
	if httpStatus == 401 {
		exitCode = ExitAuth
		code = "AUTH_ERROR"
	} else if httpStatus == 503 || httpStatus == 409 || httpStatus == 423 {
		exitCode = ExitConflict
		code = "CONFLICT_ERROR"
	}
	return &CLIError{
		Code:       code,
		ExitCode:   exitCode,
		HTTPStatus: httpStatus,
		APICode:    apiCode,
		Message:    msg,
		Hint:       hint,
	}
}

func TimeoutError(msg, hint string) *CLIError {
	return &CLIError{Code: "TIMEOUT_ERROR", ExitCode: ExitTimeout, Message: msg, Hint: hint}
}

// FlagType defines the JSON-Schema-friendly type of a CLI flag.
type FlagType string

const (
	FlagString      FlagType = "string"
	FlagInt         FlagType = "integer"
	FlagBool        FlagType = "boolean"
	FlagStringSlice FlagType = "array"
)

// FlagSpec describes a single command flag.
type FlagSpec struct {
	Name        string   `json:"name"`
	Short       string   `json:"short,omitempty"`
	Type        FlagType `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
	BodyKey     string   `json:"bodyKey,omitempty"` // Optional JSON request body field mapped automatically
	QueryKey    string   `json:"queryKey,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
}

// ArgSpec describes a positional argument.
type ArgSpec struct {
	Name        string `json:"name"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description"`
}

// EndpointSpec documents the backend HTTP/SSE/WS endpoint(s) backing a command.
type EndpointSpec struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Transport string `json:"transport,omitempty"` // json | multipart | chunked | download | sse | websocket
}

// TargetInfo identifies which JarMaster server/profile/device handled the command.
type TargetInfo struct {
	Profile string `json:"profile,omitempty"`
	URL     string `json:"url,omitempty"`
	Device  string `json:"device,omitempty"`
}

// GlobalOptions holds global CLI flags shared by all commands.
type GlobalOptions struct {
	URL           string
	Token         string
	Username      string
	Password      string
	PasswordStdin bool
	Profile       string
	Device        string
	Timeout       time.Duration
	Insecure      bool
	JSON          bool
	JSONExplicit  bool
	Pretty        bool
	Raw           bool
	Quiet         bool
	Fields        []string
	Limit         int
	DryRun        bool
	Yes           bool
	StreamNDJSON  bool
	Body          string
	BodyFile      string
}

// CommandResult is returned by a command handler to be rendered by the framework.
type CommandResult struct {
	Data       any
	QuietValue string
	Target     *TargetInfo
	RawOutput  bool // If true, writes Data directly as text in non-JSON mode
}

// Context provides parsed arguments, flags, body, I/O streams, and global options to a command handler.
type Context struct {
	Ctx      context.Context
	Command  *Command
	Registry *Registry
	Global   GlobalOptions
	Args     []string
	Flags    map[string]any
	BodyMap  map[string]any
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	Started  time.Time
	Target   *TargetInfo
}

// StringFlag returns a string flag value (or default/empty).
func (c *Context) StringFlag(name string) string {
	if v, ok := c.Flags[name]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// IntFlag returns an integer flag value (or 0).
func (c *Context) IntFlag(name string) int {
	if v, ok := c.Flags[name]; ok {
		if n, ok := v.(int); ok {
			return n
		}
	}
	return 0
}

// BoolFlag returns a boolean flag value (or false).
func (c *Context) BoolFlag(name string) bool {
	if v, ok := c.Flags[name]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// StringSliceFlag returns a []string flag value.
func (c *Context) StringSliceFlag(name string) []string {
	if v, ok := c.Flags[name]; ok {
		if ss, ok := v.([]string); ok {
			return ss
		}
	}
	return nil
}

// FlagSet reports whether a flag was explicitly provided on the command line.
func (c *Context) FlagSet(name string) bool {
	_, ok := c.Flags[name]
	return ok
}

// MergedBody returns a new map combining --body/--body-file with any explicitly passed flags that declare BodyKey.
func (c *Context) MergedBody() map[string]any {
	out := make(map[string]any, len(c.BodyMap)+len(c.Flags))
	for k, v := range c.BodyMap {
		out[k] = v
	}
	if c.Command != nil {
		for _, f := range c.Command.Flags {
			if f.BodyKey == "" {
				continue
			}
			if val, ok := c.Flags[f.Name]; ok {
				out[f.BodyKey] = val
			}
		}
	}
	return out
}

// EmitProgress writes a structured progress event to stderr (or stdout NDJSON when --stream-ndjson is set).
func (c *Context) EmitProgress(event, message string, extra map[string]any) {
	if c.Global.Quiet {
		return
	}
	if c.Global.StreamNDJSON {
		payload := map[string]any{"event": event, "message": message}
		for k, v := range extra {
			payload[k] = v
		}
		if b, err := json.Marshal(payload); err == nil {
			_, _ = fmt.Fprintln(c.Stdout, string(b))
		}
		return
	}
	if message != "" {
		_, _ = fmt.Fprintf(c.Stderr, "[%s] %s\n", event, message)
	}
}

// Command is a single leaf command or group node in the declarative CLI tree.
type Command struct {
	Path        string                                     `json:"path"`
	Group       string                                     `json:"group,omitempty"`
	Aliases     []string                                   `json:"aliases,omitempty"`
	Summary     string                                     `json:"summary"`
	Description string                                     `json:"description,omitempty"`
	Examples    []string                                   `json:"examples,omitempty"`
	Args        []ArgSpec                                  `json:"args,omitempty"`
	Flags       []FlagSpec                                 `json:"flags,omitempty"`
	Dangerous   bool                                       `json:"dangerous,omitempty"`
	Endpoints   []EndpointSpec                             `json:"endpoints,omitempty"`
	AllowBody   bool                                       `json:"allowBody,omitempty"`
	Run         func(ctx *Context) (*CommandResult, error) `json:"-"`
}
