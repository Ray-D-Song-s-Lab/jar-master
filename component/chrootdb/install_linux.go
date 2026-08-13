//go:build linux

package chrootdb

import (
	"bufio"
	"fmt"
	"io"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/pathutil"
	"jarmaster-go/util/privilegeutil"
	"os"
	"os/exec"
	"path/filepath"
)

// Install unpacks the bundle and runs its install.sh, forwarding every line the
// script prints to onProgress. It returns the connection settings read back
// from the credentials file the script wrote.
func (k Kind) Install(options InstallOptions, onProgress func(string)) (Result, error) {
	emit := func(format string, args ...any) {
		message := fmt.Sprintf(format, args...)
		logutil.Info("[%s install] %s", k.Name, message)
		if onProgress != nil {
			onProgress(message)
		}
	}

	if !CanInstall() {
		return Result{}, fmt.Errorf("当前系统不支持自动安装 %s（%s），仅支持 linux-amd64", k.Label, TargetName())
	}
	if !privilegeutil.IsRoot() {
		return Result{}, fmt.Errorf("安装 %s 需要 root 权限，请以 root 运行 JarMaster", k.Label)
	}

	options, err := k.resolveOptions(options)
	if err != nil {
		return Result{}, err
	}
	emit("安装目录: %s，数据目录: %s，端口: %s", options.InstallPath, options.DataPath, options.Port)

	bundle, err := k.BundlePath()
	if err != nil {
		return Result{}, err
	}
	bundle, err = filepath.Abs(bundle)
	if err != nil {
		return Result{}, err
	}

	extractDir := filepath.Join(k.StateDir(), "_extract")
	defer os.RemoveAll(extractDir)
	emit("解压安装包 %s ...", bundle)
	if err := k.extract(bundle, extractDir, emit); err != nil {
		return Result{}, err
	}

	packageDir, err := findPackageDir(extractDir)
	if err != nil {
		return Result{}, err
	}

	emit("执行 %s 安装脚本，这一步会复制 rootfs 并注册 systemd 服务，请耐心等待...", k.Label)
	script := filepath.Join(packageDir, "install.sh")
	if err := runStreaming(emit, "bash", k.installArgs(script, options)...); err != nil {
		return Result{}, fmt.Errorf("%s 安装脚本执行失败: %w", k.Label, err)
	}

	k.saveManifest(packageDir, emit)

	credentials, err := k.ReadCredentials()
	if err != nil {
		return Result{}, err
	}
	emit("安装完成，服务 %s 已启动", k.ServiceName)
	return Result{
		Host:     "127.0.0.1",
		Port:     options.Port,
		User:     credentials.User,
		Password: credentials.Password,
	}, nil
}

// resolveOptions fills in the upstream defaults and rejects paths the bundled
// scripts cannot handle. Validation lives here as well as in the API layer so
// that paths edited straight into the YAML are checked too.
func (k Kind) resolveOptions(options InstallOptions) (InstallOptions, error) {
	if options.InstallPath == "" {
		options.InstallPath = k.DefaultPrefix
	}
	if options.DataPath == "" {
		options.DataPath = k.DefaultDataDir
	}
	if options.Port == "" {
		options.Port = k.DefaultPort
	}
	if options.Listen == "" {
		options.Listen = k.ListenDefault
	}
	installPath, err := pathutil.ValidateInstallPath(k.Label+" ", options.InstallPath)
	if err != nil {
		return options, err
	}
	dataPath, err := pathutil.ValidateInstallPath(k.Label+"数据", options.DataPath)
	if err != nil {
		return options, err
	}
	options.InstallPath = installPath
	options.DataPath = dataPath
	return options, nil
}

func (k Kind) extract(bundle, extractDir string, emit func(string, ...any)) error {
	if _, err := exec.LookPath("tar"); err != nil {
		return fmt.Errorf("解压 %s 安装包需要系统的 tar 命令，未在 PATH 中找到", k.Label)
	}
	_ = os.RemoveAll(extractDir)
	if err := fileutil.InitFolderPath(extractDir); err != nil {
		return fmt.Errorf("创建解压目录失败: %s", extractDir)
	}
	// The rootfs carries symlinks, hard links and ownership that matter at
	// runtime, and upstream packs it with --numeric-owner; system tar restores
	// all of that faithfully, unlike a hand-rolled archive/tar walk.
	if err := runStreaming(emit, "tar", "-xzf", bundle, "-C", extractDir, "--numeric-owner", "-p"); err != nil {
		return fmt.Errorf("解压 %s 安装包失败: %w", k.Label, err)
	}
	return nil
}

// findPackageDir locates the directory holding install.sh. The archive's top
// level directory carries the bundle version, so it cannot be hard-coded.
func findPackageDir(extractDir string) (string, error) {
	if _, err := os.Stat(filepath.Join(extractDir, "install.sh")); err == nil {
		return extractDir, nil
	}
	entries, err := os.ReadDir(extractDir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(extractDir, entry.Name())
		if _, err := os.Stat(filepath.Join(candidate, "install.sh")); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("安装包中未找到 install.sh")
}

// saveManifest keeps the bundle version around for the status API. A failure
// here only costs the version display, so it must not fail the install.
func (k Kind) saveManifest(packageDir string, emit func(string, ...any)) {
	source := filepath.Join(packageDir, "manifest.json")
	data, err := os.ReadFile(source)
	if err != nil {
		return
	}
	if err := fileutil.InitFolderPath(k.StateDir()); err != nil {
		emit("记录安装包版本失败: %v", err)
		return
	}
	if err := os.WriteFile(k.manifestPath(), data, 0644); err != nil {
		emit("记录安装包版本失败: %v", err)
	}
}

// runStreaming runs a command and reports its combined output line by line, so
// the install page shows progress instead of freezing for several minutes.
func runStreaming(emit func(string, ...any), name string, args ...string) error {
	cmd := exec.Command(name, args...)
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		_ = writer.Close()
		return err
	}
	done := make(chan error, 1)
	go func() {
		waitErr := cmd.Wait()
		_ = writer.Close()
		done <- waitErr
	}()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" {
			emit("%s", line)
		}
	}
	_ = reader.CloseWithError(io.EOF)
	return <-done
}
