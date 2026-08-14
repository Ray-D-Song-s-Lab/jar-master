package cli

import (
	"fmt"
	"jarmaster-go/appservice"
	"os"
)

// InitFunc performs minimal app initialization for headless commands.
type InitFunc func() error

// RunInstallRabbitMQ is kept for callers compiled against the original CLI
// helper. The actual install now goes through the same appservice as HTTP.
func RunInstallRabbitMQ(init InitFunc) {
	if err := init(); err != nil {
		fmt.Fprintf(os.Stderr, "初始化失败: %v\n", err)
		os.Exit(1)
	}
	result, err := appservice.InstallRabbitMQ(appservice.RabbitMQRequest{}, func(message string) { fmt.Println(message) })
	if err != nil {
		printOutput(result.Output)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("RabbitMQ 安装成功: %s:%s (available=%v delayedPlugin=%v)\n", result.Host, result.Port, result.Available, result.DelayedPluginEnabled)
	printOutput(result.Output)
}
