package main

import (
	"fmt"
	"jarmanage-go/util/stringutil"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/kardianos/service"
	"jarmanage-go/filter"
	"jarmanage-go/svc"
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/enviromentutil"
	"jarmanage-go/util/loglistenerutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/proxymanager"
	"jarmanage-go/util/resourceutil"
	"jarmanage-go/util/routeutil"
)

func main() {
	debug.SetMemoryLimit(200 * 1024)
	debug.SetGCPercent(30)
	// 获取项目根目录（绝对路径），后续所有相对路径依赖于此。
	// - 管理命令 / 系统服务模式：使用可执行文件所在目录
	// - GoLand / 终端直接运行：使用当前工作目录
	var workDir string
	if len(os.Args) > 1 || !service.Interactive() {
		if exePath, err := os.Executable(); err == nil {
			workDir = filepath.Dir(exePath)
		}
	}
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	absWorkDir, _ := filepath.Abs(workDir)

	// 立即切换工作目录，确保后续所有初始化（资源解压、配置加载等）都在正确目录下执行
	os.Chdir(absWorkDir)

	// 服务配置（WorkingDirectory 会在 install 时写入系统服务配置）
	svcConfig := &service.Config{
		Name:             "jarmanage",
		DisplayName:      "Jar Manage Service",
		Description:      "Jar package deployment and management service",
		WorkingDirectory: absWorkDir,
	}

	prg := svc.NewProgram(absWorkDir)
	s, err := service.New(prg, svcConfig)
	if err != nil {
		fmt.Printf("Failed to create service: %v\n", err)
		os.Exit(1)
	}

	// 管理命令模式：install / uninstall / start / stop / restart / status
	if len(os.Args) > 1 {
		action := os.Args[1]
		err = service.Control(s, action)
		if err != nil {
			fmt.Printf("Service control %s failed: %v\n", action, err)
			os.Exit(1)
		}
		fmt.Printf("Service %s successful\n", action)
		return
	}

	// 完整初始化（直接运行或由系统服务管理器拉起）
	initApp()

	// 构建 gin 引擎
	prg.Engine = buildEngine()

	// 运行服务（直接运行时为前台进程，系统服务时由 SCM/systemd 管理生命周期）
	err = s.Run()
	if err != nil {
		logutil.Error("Service run failed: %v", err)
	}
}

// initApp 执行所有应用初始化。
func initApp() {
	resourceutil.InitResource(embeddedResources, embeddedWebapp)
	configutil.Init()
	loglistenerutil.InitLogListenter()
	databaseutil.InitDataBase()
	proxymanager.GetManager().Init()
	enviromentutil.CheckEnvInstall()
}

// buildEngine 创建并配置 gin Engine。
func buildEngine() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	r.MaxMultipartMemory = 200 << 20

	// 跨域设置
	r.Use(filter.CROSMiddleware())
	// Redis 连接检查（仅拦截 /pages/redis/ 路径）
	r.Use(filter.RedisOpenCheckMiddleware())
	// Basic 认证
	r.Use(filter.LoginMiddleware())

	// 注册 API 路由
	routeutil.InitRouter(r)

	// ========== 404 / 500 错误页面处理 ==========

	// 404 处理
	r.NoRoute(func(c *gin.Context) {
		pm := proxymanager.GetManager()
		if pm.MatchAndProxy(c.Writer, c.Request, c.Request.URL.Path) {
			return
		}
		contextpath := configutil.GetConfigValue("contextpath")
		var vistpath string
		if contextpath == "/" {
			vistpath = filepath.Join("run/webapp", c.Request.URL.Path)
		} else {
			vistpath = filepath.Join("run/webapp", stringutil.ReplacePrefix(c.Request.URL.Path, contextpath, ""))
		}
		if _, err := os.Stat(vistpath); err == nil {
			c.File(vistpath)
			return
		}
		c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"pages/error/404.html")
	})

	// 500 处理
	r.Use(gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		logutil.Error("500 Internal Server Error: %v", recovered)
		c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"pages/error/500.html")
	}))

	return r
}
