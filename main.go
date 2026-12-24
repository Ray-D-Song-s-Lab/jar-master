package main

import (
	"fmt"
	"jarmaster-go/util/stringutil"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kardianos/service"
	"jarmaster-go/appservice"
	"jarmaster-go/appservice/nativeservice"
	"jarmaster-go/cli"
	"jarmaster-go/cli/agentcli"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/jreinstall"
	dbnative "jarmaster-go/db/nativeservice"
	"jarmaster-go/filter"
	"jarmaster-go/svc"
	"jarmaster-go/util/backupjobs"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/loglistenerutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/maintenance"
	"jarmaster-go/util/migrate"
	"jarmaster-go/util/privilegeutil"
	"jarmaster-go/util/proxymanager"
	"jarmaster-go/util/resourceutil"
	"jarmaster-go/util/routeutil"
	"jarmaster-go/util/selinuxtools"
	"jarmaster-go/util/sessionutil"
	"jarmaster-go/util/updater"
)

func main() {
	agentcli.SetSkillMarkdown(embeddedAgentSkillMD)
	if agentcli.ShouldHandle(os.Args[1:]) {
		os.Exit(agentcli.Run(os.Args[1:]))
	}
	cli.SetEmbeddedBackupWorker(embeddedResources, embeddedResourcesRoot)
	selinuxtools.SetEmbeddedHelper(embeddedResources, embeddedResourcesRoot+"/selinux/jarmaster-selinux")
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := migrate.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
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

	commandArgs := os.Args[1:]
	autoInit := runtime.GOOS == "windows" && service.Interactive() &&
		(len(commandArgs) == 0 || (len(commandArgs) == 2 && commandArgs[0] == "init" && commandArgs[1] == "--windows-auto-init"))
	if autoInit {
		commandArgs = []string{"init", "--windows-auto-init"}
	}
	if relaunched, err := privilegeutil.RelaunchElevatedForServiceCommand(commandArgs); err != nil {
		if autoInit {
			cli.ShowAutoInitResult(false, err.Error())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	} else if relaunched {
		return
	}
	if len(commandArgs) > 0 {
		release, err := maintenance.Job()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer release()
	} else if err := maintenance.Check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	createLayout := runtime.GOOS == "linux" && len(commandArgs) > 0 && (commandArgs[0] == "init" || commandArgs[0] == "install")
	if err := installlayout.Initialize(absWorkDir, createLayout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if createLayout {
		if root := installlayout.Root(); root != "" {
			fmt.Printf("集中存储已启用，组件和数据的默认目录位于 %s 下。\n", filepath.Join(root, "run"))
		} else {
			fmt.Fprintln(os.Stderr, "警告：检测到已有服务或非空 run 目录，沿用旧布局，组件可能仍写入系统盘。全新安装请先卸载旧服务并选择空的专用目录。")
		}
	}
	if autoInit {
		upgraded, upgradeErr := updater.RunInteractiveUpgrade()
		if upgradeErr != nil {
			cli.ShowAutoInitResult(false, upgradeErr.Error())
			fmt.Fprintln(os.Stderr, upgradeErr)
			os.Exit(1)
		}
		if upgraded {
			return
		}
	}

	// 服务配置（WorkingDirectory 会在 install 时写入系统服务配置）
	svcConfig := &service.Config{
		Name:             "jarmaster",
		DisplayName:      "JarMaster Service",
		Description:      "Jar package deployment and management service",
		WorkingDirectory: absWorkDir,
	}
	if runtime.GOOS == "linux" {
		svcConfig.UserName = "root"
		if installlayout.Root() != "" {
			svcConfig.Dependencies = append(svcConfig.Dependencies, "RequiresMountsFor="+installlayout.Root())
		}
	}

	prg := svc.NewProgram(absWorkDir, func() *gin.Engine {
		initApp()
		return buildEngine()
	})
	s, err := service.New(prg, svcConfig)
	if err != nil {
		fmt.Printf("Failed to create service: %v\n", err)
		os.Exit(1)
	}

	if len(commandArgs) > 0 && commandArgs[0] == "backup-service" {
		if len(commandArgs) < 2 {
			fmt.Fprintln(os.Stderr, "usage: jarmaster backup-service install|upgrade|resume|status|start|stop|uninstall [mysql|postgres|all] [worker-path]")
			os.Exit(2)
		}
		configutil.Init()
		if err := databaseutil.InitDataBase(); err != nil {
			panic(err)
		}
		engine, source := "all", ""
		if len(commandArgs) > 2 {
			engine = commandArgs[2]
		}
		if len(commandArgs) > 3 {
			source = commandArgs[3]
		}
		if err := cli.BackupServices(absWorkDir, commandArgs[1], engine, source); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// 无头组件安装与 Jar 启动：与 HTTP 共用 appservice，不启动 Web 服务。
	if cli.RunHeadless(commandArgs, func() error {
		return initHeadlessRuntimeResources()
	}, func() error {
		if err := initHeadlessRuntimeResources(); err != nil {
			return err
		}
		databaseutil.InitDataBase()
		return nil
	}) {
		return
	}

	if len(commandArgs) > 0 {
		action := commandArgs[0]
		if action == "init" || action == "install" {
			if pathErr := privilegeutil.ValidateServiceInstallPath(); pathErr != nil {
				if autoInit {
					cli.ShowAutoInitResult(false, pathErr.Error())
				}
				fmt.Fprintln(os.Stderr, pathErr)
				os.Exit(1)
			}
		}
		if action == "init" {
			if diskErr := cli.ConfirmInstallDiskSpace(installlayout.Root()); diskErr != nil {
				if autoInit {
					cli.ShowAutoInitResult(false, diskErr.Error())
				}
				fmt.Fprintln(os.Stderr, diskErr)
				os.Exit(1)
			}
			address, initErr := cli.RunInit(s, func() error {
				resourceutil.InitResource(embeddedResources, embeddedResourcesRoot, embeddedWebapp)
				message, err := jreinstall.Install()
				if message != "" {
					fmt.Println(message)
				}
				if err != nil {
					return err
				}
				configutil.Init()
				if err := databaseutil.InitDataBase(); err != nil {
					return err
				}
				return cli.BackupServices(absWorkDir, "install", "all", "")
			}, cli.WaitForHTTPReady)
			if initErr != nil {
				if autoInit {
					cli.ShowAutoInitResult(false, initErr.Error())
				}
				fmt.Fprintln(os.Stderr, initErr)
				os.Exit(1)
			}
			message := "JarMaster 服务已启动，访问 " + address
			fmt.Println(message)
			if autoInit {
				cli.ShowAutoInitResult(true, message)
			}
			return
		}
		if action == "uninstall" {
			if err := cli.BackupServices(absWorkDir, "uninstall", "all", ""); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if stopErr := cli.StopBeforeUninstall(s); stopErr != nil {
				fmt.Printf("Service control %s failed: %v\n", action, stopErr)
				os.Exit(1)
			}
		}
		err = service.Control(s, action)
		if err != nil {
			fmt.Printf("Service control %s failed: %v\n", action, err)
			os.Exit(1)
		}
		if action == "install" {
			resourceutil.InitResource(embeddedResources, embeddedResourcesRoot, embeddedWebapp)
			configutil.Init()
			if err := databaseutil.InitDataBase(); err != nil {
				panic(err)
			}
			if err := cli.BackupServices(absWorkDir, "install", "all", ""); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		fmt.Printf("Service %s successful\n", action)
		return
	}

	if service.Interactive() {
		fmt.Fprintln(os.Stderr, cli.DirectRunWarning())
	}

	if err := privilegeutil.RequireLinuxRoot(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	// 运行服务；应用初始化在 Program.Start 中异步执行，避免 Windows SCM
	// 在资源解包和数据库初始化期间等待超时。
	err = s.Run()
	if err != nil {
		logutil.Error("Service run failed: %v", err)
	}
}

func initHeadlessRuntimeResources() error {
	resourcesPath := filepath.Join("run", "resources")
	if runtime.GOOS == "windows" {
		missing := missingHeadlessResourceFiles(resourcesPath, runtime.GOOS)
		if len(missing) == 0 {
			logutil.Info("Headless command: reuse existing runtime resources, skip overwrite: %s", resourcesPath)
			configutil.Init()
			return nil
		}
		logutil.Info("Headless command: runtime resources incomplete, refresh without wiping locked files: %s missing=%v", resourcesPath, missing)
		resourceutil.RefreshRuntimeResources(embeddedResources, embeddedResourcesRoot)
		if missing := missingHeadlessResourceFiles(resourcesPath, runtime.GOOS); len(missing) != 0 {
			configutil.Init()
			return fmt.Errorf("运行时资源缺少安装包: %s", strings.Join(missing, ", "))
		}
		configutil.Init()
		return nil
	}
	resourceutil.InitResource(embeddedResources, embeddedResourcesRoot, embeddedWebapp)
	configutil.Init()
	return nil
}

func windowsHeadlessBundleRelPaths() []string {
	return []string{
		filepath.Join("redis", "windows-amd64.zip"),
		filepath.Join("rabbitmq", "windows-amd64.zip"),
	}
}

func missingHeadlessResourceFiles(path, goos string) []string {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return []string{path}
	}
	if goos != "windows" {
		return nil
	}
	var missing []string
	for _, rel := range windowsHeadlessBundleRelPaths() {
		file := filepath.Join(path, rel)
		if _, err := os.Stat(file); err != nil {
			missing = append(missing, file)
		}
	}
	return missing
}

func headlessResourcesReady(path string) bool {
	return len(missingHeadlessResourceFiles(path, runtime.GOOS)) == 0
}

// initApp 执行所有应用初始化。
func initApp() {
	resourceutil.InitResource(embeddedResources, embeddedResourcesRoot, embeddedWebapp)
	configutil.Init()
	if err := chrootnginx.Kind.RepairWwwPermissions(); err != nil {
		logutil.Error("Nginx static content permission repair failed: %v", err)
	}
	loglistenerutil.InitLogListenter()
	databaseutil.InitDataBase()
	if _, err := os.Stat(dbnative.DatabaseFile); err == nil {
		manager, err := nativeservice.Default()
		if err == nil {
			err = manager.Recover()
		}
		if err != nil {
			logutil.Error("恢复独立二进制服务失败: %v", err)
		}
	}
	appservice.InitBackupDirSizeScanner()
	if err := backupjobs.Init(); err != nil {
		panic(err)
	}
	appservice.InitServiceMetricsCollector()
	sessionutil.Init()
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
	r.Use(func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
			release, err := maintenance.Job()
			if err != nil {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
				return
			}
			defer release()
		}
		c.Next()
	})
	// Redis 连接检查（仅拦截 /pages/redis/ 路径）
	r.Use(filter.RedisOpenCheckMiddleware())
	// Basic 认证
	r.Use(filter.SessionMiddleware())

	// 注册 API 路由
	routeutil.InitRouter(r)

	// 静态资源（避免 SPA 子路径回退误返回 index.html）
	assetsDir := filepath.Join("run/webapp", "assets")
	if info, err := os.Stat(assetsDir); err == nil && info.IsDir() {
		r.Static("/assets", assetsDir)
	}
	iconsPath := filepath.Join("run/webapp", "icons.svg")
	if _, err := os.Stat(iconsPath); err == nil {
		r.GET("/icons.svg", func(c *gin.Context) { c.File(iconsPath) })
	}

	// ========== 404 / 500 错误页面处理 ==========

	// 404 处理
	r.NoRoute(func(c *gin.Context) {
		pm := proxymanager.GetManager()
		if pm.MatchAndProxy(c.Writer, c.Request, c.Request.URL.Path) {
			return
		}
		contextpath := configutil.GetConfigValue("contextpath")
		relPath := c.Request.URL.Path
		if contextpath != "/" {
			relPath = stringutil.ReplacePrefix(relPath, contextpath, "")
		}
		// 修正 /login/assets/... 等子路径下相对资源请求
		if idx := strings.Index(relPath, "/assets/"); idx > 0 {
			relPath = relPath[idx:]
		}
		if strings.HasPrefix(relPath, "/icons.svg") || strings.HasSuffix(relPath, "/icons.svg") {
			relPath = "/icons.svg"
		}
		vistpath := filepath.Join("run/webapp", relPath)
		if info, err := os.Stat(vistpath); err == nil && !info.IsDir() {
			c.File(vistpath)
			return
		}
		if shouldServeSpaFallback(relPath) {
			indexPath := filepath.Join("run/webapp", "index.html")
			if _, err := os.Stat(indexPath); err == nil {
				c.File(indexPath)
				return
			}
		}
		c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"error/404")
	})

	// 500 处理
	r.Use(gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		logutil.Error("500 Internal Server Error: %v", recovered)
		c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"error/500")
	}))

	return r
}

// shouldServeSpaFallback 判断未知路径是否应回退到 React index.html。
func shouldServeSpaFallback(relPath string) bool {
	if relPath == "" || relPath == "/" {
		return true
	}
	if !strings.HasPrefix(relPath, "/") {
		relPath = "/" + relPath
	}
	apiPrefixes := []string{"/api/", "/websocket/", "/sp/"}
	for _, prefix := range apiPrefixes {
		if strings.HasPrefix(relPath, prefix) {
			return false
		}
		if relPath == strings.TrimSuffix(prefix, "/") {
			return false
		}
	}
	if strings.HasPrefix(relPath, "/static/") {
		return false
	}
	return true
}
