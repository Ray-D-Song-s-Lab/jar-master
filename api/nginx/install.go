package nginx

import (
	"encoding/json"
	"errors"
	"jarmaster-go/appservice"
	"strings"

	"jarmaster-go/api/common"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/nginxinstall"
	"jarmaster-go/component/nginxsvc"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

// installGate serialises installs: unpacking a rootfs and registering a service
// twice at once would fight over the same directories.
var installGate = make(chan struct{}, 1)

type installEvent struct {
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// InstallStreamHandler POST /api/nginx/install/stream streams the chroot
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
		writeEvent("complete", installEvent{Error: "Nginx 正在安装，请勿重复提交"})
		return
	}

	result, err := appservice.InstallNginx(nginxRequest(c), func(message string) { writeEvent("progress", installEvent{Message: message}) })
	if err != nil {
		writeEvent("complete", installEvent{Output: result.Output, Error: err.Error()})
		return
	}
	writeEvent("complete", installEvent{Success: true, Output: result.Output})
}

// InstallHandler POST /api/nginx/install installs Nginx without streaming. It
// exists for the Windows package, whose install is a matter of seconds; the
// chroot bundle unpacks a rootfs and belongs on the streaming endpoint.
func InstallHandler(c *gin.Context) {
	select {
	case installGate <- struct{}{}:
		defer func() { <-installGate }()
	default:
		resultutil.ErrorResultWithMsg("Nginx 正在安装，请勿重复提交").WriteJSON(c)
		return
	}

	result, err := appservice.InstallNginx(nginxRequest(c), nil)
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", result.Output)
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("output", result.Output)
	ok.WriteJSON(c)
}

func nginxRequest(c *gin.Context) appservice.NginxRequest {
	param := resultutil.GetParamMap(c)
	return appservice.NginxRequest{InstallPath: strings.TrimSpace(common.GetString(param, "installPath")), ConfDir: strings.TrimSpace(common.GetString(param, "confDir")), CertsDir: strings.TrimSpace(common.GetString(param, "certsDir")), WwwDir: strings.TrimSpace(common.GetString(param, "wwwDir")), LogDir: strings.TrimSpace(common.GetString(param, "logDir")), Port: strings.TrimSpace(common.GetString(param, "port"))}
}

func installChroot(c *gin.Context) {
	options, err := parseChrootInstall(c)
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	var log strings.Builder
	_, err = chrootnginx.Kind.Install(options, func(message string) {
		log.WriteString(message)
		log.WriteString("\n")
	})
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", log.String())
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("output", log.String())
	ok.WriteJSON(c)
}

// installBundle is the Windows path: the package is small enough that a plain
// request-response install stays responsive.
func installBundle(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	options, err := nginxinstall.ResolveOptions(nginxinstall.Options{
		InstallPath: strings.TrimSpace(common.GetString(paramMap, "installPath")),
		Port:        strings.TrimSpace(common.GetString(paramMap, "port")),
	})
	if err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}
	if err := saveLayout(configutil.NginxConfig{
		InstallPath: options.InstallPath,
		ConfPath:    nginxinstall.ConfDirOf(options.InstallPath),
		CertsPath:   nginxinstall.CertsDirOf(options.InstallPath),
		WwwPath:     nginxinstall.WwwDirOf(options.InstallPath),
		LogPath:     nginxinstall.LogDirOf(options.InstallPath),
		Port:        options.Port,
	}); err != nil {
		resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
		return
	}

	var log strings.Builder
	_, err = nginxinstall.Install(options, func(message string) {
		log.WriteString(message)
		log.WriteString("\n")
	})
	if err != nil {
		failure := resultutil.ErrorResultWithMsg(err.Error())
		failure.Add("output", log.String())
		failure.WriteJSON(c)
		return
	}
	ok := resultutil.OkResult()
	ok.Add("output", log.String())
	ok.WriteJSON(c)
}

// ensureInstallable reports the reasons an install cannot even be attempted.
func ensureInstallable() error {
	if nginxsvc.Installer() == nginxsvc.InstallerNone {
		return errors.New("当前系统不支持自动安装 Nginx（" + nginxsvc.TargetName() + "）")
	}
	return nil
}

// parseChrootInstall validates the install dialog and records the layout before
// the installer runs, so the status page and the editors point at the new
// directories even if the script fails halfway through.
func parseChrootInstall(c *gin.Context) (chrootnginx.Options, error) {
	paramMap := resultutil.GetParamMap(c)
	options, err := chrootnginx.Kind.ResolveOptions(chrootnginx.Options{
		InstallPath: strings.TrimSpace(common.GetString(paramMap, "installPath")),
		ConfDir:     strings.TrimSpace(common.GetString(paramMap, "confDir")),
		CertsDir:    strings.TrimSpace(common.GetString(paramMap, "certsDir")),
		WwwDir:      strings.TrimSpace(common.GetString(paramMap, "wwwDir")),
		LogDir:      strings.TrimSpace(common.GetString(paramMap, "logDir")),
		Port:        strings.TrimSpace(common.GetString(paramMap, "port")),
	})
	if err != nil {
		return options, err
	}
	return options, saveLayout(configutil.NginxConfig{
		InstallPath: options.InstallPath,
		ConfPath:    options.ConfDir,
		CertsPath:   options.CertsDir,
		WwwPath:     options.WwwDir,
		LogPath:     options.LogDir,
		Port:        options.Port,
	})
}

func saveLayout(cfg configutil.NginxConfig) error {
	if err := configutil.UpdateNginxInstall(cfg); err != nil {
		return errors.New("保存安装配置失败: " + err.Error())
	}
	return nil
}
