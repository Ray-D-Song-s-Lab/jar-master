package routeutil

import (
	"jarmaster-go/api/appconfig"
	"jarmaster-go/api/auth"
	"jarmaster-go/api/command"
	"jarmaster-go/api/config"
	"jarmaster-go/api/database"
	"jarmaster-go/api/depoly"
	"jarmaster-go/api/depolyversion"
	"jarmaster-go/api/device"
	"jarmaster-go/api/firewall"
	"jarmaster-go/api/group"
	"jarmaster-go/api/machine"
	"jarmaster-go/api/manage"
	"jarmaster-go/api/metrics"
	"jarmaster-go/api/mysqlbackup"
	"jarmaster-go/api/nativeservice"
	"jarmaster-go/api/nginx"
	"jarmaster-go/api/nginxfile"
	"jarmaster-go/api/pfmanage"
	"jarmaster-go/api/postgresbackup"
	"jarmaster-go/api/project"
	"jarmaster-go/api/proxy"
	"jarmaster-go/api/rabbitmq"
	"jarmaster-go/api/redis"
	"jarmaster-go/api/service"
	"jarmaster-go/api/staticfile"
	"jarmaster-go/api/systemfile"
	"jarmaster-go/api/war"
	"jarmaster-go/api/websocket"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"

	"github.com/gin-gonic/gin"
)

func InitRouter(r *gin.Engine) {

	contextpath := configutil.GetConfigValue("contextpath")
	if contextpath == "/" {
		contextpath = ""
	}

	// ========== Auth ==========
	r.POST(contextpath+"/api/auth/login", auth.LoginHandler)
	r.POST(contextpath+"/api/auth/logout", auth.LogoutHandler)
	r.POST(contextpath+"/api/auth/me", auth.MeHandler)

	// ========== Phase 1：简单CRUD模块 ==========
	r.POST(contextpath+"/api/project/list", project.ListHandler)
	r.POST(contextpath+"/api/project/detail", project.DetailHandler)
	r.POST(contextpath+"/api/project/insert", project.InsertHandler)
	r.POST(contextpath+"/api/project/update", project.UpdateHandler)
	r.POST(contextpath+"/api/project/delete", project.DeleteHandler)

	r.POST(contextpath+"/api/war/list", war.ListHandler)
	r.POST(contextpath+"/api/war/detail", war.DetailHandler)
	r.POST(contextpath+"/api/war/insert", war.InsertHandler)
	r.POST(contextpath+"/api/war/update", war.UpdateHandler)
	r.POST(contextpath+"/api/war/delete", war.DeleteHandler)
	nativeservice.Register(r.Group(contextpath + "/api/native-services"))
	r.POST(contextpath+"/api/metrics/history", metrics.HistoryHandler)

	r.POST(contextpath+"/api/group/list", group.ListHandler)
	r.POST(contextpath+"/api/group/detail", group.DetailHandler)
	r.POST(contextpath+"/api/group/insert", group.InsertHandler)
	r.POST(contextpath+"/api/group/update", group.UpdateHandler)
	r.POST(contextpath+"/api/group/delete", group.DeleteHandler)

	r.POST(contextpath+"/api/command/list", command.ListHandler)
	r.POST(contextpath+"/api/command/detail", command.DetailHandler)
	r.POST(contextpath+"/api/command/insert", command.InsertHandler)
	r.POST(contextpath+"/api/command/update", command.UpdateHandler)
	r.POST(contextpath+"/api/command/delete", command.DeleteHandler)
	r.POST(contextpath+"/api/command/execute", command.ExecuteHandler)

	r.POST(contextpath+"/api/device/list", device.ListHandler)
	r.POST(contextpath+"/api/device/detail", device.DetailHandler)
	r.POST(contextpath+"/api/device/insert", device.InsertHandler)
	r.POST(contextpath+"/api/device/update", device.UpdateHandler)
	r.POST(contextpath+"/api/device/delete", device.DeleteHandler)
	r.GET(contextpath+"/sp/device/check", device.CheckHeartHandler)

	r.POST(contextpath+"/api/firewall/list", firewall.ListHandler)
	r.POST(contextpath+"/api/firewall/insert", firewall.InsertHandler)
	r.POST(contextpath+"/api/firewall/delete", firewall.DeleteHandler)

	r.POST(contextpath+"/api/proxy/list", proxy.ListHandler)
	r.POST(contextpath+"/api/proxy/detail", proxy.DetailHandler)
	r.POST(contextpath+"/api/proxy/insert", proxy.InsertHandler)
	r.POST(contextpath+"/api/proxy/update", proxy.UpdateHandler)
	r.POST(contextpath+"/api/proxy/delete", proxy.DeleteHandler)

	// ========== Phase 2：部署相关模块（12+5=17端点的）==========
	r.POST(contextpath+"/api/depoly/upload", depoly.UploadHandler)
	r.POST(contextpath+"/api/depoly/install", depoly.InstallHandler)
	r.POST(contextpath+"/api/depoly/start", depoly.StartHandler)
	r.POST(contextpath+"/api/depoly/stop", depoly.StopHandler)
	r.POST(contextpath+"/api/depoly/uninstall", depoly.UninstallHandler)
	r.POST(contextpath+"/api/depoly/replaceStart", depoly.ReplaceStartHandler)
	r.POST(contextpath+"/api/depoly/getProjectInfo", depoly.GetProjectInfoHandler)
	r.POST(contextpath+"/api/depoly/getRunningLog", depoly.GetRunningLogHandler)
	r.POST(contextpath+"/api/depoly/getBackUpList", depoly.GetBackUpListHandler)
	r.POST(contextpath+"/api/depoly/recoverBackUp", depoly.RecoverBackUpHandler)
	r.POST(contextpath+"/api/depoly/checkLock", depoly.CheckLockHandler)
	r.POST(contextpath+"/api/depoly/uploadpre", depoly.UploadPreHandler)

	r.POST(contextpath+"/api/depolyversion/list", depolyversion.ListHandler)
	r.POST(contextpath+"/api/depolyversion/detail", depolyversion.DetailHandler)
	r.POST(contextpath+"/api/depolyversion/update", depolyversion.UpdateHandler)
	r.POST(contextpath+"/api/depolyversion/delete", depolyversion.DeleteHandler)
	r.POST(contextpath+"/api/depolyversion/recover", depolyversion.RecoverHandler)

	// ========== Phase 3：文件管理模块（30端点的）==========
	r.POST(contextpath+"/api/pfmanage/list", pfmanage.ListHandler)
	r.POST(contextpath+"/api/pfmanage/detail", pfmanage.DetailHandler)
	r.GET(contextpath+"/api/pfmanage/download", pfmanage.DownloadHandler)
	r.POST(contextpath+"/api/pfmanage/upload", pfmanage.UploadHandler)
	r.POST(contextpath+"/api/pfmanage/delete", pfmanage.DeleteHandler)

	r.POST(contextpath+"/api/system/file/list", systemfile.ListHandler)
	r.POST(contextpath+"/api/system/file/detail", systemfile.DetailHandler)
	r.POST(contextpath+"/api/system/file/update", systemfile.UpdateHandler)
	r.POST(contextpath+"/api/system/file/delete", systemfile.DeleteHandler)
	r.GET(contextpath+"/api/system/file/download", systemfile.DownloadHandler)
	r.POST(contextpath+"/api/system/file/upload", systemfile.UploadHandler)
	r.POST(contextpath+"/api/system/file/add", systemfile.AddHandler)
	r.POST(contextpath+"/api/system/file/rename", systemfile.RenameHandler)
	r.POST(contextpath+"/api/system/file/zip", systemfile.ZipHandler)
	r.POST(contextpath+"/api/system/file/unzip", systemfile.UnzipHandler)

	r.POST(contextpath+"/api/nginx/file/list", nginxfile.ListHandler)
	r.POST(contextpath+"/api/nginx/file/detail", nginxfile.DetailHandler)
	r.POST(contextpath+"/api/nginx/file/update", nginxfile.UpdateHandler)
	r.POST(contextpath+"/api/nginx/file/delete", nginxfile.DeleteHandler)
	r.POST(contextpath+"/api/nginx/file/rename", nginxfile.RenameHandler)
	r.GET(contextpath+"/api/nginx/file/download", nginxfile.DownloadHandler)
	r.POST(contextpath+"/api/nginx/file/upload", nginxfile.UploadHandler)
	r.POST(contextpath+"/api/nginx/file/add", nginxfile.AddHandler)
	r.POST(contextpath+"/api/nginx/file/zip", nginxfile.ZipHandler)
	r.POST(contextpath+"/api/nginx/file/unzip", nginxfile.UnzipHandler)
	r.POST(contextpath+"/api/nginx/file/progress", nginxfile.ProgressHandler)

	r.POST(contextpath+"/api/static/file/list", staticfile.ListHandler)
	r.POST(contextpath+"/api/static/file/detail", staticfile.DetailHandler)
	r.POST(contextpath+"/api/static/file/update", staticfile.UpdateHandler)
	r.POST(contextpath+"/api/static/file/delete", staticfile.DeleteHandler)
	r.GET(contextpath+"/api/static/file/download", staticfile.DownloadHandler)
	r.POST(contextpath+"/api/static/file/upload", staticfile.UploadHandler)
	r.POST(contextpath+"/api/static/file/add", staticfile.AddHandler)
	r.POST(contextpath+"/api/static/file/zip", staticfile.ZipHandler)
	r.POST(contextpath+"/api/static/file/unzip", staticfile.UnzipHandler)

	// ========== Phase 4：配置管理模块（9端点的）==========
	r.POST(contextpath+"/api/config/list", config.ListHandler)
	r.POST(contextpath+"/api/config/detail", config.DetailHandler)
	r.POST(contextpath+"/api/config/update", config.UpdateHandler)
	r.POST(contextpath+"/api/config/delete", config.DeleteHandler)
	r.GET(contextpath+"/api/config/download", config.DownloadHandler)
	r.POST(contextpath+"/api/config/upload", config.UploadHandler)
	r.POST(contextpath+"/api/config/system", config.SystemHandler)

	r.POST(contextpath+"/api/app/config/detail", appconfig.DetailHandler)
	r.POST(contextpath+"/api/app/config/update", appconfig.UpdateHandler)

	// ========== Phase 5：Nginx管理模块 ==========
	r.POST(contextpath+"/api/nginx/status", nginx.StatusHandler)
	r.POST(contextpath+"/api/nginx/install", nginx.InstallHandler)
	r.POST(contextpath+"/api/nginx/install/stream", nginx.InstallStreamHandler)
	r.POST(contextpath+"/api/nginx/service", nginx.ServiceHandler)
	r.POST(contextpath+"/api/nginx/home/detail", nginx.HomeDetailHandler)
	r.POST(contextpath+"/api/nginx/home/save", nginx.HomeSaveHandler)
	r.POST(contextpath+"/api/nginx/conf/list", nginx.ConfListHandler)
	r.POST(contextpath+"/api/nginx/conf/detail", nginx.ConfDetailHandler)
	r.POST(contextpath+"/api/nginx/conf/save", nginx.ConfSaveHandler)
	r.POST(contextpath+"/api/nginx/conf/delete", nginx.ConfDeleteHandler)
	r.POST(contextpath+"/api/nginx/conf/test", nginx.ConfTestHandler)

	// ========== Phase 6：Redis管理模块（11端点的）==========
	r.POST(contextpath+"/api/redis/status", redis.StatusHandler)
	r.POST(contextpath+"/api/redis/install", redis.InstallHandler)
	r.POST(contextpath+"/api/redis/install/stream", redis.InstallStreamHandler)
	r.POST(contextpath+"/api/redis/credentials", redis.CredentialsHandler)
	r.POST(contextpath+"/api/redis/password", redis.PasswordHandler)
	r.POST(contextpath+"/api/redis/service", redis.ServiceHandler)
	r.POST(contextpath+"/api/redis/connection/save", redis.ConnectionSaveHandler)
	r.POST(contextpath+"/api/redis/getDataBaseInfo", redis.GetDataBaseInfoHandler)
	r.POST(contextpath+"/api/redis/getDataBaseKeyList", redis.GetDataBaseKeyListHandler)
	r.POST(contextpath+"/api/redis/addKey", redis.AddKeyHandler)
	r.POST(contextpath+"/api/redis/getValueDetail", redis.GetValueDetailHandler)
	r.POST(contextpath+"/api/redis/updateStringValue", redis.UpdateStringValueHandler)
	r.POST(contextpath+"/api/redis/addRow", redis.AddRowHandler)
	r.POST(contextpath+"/api/redis/deleteRow", redis.DeleteRowHandler)
	r.POST(contextpath+"/api/redis/updateRow", redis.UpdateRowHandler)
	r.POST(contextpath+"/api/redis/deleteKey", redis.DeleteKeyHandler)
	r.POST(contextpath+"/api/redis/updateExpire", redis.UpdateExpireHandler)
	r.POST(contextpath+"/api/redis/flushDB", redis.FlushDBHandler)

	// ========== RabbitMQ 状态与安装 ==========
	r.POST(contextpath+"/api/rabbitmq/status", rabbitmq.StatusHandler)
	r.POST(contextpath+"/api/rabbitmq/install", rabbitmq.InstallHandler)
	r.POST(contextpath+"/api/rabbitmq/install/stream", rabbitmq.InstallStreamHandler)
	r.POST(contextpath+"/api/rabbitmq/credentials", rabbitmq.CredentialsHandler)
	r.POST(contextpath+"/api/rabbitmq/connection/save", rabbitmq.ConnectionSaveHandler)

	// ========== RabbitMQ 管理接口（17端点） ==========
	r.POST(contextpath+"/api/rabbitmq/overview", rabbitmq.OverviewHandler)
	r.POST(contextpath+"/api/rabbitmq/vhosts", rabbitmq.VHostListHandler)
	r.POST(contextpath+"/api/rabbitmq/vhosts/save", rabbitmq.VHostSaveHandler)
	r.POST(contextpath+"/api/rabbitmq/vhosts/delete", rabbitmq.VHostDeleteHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/list", rabbitmq.QueueListHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/detail", rabbitmq.QueueDetailHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/save", rabbitmq.QueueSaveHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/delete", rabbitmq.QueueDeleteHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/purge", rabbitmq.QueuePurgeHandler)
	r.POST(contextpath+"/api/rabbitmq/queues/messages", rabbitmq.QueueMessagesHandler)
	r.POST(contextpath+"/api/rabbitmq/exchanges/list", rabbitmq.ExchangeListHandler)
	r.POST(contextpath+"/api/rabbitmq/exchanges/save", rabbitmq.ExchangeSaveHandler)
	r.POST(contextpath+"/api/rabbitmq/exchanges/delete", rabbitmq.ExchangeDeleteHandler)
	r.POST(contextpath+"/api/rabbitmq/exchanges/publish", rabbitmq.ExchangePublishHandler)
	r.POST(contextpath+"/api/rabbitmq/bindings/list", rabbitmq.BindingListHandler)
	r.POST(contextpath+"/api/rabbitmq/bindings/save", rabbitmq.BindingSaveHandler)
	r.POST(contextpath+"/api/rabbitmq/bindings/delete", rabbitmq.BindingDeleteHandler)

	// ========== 数据库（MySQL / PostgreSQL）状态与安装 ==========
	for _, kind := range chrootdb.Kinds() {
		prefix := contextpath + "/api/" + kind.Name
		r.POST(prefix+"/status", database.StatusHandler(kind))
		r.POST(prefix+"/install", database.InstallHandler(kind))
		r.POST(prefix+"/install/stream", database.InstallStreamHandler(kind))
		r.POST(prefix+"/credentials", database.CredentialsHandler(kind))
		r.POST(prefix+"/password", database.PasswordHandler(kind))
		r.POST(prefix+"/connection/save", database.ConnectionSaveHandler(kind))
		r.POST(prefix+"/service", database.ServiceHandler(kind))
	}

	// ========== MySQL 备份 ==========
	r.POST(contextpath+"/api/mysql/backup/status", mysqlbackup.StatusHandler)
	r.POST(contextpath+"/api/mysql/backup/config/save", mysqlbackup.ConfigSaveHandler)
	r.POST(contextpath+"/api/mysql/backup/list", mysqlbackup.ListHandler)
	r.POST(contextpath+"/api/mysql/backup/run", mysqlbackup.RunHandler)
	r.POST(contextpath+"/api/mysql/backup/task", mysqlbackup.TaskHandler)
	r.POST(contextpath+"/api/mysql/backup/recovery/acknowledge", mysqlbackup.RecoveryHandler)
	r.POST(contextpath+"/api/mysql/backup/recovery/retry", mysqlbackup.RecoveryRetryHandler)
	r.POST(contextpath+"/api/mysql/backup/restore", mysqlbackup.RestoreHandler)
	r.POST(contextpath+"/api/mysql/backup/delete", mysqlbackup.DeleteHandler)
	r.POST(contextpath+"/api/mysql/backup/download", mysqlbackup.DownloadHandler)

	// ========== PostgreSQL 17 物理备份 ==========
	r.POST(contextpath+"/api/postgres/backup/status", postgresbackup.StatusHandler)
	r.POST(contextpath+"/api/postgres/backup/config/save", postgresbackup.ConfigSaveHandler)
	r.POST(contextpath+"/api/postgres/backup/list", postgresbackup.ListHandler)
	r.POST(contextpath+"/api/postgres/backup/run", postgresbackup.RunHandler)
	r.POST(contextpath+"/api/postgres/backup/task", postgresbackup.TaskHandler)
	r.POST(contextpath+"/api/postgres/backup/recovery/acknowledge", postgresbackup.RecoveryHandler)
	r.POST(contextpath+"/api/postgres/backup/recovery/retry", postgresbackup.RecoveryRetryHandler)
	r.POST(contextpath+"/api/postgres/backup/restore", postgresbackup.RestoreHandler)
	r.POST(contextpath+"/api/postgres/backup/delete", postgresbackup.DeleteHandler)
	r.POST(contextpath+"/api/postgres/backup/download", postgresbackup.DownloadHandler)
	r.GET(contextpath+"/api/postgres/backup/download", postgresbackup.DownloadHandler)
	r.GET(contextpath+"/api/postgres/backup/bundle", postgresbackup.BundleHandler)

	// ========== Phase 7：服务器监控模块（2端点的）==========
	r.POST(contextpath+"/api/machine/detail", machine.DetailHandler)
	r.POST(contextpath+"/api/machine/refresh", machine.RefreshHandler)

	// ========== Phase 8：服务管理模块（3端点的）==========
	r.POST(contextpath+"/api/service/list", service.ListHandler)
	r.POST(contextpath+"/api/service/start", service.StartHandler)
	r.POST(contextpath+"/api/service/stop", service.StopHandler)

	// ========== Phase 9：导入/导出模块（3端点的）==========
	r.POST(contextpath+"/api/manage/export", manage.ExportHandler)
	r.POST(contextpath+"/api/manage/import", manage.ImportHandler)
	r.GET(contextpath+"/api/manage/read", manage.ReadHandler)

	// ========== Phase 11：WebSSH WebSocket ==========
	r.GET(contextpath+"/websocket/ssh", websocket.SSHHandler)
}
