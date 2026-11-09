package migrate

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"jarmaster-go/cli"
	"jarmaster-go/util/maintenance"
)

const stateDir = "/var/lib/jarmaster-migration"
const stateFile = stateDir + "/transaction.json"
const defaultTarget = "/home/jarmaster"

const (
	applying   = "applying"
	ready      = "ready"
	committed  = "committed"
	rolledBack = "rolled-back"
	cleaned    = "cleaned"
)

type transaction struct {
	inventory
	ID, Phase                 string
	TargetDevice, TargetInode uint64
	TargetExisted             bool
	Labels                    []labelRule
	allowCallerCWD            bool
}

const usage = "用法: jarmaster migrate，或 jarmaster migrate plan|apply --target /home/jarmaster [--confirm-downtime]，或 jarmaster migrate status|commit|rollback|cleanup [--confirm-delete]"

func Run(args []string) error {
	if os.Geteuid() != 0 {
		return errors.New("请以 root 身份执行 jarmaster migrate")
	}
	if len(args) == 0 {
		return execMigrationRunner()
	}
	if len(args) == 1 && args[0] == migrationRunnerArg {
		return runAutomaticMigration()
	}
	command := args[0]
	flags := flag.NewFlagSet("migrate "+command, flag.ContinueOnError)
	var target string
	var confirmed bool
	switch command {
	case "plan", "apply":
		flags.StringVar(&target, "target", defaultTarget, "迁移目标")
		if command == "apply" {
			flags.BoolVar(&confirmed, "confirm-downtime", false, "确认已停止外部写入并可停机")
		}
	case "cleanup":
		flags.BoolVar(&confirmed, "confirm-delete", false, "确认服务和备份已验收，可删除旧副本")
	case "status", "commit", "rollback":
	default:
		return errors.New(usage)
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New(usage)
	}
	if command == "plan" {
		p, err := discover(target)
		if p != nil {
			p.print()
		}
		return err
	}
	if command == "status" {
		t, err := load()
		if err != nil {
			return err
		}
		fmt.Printf("迁移 %s，阶段 %s\n", t.ID, t.Phase)
		t.print()
		return nil
	}
	if !confirmed && (command == "apply" || command == "cleanup") {
		return errors.New(usage)
	}
	release, err := maintenance.Exclusive()
	if err != nil {
		return err
	}
	defer release()
	if command == "apply" {
		return apply(target)
	}
	t, err := load()
	if err != nil {
		return err
	}
	switch command {
	case "commit":
		return t.commit()
	case "rollback":
		return t.rollback()
	default:
		return t.cleanup()
	}
}

func checkNewMigration() error {
	if prior, err := load(); err == nil && prior.Phase != rolledBack {
		return fmt.Errorf("已有迁移 %s (%s)，请先执行 migrate status", prior.ID, prior.Phase)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	return maintenance.Check()
}

func apply(target string) error {
	if err := checkNewMigration(); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if inside(cwd, legacyRoot) || inside(exe, legacyRoot) || inside(cwd, target) || inside(exe, target) {
		return errors.New("请从原目录和目标目录之外运行迁移程序，供停机期间提交或回滚")
	}
	p, err := discover(target)
	if err != nil {
		return err
	}
	p.print()
	t, err := beginMigration(p)
	if err != nil {
		return err
	}
	if err := t.stage(); err != nil {
		return fmt.Errorf("迁移未提交，请执行 migrate rollback 恢复旧服务: %w", err)
	}
	fmt.Println("离线校验通过。执行 migrate commit 切换并启动服务，或执行 migrate rollback 恢复旧安装。")
	return nil
}

func beginMigration(p *inventory) (*transaction, error) {
	if err := os.Mkdir(stateDir, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	if err := checkStateDir(); err != nil {
		return nil, err
	}
	id, err := os.ReadFile("/proc/sys/kernel/random/uuid")
	if err != nil {
		return nil, err
	}
	t := transaction{inventory: *p, ID: strings.TrimSpace(string(id)), Phase: applying}
	if _, err := os.Lstat(p.Target); err == nil {
		t.TargetExisted = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return &t, t.save()
}

func checkStateDir() error {
	if err := secureDir(stateDir); err != nil {
		return err
	}
	info, err := stat(stateDir)
	if err != nil {
		return err
	}
	if info.Mode&0077 != 0 {
		return fmt.Errorf("迁移记录目录必须仅 root 可访问: %s", stateDir)
	}
	return nil
}

func load() (*transaction, error) {
	if err := checkStateDir(); err != nil {
		return nil, err
	}
	data, err := readManaged(stateFile)
	if err != nil {
		return nil, err
	}
	if data.Mode != 0600 {
		return nil, fmt.Errorf("迁移记录须为 root 私有文件")
	}
	var t transaction
	if err := json.Unmarshal(data.Before, &t); err != nil {
		return nil, err
	}
	if !safeName.MatchString(t.ID) || !safePath.MatchString(t.Target) || !inside(t.Target, "/home") ||
		t.Target == "/home" || filepath.Clean(t.Target) != t.Target || len(t.Moves) == 0 ||
		t.Moves[0].From != legacyRoot || t.Moves[0].To != t.Target {
		return nil, fmt.Errorf("迁移记录无效: %s", stateFile)
	}
	return &t, nil
}

func (t *transaction) save() error {
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(stateFile, raw, 0600)
}

func atomicFile(path string, data []byte, mode fs.FileMode) error {
	if err := secureDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".jarmaster-migration-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return syncDir(filepath.Dir(path))
}

func guardPath(name string) string {
	return filepath.Join(unitDir, name+".service.d", "90-jarmaster-migration.conf")
}

func (t *transaction) guard() error {
	body := []byte("[Unit]\nConditionPathExists=!" + maintenance.Hold + "\n")
	for _, service := range t.Services {
		if !safeName.MatchString(service.Name) {
			return fmt.Errorf("无效的服务名称")
		}
		file := guardPath(service.Name)
		if err := os.Mkdir(filepath.Dir(file), 0755); err != nil && !os.IsExist(err) {
			return err
		}
		if err := syncDir(unitDir); err != nil {
			return err
		}
		if f, err := readManaged(file); err == nil {
			if string(f.Before) != string(body) {
				return fmt.Errorf("迁移服务覆盖文件已存在: %s", file)
			}
		} else if !os.IsNotExist(err) {
			return err
		} else if err := atomicFile(file, body, 0644); err != nil {
			return err
		}
	}
	if err := atomicFile(maintenance.Hold, []byte(t.ID+"\n"), 0600); err != nil {
		return err
	}
	_, err := run("systemctl", "daemon-reload")
	return err
}

func (t *transaction) unguard() error {
	for _, service := range t.Services {
		if err := removeFile(guardPath(service.Name)); err != nil {
			return err
		}
	}
	if _, err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return removeFile(maintenance.Hold)
}

func (t *transaction) stop() error {
	for i := len(t.Services) - 1; i >= 0; i-- {
		name := t.Services[i].Name
		fmt.Printf("停止 %s\n", name)
		if _, err := run("systemctl", "stop", name+".service"); err != nil {
			return err
		}
		props, err := properties(name)
		if err != nil {
			return err
		}
		if props["MainPID"] != "0" || (props["ActiveState"] != "inactive" && props["ActiveState"] != "failed") {
			return fmt.Errorf("服务仍在运行: %s", name)
		}
	}
	if err := t.stopDetachedRabbitMQEPMD(); err != nil {
		return err
	}
	if err := t.unmountRuntimeMounts(); err != nil {
		return err
	}
	return t.checkProcesses(false)
}

func (t *transaction) unmountRuntimeMounts() error {
	for _, expected := range t.RuntimeMounts {
		mounts, err := mountPointsBelow(expected.Path)
		if err != nil {
			return err
		}
		found := false
		for _, current := range mounts {
			if current.Target != expected.Path {
				continue
			}
			if found {
				return fmt.Errorf("组件运行挂载存在重复层: %s", expected.Path)
			}
			found = true
			if err := verifyRuntimeMount(current, runtimeMount{Source: expected.Source, Filesystem: expected.Filesystem}); err != nil {
				return err
			}
		}
		if !found {
			continue
		}
		fmt.Printf("卸载已验证的组件运行挂载 %s\n", expected.Path)
		if _, err := run("umount", expected.Path); err != nil {
			return fmt.Errorf("卸载组件运行挂载失败 %s: %w", expected.Path, err)
		}
	}
	return nil
}

func epmdHasRegisteredNodes(output string) (bool, error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "epmd: up and running on port ") || !strings.HasSuffix(lines[0], " with data:") {
		return false, fmt.Errorf("无法确认 EPMD 节点状态: %s", strings.TrimSpace(output))
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) != "" {
			return true, nil
		}
	}
	return false, nil
}

func (t *transaction) stopDetachedRabbitMQEPMD() error {
	var rootfs string
	for _, m := range t.Moves {
		if filepath.ToSlash(m.To) == filepath.ToSlash(filepath.Join(t.Target, "run/components/rabbitmq")) {
			rootfs = filepath.Join(m.From, "rootfs")
			break
		}
	}
	if rootfs == "" {
		return nil
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		proc := filepath.Join("/proc", entry.Name())
		comm, err := os.ReadFile(filepath.Join(proc, "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "epmd" {
			continue
		}
		exe, err := os.Readlink(filepath.Join(proc, "exe"))
		if err != nil {
			continue
		}
		exe = strings.TrimSuffix(exe, " (deleted)")
		if !inside(exe, rootfs) {
			continue
		}
		output, err := exec.Command(filepath.Join(proc, "exe"), "-names").CombinedOutput()
		if err != nil {
			return fmt.Errorf("检查 RabbitMQ EPMD 节点失败: %w: %s", err, strings.TrimSpace(string(output)))
		}
		hasNodes, err := epmdHasRegisteredNodes(string(output))
		if err != nil {
			return err
		}
		if hasNodes {
			return fmt.Errorf("RabbitMQ 停止后 EPMD 仍有 Erlang 节点注册，拒绝迁移: pid %d", pid)
		}
		currentExe, err := os.Readlink(filepath.Join(proc, "exe"))
		if err != nil || strings.TrimSuffix(currentExe, " (deleted)") != exe {
			continue
		}
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("停止已空闲的 RabbitMQ EPMD 失败: pid %d: %w", pid, err)
		}
		for range 30 {
			if _, err := os.Stat(proc); os.IsNotExist(err) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if _, err := os.Stat(proc); err == nil {
			return fmt.Errorf("已空闲的 RabbitMQ EPMD 未退出: pid %d", pid)
		}
	}
	return nil
}

func (t *transaction) start() error {
	var failures []error
	for _, s := range t.Services {
		// The migration replaces unit fragments in place, so enablement
		// symlinks are preserved. Verify instead of creating new ones.
		props, err := properties(s.Name)
		if err != nil || props["UnitFileState"] != s.Enabled {
			failures = append(failures, fmt.Errorf("无法验证 %s 原有开机状态 %s", s.Name, s.Enabled))
		}
		if !s.Active {
			continue
		}
		fmt.Printf("启动 %s\n", s.Name)
		if _, err := run("systemctl", "start", s.Name+".service"); err != nil {
			failures = append(failures, err)
			continue
		}
		if _, err := run("systemctl", "is-active", "--quiet", s.Name+".service"); err != nil {
			failures = append(failures, fmt.Errorf("%s 未进入 active 状态: %w", s.Name, err))
		} else if s.Name == "jarmaster" {
			root := t.Target
			if t.Phase == rolledBack {
				root = legacyRoot
			}
			if err := checkManagerHTTP(root); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func checkManagerHTTP(root string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return err
	}
	_, ready := cli.WaitForHTTPReady()
	return errors.Join(ready, os.Chdir(cwd))
}

func (t *transaction) checkProcesses(retired bool) error {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	var callers []int
	if t.allowCallerCWD && !retired {
		callers = migrationCallerPIDs()
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		proc := "/proc/" + e.Name()
		links := []string{proc + "/cwd", proc + "/root", proc + "/exe"}
		fds, err := os.ReadDir(proc + "/fd")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, fd := range fds {
			links = append(links, proc+"/fd/"+fd.Name())
		}
		for _, link := range links {
			path, err := os.Readlink(link)
			if err != nil {
				if !os.IsNotExist(err) && !errors.Is(err, syscall.EINVAL) {
					return err
				}
				continue
			}
			path = strings.TrimSuffix(path, " (deleted)")
			// The invoking shell can stay in /opt/jarmaster while the runner moves it.
			if link == proc+"/cwd" && inside(path, legacyRoot) && slices.Contains(callers, pid) {
				continue
			}
			for _, m := range t.Moves {
				if inside(path, m.From) || (retired && inside(path, t.retired(m))) {
					return fmt.Errorf("进程 %d 仍使用待迁移目录: %s", pid, path)
				}
			}
		}
	}
	return nil
}

func (t *transaction) retired(m move) string { return m.From + ".jarmaster-retired-" + t.ID }

func checkIdentity(path string, device, inode uint64) error {
	s, err := stat(path)
	if err != nil {
		return err
	}
	if s.Dev != device || s.Ino != inode || s.Mode&syscall.S_IFMT == syscall.S_IFLNK {
		return fmt.Errorf("文件或挂载在迁移后发生变化: %s", path)
	}
	if mount, err := mountedBelow(path); err != nil {
		return err
	} else if mount != "" {
		return fmt.Errorf("目录含挂载点: %s", mount)
	}
	return nil
}

func (t *transaction) copy() error {
	if _, _, err := checkHome(t.Target, true); err != nil {
		return err
	}
	if err := os.Mkdir(t.Target, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	s, err := stat(t.Target)
	if err != nil {
		return err
	}
	t.TargetDevice, t.TargetInode = s.Dev, s.Ino
	if err := syncDir(filepath.Dir(t.Target)); err != nil {
		return err
	}
	if err := t.save(); err != nil {
		return err
	}
	for _, m := range t.Moves {
		if err := checkIdentity(m.From, m.Device, m.Inode); err != nil {
			return err
		}
		if m.To != t.Target {
			if err := os.MkdirAll(filepath.Dir(m.To), 0755); err != nil {
				return err
			}
		}
		info, err := os.Lstat(m.From)
		if err != nil {
			return err
		}
		src, dst := m.From, m.To
		if info.IsDir() {
			src, dst = src+"/", dst+"/"
		}
		fmt.Printf("复制并校验 %s → %s\n", m.From, m.To)
		flags := rsyncCopyFlags(m, t.Target)
		if _, err := run("rsync", append(flags, "--", src, dst)...); err != nil {
			return err
		}
		out, err := run("rsync", append(flags, "--dry-run", "--checksum", "--itemize-changes", "--delete", "--", src, dst)...)
		if err != nil {
			return err
		}
		if out != "" {
			return fmt.Errorf("复制结果与原目录不一致: %s", m.From)
		}
	}
	return nil
}

func rsyncCopyFlags(m move, root string) []string {
	flags := []string{"-aHAXS", "--numeric-ids", "--one-file-system"}
	if m.To != root && inside(m.To, root) {
		// The install-root copy already placed JarMaster's component manifest here.
		flags = append(flags, "--filter=P /manifest.json")
	}
	return flags
}

func (t *transaction) writeFiles(before bool) error {
	for _, file := range t.Files {
		path, raw := t.rebase(file.Path), file.After
		if before {
			if path != file.Path {
				continue
			}
			path, raw = file.Path, file.Before
		}
		existing, err := readManaged(path)
		if err != nil && !(file.Create && os.IsNotExist(err)) {
			return err
		}
		if err == nil && !bytes.Equal(existing.Before, file.Before) && !bytes.Equal(existing.Before, file.After) {
			return fmt.Errorf("文件在迁移期间被修改: %s", path)
		}
		if before && file.Create {
			if err := removeFile(path); err != nil {
				return err
			}
			continue
		}
		if err := atomicFile(path, raw, file.Mode); err != nil {
			return err
		}
		if path == file.Path {
			if err := relabel(path, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *transaction) stage() error {
	if err := t.guard(); err != nil {
		return err
	}
	if err := t.stop(); err != nil {
		return err
	}
	if err := t.copy(); err != nil {
		return err
	}
	if err := t.updateSettings(); err != nil {
		return err
	}
	if err := t.updateDatabase(); err != nil {
		return err
	}
	if err := t.writeLayout(); err != nil {
		return err
	}
	if err := t.writeFiles(false); err != nil {
		return err
	}
	if err := t.applyLabels(); err != nil {
		return err
	}
	if err := t.verifyUnits(); err != nil {
		return err
	}
	if err := t.checkUnitReferences(false); err != nil {
		return err
	}
	f, err := os.Open(t.Target)
	if err != nil {
		return err
	}
	err = unix.Syncfs(int(f.Fd()))
	_ = f.Close()
	if err != nil {
		return err
	}
	for _, m := range t.Moves {
		if err := checkIdentity(m.From, m.Device, m.Inode); err != nil {
			return err
		}
		if err := unix.Renameat2(unix.AT_FDCWD, m.From, unix.AT_FDCWD, t.retired(m), unix.RENAME_NOREPLACE); err != nil {
			return err
		}
		if err := syncDir(filepath.Dir(m.From)); err != nil {
			return err
		}
	}
	t.Phase = ready
	return t.save()
}

func (t *transaction) verifyUnits() error {
	files := []string{"verify"}
	for _, s := range t.Services {
		files = append(files, filepath.Join(unitDir, s.Name+".service"))
	}
	if _, err := run("systemd-analyze", files...); err != nil {
		return err
	}
	_, err := run("systemctl", "daemon-reload")
	return err
}

func (t *transaction) targetReady() error {
	if _, _, err := checkHome(t.Target, false); err != nil {
		return err
	}
	return checkIdentity(t.Target, t.TargetDevice, t.TargetInode)
}

func (t *transaction) commit() error {
	if t.Phase != ready && t.Phase != committed {
		return fmt.Errorf("当前阶段 %s 不可提交", t.Phase)
	}
	if err := t.targetReady(); err != nil {
		return err
	}
	if t.Phase == ready {
		if err := t.checkUnitReferences(false); err != nil {
			return err
		}
		if err := t.verifyUnits(); err != nil {
			return err
		}
		t.Phase = committed
		if err := t.save(); err != nil {
			return err
		}
	}
	if err := t.unguard(); err != nil {
		return err
	}
	if err := t.start(); err != nil {
		return fmt.Errorf("迁移已提交，请检查目标服务，旧副本不能回滚: %w", err)
	}
	fmt.Printf("迁移已提交，服务使用 %s。验证业务和历史备份后，从新目录执行 migrate cleanup --confirm-delete 回收空间。\n", t.Target)
	return nil
}

func (t *transaction) rollback() error {
	if t.Phase != applying && t.Phase != ready && t.Phase != rolledBack {
		return fmt.Errorf("当前阶段 %s 不可回滚", t.Phase)
	}
	if t.Phase != rolledBack {
		if err := t.guard(); err != nil {
			return err
		}
		if err := t.stop(); err != nil {
			return err
		}
		for _, m := range t.Moves {
			old := t.retired(m)
			if _, err := os.Lstat(old); os.IsNotExist(err) {
				if err := checkIdentity(m.From, m.Device, m.Inode); err != nil {
					return err
				}
				continue
			} else if err != nil {
				return err
			}
			if err := checkIdentity(old, m.Device, m.Inode); err != nil {
				return err
			}
			if err := unix.Renameat2(unix.AT_FDCWD, old, unix.AT_FDCWD, m.From, unix.RENAME_NOREPLACE); err != nil {
				return err
			}
			if err := syncDir(filepath.Dir(m.From)); err != nil {
				return err
			}
		}
		if err := t.writeFiles(true); err != nil {
			return err
		}
		if err := t.removeLabels(); err != nil {
			return err
		}
		if t.TargetInode != 0 {
			if _, err := os.Lstat(t.Target); err == nil {
				if err := t.targetReady(); err != nil {
					fmt.Fprintf(os.Stderr, "保留无法确认的目标副本 %s: %v\n", t.Target, err)
				} else {
					if err := os.RemoveAll(t.Target); err != nil {
						return err
					}
					if err := syncDir(filepath.Dir(t.Target)); err != nil {
						return err
					}
				}
			} else if !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "保留无法检查的目标副本 %s: %v\n", t.Target, err)
			}
		}
		t.Phase = rolledBack
		if err := t.save(); err != nil {
			return err
		}
	}
	if err := t.unguard(); err != nil {
		return err
	}
	if t.TargetExisted {
		if _, _, err := checkHome(t.Target, true); err == nil {
			if err := os.Mkdir(t.Target, 0755); err != nil && !os.IsExist(err) {
				return err
			}
		}
	}
	return t.start()
}

func (t *transaction) cleanup() error {
	if t.Phase == cleaned {
		fmt.Println("旧副本已清理。")
		return nil
	}
	if t.Phase != committed {
		return fmt.Errorf("当前阶段 %s 不可删除旧副本", t.Phase)
	}
	if err := t.targetReady(); err != nil {
		return err
	}
	if err := maintenance.Check(); err != nil {
		return err
	}
	if err := t.checkUnitReferences(false); err != nil {
		return err
	}
	for _, s := range t.Services {
		props, err := properties(s.Name)
		if err != nil {
			return err
		}
		if props["LoadState"] != "loaded" || (s.Active && props["ActiveState"] != "active") {
			return fmt.Errorf("请先验证目标服务 %s", s.Name)
		}
	}
	if err := t.checkProcesses(true); err != nil {
		return err
	}
	for _, m := range t.Moves {
		if _, err := os.Lstat(m.From); !os.IsNotExist(err) {
			return fmt.Errorf("旧路径被重新使用: %s", m.From)
		}
		old := t.retired(m)
		if err := checkIdentity(old, m.Device, m.Inode); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	var before, after syscall.Statfs_t
	if err := syscall.Statfs("/", &before); err != nil {
		return err
	}
	for _, m := range t.Moves {
		old := t.retired(m)
		if err := os.RemoveAll(old); err != nil {
			return err
		}
		if err := syncDir(filepath.Dir(old)); err != nil {
			return err
		}
	}
	if err := syscall.Statfs("/", &after); err != nil {
		return err
	}
	t.Phase = cleaned
	if err := t.save(); err != nil {
		return err
	}
	fmt.Printf("旧副本已删除，根分区可用空间变化 %+d MiB\n", (int64(after.Bavail)-int64(before.Bavail))*int64(after.Bsize)/(1<<20))
	return nil
}
