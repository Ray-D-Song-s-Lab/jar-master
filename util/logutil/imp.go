package logutil

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var (
	infoLogger  *log.Logger
	warnLogger  *log.Logger
	errorLogger *log.Logger

	once       sync.Once
	mu         sync.Mutex
	logFile    *os.File
	currentDay string // 当前日志文件对应的日期，格式 "2006-01-02"
)

const (
	logDirName = "run/logs"
)

// getLogFilePath 根据当前日期生成日志文件路径
func getLogFilePath() string {
	today := time.Now().Format("2006-01-02")
	return filepath.Join(logDirName, fmt.Sprintf("jarmaster-%s.log", today))
}

// getCallerInfo 获取调用者的简略文件路径（包名/文件名）和行号
func getCallerInfo(skip int) string {
	_, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "???:0"
	}
	dir := filepath.Base(filepath.Dir(file)) // 父目录名 = 包名
	return dir + "/" + filepath.Base(file) + ":" + fmt.Sprint(line)
}

// initLoggers 初始化日志记录器（懒加载，线程安全）
// 注意：不使用 Lshortfile，改为在 Info/Warn/Error 中手动注入调用者信息（含包名）
func initLoggers() {
	once.Do(func() {
		if err := os.MkdirAll(logDirName, os.ModePerm); err != nil {
			log.Printf("logutil: 创建日志目录失败: %v", err)
			infoLogger = log.New(os.Stdout, "[INFO] ", log.LstdFlags)
			warnLogger = log.New(os.Stdout, "[WARN] ", log.LstdFlags)
			errorLogger = log.New(os.Stderr, "[ERROR] ", log.LstdFlags)
			return
		}

		openLogFile()

		if logFile != nil {
			multiWriterInfo := io.MultiWriter(os.Stdout, logFile)
			multiWriterWarn := io.MultiWriter(os.Stdout, logFile)
			multiWriterError := io.MultiWriter(os.Stderr, logFile)

			infoLogger = log.New(multiWriterInfo, "[INFO] ", log.LstdFlags)
			warnLogger = log.New(multiWriterWarn, "[WARN] ", log.LstdFlags)
			errorLogger = log.New(multiWriterError, "[ERROR] ", log.LstdFlags)
		} else {
			infoLogger = log.New(os.Stdout, "[INFO] ", log.LstdFlags)
			warnLogger = log.New(os.Stdout, "[WARN] ", log.LstdFlags)
			errorLogger = log.New(os.Stderr, "[ERROR] ", log.LstdFlags)
		}

		currentDay = time.Now().Format("2006-01-02")
	})
}

// openLogFile 打开当日日志文件
func openLogFile() {
	logFilePath := getLogFilePath()
	f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Printf("logutil: 打开日志文件失败: %v", err)
		logFile = nil
		return
	}
	logFile = f
}

// rolloverIfNeeded 检查日期是否变更，若变更则切换到新日期的日志文件
func rolloverIfNeeded() {
	today := time.Now().Format("2006-01-02")
	if today == currentDay {
		return
	}

	mu.Lock()
	defer mu.Unlock()

	// 双重检查（避免并发重复切换）
	today = time.Now().Format("2006-01-02")
	if today == currentDay {
		return
	}

	// 关闭旧日志文件
	if logFile != nil {
		logFile.Close()
	}

	// 打开新日志文件
	openLogFile()

	// 更新所有 logger 的 writer
	if logFile != nil {
		multiWriterInfo := io.MultiWriter(os.Stdout, logFile)
		multiWriterWarn := io.MultiWriter(os.Stdout, logFile)
		multiWriterError := io.MultiWriter(os.Stderr, logFile)

		infoLogger.SetOutput(multiWriterInfo)
		warnLogger.SetOutput(multiWriterWarn)
		errorLogger.SetOutput(multiWriterError)
	} else {
		infoLogger.SetOutput(os.Stdout)
		warnLogger.SetOutput(os.Stdout)
		errorLogger.SetOutput(os.Stderr)
	}

	currentDay = today
}

// Info 记录信息级别日志
func Info(format string, v ...interface{}) {
	initLoggers()
	rolloverIfNeeded()
	infoLogger.Printf(getCallerInfo(2)+": "+format, v...)
}

// Warn 记录警告级别日志
func Warn(format string, v ...interface{}) {
	initLoggers()
	rolloverIfNeeded()
	warnLogger.Printf(getCallerInfo(2)+": "+format, v...)
}

// Error 记录错误级别日志
func Error(format string, v ...interface{}) {
	initLoggers()
	rolloverIfNeeded()
	errorLogger.Printf(getCallerInfo(2)+": "+format, v...)
}
