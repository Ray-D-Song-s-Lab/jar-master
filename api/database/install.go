package database

import (
	"encoding/json"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/appservice"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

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

		request, err := databaseRequestFromContext(c)
		if err != nil {
			writeEvent("complete", installEvent{Error: err.Error()})
			return
		}

		result, err := appservice.InstallDatabase(k, request, func(message string) {
			writeEvent("progress", installEvent{Message: message})
		})
		if err != nil {
			writeEvent("complete", installEvent{
				Output: result.Output, Host: result.Host, Port: result.Port, Error: err.Error(),
			})
			return
		}
		cfg := configutil.GetDatabaseConfig(k.Section)
		writeEvent("complete", installEvent{
			Success: true, Host: result.Host, Port: result.Port, User: cfg.UserOrDefault(k.DefaultUser),
		})
	}
}

// InstallHandler POST /api/{mysql,postgres}/install is the non-streaming
// variant, kept for callers that cannot consume server-sent events.
func InstallHandler(k chrootdb.Kind) gin.HandlerFunc {
	return func(c *gin.Context) {
		request, err := databaseRequestFromContext(c)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}

		result, err := appservice.InstallDatabase(k, request, func(message string) {
			_ = message
		})
		if err != nil {
			failure := resultutil.ErrorResultWithMsg(err.Error())
			failure.Add("output", result.Output)
			if result.Host != "" {
				failure.Add("host", result.Host)
			}
			if result.Port != "" {
				failure.Add("port", result.Port)
			}
			failure.WriteJSON(c)
			return
		}
		cfg := configutil.GetDatabaseConfig(k.Section)
		ok := resultutil.OkResult()
		ok.Add("available", result.Available)
		ok.Add("host", result.Host)
		ok.Add("port", result.Port)
		ok.Add("user", cfg.UserOrDefault(k.DefaultUser))
		ok.Add("output", result.Output)
		ok.WriteJSON(c)
	}
}

func databaseRequestFromContext(c *gin.Context) (appservice.DatabaseRequest, error) {
	paramMap := resultutil.GetParamMap(c)
	return appservice.DatabaseRequest{
		InstallPath: strings.TrimSpace(common.GetString(paramMap, "installPath")),
		DataPath:    strings.TrimSpace(common.GetString(paramMap, "dataPath")),
		Port:        strings.TrimSpace(common.GetString(paramMap, "port")),
		Listen:      strings.TrimSpace(common.GetString(paramMap, "listen")),
		Password:    common.GetString(paramMap, "password"),
	}, nil
}
