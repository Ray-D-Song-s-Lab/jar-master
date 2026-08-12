package rabbitmq

import (
	"encoding/json"
	"jarmanage-go/api/common"
	"jarmanage-go/component/rabbitmqinstall"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/rabbitmqutil"
	"jarmanage-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

var installGate = make(chan struct{}, 1)

type installEvent struct {
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
	Success bool   `json:"success"`
	Host    string `json:"host,omitempty"`
	Port    string `json:"port,omitempty"`
	Error   string `json:"error,omitempty"`
}

// StatusHandler POST /api/rabbitmq/status
func StatusHandler(c *gin.Context) {
	cfg := configutil.GetRabbitMQConfig()
	available := cfg.Open && rabbitmqutil.CheckConnect()
	result := resultutil.OkResult()
	result.Add("open", cfg.Open)
	result.Add("available", available)
	result.Add("host", cfg.Host)
	result.Add("port", cfg.Port)
	result.Add("canInstall", rabbitmqinstall.CanInstall())
	result.Add("installed", rabbitmqinstall.IsInstalled())
	result.Add("platform", rabbitmqinstall.PlatformName())
	result.Add("arch", rabbitmqinstall.ArchName())
	result.Add("target", rabbitmqinstall.TargetName())
	result.Add("installPath", rabbitmqinstall.InstallPath())
	result.Add("delayedPluginEnabled", rabbitmqutil.IsDelayedPluginEnabled())
	result.WriteJSON(c)
}

// InstallHandler POST /api/rabbitmq/install
func InstallHandler(c *gin.Context) {
	cfg := configutil.GetRabbitMQConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("rabbitmq 管理未开启").WriteJSON(c)
		return
	}
	if !rabbitmqinstall.CanInstall() {
		resultutil.ErrorResultWithMsg("当前系统不支持自动安装 RabbitMQ（" + rabbitmqinstall.TargetName() + "）").WriteJSON(c)
		return
	}
	output, err := rabbitmqinstall.Install()
	if err != nil {
		result := resultutil.ErrorResultWithMsg(err.Error())
		result.Add("output", output)
		result.WriteJSON(c)
		return
	}
	result, finishErr := rabbitmqinstall.FinishInstall(cfg)
	if finishErr != nil {
		res := resultutil.ErrorResultWithMsg(finishErr.Error())
		res.Add("output", output)
		res.Add("available", result.Available)
		res.Add("delayedPluginEnabled", result.DelayedPluginEnabled)
		res.Add("host", result.Host)
		res.Add("port", result.Port)
		res.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("available", result.Available)
	ok.Add("delayedPluginEnabled", result.DelayedPluginEnabled)
	ok.Add("host", result.Host)
	ok.Add("port", result.Port)
	ok.Add("output", output)
	ok.WriteJSON(c)
}

// InstallStreamHandler POST /api/rabbitmq/install/stream streams install
// progress as server-sent events and ends with a "complete" event.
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
		writeEvent("complete", installEvent{Error: "RabbitMQ 正在安装，请勿重复提交"})
		return
	}

	cfg := configutil.GetRabbitMQConfig()
	if !cfg.Open {
		writeEvent("complete", installEvent{Error: "rabbitmq 管理未开启"})
		return
	}
	if !rabbitmqinstall.CanInstall() {
		writeEvent("complete", installEvent{Error: "当前系统不支持自动安装 RabbitMQ（" + rabbitmqinstall.TargetName() + "）"})
		return
	}

	writeEvent("progress", installEvent{Message: "已接收安装请求，开始准备 RabbitMQ..."})
	output, err := rabbitmqinstall.InstallWithUserProgress(func(message string) {
		writeEvent("progress", installEvent{Message: message})
	})
	if err != nil {
		writeEvent("complete", installEvent{Output: output, Error: err.Error()})
		return
	}

	writeEvent("progress", installEvent{Message: "保存本地连接配置并验证..."})
	result, finishErr := rabbitmqinstall.FinishInstall(cfg)
	if finishErr != nil {
		writeEvent("complete", installEvent{
			Output: output, Host: result.Host, Port: result.Port, Error: finishErr.Error(),
		})
		return
	}
	writeEvent("complete", installEvent{
		Success: true, Host: result.Host, Port: result.Port,
	})
}

// ConnectionSaveHandler POST /api/rabbitmq/connection/save
func ConnectionSaveHandler(c *gin.Context) {
	cfg := configutil.GetRabbitMQConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("rabbitmq 管理未开启").WriteJSON(c)
		return
	}
	paramMap := resultutil.GetParamMap(c)
	host := common.GetString(paramMap, "host")
	port := common.GetString(paramMap, "port")
	if host == "" || port == "" {
		resultutil.ErrorResultWithMsg("host 和 port 不能为空").WriteJSON(c)
		return
	}
	if err := configutil.UpdateRabbitMQConnection(host, port); err != nil {
		resultutil.ErrorResultWithMsg("保存配置失败").WriteJSON(c)
		return
	}
	available := rabbitmqutil.CheckConnect()
	result := resultutil.OkResult()
	result.Add("available", available)
	result.Add("host", host)
	result.Add("port", port)
	result.Add("delayedPluginEnabled", rabbitmqutil.IsDelayedPluginEnabled())
	result.WriteJSON(c)
}
