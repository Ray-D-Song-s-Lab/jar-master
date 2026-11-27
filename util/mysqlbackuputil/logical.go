//go:build linux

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

func RunLogicalFullBackup(target dbutil.Target, setRoot string, compress bool, _throttleMBps int, logFn func(string)) (BackupResult, error) {
	if err := logicalEnsureTools(logFn); err != nil {
		return BackupResult{}, err
	}
	dumpBin, err := logicalMysqldumpBin()
	if err != nil {
		return BackupResult{}, err
	}
	if err := fileutil.InitFolderPath(FullDir(setRoot)); err != nil {
		return BackupResult{}, err
	}
	defaults, cleanup, err := logicalClientDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	dumpPath := DumpPath(setRoot, compress)
	args := []string{defaultsArg(defaults), "--single-transaction", "--routines", "--triggers", "--events", "--source-data=2", "--all-databases"}
	if logFn != nil {
		logFn("执行 mysqldump 一致性全量备份…")
	}
	if err := runLogicalCommandToFile(logFn, dumpBin, args, dumpPath, compress); err != nil {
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

func RunLogicalIncrementalBackup(target dbutil.Target, setRoot string, logFn func(string)) (BackupResult, error) {
	if err := logicalEnsureTools(logFn); err != nil {
		return BackupResult{}, err
	}
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return BackupResult{}, fmt.Errorf("logical 备份集缺少有效 manifest: %w", err)
	}
	if manifest.Format != "logical" {
		return BackupResult{}, fmt.Errorf("当前备份集不是 logical 格式")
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
	bin, err := logicalMysqlbinlogBin()
	if err != nil {
		return BackupResult{}, err
	}
	defaults, cleanup, err := logicalClientDefaultsFile(target)
	if err != nil {
		return BackupResult{}, err
	}
	defer cleanup()
	staging := BinlogStagingDir(setRoot)
	if toolNeedsChroot(bin) {
		staging = filepath.Join(mysqlRootfsPath(), "run", "tmp", "mysql-backup-binlog-"+filepath.Base(setRoot))
	}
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
		args := []string{defaultsArg(defaults), "--read-from-remote-server", "--raw", "--result-file=" + logicalDefaultsPath(staging) + string(os.PathSeparator), name}
		if err := runToolCommand(logFn, bin, args...); err != nil {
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
	return BackupResult{Path: BinlogDir(setRoot), SizeBytes: totalLogicalArchivedSize(manifest), BinlogFile: active, BinlogPosition: "4", BinlogStartFile: pending[0], BinlogStartPosition: "4", BinlogEndFile: last.Name, BinlogEndPosition: strconv.FormatInt(last.SizeBytes, 10), ManifestPath: ManifestPath(setRoot), Checksum: last.SHA256}, nil
}

func totalLogicalArchivedSize(manifest BackupManifest) int64 {
	var total int64
	for _, item := range manifest.ArchivedFiles {
		total += item.SizeBytes
	}
	return total
}

func RestoreLogicalBackup(target dbutil.Target, setRoot, pointInTime string, logFn func(string)) error {
	if err := logicalEnsureTools(logFn); err != nil {
		return err
	}
	manifest, err := ReadBackupManifest(setRoot)
	if err != nil {
		return fmt.Errorf("仅支持带 manifest 的 logical 备份集: %w", err)
	}
	if manifest.Format != "logical" {
		return fmt.Errorf("备份集不是 logical 格式")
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
	defaults, cleanup, err := logicalClientDefaultsFile(target)
	if err != nil {
		return err
	}
	defer cleanup()
	client, err := logicalMysqlBin()
	if err != nil {
		return err
	}
	if logFn != nil {
		logFn("导入全量 dump…")
	}
	if err := importLogicalDump(client, defaultsArg(defaults), dumpPath, manifest.Dump.Compressed); err != nil {
		return err
	}
	if len(manifest.ArchivedFiles) > 0 {
		if err := applyLogicalBinlogs(setRoot, manifest, pointInTime, defaultsArg(defaults), logFn); err != nil {
			return err
		}
	}
	return dbutil.Ping(target)
}

func logicalClientDefaultsFile(target dbutil.Target) (string, func(), error) {
	dir := filepath.Join("run", "tmp")
	if mysqlUseChroot() {
		dir = filepath.Join(mysqlRootfsPath(), "run", "tmp")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", nil, err
	}
	tempPaths := make([]string, 0, 2)
	cleanup := func() {
		for _, path := range tempPaths {
			_ = os.Remove(path)
		}
	}
	mode := strings.ToLower(strings.TrimSpace(target.TLSMode))
	if mode == "" {
		mode = "disabled"
	}
	caPath := strings.TrimSpace(target.TLSCAFile)
	if caPath != "" && mode != "disabled" && mysqlUseChroot() {
		caFile, err := os.CreateTemp(dir, "mysql-backup-ca-*.pem")
		if err != nil {
			return "", cleanup, err
		}
		caPath = caFile.Name()
		tempPaths = append(tempPaths, caPath)
		if err := caFile.Close(); err != nil {
			cleanup()
			return "", cleanup, err
		}
		if err := fileutil.CopyFile(target.TLSCAFile, caPath); err != nil {
			cleanup()
			return "", cleanup, err
		}
		if err := os.Chmod(caPath, 0600); err != nil {
			cleanup()
			return "", cleanup, err
		}
	}
	file, err := os.CreateTemp(dir, "mysql-backup-*.cnf")
	if err != nil {
		cleanup()
		return "", cleanup, err
	}
	tempPaths = append(tempPaths, file.Name())
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		cleanup()
		return "", cleanup, err
	}
	host := target.Host
	if host == "" {
		host = "127.0.0.1"
	}
	contents := fmt.Sprintf("[client]\nhost=%s\nport=%s\nuser=%s\npassword=%s\nssl-mode=%s\n", optionValue(host), optionValue(target.Port), optionValue(target.User), optionValue(target.Password), strings.ToUpper(mode))
	if caPath != "" && mode != "disabled" {
		contents += "ssl-ca=" + optionValue(logicalDefaultsPath(caPath)) + "\n"
	}
	if _, err := file.WriteString(contents); err != nil {
		_ = file.Close()
		cleanup()
		return "", cleanup, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", cleanup, err
	}
	return file.Name(), cleanup, nil
}

func defaultsArg(path string) string { return "--defaults-extra-file=" + logicalDefaultsPath(path) }

func logicalDefaultsPath(path string) string {
	rootfs := mysqlRootfsPath()
	absolutePath, err := filepath.Abs(path)
	if err == nil {
		absoluteRootfs, rootErr := filepath.Abs(rootfs)
		if rootErr == nil {
			prefix := absoluteRootfs + string(os.PathSeparator)
			if strings.HasPrefix(absolutePath, prefix) {
				return filepath.ToSlash("/" + strings.TrimPrefix(absolutePath, prefix))
			}
		}
	}
	return path
}

func runLogicalCommandToFile(logFn func(string), name []string, args []string, destination string, compress bool) error {
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer file.Close()
	cmd := newToolCommand(name, args...)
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
	var zipWriter *gzip.Writer
	if compress {
		zipWriter = gzip.NewWriter(file)
		writer = zipWriter
	}
	_, copyErr := io.Copy(writer, stdout)
	if zipWriter != nil {
		if err := zipWriter.Close(); err != nil && copyErr == nil {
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
		zipReader, err := gzip.NewReader(file)
		if err != nil {
			return BinlogCoordinate{}, err
		}
		defer zipReader.Close()
		reader = zipReader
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

func importLogicalDump(client []string, defaults, dumpPath string, compressed bool) error {
	input, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	defer input.Close()
	var reader io.Reader = input
	if compressed {
		zipReader, err := gzip.NewReader(input)
		if err != nil {
			return err
		}
		defer zipReader.Close()
		reader = zipReader
	}
	cmd := newToolCommand(client, defaults)
	cmd.Stdin = reader
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func applyLogicalBinlogs(setRoot string, manifest BackupManifest, pointInTime, defaults string, logFn func(string)) error {
	bin, err := logicalMysqlbinlogBin()
	if err != nil {
		return err
	}
	client, err := logicalMysqlBin()
	if err != nil {
		return err
	}
	for index, item := range manifest.ArchivedFiles {
		if logFn != nil {
			logFn("应用 binlog: " + item.Name)
		}
		inputPath, cleanup, err := stageToolInput(bin, filepath.Join(BinlogDir(setRoot), item.Name))
		if err != nil {
			return err
		}
		args := []string{}
		if index == 0 && item.Name == manifest.Baseline.File {
			args = append(args, "--start-position="+manifest.Baseline.Position)
		}
		if strings.TrimSpace(pointInTime) != "" {
			args = append(args, "--stop-datetime="+mysqlbinlogStopDatetime(pointInTime))
		}
		args = append(args, inputPath)
		pipeErr := pipeCommand(bin, args, client, []string{defaults})
		cleanup()
		if pipeErr != nil {
			return pipeErr
		}
	}
	return nil
}

func pipeCommand(producer []string, producerArgs []string, consumer []string, consumerArgs []string) error {
	left := newToolCommand(producer, producerArgs...)
	right := newToolCommand(consumer, consumerArgs...)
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

func newToolCommand(command []string, args ...string) *exec.Cmd {
	fullArgs := append(append([]string{}, command[1:]...), args...)
	return taskexec.Command(command[0], fullArgs...)
}

func runToolCommand(logFn func(string), command []string, args ...string) error {
	fullArgs := append(append([]string{}, command[1:]...), args...)
	return runCommand(logFn, command[0], fullArgs...)
}

func toolNeedsChroot(command []string) bool {
	return len(command) >= 3 && filepath.Base(command[0]) == "chroot"
}

func stageToolInput(command []string, path string) (string, func(), error) {
	if !toolNeedsChroot(command) {
		return path, func() {}, nil
	}
	stageDir := filepath.Join(mysqlRootfsPath(), "run", "tmp", fmt.Sprintf("mysql-backup-input-%d", os.Getpid()))
	if err := os.MkdirAll(stageDir, 0700); err != nil {
		return "", nil, err
	}
	staged := filepath.Join(stageDir, filepath.Base(path))
	if err := fileutil.CopyFile(path, staged); err != nil {
		_ = os.RemoveAll(stageDir)
		return "", nil, err
	}
	return logicalDefaultsPath(staged), func() { _ = os.RemoveAll(stageDir) }, nil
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
