//go:build windows && headless_integration

package postgresbackuputil

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"jarmaster-go/util/logutil"
)

const windowsRestoreDiagnosticLog = "jarmaster-restore-command.log"

// windowsRestoreCommand keeps the production restore command semantics while
// recording the exact account, source path, destination path, ACL and exit
// code used by PostgreSQL. This is compiled only into the CI integration
// binary so a failed CI run can distinguish a missing WAL from an ACL or
// command-line problem without guessing.
func windowsRestoreCommand(dataPath, walDir string) (string, error) {
	commandPath := filepath.Join(dataPath, "jarmaster-restore-command.cmd")
	logPath := filepath.Join(dataPath, windowsRestoreDiagnosticLog)
	commandPathForConfig := filepath.ToSlash(commandPath)
	logPathForBatch := filepath.ToSlash(logPath)
	walDirForBatch := filepath.ToSlash(walDir)
	walDirNativeForBatch := filepath.Clean(walDir)
	content := "@echo off\r\n" +
		"setlocal EnableExtensions\r\n" +
		"set \"log=" + logPathForBatch + "\"\r\n" +
		"set \"wal_dir=" + walDirForBatch + "\"\r\n" +
		"set \"wal_dir_native=" + walDirNativeForBatch + "\"\r\n" +
		"set \"source=%wal_dir%/%~1\"\r\n" +
		"set \"source_native=%wal_dir_native%\\%~1\"\r\n" +
		"for %%I in (\"%~2\") do set \"destination_absolute=%%~fI\"\r\n" +
		"for %%I in (\"%~2\") do set \"destination_parent=%%~dpI\"\r\n" +
		">>\"%log%\" echo [%date% %time%] restore_command source=%source% destination=%~2\r\n" +
		">>\"%log%\" echo expected_wal_directory=" + walDirForBatch + "\r\n" +
		"whoami /all >>\"%log%\" 2>&1\r\n" +
		">>\"%log%\" echo cwd=%CD%\r\n" +
		">>\"%log%\" echo source=%source%\r\n" +
		">>\"%log%\" echo source_native=%source_native%\r\n" +
		">>\"%log%\" echo destination=%~2\r\n" +
		">>\"%log%\" echo destination_absolute=%destination_absolute%\r\n" +
		">>\"%log%\" echo destination_parent=%destination_parent%\r\n" +
		"if exist \"%source%\" (\r\n" +
		"  >>\"%log%\" echo source_present=true\r\n" +
		"  icacls \"%source%\" >>\"%log%\" 2>&1\r\n" +
		") else (\r\n" +
		"  >>\"%log%\" echo source_present=false\r\n" +
		")\r\n" +
		"if exist \"%source_native%\" (\r\n" +
		"  >>\"%log%\" echo source_native_present=true\r\n" +
		") else (\r\n" +
		"  >>\"%log%\" echo source_native_present=false\r\n" +
		")\r\n" +
		"if exist \"%destination_parent%\" (\r\n" +
		"  >>\"%log%\" echo destination_parent_present=true\r\n" +
		") else (\r\n" +
		"  >>\"%log%\" echo destination_parent_present=false\r\n" +
		")\r\n" +
		"copy /Y \"%source%\" \"%~2\" >>\"%log%\" 2>&1\r\n" +
		"set \"rc=%errorlevel%\"\r\n" +
		">>\"%log%\" echo copy_exit_code=%rc%\r\n" +
		"exit /b %rc%\r\n"
	if err := os.WriteFile(commandPath, []byte(content), 0600); err != nil {
		return "", fmt.Errorf("写入 Windows 恢复诊断命令失败: %w", err)
	}
	// CALL is a cmd.exe builtin. PostgreSQL still receives the same source and
	// destination substitutions as with the direct COPY command.
	return "call \"" + commandPathForConfig + "\" \"%f\" \"%p\"", nil
}

func windowsRestoreDiagnostics(serviceName, dataPath, walDir string) {
	logutil.Info("Windows restore diagnostics: service=%q dataPath=%q walDir=%q", serviceName, dataPath, walDir)
	logWindowsDiagnosticCommand("sc.exe qc", "sc.exe", "qc", serviceName)
	for _, path := range []string{dataPath, walDir} {
		logWindowsPathDiagnostics(path)
	}
	if entries, err := os.ReadDir(walDir); err != nil {
		logutil.Info("Windows restore diagnostics: read WAL directory %q failed: %v", walDir, err)
	} else {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(walDir, entry.Name())
			info, statErr := entry.Info()
			if statErr != nil {
				logutil.Info("Windows restore diagnostics: WAL file=%q stat failed: %v", path, statErr)
				continue
			}
			file, openErr := os.Open(path)
			if openErr == nil {
				_ = file.Close()
			}
			logutil.Info("Windows restore diagnostics: WAL file=%q size=%d openError=%v", path, info.Size(), openErr)
			logWindowsDiagnosticCommand("icacls", "icacls.exe", path)
		}
	}
}

func windowsRestoreFailureDiagnostics(dataPath, walDir string, cause error) {
	logutil.Info("Windows restore failure diagnostics: dataPath=%q walDir=%q cause=%v", dataPath, walDir, cause)
	for _, name := range []string{"postgresql.auto.conf", "recovery.signal", windowsRestoreDiagnosticLog} {
		path := filepath.Join(dataPath, name)
		logWindowsDiagnosticFile(path, 160)
	}
	logWindowsDiagnosticCommand("pg_ctl status", filepath.Join(postgresToolDir(), "pg_ctl.exe"), "status", "-D", dataPath)
	logWindowsDiagnosticCommand("pg_controldata", filepath.Join(postgresToolDir(), "pg_controldata.exe"), dataPath)
	logWindowsDiagnosticCommand("icacls WAL directory", "icacls.exe", walDir)
	logWindowsDiagnosticLogs(filepath.Join(dataPath, "log"))
}

func logWindowsPathDiagnostics(path string) {
	info, err := os.Stat(path)
	if err != nil {
		logutil.Info("Windows restore diagnostics: path=%q statError=%v", path, err)
	} else {
		logutil.Info("Windows restore diagnostics: path=%q isDir=%t mode=%s", path, info.IsDir(), info.Mode())
	}
	logWindowsDiagnosticCommand("icacls", "icacls.exe", path)
}

func logWindowsDiagnosticCommand(label, name string, args ...string) {
	command := exec.Command(name, args...)
	output, err := command.CombinedOutput()
	result := strings.TrimSpace(string(output))
	if err != nil {
		logutil.Info("Windows restore diagnostics: %s args=%q error=%v output=%q", label, args, err, result)
		return
	}
	logutil.Info("Windows restore diagnostics: %s args=%q output=%q", label, args, result)
}

func logWindowsDiagnosticFile(path string, maxLines int) {
	file, err := os.Open(path)
	if err != nil {
		if !os.IsNotExist(err) {
			logutil.Info("Windows restore diagnostics: file=%q openError=%v", path, err)
		}
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		logutil.Info("Windows restore diagnostics: file=%q readError=%v", path, err)
		return
	}
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	logutil.Info("Windows restore diagnostics: file=%q tail=%q", path, strings.Join(lines, "\n"))
}

func logWindowsDiagnosticLogs(logDir string) {
	entries, err := os.ReadDir(logDir)
	if err != nil {
		if !os.IsNotExist(err) {
			logutil.Info("Windows restore diagnostics: PostgreSQL log directory=%q readError=%v", logDir, err)
		}
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "postgresql-") {
			continue
		}
		logWindowsDiagnosticFile(filepath.Join(logDir, entry.Name()), 120)
	}
}
