package rabbitmq

import (
	"encoding/json"
	"errors"
	"jarmaster-go/api/common"
	"jarmaster-go/component/rabbitmqinstall"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/rabbitmqutil"
	"jarmaster-go/util/resultutil"
	"strconv"
	"strings"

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
	// Probing the management API costs an HTTP round trip, so only try it when
	// the broker itself already answered on the AMQP port.
	result.Add("managementAvailable", available && rabbitmqutil.CheckManagement())
	result.Add("host", cfg.Host)
	result.Add("port", cfg.Port)
	result.Add("managementPort", cfg.ManagementPortOrDefault())
	result.Add("user", cfg.User)
	result.Add("vhost", cfg.VHostOrDefault())
	result.Add("canInstall", rabbitmqinstall.CanInstall())
	result.Add("installed", rabbitmqinstall.IsInstalled())
	result.Add("platform", rabbitmqinstall.PlatformName())
	result.Add("arch", rabbitmqinstall.ArchName())
	result.Add("target", rabbitmqinstall.TargetName())
	result.Add("installPath", rabbitmqinstall.InstallPath())
	result.Add("defaultInstallPath", rabbitmqinstall.DefaultInstallPath())
	result.Add("delayedPluginEnabled", rabbitmqutil.IsDelayedPluginEnabled())
	result.WriteJSON(c)
}

// applyInstallOptions validates the install location and credentials submitted
// with the request and persists them before the installer runs: the installer
// reads the install root, the account and the password back from the
// configuration, which is the single source of truth for all of them.
//
// An empty install path resets the component to the default location under
// run/components, matching the placeholder shown in the install dialog.
func applyInstallOptions(c *gin.Context) error {
	paramMap := resultutil.GetParamMap(c)
	installPath := strings.TrimSpace(common.GetString(paramMap, "installPath"))
	if installPath != "" {
		resolved, err := pathutil.ValidateInstallPath("RabbitMQ ", installPath)
		if err != nil {
			return err
		}
		installPath = resolved
	}
	user := strings.TrimSpace(common.GetString(paramMap, "user"))
	password := common.GetString(paramMap, "password")
	if err := configutil.UpdateRabbitMQInstall(installPath, user, password); err != nil {
		return errors.New("保存安装配置失败: " + err.Error())
	}
	return nil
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
	if err := applyInstallOptions(c); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	cfg = configutil.GetRabbitMQConfig()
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
	if err := applyInstallOptions(c); err != nil {
		writeEvent("complete", installEvent{Error: err.Error()})
		return
	}
	cfg = configutil.GetRabbitMQConfig()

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
	host := strings.TrimSpace(common.GetString(paramMap, "host"))
	port := strings.TrimSpace(common.GetString(paramMap, "port"))
	managementPort := strings.TrimSpace(common.GetString(paramMap, "managementPort"))
	user := strings.TrimSpace(common.GetString(paramMap, "user"))
	vhost := strings.TrimSpace(common.GetString(paramMap, "vhost"))
	if host == "" || port == "" {
		resultutil.ErrorResultWithMsg("host 和 port 不能为空").WriteJSON(c)
		return
	}
	if !validPort(port) {
		resultutil.ErrorResultWithMsg("AMQP 端口必须为 1-65535 之间的数字").WriteJSON(c)
		return
	}
	if managementPort == "" {
		managementPort = "15672"
	}
	if !validPort(managementPort) {
		resultutil.ErrorResultWithMsg("管理端口必须为 1-65535 之间的数字").WriteJSON(c)
		return
	}
	if user == "" {
		user = "guest"
	}
	if vhost == "" {
		vhost = "/"
	}
	// An empty password means "keep the stored one", so the frontend never has
	// to echo the secret back.
	password := common.GetString(paramMap, "password")
	if password == "" {
		password = cfg.Password
	}
	if err := configutil.UpdateRabbitMQConnection(host, port, managementPort, user, password, vhost); err != nil {
		resultutil.ErrorResultWithMsg("保存配置失败").WriteJSON(c)
		return
	}
	available := rabbitmqutil.CheckConnect()
	result := resultutil.OkResult()
	result.Add("available", available)
	result.Add("managementAvailable", available && rabbitmqutil.CheckManagement())
	result.Add("host", host)
	result.Add("port", port)
	result.Add("managementPort", managementPort)
	result.Add("user", user)
	result.Add("vhost", vhost)
	result.Add("delayedPluginEnabled", rabbitmqutil.IsDelayedPluginEnabled())
	result.WriteJSON(c)
}

func validPort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value >= 1 && value <= 65535
}
