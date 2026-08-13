package database

import (
	"encoding/json"
	"strings"
	"sync"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// installGates serialises installs per component: unpacking a rootfs and
// running systemd twice at once would fight over the same directories.
var (
	gatesMu      sync.Mutex
	installGates = map[string]chan struct{}{}
)

func installGate(k chrootdb.Kind) chan struct{} {
	gatesMu.Lock()
	defer gatesMu.Unlock()
	gate, ok := installGates[k.Name]
	if !ok {
		gate = make(chan struct{}, 1)
		installGates[k.Name] = gate
	}
	return gate
}

type installEvent struct {
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
	Success bool   `json:"success"`
	Host    string `json:"host,omitempty"`
	Port    string `json:"port,omitempty"`
	User    string `json:"user,omitempty"`
	Error   string `json:"error,omitempty"`
}

// InstallStreamHandler POST /api/{mysql,postgres}/install/stream streams the
// install progress as server-sent events and ends with a "complete" event.
func InstallStreamHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")

		writeEvent := func(event string, value installEvent) {
			data, _ := json.Marshal(value)
			_, _ = c.Writer.Write([]byte("event: " + event + "\ndata: " + string(data) + "\n\n"))
			c.Writer.Flush()
		}

		gate := installGate(k)
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			writeEvent("complete", installEvent{Error: k.Label + " 正在安装，请勿重复提交"})
			return
		}

		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			writeEvent("complete", installEvent{Error: k.Label + "管理未开启"})
			return
		}
		if !chrootdb.CanInstall() {
			writeEvent("complete", installEvent{
				Error: "当前系统不支持自动安装 " + k.Label + "（" + chrootdb.TargetName() + "），仅支持 linux-amd64",
			})
			return
		}
		request, err := parseInstallRequest(c, k)
		if err != nil {
			writeEvent("complete", installEvent{Error: err.Error()})
			return
		}

		var log strings.Builder
		writeEvent("progress", installEvent{Message: "已接收安装请求，开始准备 " + k.Label + "..."})
		result, err := k.Install(request.options, func(message string) {
			log.WriteString(message)
			log.WriteString("\n")
			writeEvent("progress", installEvent{Message: message})
		})
		if err != nil {
			writeEvent("complete", installEvent{Output: log.String(), Error: err.Error()})
			return
		}

		writeEvent("progress", installEvent{Message: "保存连接配置并验证..."})
		result, err = finishInstall(k, result, request.password)
		if err != nil {
			writeEvent("complete", installEvent{
				Output: log.String(), Host: result.Host, Port: result.Port, Error: err.Error(),
			})
			return
		}
		if err := dbutil.Ping(target(k)); err != nil {
			writeEvent("complete", installEvent{
				Output: log.String(), Host: result.Host, Port: result.Port,
				Error: "安装完成但连接失败: " + err.Error(),
			})
			return
		}
		writeEvent("complete", installEvent{
			Success: true, Host: result.Host, Port: result.Port, User: result.User,
		})
	}
}

// InstallHandler POST /api/{mysql,postgres}/install is the non-streaming
// variant, kept for callers that cannot consume server-sent events.
func InstallHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := configutil.GetDatabaseConfig(k.Section)
		if !cfg.Open {
			resultutil.ErrorResultWithMsg(k.Label + "管理未开启").WriteJSON(c)
			return
		}
		if !chrootdb.CanInstall() {
			resultutil.ErrorResultWithMsg(
				"当前系统不支持自动安装 " + k.Label + "（" + chrootdb.TargetName() + "），仅支持 linux-amd64",
			).WriteJSON(c)
			return
		}

		gate := installGate(k)
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			resultutil.ErrorResultWithMsg(k.Label + " 正在安装，请勿重复提交").WriteJSON(c)
			return
		}

		request, err := parseInstallRequest(c, k)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}

		var log strings.Builder
		result, err := k.Install(request.options, func(message string) {
			log.WriteString(message)
			log.WriteString("\n")
		})
		if err != nil {
			failure := resultutil.ErrorResultWithMsg(err.Error())
			failure.Add("output", log.String())
			failure.WriteJSON(c)
			return
		}
		result, err = finishInstall(k, result, request.password)
		if err != nil {
			failure := resultutil.ErrorResultWithMsg(err.Error())
			failure.Add("output", log.String())
			failure.WriteJSON(c)
			return
		}
		ok := resultutil.OkResult()
		ok.Add("available", dbutil.Available(target(k)))
		ok.Add("host", result.Host)
		ok.Add("port", result.Port)
		ok.Add("user", result.User)
		ok.Add("output", log.String())
		ok.WriteJSON(c)
	}
}
