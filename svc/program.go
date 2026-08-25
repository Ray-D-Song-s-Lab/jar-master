// Package svc 实现 kardianos/service 的 service.Interface，
// 使 jarmaster-go 可以注册为 Windows/Linux 系统服务并支持优雅关闭。
package svc

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kardianos/service"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
)

// Program 实现 service.Interface，负责服务的启动和优雅关闭。
type Program struct {
	Engine     *gin.Engine
	workDir    string
	httpServer *http.Server
	exit       chan struct{}
}

// NewProgram 创建一个 Program 实例，workDir 为项目根目录（main 启动时 os.Getwd 获取）。
func NewProgram(workDir string) *Program {
	return &Program{
		workDir: workDir,
		exit:    make(chan struct{}),
	}
}

// Start 在服务启动时被调用，确保工作目录正确并启动 HTTP 服务。
func (p *Program) Start(s service.Service) error {
	// 切到项目根目录。
	// - GoLand 直接运行：os.Getwd 已是项目根目录，此调用为 no-op。
	// - 系统服务运行：主流程通过 service.Config.WorkingDirectory 已设好目录，这里做兜底。
	if p.workDir != "" {
		if err := os.Chdir(p.workDir); err != nil {
			logutil.Error("Failed to change working directory to %s: %v", p.workDir, err)
		} else {
			logutil.Info("Working directory set to: %s", p.workDir)
		}
	}

	go p.run()
	return nil
}

// Stop 在服务停止时被调用，执行 HTTP 服务的优雅关闭。
func (p *Program) Stop(s service.Service) error {
	logutil.Info("Service stopping, shutting down HTTP server...")
	close(p.exit)

	if p.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := p.httpServer.Shutdown(ctx); err != nil {
			logutil.Error("HTTP server forced shutdown: %v", err)
			return err
		}
	}

	logutil.Info("Service stopped")
	return nil
}

// run 启动 gin HTTP 服务器。
func (p *Program) run() {
	port := configutil.GetConfigValue("port")
	p.httpServer = &http.Server{
		// An empty host in :port is the wildcard listener. Keep JarMaster
		// reachable on every interface; component client hosts remain separate.
		Addr:    ":" + port,
		Handler: p.Engine,
	}

	logutil.Info("JarMaster Service Start Success, listening on :%s", port)

	if err := p.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logutil.Error("HTTP server error: %v", err)
	}
}
