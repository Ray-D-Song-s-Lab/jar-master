package rabbitmqinstall

import (
	"bufio"
	"fmt"
	"jarmaster-go/util/logutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const traceLogName = "install-trace.log"

func (i *installer) openTraceLog() {
	path := filepath.Join(InstallPath(), traceLogName)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		logutil.Error("[RabbitMQ install] 无法创建 trace 日志目录: %v", err)
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		logutil.Error("[RabbitMQ install] 无法创建 trace 日志: %v", err)
		return
	}
	i.traceFile = f
	i.trace("trace 日志: %s", path)
}

func (i *installer) closeTraceLog() {
	if i.traceFile != nil {
		_ = i.traceFile.Close()
		i.traceFile = nil
	}
}

func (i *installer) beginStep(name string) {
	i.stepName = name
	i.stepStartedAt = time.Now()
	i.trace(">>> 阶段开始: %s", name)
}

func (i *installer) endStep(name string) {
	elapsed := time.Since(i.stepStartedAt).Round(time.Millisecond)
	i.trace("<<< 阶段完成: %s，耗时 %s", name, elapsed)
}

func (i *installer) trace(format string, args ...interface{}) {
	total := time.Since(i.startedAt).Round(time.Millisecond)
	step := time.Since(i.stepStartedAt).Round(time.Millisecond)
	line := fmt.Sprintf("[RabbitMQ trace +%s / step +%s] "+format, append([]interface{}{total, step}, args...)...)
	logutil.Info("%s", line)
	if i.traceFile != nil {
		_, _ = i.traceFile.WriteString(line + "\n")
	}
	if i.onTrace != nil {
		i.onTrace(line)
	}
}

func (i *installer) traceDiag() {
	i.trace("--- 诊断快照 ---")
	i.trace("端口 5672=%v 15672=%v 25672=%v", isTCPPortOpen("127.0.0.1", "5672"), isTCPPortOpen("127.0.0.1", "15672"), isTCPPortOpen("127.0.0.1", "25672"))
	if pid, uptime := findBeamProcess(); pid > 0 {
		i.trace("beam.smp pid=%d 运行时长=%s", pid, uptime)
	} else {
		i.trace("beam.smp 未运行")
	}
	if tail := tailRabbitLog(3); tail != "" {
		i.trace("rabbit@localhost.log 尾部:\n%s", tail)
	}
	if mem := readMemAvailable(); mem != "" {
		i.trace("内存: %s", mem)
	}
	soft, hard := readNoFileLimit()
	i.trace("RLIMIT_NOFILE soft=%d hard=%d", soft, hard)
	i.trace("--- 诊断结束 ---")
}

func findBeamProcess() (int, time.Duration) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0
	}
	installPath := InstallPath()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid := 0
		if _, err := fmt.Sscanf(entry.Name(), "%d", &pid); err != nil || pid <= 0 {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(cmdline), "\x00", " ")
		if !strings.Contains(text, "beam.smp") || !strings.Contains(text, installPath) {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			return pid, 0
		}
		fields := strings.Fields(string(stat))
		if len(fields) < 22 {
			return pid, 0
		}
		var startTicks uint64
		fmt.Sscanf(fields[21], "%d", &startTicks)
		uptimeSec := readProcessUptime(startTicks)
		return pid, time.Duration(uptimeSec * float64(time.Second))
	}
	return 0, 0
}

func readProcessUptime(startTicks uint64) float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 1 {
		return 0
	}
	var uptime float64
	fmt.Sscanf(fields[0], "%f", &uptime)
	hz := float64(100)
	if runtime.GOOS == "linux" {
		hz = 100
	}
	return uptime - float64(startTicks)/hz
}

func tailRabbitLog(lines int) string {
	home := ServerHome()
	if home == "" {
		return ""
	}
	logPath := filepath.Join(home, "var", "log", "rabbitmq", "rabbit@localhost.log")
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	buf := make([]string, 0, lines)
	for scanner.Scan() {
		buf = append(buf, scanner.Text())
		if len(buf) > lines {
			buf = buf[1:]
		}
	}
	return strings.Join(buf, "\n")
}

func readMemAvailable() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return ""
	}
	var total, available uint64
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fmt.Sscanf(line, "MemTotal: %d kB", &total)
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			fmt.Sscanf(line, "MemAvailable: %d kB", &available)
		}
	}
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("MemAvailable=%dMB / MemTotal=%dMB", available/1024, total/1024)
}

func dirSizeHuman(path string) string {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	if total >= 1<<20 {
		return fmt.Sprintf("%.1fMB", float64(total)/(1<<20))
	}
	return fmt.Sprintf("%dKB", total>>10)
}
