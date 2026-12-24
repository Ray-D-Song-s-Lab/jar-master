//go:build linux

package chrootbundle

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"jarmaster-go/util/fileutil"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/privatefile"
	"jarmaster-go/util/privilegeutil"
	"jarmaster-go/util/selinuxtools"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RunInstall unpacks the bundle and runs its install.sh, forwarding every line
// the script prints to onProgress. The command line comes from args because
// each upstream script takes a different set of flags and rejects unknown ones.
func (b Bundle) RunInstall(args func(script string) []string, extraEnv []string, onProgress func(string)) error {
	emit := func(format string, values ...any) {
		message := fmt.Sprintf(format, values...)
		logutil.Info("[%s install] %s", b.Name, message)
		if onProgress != nil {
			onProgress(message)
		}
	}

	if !CanInstall() {
		return fmt.Errorf("当前系统不支持自动安装 %s（%s），仅支持 linux-amd64", b.Label, TargetName())
	}
	if !privilegeutil.IsRoot() {
		return fmt.Errorf("安装 %s 需要 root 权限，请以 root 运行 JarMaster", b.Label)
	}
	if installlayout.Root() != "" {
		prefix, paths := managedPaths(args(""))
		if prefix == "" {
			return fmt.Errorf("%s 缺少安装目录", b.Label)
		}
		if err := installlayout.CheckService(b.ServiceName, prefix, paths...); err != nil {
			return err
		}
	}

	bundle, err := b.BundlePath()
	if err != nil {
		return err
	}
	bundle, err = filepath.Abs(bundle)
	if err != nil {
		return err
	}

	extractDir := filepath.Join(b.StateDir(), "_extract")
	defer os.RemoveAll(extractDir)
	emit("解压安装包 %s ...", bundle)
	if err := b.extract(bundle, extractDir, emit); err != nil {
		return err
	}

	packageDir, err := findPackageDir(extractDir)
	if err != nil {
		return err
	}
	if installlayout.Root() != "" {
		if _, err := os.Stat(filepath.Join(packageDir, "install-layout.sh")); err != nil {
			return fmt.Errorf("%s 安装包不支持跟随安装目录的集中布局，请更新组件安装包后重试", b.Label)
		}
		enabled, err := installlayout.SELinuxEnabled()
		if err != nil {
			return err
		}
		if enabled {
			if err := enableLayoutSELinux(filepath.Join(packageDir, "install-layout.sh")); err != nil {
				return err
			}
			path, cleanup, err := selinuxtools.ComponentPath()
			if err != nil {
				return err
			}
			defer cleanup()
			if path != "" {
				extraEnv = append(extraEnv, "PATH="+path)
			}
		}
	}

	emit("执行 %s 安装脚本，这一步会复制 rootfs 并注册 systemd 服务，请耐心等待...", b.Label)
	script := filepath.Join(packageDir, "install.sh")
	installArgs := args(script)
	if needsLegacySystemd(b.ServiceName) {
		installArgs = append([]string{"-c", legacySystemd, "jarmaster-component-install"}, installArgs...)
	}
	if err := runStreaming(emit, extraEnv, "bash", installArgs...); err != nil {
		return fmt.Errorf("%s 安装脚本执行失败: %w", b.Label, err)
	}

	b.saveManifest(packageDir, emit)
	emit("安装完成，服务 %s 已启动", b.ServiceName)
	return nil
}

// All five install.sh adapters emit a script followed by flag/value pairs.
func managedPaths(args []string) (prefix string, paths []string) {
	for i := 1; i+1 < len(args); i += 2 {
		switch args[i] {
		case "--prefix":
			prefix = args[i+1]
		case "--data-dir", "--conf-dir", "--certs-dir", "--www-dir", "--log-dir", "--credentials-file":
			paths = append(paths, args[i+1])
		}
	}
	return prefix, paths
}

// The pinned chroot bundles gate layout_prepare's SELinux block on /home.
// Adapt only the temporary extracted copy, keeping the original rules, checks
// and layout_apply timing (before initdb or the first service start).
func enableLayoutSELinux(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("组件布局脚本必须为普通文件: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	const guard = "\n" + `  [[ "$layout_home" == 1 ]] || return 0` + "\n"
	script := string(raw)
	if strings.Count(script, guard) != 1 {
		return fmt.Errorf("无法确认组件安装包的 SELinux 布局检查: %s", path)
	}
	// The script is sourced by root. Replace it atomically rather than
	// writing through a potential archive hard link.
	return privatefile.Write(path, []byte(strings.Replace(script, guard, "\n", 1)))
}

func needsLegacySystemd(service string) bool {
	out, err := exec.Command("systemctl", "show", service+".service", "--property=LoadState,ExecStart,ProtectHome,InaccessiblePaths,ReadOnlyPaths").Output()
	var exit *exec.ExitError
	state := "\n" + string(out) + "\n"
	return errors.As(err, &exit) && exit.ExitCode() == 1 &&
		(strings.Contains(state, "\nLoadState=not-found\n") || strings.Contains(state, "\nLoadState=loaded\n"))
}

// systemd 219 rejects the property names used in the bundled scripts. Query
// all properties and pass only those needed by their service checks.
const legacySystemd = `
systemctl() {
    if [[ "${1-}" != show || "${3-}" != --property=LoadState,ExecStart,ProtectHome,InaccessiblePaths,ReadOnlyPaths || "$#" != 3 ]]; then
        command systemctl "$@"
        return
    fi
    local output
    output="$(command systemctl show "$2")" || return
    printf '%s\n' "$output" | sed -n \
        -e '/^\(LoadState\|ExecStart\|ProtectHome\|InaccessiblePaths\|ReadOnlyPaths\)=/p' \
        -e 's/^InaccessibleDirectories=/InaccessiblePaths=/p' \
        -e 's/^ReadOnlyDirectories=/ReadOnlyPaths=/p'
}
source "$@"
`

func (b Bundle) extract(bundle, extractDir string, emit func(string, ...any)) error {
	if _, err := exec.LookPath("tar"); err != nil {
		return fmt.Errorf("解压 %s 安装包需要系统的 tar 命令，未在 PATH 中找到", b.Label)
	}
	_ = os.RemoveAll(extractDir)
	if err := fileutil.InitFolderPath(extractDir); err != nil {
		return fmt.Errorf("创建解压目录失败: %s", extractDir)
	}
	// The rootfs carries symlinks, hard links and ownership that matter at
	// runtime, and upstream packs it with --numeric-owner; system tar restores
	// all of that faithfully, unlike a hand-rolled archive/tar walk.
	if err := runStreaming(emit, nil, "tar", "-xzf", bundle, "-C", extractDir, "--numeric-owner", "-p"); err != nil {
		return fmt.Errorf("解压 %s 安装包失败: %w", b.Label, err)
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

// runStreaming runs a command and reports its combined output line by line, so
// the install page shows progress instead of freezing for several minutes.
func runStreaming(emit func(string, ...any), extraEnv []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if len(extraEnv) > 0 {
		cmd.Env = mergeEnv(os.Environ(), extraEnv)
	}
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

func mergeEnv(base, overrides []string) []string {
	result := append([]string(nil), base...)
	index := make(map[string]int, len(result))
	for i, item := range result {
		if name, _, ok := strings.Cut(item, "="); ok {
			index[name] = i
		}
	}
	for _, item := range overrides {
		name, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if i, exists := index[name]; exists {
			result[i] = item
			continue
		}
		index[name] = len(result)
		result = append(result, item)
	}
	return result
}
