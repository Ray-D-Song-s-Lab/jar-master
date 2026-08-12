package cli

import (
	"fmt"
	"jarmaster-go/component/rabbitmqinstall"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/privilegeutil"
	"os"
)

// InitFunc performs minimal app initialization for headless commands.
type InitFunc func() error

// RunInstallRabbitMQ installs bundled RabbitMQ without starting the HTTP server.
func RunInstallRabbitMQ(init InitFunc) {
	if err := privilegeutil.RequireLinuxRoot(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	if err := init(); err != nil {
		fmt.Fprintf(os.Stderr, "初始化失败: %v\n", err)
		os.Exit(1)
	}

	cfg := configutil.GetRabbitMQConfig()
	if !cfg.Open {
		fmt.Fprintln(os.Stderr, "rabbitmq 管理未开启，请在 application.yml 中设置 rabbitmq.open: true")
		os.Exit(1)
	}
	if !rabbitmqinstall.CanInstall() {
		fmt.Fprintf(os.Stderr, "当前系统不支持自动安装 RabbitMQ（%s）\n", rabbitmqinstall.TargetName())
		os.Exit(1)
	}

	output, err := rabbitmqinstall.InstallWithProgress(func(message string) {
		fmt.Println(message)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		if output != "" {
			fmt.Println("--- 安装输出 ---")
			fmt.Print(output)
		}
		os.Exit(1)
	}

	result, finishErr := rabbitmqinstall.FinishInstall(cfg)
	if finishErr != nil {
		fmt.Fprintln(os.Stderr, finishErr.Error())
		fmt.Printf("available=%v delayedPlugin=%v host=%s port=%s\n", result.Available, result.DelayedPluginEnabled, result.Host, result.Port)
		if output != "" {
			fmt.Println("--- 安装输出 ---")
			fmt.Print(output)
		}
		os.Exit(1)
	}

	fmt.Printf("RabbitMQ 安装成功: %s:%s (available=%v delayedPlugin=%v)\n", result.Host, result.Port, result.Available, result.DelayedPluginEnabled)
	if output != "" {
		fmt.Println("--- 安装输出 ---")
		fmt.Print(output)
	}
}
