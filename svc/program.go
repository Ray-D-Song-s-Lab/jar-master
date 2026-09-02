// Package svc 实现 kardianos/service 的 service.Interface，
// 使 jarmaster-go 可以注册为 Windows/Linux 系统服务并支持优雅关闭。
package svc

import (
	"context"
	"net/http"
	"os"
	"sync"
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
	initialize func() *gin.Engine
	mu         sync.Mutex
	httpServer *http.Server
	runDone    chan struct{}
	stopOnce   sync.Once
	stopped    bool
}

// NewProgram 创建一个 Program 实例，workDir 为项目根目录，initialize 负责加载资源、
// 初始化应用并返回 HTTP 引擎。
func NewProgram(workDir string, initialize func() *gin.Engine) *Program {
	return &Program{
		workDir:    workDir,
		initialize: initialize,
		runDone:    make(chan struct{}),
	}
}

// Start 在服务启动时被调用。初始化放到后台执行，使 Windows SCM 能及时收到
// 服务已启动的响应，不会被资源解包或数据库初始化拖过超时限制。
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

	go func() {
		defer close(p.runDone)
		p.run()
	}()
	return nil
}

// Stop 在服务停止时被调用，执行 HTTP 服务的优雅关闭。
func (p *Program) Stop(s service.Service) error {
	var shutdownErr error
	p.stopOnce.Do(func() {
		logutil.Info("Service stopping, shutting down HTTP server...")

		p.mu.Lock()
		p.stopped = true
		server := p.httpServer
		p.mu.Unlock()

		if server != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			if err := server.Shutdown(ctx); err != nil {
				logutil.Error("HTTP server forced shutdown: %v", err)
				shutdownErr = err
			}
		}
	})
	<-p.runDone
	if shutdownErr != nil {
		return shutdownErr
	}

	logutil.Info("Service stopped")
	return nil
}

// run 启动 gin HTTP 服务器。
func (p *Program) run() {
	if p.initialize != nil {
		p.Engine = p.initialize()
	}

	port := configutil.GetConfigValue("port")
	server := &http.Server{
		// An empty host in :port is the wildcard listener. Keep JarMaster
		// reachable on every interface; component client hosts remain separate.
		Addr:    ":" + port,
		Handler: p.Engine,
	}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	p.httpServer = server
	p.mu.Unlock()

	logutil.Info("JarMaster Service Start Success, listening on :%s", port)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logutil.Error("HTTP server error: %v", err)
	}
	p.mu.Lock()
	if p.httpServer == server {
		p.httpServer = nil
	}
	p.mu.Unlock()
}
