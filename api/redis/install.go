package redis

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/component/chrootredis"
	"jarmaster-go/component/redisinstall"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/redisutil"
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

	if err := ensureInstallable(); err != nil {
		writeEvent("complete", installEvent{Error: err.Error()})
		return
	}
	if !useChroot() {
		writeEvent("complete", installEvent{Error: "当前系统的 Redis 安装不支持流式进度，请使用普通安装接口"})
		return
	}
	request, err := parseChrootInstall(c)
	if err != nil {
		writeEvent("complete", installEvent{Error: err.Error()})
		return
	}

	var log strings.Builder
	writeEvent("progress", installEvent{Message: "已接收安装请求，开始准备 Redis..."})
	result, err := runChrootInstall(request, func(message string) {
		log.WriteString(message)
		log.WriteString("\n")
		writeEvent("progress", installEvent{Message: message})
	})
	if err != nil {
		writeEvent("complete", installEvent{Output: log.String(), Error: err.Error()})
		return
	}

	writeEvent("progress", installEvent{Message: "保存连接配置并验证..."})
	if err := finishChrootInstall(&result, request.password); err != nil {
		writeEvent("complete", installEvent{
			Output: log.String(), Host: result.Host, Port: result.Port, Error: err.Error(),
		})
		return
	}
	if !redisutil.CheckConnect() {
		writeEvent("complete", installEvent{
			Output: log.String(), Host: result.Host, Port: result.Port,
			Error: "安装完成但连接失败，请查看安装日志",
		})
		return
	}
	writeEvent("complete", installEvent{Success: true, Host: result.Host, Port: result.Port})
}

// InstallHandler POST /api/redis/install installs Redis without streaming. On
// Linux it drives the same chroot bundle as the stream handler; on Windows it
// keeps the zip installer.
func InstallHandler(c *gin.Context) {
	if err := ensureInstallable(); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}

	select {
	case installGate <- struct{}{}:
		defer func() { <-installGate }()
	default:
		resultutil.ErrorResultWithMsg("Redis 正在安装，请勿重复提交").WriteJSON(c)
		return
	}

	if useChroot() {
		installChroot(c)
		return
	}
	installBundle(c)
}

func installChroot(c *gin.Context) {
	request, err := parseChrootInstall(c)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	var log strings.Builder
	result, err := runChrootInstall(request, func(message string) {
		log.WriteString(message)
		log.WriteString("\n")
	})
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", log.String())
		failure.WriteJSON(c)
		return
	}
	if err := finishChrootInstall(&result, request.password); err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", log.String())
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("available", redisutil.CheckConnect())
	ok.Add("host", result.Host)
	ok.Add("port", result.Port)
	ok.Add("output", log.String())
	ok.WriteJSON(c)
}

// installBundle is the Windows path: the zip installer writes redis.conf from
// the configuration, so the options are persisted before it runs.
func installBundle(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	installPath := strings.TrimSpace(common.GetString(paramMap, "installPath"))
	if installPath != "" {
		resolved, err := pathutil.ValidateInstallPath("Redis ", installPath)
		if err != nil {
			resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
			return
		}
		installPath = resolved
	}
	user := strings.TrimSpace(common.GetString(paramMap, "user"))
	password := common.GetString(paramMap, "password")
	if user != "" && password == "" {
		resultutil.ErrorResultWithMsg("指定 Redis 用户名时必须同时设置密码").WriteJSON(c)
		return
	}

	cfg := configutil.GetRedisConfig()
	cfg.InstallPath = installPath
	cfg.User = user
	cfg.Password = password
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		resultutil.ErrorResultWithMsg("保存安装配置失败: " + err.Error()).WriteJSON(c)
		return
	}

	output, err := redisinstall.Install()
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}

	cfg = configutil.GetRedisConfig()
	cfg.Host = "127.0.0.1"
	cfg.Port = cfg.PortOrDefault(defaultPort)
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		failure := resultutil.ErrorResultWithMsg("保存配置失败")
		failure.Add("output", output)
		failure.WriteJSON(c)
		return
	}
	redisutil.ResetClients()
	if !redisutil.CheckConnect() {
		failure := resultutil.ErrorResultWithMsg("安装完成但连接失败，请查看安装日志")
		failure.Add("output", output)
		failure.Add("available", false)
		failure.Add("host", cfg.Host)
		failure.Add("port", cfg.Port)
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("available", true)
	ok.Add("host", cfg.Host)
	ok.Add("port", cfg.Port)
	ok.Add("output", output)
	ok.WriteJSON(c)
}

// ensureInstallable reports the reasons an install cannot even be attempted.
func ensureInstallable() error {
	if !configutil.GetRedisConfig().Open {
		return errors.New("redis管理未开启")
	}
	if installerName() == installerNone {
		return errors.New("当前系统不支持自动安装 Redis（" + targetName() + "）")
	}
	return nil
}

// chrootInstallRequest is the validated form of the chroot install dialog.
type chrootInstallRequest struct {
	options  chrootdb.InstallOptions
	password string
}

// parseChrootInstall validates the install options and persists the locations
// before the installer runs, because the installer reads the paths back from
// the configuration.
func parseChrootInstall(c *gin.Context) (chrootInstallRequest, error) {
	paramMap := resultutil.GetParamMap(c)
	request := chrootInstallRequest{}

	installPath := strings.TrimSpace(common.GetString(paramMap, "installPath"))
	if installPath != "" {
		resolved, err := pathutil.ValidateInstallPath("Redis ", installPath)
		if err != nil {
			return request, err
		}
		installPath = resolved
	}
	dataPath := strings.TrimSpace(common.GetString(paramMap, "dataPath"))
	if dataPath != "" {
		resolved, err := pathutil.ValidateInstallPath("Redis 数据", dataPath)
		if err != nil {
			return request, err
		}
		dataPath = resolved
	}
	port := strings.TrimSpace(common.GetString(paramMap, "port"))
	if port == "" {
		port = defaultPort
	}
	if !validPort(port) {
		return request, errors.New("端口必须是 1-65535 之间的数字")
	}
	listen := strings.TrimSpace(common.GetString(paramMap, "listen"))
	if err := validateBind(listen); err != nil {
		return request, err
	}
	password := common.GetString(paramMap, "password")
	if password != "" {
		if err := chrootredis.ValidatePassword(password); err != nil {
			return request, err
		}
	}

	if err := configutil.UpdateDatabaseInstall(configutil.RedisSection, installPath, dataPath, port); err != nil {
		return request, errors.New("保存安装配置失败: " + err.Error())
	}
	request.options = chrootdb.InstallOptions{
		InstallPath: installPath,
		DataPath:    dataPath,
		Port:        port,
		Listen:      listen,
	}
	request.password = password
	return request, nil
}

func runChrootInstall(request chrootInstallRequest, onProgress func(string)) (chrootdb.Result, error) {
	chrootredis.StopLegacyService(onProgress)
	return chrootredis.Kind.Install(request.options, onProgress)
}

// finishChrootInstall applies the optional custom password and stores the
// resulting connection settings. The account stays empty so the client
// authenticates with the plain requirepass password, which also works against
// instances without ACL support.
func finishChrootInstall(result *chrootdb.Result, password string) error {
	if password != "" {
		if err := redisutil.SetRequirePass(result.Host, result.Port, "", result.Password, password); err != nil {
			return err
		}
		result.Password = password
		if err := chrootredis.RewriteRequirePass(password); err != nil {
			return err
		}
		if err := chrootredis.Kind.WriteCredentials(chrootdb.Credentials{
			Password: password,
			Port:     result.Port,
		}); err != nil {
			return err
		}
	}

	cfg := configutil.GetRedisConfig()
	cfg.Host = result.Host
	cfg.Port = result.Port
	cfg.User = ""
	cfg.Password = result.Password
	if err := configutil.UpdateDatabaseConnection(configutil.RedisSection, cfg); err != nil {
		return errors.New("保存连接配置失败: " + err.Error())
	}
	redisutil.ResetClients()
	return nil
}

func validPort(port string) bool {
	value, err := strconv.Atoi(port)
	return err == nil && value > 0 && value <= 65535
}

// validateBind mirrors the character set install.sh accepts, so a typo fails
// before the rootfs is unpacked. Spaces are allowed because Redis takes several
// bind addresses separated by them.
func validateBind(bind string) error {
	if bind == "" {
		return nil
	}
	for _, r := range bind {
		isAllowed := r == '.' || r == ':' || r == '_' || r == '-' || r == ' ' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAllowed {
			return errors.New("绑定地址只能包含字母、数字与 . : _ - 字符，多个地址用空格分隔")
		}
	}
	return nil
}
