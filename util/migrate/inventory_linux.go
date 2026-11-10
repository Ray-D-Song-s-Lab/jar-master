package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"jarmaster-go/component/chrootdb"
	"jarmaster-go/component/chrootnginx"
	"jarmaster-go/component/chrootrabbitmq"
	"jarmaster-go/component/chrootredis"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/selinuxtools"
)

const legacyRoot = "/opt/jarmaster"
const unitDir = "/etc/systemd/system"

var safePath = regexp.MustCompile("^/[a-zA-Z0-9_./-]+$")
var safeName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$")
var systemdExecutable = regexp.MustCompile("(?:^|[ {;])path=([^ ;}]+)")

type move struct {
	From, To      string
	Device, Inode uint64
	Bytes         uint64
}

type change struct {
	Path          string
	Before, After []byte
	Mode          fs.FileMode
	Create        bool
}

type service struct {
	Name    string
	Active  bool
	Enabled string
	Mounts  []string
}

type component struct {
	Name, Unit string
	Paths      map[string]string
}

type inventory struct {
	Target, Executable, Filesystem string
	Moves                          []move
	Services                       []service // start order
	Files                          []change
	Components                     []component
	RuntimeMounts                  []runtimeMountRecord
	External                       []string
	Bytes, RootBytes, Free         uint64
}

type mountInfo struct {
	Target, Root, Filesystem, Source string
}

type runtimeMount struct {
	Source, Filesystem string
}

type runtimeMountRecord struct {
	Path, Source, Filesystem string
}

func inside(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

func isManagedChrootDevice(path, root string, info syscall.Stat_t) bool {
	if filepath.Dir(path) != filepath.Join(root, "rootfs", "dev") || info.Mode&syscall.S_IFMT != syscall.S_IFCHR {
		return false
	}
	devices := map[string]uint64{
		"console": unix.Mkdev(5, 1),
		"full":    unix.Mkdev(1, 7),
		"null":    unix.Mkdev(1, 3),
		"ptmx":    unix.Mkdev(5, 2),
		"random":  unix.Mkdev(1, 8),
		"tty":     unix.Mkdev(5, 0),
		"urandom": unix.Mkdev(1, 9),
		"zero":    unix.Mkdev(1, 5),
	}
	want, ok := devices[filepath.Base(path)]
	return ok && uint64(info.Rdev) == want
}

func movesOverlap(prior move, from, to, target string) bool {
	if inside(from, prior.From) || inside(prior.From, from) {
		return true
	}
	if !inside(to, prior.To) && !inside(prior.To, to) {
		return false
	}
	// Component trees are copied into the main installation's destination.
	// This parent-child relationship is intentional; overlapping component
	// destinations still fail below.
	return !((prior.To == target && to != target && inside(to, target)) ||
		(to == target && prior.To != target && inside(prior.To, target)))
}

func (p *inventory) rebase(path string) string {
	for _, m := range p.Moves {
		if inside(path, m.From) {
			return m.To + strings.TrimPrefix(path, m.From)
		}
	}
	return path
}

// Replace complete path tokens. In particular, /opt/foo must not match /opt/foobar.
var pathToken = regexp.MustCompile("/[a-zA-Z0-9_./-]+")

func (p *inventory) rewrite(text string) string {
	return pathToken.ReplaceAllStringFunc(text, p.rebase)
}

func run(name string, args ...string) (string, error) {
	out, err := selinuxtools.CombinedOutput(name, args...)
	result := strings.TrimSpace(string(out))
	if err != nil {
		return result, fmt.Errorf("%s: %w: %s", name, err, result)
	}
	return result, nil
}

func properties(name string) (map[string]string, error) {
	out, err := run("systemctl", "show", name+".service", "--property=LoadState,FragmentPath,DropInPaths,ExecStart,WorkingDirectory,ActiveState,UnitFileState,MainPID,ProtectHome,ProtectSystem,InaccessiblePaths,ReadOnlyPaths,BindPaths,BindReadOnlyPaths,RootDirectory,RootImage")
	if err != nil && !strings.Contains("\n"+out+"\n", "\nLoadState=not-found\n") {
		return nil, err
	}
	result := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		key, value, _ := strings.Cut(line, "=")
		result[key] = value
	}
	return result, nil
}

func stat(path string) (syscall.Stat_t, error) {
	var s syscall.Stat_t
	err := syscall.Lstat(path, &s)
	return s, err
}

func secureDir(path string) error {
	if !safePath.MatchString(path) || filepath.Clean(path) != path {
		return fmt.Errorf("目录不是规范的绝对路径: %s", path)
	}
	for ; ; path = filepath.Dir(path) {
		info, err := stat(path)
		if err != nil {
			return err
		}
		if info.Uid != 0 || info.Mode&syscall.S_IFMT != syscall.S_IFDIR || info.Mode&0022 != 0 {
			if path == "/var/log" && info.Uid == 0 && info.Mode&syscall.S_IFMT == syscall.S_IFDIR && info.Mode&0777 == 0775 {
				group, err := user.LookupGroupId(strconv.FormatUint(uint64(info.Gid), 10))
				if err == nil && trustedSyslogLogDirectory(path, info, group.Name) {
					continue
				}
			}
			return fmt.Errorf("目录或父目录由非 root 管理，或是符号链接: %s", path)
		}
		if path == "/" {
			return nil
		}
	}
}

func trustedSyslogLogDirectory(path string, info syscall.Stat_t, group string) bool {
	return path == "/var/log" && group == "syslog" && info.Uid == 0 &&
		info.Mode&syscall.S_IFMT == syscall.S_IFDIR && info.Mode&0777 == 0775 && info.Mode&0002 == 0
}

func checkHome(target string, empty bool) (string, uint64, error) {
	if !installlayout.IsHome(target) || !safePath.MatchString(target) || filepath.Clean(target) != target {
		return "", 0, fmt.Errorf("目标必须为 /home 下的专用绝对路径: %s", target)
	}
	if err := secureDir(filepath.Dir(target)); err != nil {
		return "", 0, err
	}
	probe := target
	if err := secureDir(target); err != nil {
		if !empty || !os.IsNotExist(err) {
			return "", 0, err
		}
		probe = filepath.Dir(target)
	} else if empty {
		items, err := os.ReadDir(target)
		if err != nil || len(items) != 0 {
			return "", 0, fmt.Errorf("目标目录必须为空: %s", target)
		}
	}
	actual, err := run("findmnt", "-n", "-o", "TARGET,SOURCE,FSTYPE,OPTIONS", "-T", probe)
	if err != nil {
		return "", 0, err
	}
	fields := strings.Fields(actual)
	if len(fields) != 4 || fields[0] != "/home" {
		return "", 0, fmt.Errorf("目标必须位于独立挂载的 /home: %s", actual)
	}
	switch fields[2] {
	case "ext4", "xfs", "btrfs":
	default:
		return "", 0, fmt.Errorf("不支持的 /home 文件系统: %s", fields[2])
	}
	for _, opt := range strings.Split(fields[3], ",") {
		if opt == "ro" || opt == "noexec" || opt == "nosuid" || strings.Contains(opt, "context=") {
			return "", 0, fmt.Errorf("/home 挂载选项不支持迁移: %s", opt)
		}
	}
	root, err := stat("/")
	if err != nil {
		return "", 0, err
	}
	home, err := stat("/home")
	if err != nil {
		return "", 0, err
	}
	if home.Dev == root.Dev {
		return "", 0, fmt.Errorf("/home 与 / 使用同一文件系统，无法释放根分区容量")
	}
	property, err := run("systemctl", "show", "home.mount", "--property=FragmentPath")
	persisted, found := strings.CutPrefix(property, "FragmentPath=")
	if err != nil || !found || !(strings.HasPrefix(persisted, "/etc/systemd/system/") || strings.HasPrefix(persisted, "/run/systemd/generator/")) {
		return "", 0, fmt.Errorf("请通过 /etc/fstab 或持久的 home.mount 定义 /home 挂载")
	}
	var space syscall.Statfs_t
	if err := syscall.Statfs(probe, &space); err != nil {
		return "", 0, err
	}
	return strings.Join(fields[1:3], " "), space.Bavail * uint64(space.Bsize), nil
}

func parseMountInfo(raw string) []mountInfo {
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\").Replace
	var mounts []mountInfo
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		separator := -1
		for i, field := range fields {
			if field == "-" {
				separator = i
				break
			}
		}
		if separator < 6 || len(fields) < separator+3 {
			continue
		}
		mounts = append(mounts, mountInfo{
			Target:     unescape(fields[4]),
			Root:       unescape(fields[3]),
			Filesystem: fields[separator+1],
			Source:     unescape(fields[separator+2]),
		})
	}
	return mounts
}

func mountPointsBelow(path string) ([]mountInfo, error) {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var result []mountInfo
	for _, mount := range parseMountInfo(string(raw)) {
		if inside(mount.Target, path) {
			result = append(result, mount)
		}
	}
	return result, nil
}

func mountedBelow(path string) (string, error) {
	mounts, err := mountPointsBelow(path)
	if err != nil || len(mounts) == 0 {
		return "", err
	}
	return mounts[0].Target, nil
}

func verifyRuntimeMount(mount mountInfo, expected runtimeMount) error {
	if expected.Filesystem != "" {
		if mount.Filesystem != expected.Filesystem || mount.Source != expected.Source || mount.Root != "/" {
			return fmt.Errorf("挂载来源与组件运行方式不符: %s (%s %s)", mount.Target, mount.Filesystem, mount.Source)
		}
		return nil
	}
	var mounted, source syscall.Stat_t
	if err := syscall.Stat(mount.Target, &mounted); err != nil {
		return err
	}
	if err := syscall.Stat(expected.Source, &source); err != nil {
		return err
	}
	if mounted.Mode&syscall.S_IFMT != syscall.S_IFDIR || source.Mode&syscall.S_IFMT != syscall.S_IFDIR ||
		mounted.Dev != source.Dev || mounted.Ino != source.Ino {
		return fmt.Errorf("挂载来源与组件登记目录不符: %s → %s", mount.Target, expected.Source)
	}
	return nil
}

func (p *inventory) addMove(from, to string) error {
	return p.addMoveWithMounts(from, to, nil)
}

func (p *inventory) addMoveWithMounts(from, to string, allowedMounts map[string]runtimeMount) error {
	for _, m := range p.Moves {
		if movesOverlap(m, from, to, p.Target) {
			return fmt.Errorf("迁移路径重叠: %s → %s 与 %s → %s", from, to, m.From, m.To)
		}
	}
	if err := secureDir(filepath.Dir(from)); err != nil {
		return err
	}
	s, err := stat(from)
	if err != nil {
		return err
	}
	switch s.Mode & syscall.S_IFMT {
	case syscall.S_IFDIR, syscall.S_IFREG:
	default:
		return fmt.Errorf("迁移目录或文件类型不受支持: %s", from)
	}
	mounts, err := mountPointsBelow(from)
	if err != nil {
		return err
	}
	skipMounts := make(map[string]struct{}, len(mounts))
	for _, mount := range mounts {
		expected, ok := allowedMounts[mount.Target]
		if !ok {
			return fmt.Errorf("来源包含挂载点: %s", mount.Target)
		}
		if err := verifyRuntimeMount(mount, expected); err != nil {
			return err
		}
		if _, duplicate := skipMounts[mount.Target]; duplicate {
			return fmt.Errorf("来源包含重复挂载点: %s", mount.Target)
		}
		skipMounts[mount.Target] = struct{}{}
	}
	root, err := stat("/")
	if err != nil {
		return err
	}
	var size uint64
	seen := map[uint64]uint64{}
	hardlinks := map[uint64]uint64{}
	err = filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if _, ok := skipMounts[path]; ok {
			return filepath.SkipDir
		}
		entry, err := stat(path)
		if err != nil {
			return err
		}
		if entry.Dev != s.Dev {
			return fmt.Errorf("来源中包含其他文件系统: %s", path)
		}
		switch entry.Mode & syscall.S_IFMT {
		case syscall.S_IFREG:
			if entry.Nlink > 1 {
				seen[entry.Ino]++
				if seen[entry.Ino] > 1 {
					return nil
				}
				hardlinks[entry.Ino] = uint64(entry.Nlink)
			}
		case syscall.S_IFLNK:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if strings.Contains(path, "/rootfs/") {
				// Absolute links in a chroot resolve relative to that chroot.
				return nil
			}
			if isPGBackupLink(path, link, from) {
				return nil
			}
			if filepath.IsAbs(link) || !inside(filepath.Clean(filepath.Join(filepath.Dir(path), link)), from) {
				return fmt.Errorf("符号链接指向迁移目录之外: %s", path)
			}
		case syscall.S_IFDIR:
		case syscall.S_IFSOCK:
			if !strings.Contains(path, "/rootfs/run/") {
				return fmt.Errorf("来源包含活动套接字: %s", path)
			}
		case syscall.S_IFCHR:
			if !isManagedChrootDevice(path, from, entry) {
				return fmt.Errorf("来源包含不支持的设备节点: %s", path)
			}
		default:
			return fmt.Errorf("来源包含不支持的特殊文件: %s", path)
		}
		size += uint64(entry.Blocks) * 512
		return nil
	})
	if err != nil {
		return err
	}
	for inode, links := range hardlinks {
		if seen[inode] != links {
			return fmt.Errorf("来源包含跨目录硬链接，无法完整复制: %s (inode %d)", from, inode)
		}
	}
	p.Moves = append(p.Moves, move{from, to, s.Dev, s.Ino, size})
	p.Bytes += size
	if s.Dev == root.Dev {
		p.RootBytes += size
	}
	return nil
}

func componentRuntimeMounts(name, prefix string, config settings) map[string]runtimeMount {
	_, paths := locations(name)
	configured := make(map[string]string, len(paths))
	for _, path := range paths {
		configured[path.key] = config.componentPath(name, path)
	}
	rootfs := filepath.Join(prefix, "rootfs")
	result := map[string]runtimeMount{}
	bind := func(target, key string) {
		if source := configured[key]; source != "" {
			result[filepath.Join(rootfs, target)] = runtimeMount{Source: source}
		}
	}
	switch name {
	case "mysql":
		bind("var/lib/mysql", "DATA_DIR")
		result[filepath.Join(rootfs, "dev/shm")] = runtimeMount{Source: "/dev/shm"}
	case "postgres":
		bind("var/lib/postgresql", "DATA_DIR")
		result[filepath.Join(rootfs, "dev/shm")] = runtimeMount{Source: "/dev/shm"}
	case "redis":
		bind("var/lib/redis", "DATA_DIR")
		bind("etc/redis", "CONF_DIR")
	case "rabbitmq":
		bind("var/lib/rabbitmq", "DATA_DIR")
		bind("etc/rabbitmq", "CONF_DIR")
		bind("var/log/rabbitmq", "LOG_DIR")
		result[filepath.Join(rootfs, "proc")] = runtimeMount{Source: "proc", Filesystem: "proc"}
	case "nginx":
		bind("etc/nginx/conf.d", "CONF_DIR")
		bind("etc/nginx/certs", "CERTS_DIR")
		bind("var/www/html", "WWW_DIR")
		bind("var/log/nginx", "LOG_DIR")
	}
	return result
}

func isPGBackupLink(path, link, from string) bool {
	const mount = "/mnt/chroot-pg-backup/"
	if !strings.HasPrefix(link, mount) || filepath.Clean(link) != link ||
		filepath.Base(filepath.Dir(path)) != "pg_tblspc" ||
		strings.Trim(filepath.Base(path), "0123456789") != "" {
		return false
	}
	base, source, ok := strings.Cut(path, "/sets/")
	id, _, _ := strings.Cut(source, "/")
	if !ok || !inside(base, from) || !strings.HasPrefix(link, mount+"sets/"+id+"/tablespaces/") {
		return false
	}
	target := filepath.Join(base, strings.TrimPrefix(link, mount))
	resolved, err := filepath.EvalSymlinks(target)
	return err == nil && resolved == target
}

func (p *inventory) external(path string) {
	for _, prior := range p.External {
		if prior == path {
			return
		}
	}
	p.External = append(p.External, path)
}

func (p *inventory) addService(name string, props map[string]string, expectedExe string, mounts []string) error {
	if !safeName.MatchString(name) || props["LoadState"] != "loaded" || props["FragmentPath"] != filepath.Join(unitDir, name+".service") {
		return fmt.Errorf("无法确认服务归属: %s", name)
	}
	if props["DropInPaths"] != "" || props["RootDirectory"] != "" || props["RootImage"] != "" ||
		props["InaccessiblePaths"] != "" || props["ReadOnlyPaths"] != "" || props["ProtectSystem"] == "strict" ||
		props["BindPaths"] != "" || props["BindReadOnlyPaths"] != "" ||
		(props["ProtectHome"] != "" && props["ProtectHome"] != "no") {
		return fmt.Errorf("服务包含自定义覆盖或路径限制，请先检查: %s", name)
	}
	match := systemdExecutable.FindStringSubmatch(props["ExecStart"])
	if len(match) != 2 || match[1] != expectedExe {
		return fmt.Errorf("服务 %s 启动程序与已知布局不一致，应为 %s", name, expectedExe)
	}
	switch props["ActiveState"] {
	case "active", "inactive", "failed":
	default:
		return fmt.Errorf("服务状态正在变化: %s (%s)", name, props["ActiveState"])
	}
	switch props["UnitFileState"] {
	case "enabled", "disabled", "static":
	default:
		return fmt.Errorf("不支持的服务启用状态: %s (%s)", name, props["UnitFileState"])
	}
	file, err := readManaged(props["FragmentPath"])
	if err != nil {
		return err
	}
	if !bytes.Contains(file.Before, []byte("[Unit]")) {
		return fmt.Errorf("服务定义缺少 [Unit]: %s", file.Path)
	}
	p.Files = append(p.Files, file)
	p.Services = append(p.Services, service{name, props["ActiveState"] == "active", props["UnitFileState"], mounts})
	return nil
}

func managedFile(path string) (fs.FileInfo, error) {
	if err := secureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode().Perm()&0022 != 0 {
		return nil, fmt.Errorf("文件必须是 root 管理的普通文件: %s", path)
	}
	return info, nil
}

func readManaged(path string) (change, error) {
	info, err := managedFile(path)
	if err != nil {
		return change{}, err
	}
	raw, err := os.ReadFile(path)
	return change{Path: path, Before: raw, Mode: info.Mode().Perm()}, err
}

type location struct{ key, flag, from, to string }

func locations(name string) (string, []location) {
	var kind chrootdb.Kind
	switch name {
	case "mysql":
		kind = chrootdb.MySQL
	case "postgres":
		kind = chrootdb.Postgres
	case "redis":
		kind = chrootredis.Kind
	case "rabbitmq":
		return chrootrabbitmq.Bundle.ServiceName, []location{
			{"PREFIX", "--rootfs", chrootrabbitmq.DefaultPrefix, "components/rabbitmq"},
			{"DATA_DIR", "--data-dir", chrootrabbitmq.DefaultDataDir, "data/rabbitmq"},
			{"CONF_DIR", "--conf-dir", chrootrabbitmq.DefaultConfDir, "conf/rabbitmq/conf"},
			{"LOG_DIR", "--log-dir", chrootrabbitmq.DefaultLogDir, "logs/rabbitmq"},
			{"CREDENTIALS", "", chrootrabbitmq.CredentialsPath, "conf/rabbitmq/credentials"},
		}
	case "nginx":
		c := chrootnginx.Kind
		return c.ServiceName, []location{
			{"PREFIX", "--rootfs", c.DefaultPrefix, "components/nginx"},
			{"CONF_DIR", "--conf-dir", c.DefaultConfDir, "conf/nginx/conf.d"},
			{"CERTS_DIR", "--certs-dir", c.DefaultCertsDir, "conf/nginx/certs"},
			{"WWW_DIR", "--www-dir", c.DefaultWwwDir, "data/nginx/www"},
			{"LOG_DIR", "--log-dir", c.DefaultLogDir, "logs/nginx"},
		}
	}
	result := []location{
		{"PREFIX", "--rootfs", kind.DefaultPrefix, "components/" + name},
		{"DATA_DIR", "--data-dir", kind.DefaultDataDir, "data/" + name},
		{"CREDENTIALS", "", kind.CredentialsPath, "conf/" + name + "/credentials"},
	}
	if kind.DefaultConfDir != "" {
		result = append(result, location{"CONF_DIR", "--conf-dir", kind.DefaultConfDir, "conf/" + name + "/conf"})
	}
	return kind.ServiceName, result
}

func unitArgument(command, flag string) string {
	parts := strings.SplitN(command, " ; ", 3)
	if len(parts) != 3 || !strings.HasPrefix(parts[1], "argv[]=") {
		return ""
	}
	args := strings.Fields(strings.TrimPrefix(parts[1], "argv[]="))
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func (p *inventory) addComponent(name string, config settings) error {
	unit, paths := locations(name)
	props, err := properties(unit)
	if err != nil {
		return err
	}
	if props["LoadState"] == "not-found" {
		for _, loc := range paths {
			if _, err := os.Lstat(loc.from); !os.IsNotExist(err) {
				return fmt.Errorf("未找到服务 %s，但存在未确认归属的路径 %s", unit, loc.from)
			}
		}
		return nil
	}
	c := component{Name: name, Unit: unit, Paths: map[string]string{}}
	var mounts []string
	var executable string
	for _, loc := range paths {
		actual := config.componentPath(name, loc)
		if !safePath.MatchString(actual) || actual == "/" || filepath.Clean(actual) != actual {
			return fmt.Errorf("组件路径不安全: %s", actual)
		}
		if loc.flag != "" {
			expected := actual
			if loc.key == "PREFIX" {
				expected = filepath.Join(actual, "rootfs")
				executable = filepath.Join(actual, "bin", unit+"-run")
				if _, err := managedFile(executable); err != nil {
					return err
				}
			}
			if unitArgument(props["ExecStart"], loc.flag) != expected {
				return fmt.Errorf("服务 %s 的 %s 与 JarMaster 配置不一致，应为 %s", unit, loc.flag, expected)
			}
		}
		resolved, err := filepath.EvalSymlinks(actual)
		if err != nil || resolved != actual {
			return fmt.Errorf("组件路径不存在或包含符号链接: %s", actual)
		}
		if actual == loc.from {
			allowed := map[string]runtimeMount(nil)
			if loc.key == "PREFIX" {
				allowed = componentRuntimeMounts(name, actual, config)
				for path, mount := range allowed {
					p.RuntimeMounts = append(p.RuntimeMounts, runtimeMountRecord{Path: path, Source: mount.Source, Filesystem: mount.Filesystem})
				}
			}
			if err := p.addMoveWithMounts(actual, filepath.Join(p.Target, "run", loc.to), allowed); err != nil {
				return err
			}
		}
		c.Paths[loc.key] = p.rebase(actual)
		if actual == c.Paths[loc.key] {
			p.external(actual)
		}
		if loc.key == "CREDENTIALS" {
			info, err := managedFile(actual)
			if err != nil {
				return err
			}
			if info.Mode().Perm()&0077 != 0 {
				return fmt.Errorf("组件凭据必须仅 root 可读写: %s", actual)
			}
		}
		mounts = append(mounts, c.Paths[loc.key])
	}
	if name == "postgres" {
		liveData := config.componentPath(name, paths[1])
		for _, rel := range []string{"data/pg_tblspc", "data/pg_wal"} {
			path := filepath.Join(liveData, rel)
			info, err := os.Lstat(path)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("无法安全迁移 PG 自定义 WAL/表空间路径: %s", path)
			}
			if rel == "data/pg_tblspc" {
				entries, err := os.ReadDir(path)
				if err != nil || len(entries) != 0 {
					return fmt.Errorf("首版迁移要求 PostgreSQL 不使用外部活动表空间: %s", path)
				}
			}
		}
	}
	p.Components = append(p.Components, c)
	return p.addService(unit, props, executable, mounts)
}

func (p *inventory) print() {
	fmt.Printf("目标 %s，挂载 %s，可用 %d MiB\n", p.Target, p.Filesystem, p.Free>>20)
	for _, m := range p.Moves {
		fmt.Printf("迁移 %s → %s (%d MiB)\n", m.From, m.To, m.Bytes>>20)
	}
	sort.Strings(p.External)
	for _, path := range p.External {
		fmt.Printf("保留 %s（自定义路径）\n", path)
	}
	fmt.Printf("预计复制 %d MiB，清理旧副本后可释放根分区约 %d MiB\n", p.Bytes>>20, p.RootBytes>>20)
}

func sameBinary(path string, props map[string]string) error {
	current, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{current, path}
	if props["ActiveState"] == "active" {
		pid := props["MainPID"]
		if !regexp.MustCompile("^[1-9][0-9]*$").MatchString(pid) {
			return fmt.Errorf("无法识别运行中的 JarMaster 进程")
		}
		args = append(args, "/proc/"+pid+"/exe")
	}
	for _, other := range args[1:] {
		if err := exec.Command("cmp", "-s", "--", current, other).Run(); err != nil {
			return errors.New("请先将原位置运行的 JarMaster 升级至当前迁移版本，再执行迁移")
		}
	}
	return nil
}
