//go:build linux

package installlayout

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"jarmaster-go/util/selinuxtools"
)

func validateRoot(root string) error {
	if !validRootPath(root) {
		return fmt.Errorf("请使用专用绝对目录（仅限 ASCII 字母、数字、点、下划线与连字符），不能直接安装到系统目录: %s", root)
	}
	for path := root; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || !info.IsDir() || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("专用安装目录及父目录必须由 root 管理且不可被其他用户改写: %s；不会自动放宽目录权限", path)
		}
		if path == "/" {
			break
		}
	}
	return nil
}

func validateOwnedFile(path string, private bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || (private && info.Mode().Perm()&0077 != 0) {
		return fmt.Errorf("安装程序及布局记录必须是 root 管理的普通文件，布局记录须仅 root 可读写: %s", path)
	}
	return nil
}

func output(name string, args ...string) (string, error) {
	data, err := selinuxtools.CombinedOutput(name, args...)
	result := strings.TrimSpace(string(data))
	if err != nil {
		return result, fmt.Errorf("%s 执行失败: %w: %s", name, err, result)
	}
	return result, nil
}

func CheckService(name, root string, paths ...string) error {
	_, err := serviceInstalled(name, root, paths...)
	return err
}

func serviceInstalled(name, root string, paths ...string) (bool, error) {
	props, err := ServiceProperties(name)
	if err != nil {
		return false, err
	}
	if err := checkServiceProperties(name, root, props, paths...); err != nil {
		return false, err
	}
	return props["LoadState"] != "not-found", nil
}

// ServiceProperties reads the supported properties on this systemd version.
// Asking for unknown property names causes systemd 219 to exit unsuccessfully.
func ServiceProperties(name string) (map[string]string, error) {
	data, err := exec.Command("systemctl", "show", name+".service").Output()
	props := parseServiceProperties(string(data))
	if err != nil && props["LoadState"] != "not-found" {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("systemctl 执行失败: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("systemctl 执行失败: %w", err)
	}
	return props, nil
}

func parseServiceProperties(data string) map[string]string {
	props := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "InaccessibleDirectories":
			key = "InaccessiblePaths"
		case "ReadOnlyDirectories":
			key = "ReadOnlyPaths"
		}
		switch key {
		case "InaccessiblePaths", "ReadOnlyPaths":
			props[key] = strings.TrimSpace(props[key] + " " + value)
		case "LoadState", "FragmentPath", "DropInPaths", "ExecStart", "WorkingDirectory", "ActiveState", "UnitFileState", "MainPID", "ProtectHome", "ProtectSystem", "BindPaths", "BindReadOnlyPaths", "RootDirectory", "RootImage":
			props[key] = value
		}
	}
	return props
}

func checkServiceProperties(name, root string, props map[string]string, paths ...string) error {
	if props["LoadState"] == "not-found" {
		return nil
	}
	if props["LoadState"] != "loaded" {
		return fmt.Errorf("无法确认服务 %s 的安装位置: %s", name, props["LoadState"])
	}
	// systemctl's serialized command includes path= before argv[]. Match the
	// executable, not an argument which might happen to contain the new root.
	executable := regexp.MustCompile(`(?:^|[ {;])path=([^ ;}]+)`).FindStringSubmatch(props["ExecStart"])
	if len(executable) != 2 || !strings.HasPrefix(executable[1], root+"/") || (name == "jarmaster" && filepath.Dir(executable[1]) != root) {
		return fmt.Errorf("同名服务 %s 已安装在其他位置，拒绝接管: %s", name, props["ExecStart"])
	}
	if work := props["WorkingDirectory"]; name == "jarmaster" && work != "" && filepath.Clean(work) != root {
		return fmt.Errorf("服务 %s 的工作目录 %s 与安装目录 %s 不一致", name, work, root)
	}
	for _, path := range append(paths, root) {
		if err := checkServicePath(name, filepath.Clean(path), props); err != nil {
			return err
		}
	}
	return nil
}

func checkServicePath(name, root string, props map[string]string) error {
	home := strings.HasPrefix(root, "/home/") || strings.HasPrefix(root, "/root/") || strings.HasPrefix(root, "/run/user/")
	if protect := props["ProtectHome"]; home && protect != "" && protect != "no" && protect != "false" {
		return fmt.Errorf("服务 %s 的 ProtectHome=%s 限制安装目录 %s，请检查该服务的 systemd 配置", name, protect, root)
	}
	for _, key := range []string{"InaccessiblePaths", "ReadOnlyPaths"} {
		for _, path := range strings.Fields(props[key]) {
			path = strings.TrimLeft(path, "-+")
			if path == "/" || root == path || strings.HasPrefix(root, path+"/") || strings.HasPrefix(path, root+"/") {
				return fmt.Errorf("服务 %s 的 %s=%s 限制安装目录", name, key, path)
			}
		}
	}
	return nil
}

func SELinuxMode() (string, error) {
	data, err := exec.Command("getenforce").Output()
	if err == nil {
		value := strings.TrimSpace(string(data))
		if value == "Disabled" || value == "Enforcing" || value == "Permissive" {
			return value, nil
		}
		return "", fmt.Errorf("无法识别 SELinux 状态: %s", value)
	}
	if !errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("无法读取 SELinux 状态: %w", err)
	}
	data, err = os.ReadFile("/sys/fs/selinux/enforce")
	if os.IsNotExist(err) {
		return "Disabled", nil
	}
	if err != nil {
		return "", err
	}
	switch strings.TrimSpace(string(data)) {
	case "1":
		return "Enforcing", nil
	case "0":
		return "Permissive", nil
	default:
		return "", fmt.Errorf("无法识别 SELinux 状态: %s", data)
	}
}

func selinuxEnabled() (bool, error) {
	mode, err := SELinuxMode()
	return mode == "Enforcing" || mode == "Permissive", err
}

// SELinuxEnabled is also used by the offline migration preflight.
func SELinuxEnabled() (bool, error) { return selinuxEnabled() }

// MountPoint returns the actual containing mount for systemd assertions.
// RequiresMountsFor handles ordering. The root filesystem needs no assertion.
func MountPoint(root string) (string, error) {
	target, err := output("findmnt", "--noheadings", "--output", "TARGET", "--target", root)
	if err != nil {
		return "", err
	}
	if target == "/" {
		return "", nil
	}
	if !filepath.IsAbs(target) || (target != root && !strings.HasPrefix(root, target+"/")) {
		return "", fmt.Errorf("无法确认 %s 的挂载点: %s", root, target)
	}
	return target, nil
}

// Prepare is used for explicit installation, never for a periodic task.
func Prepare(root string, reportSpace bool) error {
	if err := validateRoot(root); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if filepath.Dir(exe) != root {
		return fmt.Errorf("程序不在安装根目录内: %s", exe)
	}
	if err := validateOwnedFile(exe, false); err != nil {
		return err
	}
	mount, err := output("findmnt", "--noheadings", "--output", "TARGET,SOURCE,FSTYPE,OPTIONS", "--target", root)
	if err != nil {
		return err
	}
	fields := strings.Fields(mount)
	if len(fields) != 4 {
		return fmt.Errorf("无法解析安装分区: %s", mount)
	}
	if err := checkMount(fields[2], fields[3]); err != nil {
		return err
	}
	var space syscall.Statfs_t
	if err := syscall.Statfs(root, &space); err != nil {
		return err
	}
	if space.Bavail == 0 {
		return fmt.Errorf("安装分区无可用空间: %s", root)
	}
	if reportSpace {
		fmt.Printf("安装目录 %s；分区 %s (%s)，可用 %.2f GiB\n", root, fields[0], fields[1], float64(space.Bavail)*float64(space.Bsize)/(1<<30))
		var rootStat, targetStat syscall.Stat_t
		if syscall.Stat("/", &rootStat) == nil && syscall.Stat(root, &targetStat) == nil && rootStat.Dev == targetStat.Dev {
			fmt.Println("提示：安装目录与 / 位于同一分区，组件数据将占用根分区空间。")
		}
	}
	enabled, err := selinuxEnabled()
	if err != nil || !enabled {
		return err
	}
	if err := selinuxtools.Check(); err != nil {
		return err
	}
	for path := filepath.Dir(root); path != "/"; path = filepath.Dir(path) {
		context, err := output("ls", "-Zd", path)
		if err != nil {
			return err
		}
		if strings.Contains(context, ":user_home_dir_t:") || strings.Contains(context, ":user_home_t:") {
			return fmt.Errorf("父目录仍为个人家目录 SELinux 标签: %s；请使用专用安装目录，不会修改个人家目录标签", path)
		}
	}
	if err := ensureInstallRules(root, exe); err != nil {
		return err
	}
	for _, path := range []string{root, exe} {
		if err := Relabel(path, false); err != nil {
			return err
		}
	}
	return nil
}

func ensureInstallRules(root, exe string) error {
	// Only label the directory itself and managed content. An installation
	// directly on /data must not change the policy for unrelated siblings.
	base := regexp.QuoteMeta(root)
	// Older installs already have a recursive rule. Adding another one now
	// would take precedence over their more specific component labels.
	legacy := base + "(/.*)?"
	for _, pattern := range []string{base, base + "/run(/.*)?"} {
		if err := ensureRule(pattern, "usr_t", legacy); err != nil {
			return err
		}
	}
	return ensureRule(regexp.QuoteMeta(exe), "bin_t")
}

func checkMount(fs, options string) error {
	if fs == "nfs" || fs == "nfs4" || fs == "cifs" {
		return fmt.Errorf("集中安装需要本地支持 SELinux 标签的文件系统，当前为 %s", fs)
	}
	for _, option := range strings.Split(options, ",") {
		if option == "noexec" || option == "ro" || strings.HasPrefix(option, "context=") {
			return fmt.Errorf("安装分区选项 %s 不支持程序及 chroot 执行；请使用可执行、可写且支持逐文件标签的分区", option)
		}
	}
	return nil
}

// EnsureSELinuxRule adds a persistent label for a managed path on SELinux hosts.
func EnsureSELinuxRule(pattern, label string) error {
	if err := selinuxtools.Check(); err != nil {
		return err
	}
	return ensureRule(pattern, label)
}

func ensureRule(pattern, label string, covering ...string) error {
	current, err := output("semanage", "fcontext", "-l", "-C")
	if err != nil {
		return err
	}
	found := false
	for _, line := range strings.Split(current, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && (fields[0] == pattern || slices.Contains(covering, fields[0])) {
			parts := strings.Split(fields[len(fields)-1], ":")
			if len(parts) >= 3 && parts[2] == label {
				found = true
				continue
			}
			return fmt.Errorf("SELinux 本地规则冲突，不会覆盖: %s", line)
		}
	}
	if found {
		return nil
	}
	_, err = output("semanage", "fcontext", "-a", "-t", label, pattern)
	return err
}

func Relabel(path string, recursive bool) error {
	enabled, err := selinuxEnabled()
	if err != nil || !enabled {
		return err
	}
	flags := "-F"
	if recursive {
		flags = "-RF"
	}
	if _, err := output("restorecon", flags, path); err != nil {
		return err
	}
	_, err = output("matchpathcon", "-V", path)
	return err
}
