package depoly

import (
	"jarmanage-go/db/project"
)

// DepolyStatus 部署状态常量（对应 Java DepolyStatus）
const (
	UnUpload  = "未上传"
	UnInstall = "未安装"
	Stopped   = "已停止"
	Running   = "运行中"
	Startting = "启动中"
	Stopping  = "停止中"
)

// DepolyService 部署服务接口（对应 Java DepolyService 接口）
type DepolyService interface {
	// Install 安装服务
	Install(entity *project.Project)

	// UnInstall 卸载服务
	UnInstall(entity *project.Project)

	// Start 启动服务
	Start(entity *project.Project)

	// Stop 停止服务
	Stop(entity *project.Project)

	// GetStatus 获取服务运行状态
	GetStatus(serviceName string) string
}
