package cli

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kardianos/service"
	"jarmaster-go/util/configutil"
)

const (
	initReadyTimeout  = 30 * time.Second
	initReadyInterval = 250 * time.Millisecond
)

// ServiceController contains the service operations needed by init.
type ServiceController interface {
	Install() error
	Start() error
	Status() (service.Status, error)
}

// RunInit registers JarMaster when needed, ensures it is running, and waits
// for its HTTP endpoint to become available.
func RunInit(controller ServiceController, prepare func() error, waitForReady func() (string, error)) (string, error) {
	if err := prepare(); err != nil {
		return "", err
	}
	status, err := controller.Status()
	switch {
	case errors.Is(err, service.ErrNotInstalled):
		if err := controller.Install(); err != nil {
			return "", fmt.Errorf("注册 JarMaster 服务失败: %w", err)
		}
		if err := controller.Start(); err != nil {
			return "", fmt.Errorf("启动 JarMaster 服务失败: %w", err)
		}
	case err != nil:
		return "", fmt.Errorf("查询 JarMaster 服务状态失败: %w", err)
	case status == service.StatusStopped:
		if err := controller.Start(); err != nil {
			return "", fmt.Errorf("启动 JarMaster 服务失败: %w", err)
		}
	case status != service.StatusRunning:
		return "", fmt.Errorf("JarMaster 服务状态未知，无法初始化")
	}

	address, err := waitForReady()
	if err != nil {
		return "", err
	}
	return address, nil
}

// WaitForHTTPReady waits for the configured local HTTP endpoint and returns
// the corresponding browser address. It reads the current custom config, so
// existing installations retain their configured port and context path.
func WaitForHTTPReady() (string, error) {
	deadline := time.Now().Add(initReadyTimeout)
	var address string
	var lastErr error
	for time.Now().Before(deadline) {
		configutil.Init()
		address = localAddress(configutil.GetConfigValue("port"), configutil.GetConfigValue("contextpath"))
		response, err := (&http.Client{
			Timeout:       2 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		}).Get(address)
		if err == nil {
			_ = response.Body.Close()
			return address, nil
		}
		lastErr = err
		time.Sleep(initReadyInterval)
	}
	if address == "" {
		address = "http://127.0.0.1:18555/"
	}
	if lastErr == nil {
		lastErr = errors.New("未收到 HTTP 响应")
	}
	return "", fmt.Errorf("JarMaster 服务已发出启动请求，但 %s 在 %s 内未就绪: %w", address, initReadyTimeout, lastErr)
}

func localAddress(port, contextPath string) string {
	if port == "" {
		port = "18555"
	}
	contextPath = strings.TrimSpace(contextPath)
	if contextPath == "" || contextPath == "/" {
		return "http://127.0.0.1:" + port + "/"
	}
	return "http://127.0.0.1:" + port + "/" + strings.Trim(contextPath, "/") + "/"
}
