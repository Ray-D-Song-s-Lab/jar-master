package nativeservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	db "jarmaster-go/db/nativeservice"
	"jarmaster-go/util/installlayout"
)

type linuxController struct{ root string }

var linuxLabelLock sync.Mutex

func newController(root string) (controller, error) {
	root, err := rootPath(root)
	if err != nil {
		return nil, err
	}
	if os.Geteuid() != 0 {
		return nil, errors.New("服务部署需要以 root 运行 JarMaster")
	}
	for dir := filepath.Dir(base(root)); ; dir = filepath.Dir(dir) {
		if err := checkRootDir(dir); err != nil {
			return nil, err
		}
		if dir == "/" {
			break
		}
	}
	if err := mkdirRootDir(base(root), 0711); err != nil {
		return nil, err
	}
	if err := mkdirRootDir(filepath.Join(base(root), ".state"), 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(filepath.Join(base(root), ".state"), 0700); err != nil {
		return nil, err
	}
	return &linuxController{root: root}, nil
}

func checkRootDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return fmt.Errorf("服务部署目录及其父目录须由 root 管理且不可由其他用户改写: %s", path)
	}
	return nil
}

func mkdirRootDir(path string, mode os.FileMode) error {
	if err := os.Mkdir(path, mode); err != nil && !os.IsExist(err) {
		return err
	}
	return checkRootDir(path)
}

func (c *linuxController) prepare(id string) error {
	dir := projectDir(c.root, id)
	for _, dir := range []string{dir, filepath.Join(dir, "versions")} {
		if err := mkdirRootDir(dir, 0711); err != nil {
			return err
		}
	}
	return ensurePlainDir(DataDir(c.root, id), 0700)
}

func replaceFile(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return syncDir(filepath.Dir(to))
}

func syncDataFileOwner(dataDir, filePath string) error {
	info, err := os.Stat(dataDir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if stat.Uid == 0 && stat.Gid == 0 {
		return nil
	}
	return os.Chown(filePath, int(stat.Uid), int(stat.Gid))
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func runCommand(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	message := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("%s 执行失败: %w: %s", name, err, message)
	}
	return message, nil
}

func systemctl(args ...string) error {
	_, err := runCommand(40*time.Second, "systemctl", args...)
	return err
}

func unitPath(id string) string { return filepath.Join("/etc/systemd/system", UnitName(id)+".service") }

func unitMarker(id string) string { return "# JarMaster native service " + id + "\n" }

func ownedUnit(id string) (bool, error) {
	path := unitPath(id)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return false, fmt.Errorf("无法确认系统服务归属: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if !bytes.HasPrefix(data, []byte(unitMarker(id))) {
		return false, fmt.Errorf("无法确认系统服务归属: %s", path)
	}
	return true, nil
}

func (c *linuxController) status(id string) (Status, error) {
	props, err := installlayout.ServiceProperties(UnitName(id))
	if err != nil {
		return Status{}, err
	}
	owned, err := ownedUnit(id)
	if err != nil {
		return Status{}, err
	}
	if !owned && props["FragmentPath"] == unitPath(id) && props["DropInPaths"] == "" &&
		(props["ActiveState"] == "inactive" || props["ActiveState"] == "failed") {
		// A crash after unlinking a stopped unit can leave its old definition
		// in systemd's cache until the next daemon-reload.
		if err := systemctl("daemon-reload"); err != nil {
			return Status{}, err
		}
		props, err = installlayout.ServiceProperties(UnitName(id))
		if err != nil {
			return Status{}, err
		}
	}
	if !owned && props["LoadState"] == "not-found" {
		return Status{State: "uninstalled"}, nil
	}
	if !owned || (props["LoadState"] != "not-found" &&
		(props["FragmentPath"] != unitPath(id) || props["DropInPaths"] != "")) {
		return Status{}, fmt.Errorf("同名系统服务已存在或有自定义覆盖: %s", UnitName(id))
	}
	pid, _ := strconv.ParseUint(props["MainPID"], 10, 32)
	status := Status{Installed: true, Enabled: props["UnitFileState"] == "enabled", PID: uint32(pid)}
	switch props["ActiveState"] {
	case "active":
		status.State = "running"
	case "activating":
		status.State = "starting"
	case "deactivating":
		status.State = "stopping"
	case "failed":
		status.State = "failed"
	default:
		status.State = "stopped"
	}
	return status, nil
}

// LinuxUnit is also used by migration to verify and regenerate a managed unit.
func LinuxUnit(root, id string, launch db.Launch, mountedHome bool) []byte {
	data := DataDir(root, id)
	executable := versionPath(root, id, launch.Version)
	var out strings.Builder
	out.WriteString(unitMarker(id))
	out.WriteString("[Unit]\nDescription=JarMaster binary service " + id + "\nAfter=network.target\n")
	if mountedHome {
		out.WriteString("AssertPathIsMountPoint=/home\n")
	}
	fmt.Fprintf(&out, "RequiresMountsFor=%s %s\n\n", unitQuote(data), unitQuote(executable))
	out.WriteString("[Service]\nType=simple\n")
	fmt.Fprintf(&out, "User=%s\nGroup=%s\nWorkingDirectory=%s\n", accountName(id), accountName(id), unitPathValue(data))
	fmt.Fprintf(&out, "EnvironmentFile=%s\nExecStart=%s", unitPathValue(environmentPath(root, id)), unitQuote(executable))
	for _, arg := range launch.Config.Args {
		out.WriteByte(' ')
		out.WriteString(unitQuote(strings.ReplaceAll(arg, "$", "$$")))
	}
	out.WriteString("\nNoNewPrivileges=yes\nUMask=0077\nTimeoutStopSec=15\n")
	out.WriteString("StandardOutput=journal\nStandardError=journal\n\n[Install]\nWantedBy=multi-user.target\n")
	return []byte(out.String())
}

func unitPathValue(value string) string {
	return strings.ReplaceAll(value, "%", "%%")
}

func unitQuote(value string) string {
	return strconv.Quote(unitPathValue(value))
}

func environmentPath(root, id string) string {
	return filepath.Join(projectDir(root, id), "environment")
}

func environmentFile(env map[string]string) []byte {
	var result strings.Builder
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		fmt.Fprintf(&result, "%s=\"%s\"\n", key, escape.Replace(env[key]))
	}
	return []byte(result.String())
}

func mountedHome(root string) bool {
	if !installlayout.IsHome(root) {
		return false
	}
	var home, main unix.Stat_t
	return unix.Stat("/home", &home) == nil && unix.Stat("/", &main) == nil && home.Dev != main.Dev
}

func accountName(id string) string { return "jm-native-" + id }

func serviceAccount(id string) (int, int, error) {
	name := accountName(id)
	account, err := user.Lookup(name)
	var unknown user.UnknownUserError
	if errors.As(err, &unknown) {
		if _, err := runCommand(15*time.Second, "useradd", "--system", "--user-group", "--no-create-home",
			"--home-dir", "/nonexistent", "--shell", "/sbin/nologin", name); err != nil {
			return 0, 0, err
		}
		account, err = user.Lookup(name)
	}
	if err != nil {
		return 0, 0, err
	}
	group, err := user.LookupGroup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, uerr := strconv.Atoi(account.Uid)
	gid, gerr := strconv.Atoi(account.Gid)
	if account.HomeDir != "/nonexistent" || account.Gid != group.Gid || uid <= 0 || gid <= 0 || uerr != nil || gerr != nil {
		return 0, 0, fmt.Errorf("无法确认运行账户归属: %s", name)
	}
	return uid, gid, nil
}

type LabelRule struct{ Pattern, Type string }

func LinuxLabelRules(root string) []LabelRule {
	dir := regexp.QuoteMeta(base(root)) + "/[a-f0-9]{20}"
	return []LabelRule{
		{dir + "/versions/[a-f0-9]{20}", "bin_t"},
		{dir + "/data(/.*)?", "var_lib_t"},
	}
}

func (c *linuxController) apply(id string, launch db.Launch) error {
	if !ValidID(launch.Version) {
		return errors.New("版本 ID 无效")
	}
	if _, err := c.status(id); err != nil {
		return err
	}
	if err := c.prepare(id); err != nil {
		return err
	}
	program, data := versionPath(c.root, id, launch.Version), DataDir(c.root, id)
	var fs unix.Statfs_t
	if err := unix.Statfs(program, &fs); err != nil {
		return err
	}
	if fs.Flags&unix.ST_NOEXEC != 0 {
		return fmt.Errorf("程序所在分区设置了 noexec: %s", program)
	}
	uid, gid, err := serviceAccount(id)
	if err != nil {
		return err
	}
	binary, err := openRegular(program)
	if err != nil {
		return err
	}
	defer binary.Close()
	info, err := binary.Stat()
	if err != nil {
		return err
	}
	if info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("无法确认程序文件归属: %s", program)
	}
	if err := binary.Chown(0, gid); err != nil {
		return err
	}
	if err := binary.Chmod(0750); err != nil {
		return err
	}
	info, err = os.Lstat(data)
	if err != nil {
		return err
	}
	owner := int(info.Sys().(*syscall.Stat_t).Uid)
	if owner != 0 && owner != uid {
		return fmt.Errorf("数据目录属于其他账户: %s", data)
	}
	if owner == 0 {
		if err := os.Chown(data, uid, gid); err != nil {
			return err
		}
	}
	if err := os.Chmod(data, 0700); err != nil {
		return err
	}
	if _, err := runCommand(10*time.Second, "runuser", "-u", accountName(id), "--", "/usr/bin/test", "-x", program); err != nil {
		return fmt.Errorf("服务账户无法执行程序，请检查安装目录的访问权限: %w", err)
	}
	if err := applyLinuxLabels(c.root, id, program, data); err != nil {
		return err
	}
	if err := atomicFile(environmentPath(c.root, id), environmentFile(launch.Config.Env), 0600); err != nil {
		return err
	}
	if err := installlayout.Relabel(environmentPath(c.root, id), false); err != nil {
		return err
	}
	if err := atomicFile(unitPath(id), LinuxUnit(c.root, id, launch, mountedHome(c.root)), 0644); err != nil {
		return err
	}
	if err := installlayout.Relabel(unitPath(id), false); err != nil {
		return err
	}
	return systemctl("daemon-reload")
}

func applyLinuxLabels(root, id, program, data string) error {
	enabled, err := installlayout.SELinuxEnabled()
	if err != nil || !enabled {
		return err
	}
	linuxLabelLock.Lock()
	defer linuxLabelLock.Unlock()
	for _, rule := range LinuxLabelRules(root) {
		if err := installlayout.EnsureSELinuxRule(rule.Pattern, rule.Type); err != nil {
			return err
		}
	}
	for _, path := range []string{base(root), projectDir(root, id), filepath.Dir(program), program, data} {
		if err := installlayout.Relabel(path, false); err != nil {
			return err
		}
	}
	return nil
}

func (c *linuxController) start(id string) error {
	status, err := c.status(id)
	if err != nil || !status.Installed {
		return errors.Join(err, errors.New("服务未安装或不可启动"))
	}
	if status.State == "failed" {
		if err := systemctl("reset-failed", UnitName(id)+".service"); err != nil {
			return err
		}
	}
	return systemctl("start", UnitName(id)+".service")
}

func (c *linuxController) stop(id string) error {
	status, err := c.status(id)
	if err != nil || !status.Installed || status.State == "stopped" || status.State == "failed" {
		return err
	}
	return systemctl("stop", UnitName(id)+".service")
}

func (c *linuxController) enable(id string, enabled bool) error {
	status, err := c.status(id)
	if err != nil {
		return err
	}
	if !status.Installed {
		return errors.New("系统服务未安装")
	}
	if status.Enabled == enabled {
		return nil
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	if err := systemctl(action, UnitName(id)+".service"); err != nil {
		return err
	}
	parent := filepath.Dir(unitPath(id))
	if err := syncDir(filepath.Join(parent, "multi-user.target.wants")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return syncDir(parent)
}

func (c *linuxController) remove(id string) error {
	status, err := c.status(id)
	if err != nil {
		return err
	}
	if status.Installed {
		if err := c.enable(id, false); err != nil {
			return err
		}
		if err := c.stop(id); err != nil {
			return err
		}
		if err := os.Remove(unitPath(id)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := syncDir(filepath.Dir(unitPath(id))); err != nil {
			return err
		}
		if err := systemctl("daemon-reload"); err != nil {
			return err
		}
	}
	if err := os.Remove(environmentPath(c.root, id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *linuxController) logs(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", "-u", UnitName(id)+".service", "-n", "200", "--no-pager")
	var out logTail
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("读取系统服务日志失败: %w", err)
	}
	return string(out), nil
}
