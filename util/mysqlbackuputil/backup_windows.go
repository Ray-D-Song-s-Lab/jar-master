//go:build windows

package mysqlbackuputil

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
"jarmaster-go/util/taskexec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"jarmaster-go/util/dbutil"
	"jarmaster-go/util/fileutil"
)

const mysqlClientToolName = "mysql-client"

func PlatformName() string            { return "windows" }
func mysqlToolDir() string            { return filepath.Join("run", "tools", mysqlClientToolName) }
func mysqldumpBin() (string, error)   { return mysqlTool("mysqldump.exe", "mysqldump") }
func mysqlBin() (string, error)       { return mysqlTool("mysql.exe", "mysql") }
func mysqlbinlogBin() (string, error) { return mysqlTool("mysqlbinlog.exe", "mysqlbinlog") }

func bundledMysqlTool(fileName string) (string, error) {
	candidate := filepath.Join(mysqlToolDir(), fileName)
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return "", fmt.Errorf("bundled MySQL client tool missing: %s", fileName)
}

func mysqlTool(fileName, fallback string) (string, error) {
	if path, err := bundledMysqlTool(fileName); err == nil {
		return path, nil
	}
	return exec.LookPath(fallback)
}

func EnsureMySQLClientTools(logFn func(string)) error {
	if _, err := bundledMysqlTool("mysqldump.exe"); err == nil {
		return nil
	}
	candidates := []string{filepath.Join("run", "resources", mysqlClientToolName, "windows-amd64.zip"), filepath.Join("resources", mysqlClientToolName, "windows-amd64.zip")}
	var bundle string
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			bundle = candidate
			break
		}
	}
	if bundle == "" {
		return fmt.Errorf("未找到 MySQL 客户端工具包，请将 windows-amd64.zip 放入 resources/%s", mysqlClientToolName)
	}
	dest := mysqlToolDir()
	if logFn != nil {
		logFn("解压 MySQL 客户端工具…")
	}
	_ = os.RemoveAll(dest)
	if err := fileutil.InitFolderPath(dest); err != nil {
		return err
	}
	return runCommand(logFn, "powershell", "-NoProfile", "-Command", fmt.Sprintf("Expand-Archive -Path '%s' -DestinationPath '%s' -Force", bundle, dest))
}

type BackupResult struct {
	Path, ToLSN, BinlogFile, BinlogPosition string
	SizeBytes                               int64
	BinlogStartFile, BinlogStartPosition    string
	BinlogEndFile, BinlogEndPosition        string
	ManifestPath, Checksum                  string
}

func clientDefaultsFile(target dbutil.Target) (string, func(), error) {
	dir := filepath.Join("run", "tmp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", nil, err
	}
	file, err := os.CreateTemp(dir, "mysql-backup-*.cnf")
	if err != nil {
		return "", nil, err
	}
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return "", nil, err
	}
	host := target.Host
	if host == "" {
		host = "127.0.0.1"
	}
	mode := strings.ToLower(strings.TrimSpace(target.TLSMode))
	if mode == "" {
		mode = "disabled"
	}
	contents := fmt.Sprintf("[client]\nhost=%s\nport=%s\nuser=%s\npassword=%s\nssl-mode=%s\n", optionValue(host), optionValue(target.Port), optionValue(target.User), optionValue(target.Password), strings.ToUpper(mode))
	if strings.TrimSpace(target.TLSCAFile) != "" && mode != "disabled" {
		contents += "ssl-ca=" + optionValue(target.TLSCAFile) + "\n"
	}
	_, err = file.WriteString(contents)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", nil, err
	}
	return file.Name(), func() { _ = os.Remove(file.Name()) }, nil
}

func defaultsArg(path string) string { return "--defaults-extra-file=" + path }

func RunFullBackup(target dbutil.Target, setRoot string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	return RunLogicalFullBackup(target, setRoot, compress, throttleMBps, logFn)
}

func RunLogicalFullBackup(target dbutil.Target, setRoot string, compress bool, _throttleMBps int, logFn func(string)) (BackupResult, error) {
	if err := EnsureMySQLClientTools(logFn); err != nil {
		return BackupResult{}, err
	}
	dumpBin, err := mysqldumpBin()
	if err != nil {
		return BackupResult{}, err
	}
	if err := fileutil.InitFolderPath(FullDir(setRoot)); err != nil {
		return BackupResult{}, err
	}
	defaults, cleanup, err := clientDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	dumpPath := DumpPath(setRoot, compress)
	args := []string{defaultsArg(defaults), "--single-transaction", "--routines", "--triggers", "--events", "--source-data=2", "--all-databases"}
	if logFn != nil {
		logFn("执行 mysqldump 一致性全量备份…")
	}
	if err := runCommandToFile(logFn, dumpBin, args, dumpPath, compress); err != nil {
		return BackupResult{}, err
	}
	baseline, err := ParseDumpBinlogCoordinate(dumpPath, compress)
	if err != nil {
		return BackupResult{}, err
	}
	checksum, size, err := SHA256File(dumpPath)
	if err != nil {
		return BackupResult{}, err
	}
	manifest := NewLogicalBackupManifest(PlatformName(), target, filepath.ToSlash(filepath.Join("full", filepath.Base(dumpPath))), compress, baseline)
	PopulateBackupSourceVersion(&manifest, target)
	manifest.Dump.SHA256 = checksum
	if err := WriteBackupManifest(setRoot, manifest); err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Path: dumpPath, SizeBytes: size, BinlogFile: baseline.File, BinlogPosition: baseline.Position, BinlogStartFile: baseline.File, BinlogStartPosition: baseline.Position, ManifestPath: ManifestPath(setRoot), Checksum: checksum}, nil
}

func RunIncrementalBackup(target dbutil.Target, setRoot, baseDir, runID string, compress bool, throttleMBps int, logFn func(string)) (BackupResult, error) {
	return runWindowsLogicalIncrementalBackup(target, setRoot, baseDir, runID, compress, throttleMBps, logFn)
}

func RunLogicalIncrementalBackup(target dbutil.Target, setRoot string, logFn func(string)) (BackupResult, error) {
	return runWindowsLogicalIncrementalBackup(target, setRoot, "", "", false, 0, logFn)
}

func runWindowsLogicalIncrementalBackup(target dbutil.Target, setRoot, _baseDir, _runID string, _compress bool, _throttleMBps int, logFn func(string)) (BackupResult, error) {
	if err := EnsureMySQLClientTools(logFn); err != nil {
		return BackupResult{}, err
	}
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return BackupResult{}, fmt.Errorf("此 Windows 备份集不支持远程 binlog 增量: %w", err)
	}
	if logFn != nil {
		logFn("轮转 MySQL binlog…")
	}
	if err := dbutil.FlushBinaryLogs(target); err != nil {
		return BackupResult{}, fmt.Errorf("无法轮转 binlog（需要 RELOAD 权限）: %w", err)
	}
	logs, err := dbutil.BinaryLogs(target)
	if err != nil {
		return BackupResult{}, fmt.Errorf("无法列出 binlog（需要复制客户端权限）: %w", err)
	}
	if len(logs) < 2 {
		return BackupResult{}, fmt.Errorf("未找到可归档的已关闭 binlog")
	}
	active := logs[len(logs)-1]
	baselineIndex := -1
	for index, name := range logs {
		if name == manifest.Baseline.File {
			baselineIndex = index
			break
		}
	}
	if baselineIndex < 0 {
		return BackupResult{}, fmt.Errorf("全量备份基线 binlog %s 已不在服务端，备份链已断裂", manifest.Baseline.File)
	}
	known := make(map[string]bool, len(manifest.ArchivedFiles))
	for _, item := range manifest.ArchivedFiles {
		known[item.Name] = true
	}
	var pending []string
	for _, name := range logs[baselineIndex : len(logs)-1] {
		if !known[name] {
			pending = append(pending, name)
		}
	}
	if len(pending) == 0 {
		return BackupResult{Path: BinlogDir(setRoot), BinlogFile: active, BinlogPosition: "4", BinlogEndFile: active, BinlogEndPosition: "4", ManifestPath: ManifestPath(setRoot)}, nil
	}
	bin, err := mysqlbinlogBin()
	if err != nil {
		return BackupResult{}, err
	}
	defaults, cleanup, err := clientDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	staging := BinlogStagingDir(setRoot)
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0700); err != nil {
		return BackupResult{}, err
	}
	defer os.RemoveAll(staging)
	if err := fileutil.InitFolderPath(BinlogDir(setRoot)); err != nil {
		return BackupResult{}, err
	}
	for _, name := range pending {
		if logFn != nil {
			logFn("远程拉取 binlog: " + name)
		}
		args := []string{defaultsArg(defaults), "--read-from-remote-server", "--raw", "--result-file=" + staging + string(os.PathSeparator), name}
		if err := runCommand(logFn, bin, args...); err != nil {
			return BackupResult{}, fmt.Errorf("拉取 %s 失败: %w", name, err)
		}
		source := filepath.Join(staging, name)
		checksum, size, err := SHA256File(source)
		if err != nil {
			return BackupResult{}, fmt.Errorf("校验 %s 失败: %w", name, err)
		}
		destination := filepath.Join(BinlogDir(setRoot), name)
		if existingChecksum, _, existingErr := SHA256File(destination); existingErr == nil {
			if existingChecksum != checksum {
				return BackupResult{}, fmt.Errorf("已存在未确认的 binlog 与远程内容不一致: %s", name)
			}
			_ = os.Remove(source)
		} else if !os.IsNotExist(existingErr) {
			return BackupResult{}, existingErr
		} else if err := os.Rename(source, destination); err != nil {
			return BackupResult{}, err
		}
		manifest.ArchivedFiles = append(manifest.ArchivedFiles, ArchivedBinlog{Name: name, SHA256: checksum, SizeBytes: size, ArchivedAt: time.Now().Format(time.RFC3339)})
	}
	sort.Slice(manifest.ArchivedFiles, func(i, j int) bool { return manifest.ArchivedFiles[i].Name < manifest.ArchivedFiles[j].Name })
	if err := WriteBackupManifest(setRoot, manifest); err != nil {
		return BackupResult{}, err
	}
	last := manifest.ArchivedFiles[len(manifest.ArchivedFiles)-1]
	return BackupResult{Path: BinlogDir(setRoot), SizeBytes: totalArchivedSize(manifest), BinlogFile: active, BinlogPosition: "4", BinlogStartFile: pending[0], BinlogStartPosition: "4", BinlogEndFile: last.Name, BinlogEndPosition: strconv.FormatInt(last.SizeBytes, 10), ManifestPath: ManifestPath(setRoot), Checksum: last.SHA256}, nil
}

func totalArchivedSize(manifest BackupManifest) int64 {
	var total int64
	for _, item := range manifest.ArchivedFiles {
		total += item.SizeBytes
	}
	return total
}

func RunBinlogHealthCheck(target dbutil.Target, minRetentionSeconds int64) error {
	health, err := dbutil.MySQLBinlogHealth(target)
	if err != nil {
		return err
	}
	if !health.Enabled {
		return fmt.Errorf("MySQL 未开启 binary log")
	}
	if health.AutoPurge && health.RetentionSeconds < minRetentionSeconds {
		return fmt.Errorf("MySQL binlog 自动保留期不足 %d 天", minRetentionSeconds/(24*60*60))
	}
	return nil
}

func RestoreBackup(target dbutil.Target, setRoot string, pointInTime string, _stopService bool, _compressed bool, logFn func(string)) error {
	return RestoreLogicalBackup(target, setRoot, pointInTime, logFn)
}

func RestoreLogicalBackup(target dbutil.Target, setRoot string, pointInTime string, logFn func(string)) error {
	if err := EnsureMySQLClientTools(logFn); err != nil {
		return err
	}
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return fmt.Errorf("仅支持带 manifest 的新版 Windows 备份集: %w", err)
	}
	dumpPath := filepath.Join(setRoot, filepath.FromSlash(manifest.Dump.Path))
	checksum, _, err := SHA256File(dumpPath)
	if err != nil || checksum != manifest.Dump.SHA256 {
		return fmt.Errorf("全量备份文件校验失败")
	}
	for _, item := range manifest.ArchivedFiles {
		actual, _, err := SHA256File(filepath.Join(BinlogDir(setRoot), item.Name))
		if err != nil || actual != item.SHA256 {
			return fmt.Errorf("binlog 文件校验失败: %s", item.Name)
		}
	}
	defaults, cleanup, err := clientDefaultsFile(target)
	if err != nil {
		return err
	}
	defer cleanup()
	client, err := mysqlBin()
	if err != nil {
		return err
	}
	if logFn != nil {
		logFn("导入全量 dump…")
	}
	if err := importDump(client, defaultsArg(defaults), dumpPath, manifest.Dump.Compressed); err != nil {
		return err
	}
	if len(manifest.ArchivedFiles) > 0 {
		if err := applyManifestBinlogs(setRoot, manifest, pointInTime, defaultsArg(defaults), logFn); err != nil {
			return err
		}
	}
	return dbutil.Ping(target)
}

func runCommandToFile(logFn func(string), name string, args []string, destination string, compress bool) error {
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer file.Close()
	cmd := taskexec.Command(name, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var stderrText bytes.Buffer
	var stderrWG sync.WaitGroup
	stderrWG.Add(1)
	go func() {
		defer stderrWG.Done()
		streamLines(io.TeeReader(stderr, &stderrText), logFn)
	}()
	var writer io.Writer = file
	var zip *gzip.Writer
	if compress {
		zip = gzip.NewWriter(file)
		writer = zip
	}
	_, copyErr := io.Copy(writer, stdout)
	if zip != nil {
		if err := zip.Close(); err != nil && copyErr == nil {
			copyErr = err
		}
	}
	if err := cmd.Wait(); err != nil {
		stderrWG.Wait()
		if diagnostic := strings.TrimSpace(stderrText.String()); diagnostic != "" {
			return fmt.Errorf("%w: %s", err, diagnostic)
		}
		return err
	}
	stderrWG.Wait()
	return copyErr
}

func ParseDumpBinlogCoordinate(dumpPath string, compressed bool) (BinlogCoordinate, error) {
	file, err := os.Open(dumpPath)
	if err != nil {
		return BinlogCoordinate{}, err
	}
	defer file.Close()
	var reader io.Reader = file
	if compressed {
		zip, err := gzip.NewReader(file)
		if err != nil {
			return BinlogCoordinate{}, err
		}
		defer zip.Close()
		reader = zip
	}
	scanner := bufio.NewScanner(io.LimitReader(reader, 2*1024*1024))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, "SOURCE_LOG_FILE") && !strings.Contains(line, "MASTER_LOG_FILE") {
			continue
		}
		fileName := mysqlOptionValue(line, "SOURCE_LOG_FILE")
		if fileName == "" {
			fileName = mysqlOptionValue(line, "MASTER_LOG_FILE")
		}
		position := mysqlOptionValue(line, "SOURCE_LOG_POS")
		if position == "" {
			position = mysqlOptionValue(line, "MASTER_LOG_POS")
		}
		if fileName != "" && position != "" {
			return BinlogCoordinate{File: fileName, Position: position}, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return BinlogCoordinate{}, err
	}
	return BinlogCoordinate{}, fmt.Errorf("全量 dump 中未找到 --source-data binlog 坐标")
}

func mysqlOptionValue(line, key string) string {
	needle := key + "="
	index := strings.Index(line, needle)
	if index < 0 {
		return ""
	}
	value := strings.Trim(strings.TrimSpace(line[index+len(needle):]), " ;'\"")
	if comma := strings.Index(value, ","); comma >= 0 {
		value = strings.Trim(value[:comma], " '")
	}
	return value
}

func importDump(client, defaults, dumpPath string, compressed bool) error {
	input, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	defer input.Close()
	var reader io.Reader = input
	if compressed {
		zip, err := gzip.NewReader(input)
		if err != nil {
			return err
		}
		defer zip.Close()
		reader = zip
	}
	cmd := taskexec.Command(client, defaults)
	cmd.Stdin = reader
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func applyManifestBinlogs(setRoot string, manifest BackupManifest, pointInTime, defaults string, logFn func(string)) error {
	bin, err := mysqlbinlogBin()
	if err != nil {
		return err
	}
	client, err := mysqlBin()
	if err != nil {
		return err
	}
	for index, item := range manifest.ArchivedFiles {
		if logFn != nil {
			logFn("应用 binlog: " + item.Name)
		}
		args := []string{}
		if index == 0 && item.Name == manifest.Baseline.File {
			args = append(args, "--start-position="+manifest.Baseline.Position)
		}
		if strings.TrimSpace(pointInTime) != "" {
			args = append(args, "--stop-datetime="+mysqlbinlogStopDatetime(pointInTime))
		}
		args = append(args, filepath.Join(BinlogDir(setRoot), item.Name))
		if err := pipeCommand(bin, args, client, []string{defaults}); err != nil {
			return err
		}
	}
	return nil
}

func pipeCommand(producer string, producerArgs []string, consumer string, consumerArgs []string) error {
	left := taskexec.Command(producer, producerArgs...)
	right := taskexec.Command(consumer, consumerArgs...)
	reader, err := left.StdoutPipe()
	if err != nil {
		return err
	}
	right.Stdin = reader
	left.Stderr = os.Stderr
	right.Stdout = os.Stdout
	right.Stderr = os.Stderr
	if err := right.Start(); err != nil {
		return err
	}
	if err := left.Start(); err != nil {
		_ = right.Process.Kill()
		_ = right.Wait()
		return err
	}
	leftErr := left.Wait()
	rightErr := right.Wait()
	if leftErr != nil {
		return leftErr
	}
	return rightErr
}

func streamLines(reader io.Reader, logFn func(string)) {
	if logFn == nil {
		return
	}
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		logFn(scanner.Text())
	}
}
