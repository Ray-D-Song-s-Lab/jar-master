package loglistenerutil

import (
	"jarmaster-go/db/project"
	"jarmaster-go/db/war"
	"jarmaster-go/util/cmdutil"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/enviromentutil"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// InitLogListenter 初始化日志监听定时任务，对应 Java LogListenerUtil.initLogListenter()
//
// Java 版使用 Quartz Scheduler 每 5 秒调度一次 LogFileRollJob。
// Go 版使用 time.Ticker 在独立 goroutine 中循环执行，等效于：
//
//	SimpleScheduleBuilder.simpleSchedule().withIntervalInSeconds(5).repeatForever()
//
// 仅在非 Windows 平台（Linux）上启动定时任务。
func InitLogListenter() {
	platform := enviromentutil.GetDepolyPlatform()
	if platform == enviromentutil.Windows {
		logutil.Info("InitLogListenter: Windows 平台，跳过日志滚动定时任务")
		return
	}

	logutil.Info("InitLogListenter: 启动日志滚动定时任务（每 5 秒执行一次）")

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			LogFileRoll()
		}
	}()
}

// LogFileRoll 日志文件滚动任务，对应 Java LogFileRollJob.execute()
// 功能：
//  1. 对 depoly 和 depoly-war 目录下的 out.log 文件，超过大小阈值时做备份截断
//  2. 对 JAR/WAR 项目 deploylog 目录下的历史日志文件，按保留数量清理多余文件
func LogFileRoll() {
	config := configutil.GetFullConfig()
	if config == nil {
		logutil.Error("LogFileRoll: 获取配置失败，config 为 nil")
		return
	}

	logFileRoll := config.JarMaster.LogFileRoll
	if !logFileRoll {
		return
	}

	logFileRollSize := config.JarMaster.LogFileRollSize
	logFileKeepFiles := config.JarMaster.LogFileKeepFiles

	// ===== 第一部分：depoly 目录下的 out.log 文件滚动 =====
	rollOutLogFiles("depoly", logFileRollSize)

	// ===== 第二部分：JAR 项目的 deploylog 目录历史日志清理 =====
	cleanJarDeployLogs(logFileKeepFiles)

	// ===== 第三部分：depoly-war 目录下的 out.log 文件滚动 =====
	rollOutLogFiles("depoly-war", logFileRollSize)

	// ===== 第四部分：WAR 项目的 deploylog 目录历史日志清理 =====
	cleanWarDeployLogs(logFileKeepFiles)

	//logutil.Info("LogFileRoll: 日志文件滚动任务执行完成")
}

// rollOutLogFiles 遍历目录下所有 out.log 文件，
// 将超过大小阈值的文件做备份（追加时间戳后缀），并清空原文件。
// 对应 Java 中对 FileUtils.listFiles 结果的处理逻辑。
func rollOutLogFiles(dirPath string, maxSizeMB int) {
	// 检查目录是否存在
	if _, err := os.Stat(dirPath); os.IsNotExist(err) {
		return
	}

	maxSize := int64(maxSizeMB) * 1024 * 1024

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // 跳过无法访问的文件
		}
		if info.IsDir() {
			return nil
		}
		if info.Name() != "out.log" {
			return nil
		}
		if info.Size() <= maxSize {
			return nil
		}

		oldFilePath := path
		newFilePath := path + commonutil.GetDateTagToSecond()

		// cp oldFilePath -> newFilePath
		cmdutil.ExecuteLinuxCommand("cp " + oldFilePath + " " + newFilePath)
		// cat /dev/null > oldFilePath（清空原文件）
		cmdutil.ExecuteLinuxCommand("cat /dev/null > " + oldFilePath)

		logutil.Info("LogFileRoll: 滚动文件 %s -> %s", oldFilePath, newFilePath)
		return nil
	})
	if err != nil {
		logutil.Error("LogFileRoll: 遍历目录 %s 失败: %v", dirPath, err)
	}
}

// cleanJarDeployLogs 清理 JAR 类型项目的 deploylog 目录下的历史日志文件。
// 查询 DepolyType 为空或 null 的项目，对其 deploylog 目录中：
//   - 匹配包含 ".out.log" 但不等于 "{ServiceName}.out.log" 的文件
//   - 按最后修改时间倒序排列
//   - 只保留 (logFilekeepFiles - 1) 个，删除其余
//
// 对应 Java 中处理 jarList 的逻辑。
func cleanJarDeployLogs(keepFiles int) {
	jarList, err := project.SelectList("DepolyType is null or DepolyType=''")
	if err != nil {
		logutil.Error("LogFileRoll: 查询 JAR 项目列表失败: %v", err)
		return
	}
	for _, entity := range jarList {
		cleanDeployLogDir(entity.JarPackagePath, entity.ServiceName, keepFiles)
	}
}

// cleanWarDeployLogs 清理 WAR 类型项目的 deploylog 目录下的历史日志文件。
// 对应 Java 中处理 warList 的逻辑。
func cleanWarDeployLogs(keepFiles int) {
	warList, err := war.SelectList("DepolyType='war'")
	if err != nil {
		logutil.Error("LogFileRoll: 查询 WAR 项目列表失败: %v", err)
		return
	}
	for _, entity := range warList {
		cleanDeployLogDir(entity.JarPackagePath, entity.ServiceName, keepFiles)
	}
}

// cleanDeployLogDir 清理单个项目 deploylog 目录下的历史日志。
// 保留最新的 (keepFiles - 1) 个历史日志文件，删除其余。
//
// 注意：与 Java 代码保持一致的逻辑 —— for 循环从 keepFiles - 1 开始删除，
// 因此实际保留的文件数是 keepFiles - 1 个（保留最旧的 keepFiles - 1 个最新文件）。
func cleanDeployLogDir(jarPackagePath, serviceName string, keepFiles int) {
	logPath := filepath.Join(jarPackagePath, "deploylog")

	info, err := os.Stat(logPath)
	if err != nil || !info.IsDir() {
		return
	}

	entries, err := os.ReadDir(logPath)
	if err != nil {
		logutil.Error("LogFileRoll: 读取目录 %s 失败: %v", logPath, err)
		return
	}

	currentLogName := serviceName + ".out.log"

	// 收集需要管理的历史日志文件
	type logEntry struct {
		path    string
		modTime int64 // Unix 时间戳，用于排序
	}
	var logFiles []logEntry

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// 包含 ".out.log" 且不是当前服务的日志文件
		if strings.Contains(name, ".out.log") && name != currentLogName {
			fileInfo, err := entry.Info()
			if err != nil {
				continue
			}
			logFiles = append(logFiles, logEntry{
				path:    filepath.Join(logPath, name),
				modTime: fileInfo.ModTime().Unix(),
			})
		}
	}

	if len(logFiles) == 0 {
		return
	}

	// 按最后修改时间倒序排列（最新的在前）
	// 对应 Java: date2.compareTo(date1)
	sort.Slice(logFiles, func(i, j int) bool {
		return logFiles[i].modTime > logFiles[j].modTime
	})

	// 只保留 (keepFiles - 1) 个最新文件，删除其余
	// 与 Java 循环 for (int i = logFilekeepFiles - 1; i < logFileArrayList.size(); i++) 一致
	if len(logFiles) > keepFiles {
		for i := keepFiles - 1; i < len(logFiles); i++ {
			if err := fileutil.Delete(logFiles[i].path); err != nil {
				logutil.Error("LogFileRoll: 删除文件 %s 失败: %v", logFiles[i].path, err)
			} else {
				logutil.Info("LogFileRoll: 删除历史日志文件 %s", logFiles[i].path)
			}
		}
	}
}
