package redis

import (
	"encoding/json"
	"jarmaster-go/appservice"
	"strconv"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// installGate serialises installs: unpacking a rootfs and registering a systemd
// unit twice at once would fight over the same directories.
var installGate = make(chan struct{}, 1)

type installEvent struct {
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
	Success bool   `json:"success"`
	Host    string `json:"host,omitempty"`
	Port    string `json:"port,omitempty"`
	Error   string `json:"error,omitempty"`
}

// InstallStreamHandler POST /api/redis/install/stream streams the chroot
// install progress as server-sent events and ends with a "complete" event.
func InstallStreamHandler(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	writeEvent := func(event string, value installEvent) {
		data, _ := json.Marshal(value)
		_, _ = c.Writer.Write([]byte("event: " + event + "\ndata: " + string(data) + "\n\n"))
		c.Writer.Flush()
	}

	select {
	case installGate <- struct{}{}:
		defer func() { <-installGate }()
	default:
		writeEvent("complete", installEvent{Error: "Redis 正在安装，请勿重复提交"})
		return
	}

	result, err := appservice.InstallRedis(redisRequest(c), func(message string) { writeEvent("progress", installEvent{Message: message}) })
	if err != nil {
		writeEvent("complete", installEvent{Output: result.Output, Host: result.Host, Port: result.Port, Error: err.Error()})
		return
	}
	writeEvent("complete", installEvent{Success: true, Output: result.Output, Host: result.Host, Port: result.Port})
}

// InstallHandler POST /api/redis/install installs Redis without streaming. On
// Linux it drives the same chroot bundle as the stream handler; on Windows it
// keeps the zip installer.
func InstallHandler(c *gin.Context) {
	select {
	case installGate <- struct{}{}:
		defer func() { <-installGate }()
	default:
		resultutil.ErrorResultWithMsg("Redis 正在安装，请勿重复提交").WriteJSON(c)
		return
	}

	result, err := appservice.InstallRedis(redisRequest(c), nil)
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", result.Output)
		failure.Add("available", result.Available)
		failure.Add("host", result.Host)
		failure.Add("port", result.Port)
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("available", result.Available)
	ok.Add("host", result.Host)
	ok.Add("port", result.Port)
	ok.Add("output", result.Output)
	ok.WriteJSON(c)
}

func redisRequest(c *gin.Context) appservice.RedisRequest {
	param := resultutil.GetParamMap(c)
	return appservice.RedisRequest{
		InstallPath: strings.TrimSpace(common.GetString(param, "installPath")),
		DataPath:    strings.TrimSpace(common.GetString(param, "dataPath")),
		Port:        strings.TrimSpace(common.GetString(param, "port")),
		Listen:      strings.TrimSpace(common.GetString(param, "listen")),
		User:        strings.TrimSpace(common.GetString(param, "user")),
		Password:    common.GetString(param, "password"),
	}
}

func validPort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value > 0 && value <= 65535
}
