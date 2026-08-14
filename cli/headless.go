package cli

import (
	"flag"
	"fmt"
	"jarmaster-go/appservice"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"os"
)

// RunHeadless handles component installation and project startup without
// starting the web server. It returns true when args selected a headless
// command (including malformed invocations, which exit non-zero).
func RunHeadless(args []string, initComponent InitFunc, initProject InitFunc) bool {
	if len(args) < 2 {
		return false
	}
	fail := func(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
	progress := func(message string) { fmt.Println(message) }
	if args[0] == "start" && args[1] == "jar" {
		if len(args) != 3 {
			fail(fmt.Errorf("用法: jarmaster start jar <projectID>"))
		}
		if err := initProject(); err != nil {
			fail(fmt.Errorf("初始化失败: %w", err))
		}
		result, err := appservice.StartProject(args[2], progress)
		if err != nil {
			fail(err)
		}
		fmt.Printf("Jar 服务已启动: status=%s installed=%v\n", result.Status, result.Installed)
		return true
	}
	if args[0] != "install" {
		return false
	}
	switch args[1] {
	case "rabbitmq":
		fs := flag.NewFlagSet("install rabbitmq", flag.ExitOnError)
		path, data, conf, log, port, managementPort, bind, user, password := fs.String("install-path", "", "安装路径"), fs.String("data-path", "", "数据路径"), fs.String("conf-path", "", "配置路径"), fs.String("log-path", "", "日志路径"), fs.String("port", "", "AMQP 端口"), fs.String("management-port", "", "管理端口"), fs.String("bind-address", "", "绑定地址"), fs.String("user", "", "用户名（仅 Windows 生效）"), fs.String("password", "", "密码（会暴露在命令历史和进程列表中）")
		_ = fs.Parse(args[2:])
		if err := initComponent(); err != nil {
			fail(fmt.Errorf("初始化失败: %w", err))
		}
		result, err := appservice.InstallRabbitMQ(appservice.RabbitMQRequest{InstallPath: *path, DataPath: *data, ConfPath: *conf, LogPath: *log, Port: *port, ManagementPort: *managementPort, BindAddress: *bind, User: *user, Password: *password}, progress)
		if err != nil {
			printOutput(result.Output)
			fail(err)
		}
		fmt.Printf("RabbitMQ 安装成功: %s:%s (available=%v delayedPlugin=%v)\n", result.Host, result.Port, result.Available, result.DelayedPluginEnabled)
		printOutput(result.Output)
		return true
	case "nginx":
		fs := flag.NewFlagSet("install nginx", flag.ExitOnError)
		path, conf, certs, www, log, port := fs.String("install-path", "", "安装路径"), fs.String("conf-dir", "", "配置目录"), fs.String("certs-dir", "", "证书目录"), fs.String("www-dir", "", "站点目录"), fs.String("log-dir", "", "日志目录"), fs.String("port", "", "端口")
		_ = fs.Parse(args[2:])
		if err := initComponent(); err != nil {
			fail(fmt.Errorf("初始化失败: %w", err))
		}
		result, err := appservice.InstallNginx(appservice.NginxRequest{InstallPath: *path, ConfDir: *conf, CertsDir: *certs, WwwDir: *www, LogDir: *log, Port: *port}, progress)
		if err != nil {
			printOutput(result.Output)
			fail(err)
		}
		fmt.Println("Nginx 安装成功")
		printOutput(result.Output)
		return true
	case "redis":
		fs := flag.NewFlagSet("install redis", flag.ExitOnError)
		path, data, port, listen, password := fs.String("install-path", "", "安装路径"), fs.String("data-path", "", "数据目录"), fs.String("port", "", "端口"), fs.String("listen", "", "绑定地址"), fs.String("password", "", "密码（会暴露在命令历史和进程列表中）")
		_ = fs.Parse(args[2:])
		if err := initComponent(); err != nil {
			fail(fmt.Errorf("初始化失败: %w", err))
		}
		result, err := appservice.InstallRedis(appservice.RedisRequest{InstallPath: *path, DataPath: *data, Port: *port, Listen: *listen, Password: *password}, progress)
		if err != nil {
			printOutput(result.Output)
			fail(err)
		}
		fmt.Printf("Redis 安装成功: %s:%s (available=%v)\n", result.Host, result.Port, result.Available)
		printOutput(result.Output)
		return true
	case "mysql", "postgres":
		kind := chrootdb.MySQL
		if args[1] == "postgres" {
			kind = chrootdb.Postgres
		}
		fs := flag.NewFlagSet("install "+args[1], flag.ExitOnError)
		path, data, port, listen, password := fs.String("install-path", "", "安装路径"), fs.String("data-path", "", "数据目录"), fs.String("port", "", "端口"), fs.String("listen", "", "绑定地址"), fs.String("password", "", "密码（会暴露在命令历史和进程列表中）")
		_ = fs.Parse(args[2:])
		if err := initComponent(); err != nil {
			fail(fmt.Errorf("初始化失败: %w", err))
		}
		result, err := appservice.InstallDatabase(kind, appservice.DatabaseRequest{
			InstallPath: *path, DataPath: *data, Port: *port, Listen: *listen, Password: *password,
		}, progress)
		if err != nil {
			printOutput(result.Output)
			fail(err)
		}
		cfg := configutil.GetDatabaseConfig(kind.Section)
		fmt.Printf("%s 安装成功: %s:%s (available=%v user=%s)\n", kind.Label, result.Host, result.Port, result.Available, cfg.UserOrDefault(kind.DefaultUser))
		printOutput(result.Output)
		return true
	default:
		return false
	}
}

func printOutput(output string) {
	if output != "" {
		fmt.Println("--- 安装输出 ---")
		fmt.Print(output)
	}
}
