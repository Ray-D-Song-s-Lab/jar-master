package migrate

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func discover(target string) (*inventory, error) {
	if err := checkPlatform(); err != nil {
		return nil, err
	}
	for _, name := range []string{"findmnt", "cmp", "rsync", "systemd-analyze"} {
		if _, err := exec.LookPath(name); err != nil {
			return nil, fmt.Errorf("迁移需要 %s", name)
		}
	}
	filesystem, free, err := checkHome(target, true)
	if err != nil {
		return nil, err
	}
	if err := secureDir(legacyRoot); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(legacyRoot, "run/install-layout.json")); !os.IsNotExist(err) {
		return nil, fmt.Errorf("原安装不属于受支持的旧布局: %s", legacyRoot)
	}
	p := &inventory{Target: target, Filesystem: filesystem, Free: free}
	if err := p.addMove(legacyRoot, target); err != nil {
		return nil, err
	}
	config, err := readSettings(legacyRoot)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"mysql", "postgres", "redis", "rabbitmq"} {
		if err := p.addComponent(name, config); err != nil {
			return nil, err
		}
	}
	legacyRabbit, err := properties("jarmaster-rabbitmq")
	if err != nil {
		return nil, err
	}
	if legacyRabbit["LoadState"] != "not-found" {
		return nil, fmt.Errorf("检测到旧版非 chroot RabbitMQ，请先迁移到受支持的组件布局")
	}
	manager, err := properties("jarmaster")
	if err != nil {
		return nil, err
	}
	matches := systemdExecutable.FindStringSubmatch(manager["ExecStart"])
	if len(matches) != 2 || filepath.Dir(matches[1]) != legacyRoot || manager["WorkingDirectory"] != legacyRoot {
		return nil, fmt.Errorf("服务 jarmaster 并非安装在 %s", legacyRoot)
	}
	if _, err := managedFile(matches[1]); err != nil {
		return nil, err
	}
	if err := sameBinary(matches[1], manager); err != nil {
		return nil, err
	}
	p.Executable = p.rebase(matches[1])
	if err := p.addService("jarmaster", manager, matches[1], []string{target}); err != nil {
		return nil, err
	}
	if err := p.addProjects(); err != nil {
		return nil, err
	}
	if err := p.addComponent("nginx", config); err != nil {
		return nil, err
	}
	if err := p.addNativeServices(); err != nil {
		return nil, err
	}
	if err := p.inspectSettings(config); err != nil {
		return nil, err
	}
	for _, c := range p.Components {
		path, data := componentRecord(c)
		if inside(path, p.Target) {
			continue
		}
		file, err := readManaged(path)
		if os.IsNotExist(err) {
			file = change{Path: path, Mode: 0600, Create: true}
		} else if err != nil {
			return nil, err
		}
		if file.Mode != 0600 {
			return nil, fmt.Errorf("安装记录权限不安全: %s", path)
		}
		file.After = data
		p.Files = append(p.Files, file)
	}
	if err := p.prepareServiceFiles(); err != nil {
		return nil, err
	}
	if err := p.checkUnitReferences(true); err != nil {
		return nil, err
	}
	if err := p.checkComponentReferences(); err != nil {
		return nil, err
	}
	if err := p.checkProjectReferences(); err != nil {
		return nil, err
	}
	if err := checkLabelTools(); err != nil {
		return nil, err
	}
	// Leave space for the directory entries, SQLite updates and filesystem
	// allocation differences between the source and destination.
	if p.Free < p.Bytes+max(p.Bytes/20, 1<<30) {
		return p, fmt.Errorf("/home 空间不足，至少需要 %d MiB（含保留空间）", (p.Bytes+max(p.Bytes/20, 1<<30))>>20)
	}
	return p, nil
}

func checkPlatform() error {
	raw, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return err
	}
	var id, version string
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "ID":
			id = strings.Trim(value, "\"")
		case "VERSION_ID":
			version = strings.Trim(value, "\"")
		}
	}
	if id == "ubuntu" && version == "24.04" || id == "almalinux" && strings.SplitN(version, ".", 2)[0] == "9" || id == "centos" && version == "7" {
		return nil
	}
	return fmt.Errorf("此版本的迁移支持 Ubuntu 24.04、AlmaLinux 9 和 CentOS 7，当前系统为 %s %s", id, version)
}

func (p *inventory) addProjects() error {
	db, err := openDatabase(legacyRoot, "ro")
	if err != nil {
		return err
	}
	defer db.Close()
	for _, query := range []string{
		"SELECT count(*) FROM MySQLBackupSet WHERE Status = 'restoring'",
		"SELECT count(*) FROM PostgresBackupSet WHERE Status = 'restoring'",
		"SELECT count(*) FROM MySQLBackupRun WHERE Status = 'running'",
		"SELECT count(*) FROM PostgresBackupRun WHERE Status = 'running'",
	} {
		var count int
		if err := db.QueryRow(query).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("管理数据库记录了正在执行或未收尾的备份/恢复任务")
		}
	}
	for _, table := range []string{"MySQLBackupSet", "PostgresBackupSet"} {
		rows, err := db.Query("SELECT DISTINCT BackupDir FROM " + table + " WHERE BackupDir IS NOT NULL AND BackupDir != ''")
		if err != nil {
			return err
		}
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				_ = rows.Close()
				return err
			}
			path := absolute(value)
			if p.rebase(path) == path {
				if err := p.checkExternal(path); err != nil {
					_ = rows.Close()
					return err
				}
				p.external(path)
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
	}
	list, err := projects(db)
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.name == "" {
			continue
		}
		if _, err := p.rewriteWARParameter(item); err != nil {
			return err
		}
		for _, name := range []string{"jarmaster", "chroot-mysql", "chroot-pg", "chroot-redis", "chroot-rabbitmq", "chroot-nginx"} {
			if item.name == name {
				return fmt.Errorf("Java 服务名称与组件冲突: %s", item.name)
			}
		}
		jar := absolute(item.jar)
		if item.jar != "" && p.rebase(jar) == jar {
			if err := p.checkExternal(jar); err != nil {
				return err
			}
			p.external(jar)
		}
		if item.java != "" && p.rebase(absolute(item.java)) == absolute(item.java) {
			if err := p.checkExternal(absolute(item.java)); err != nil {
				return err
			}
			p.external(absolute(item.java))
		}
		props, err := properties(item.name)
		if err != nil {
			return err
		}
		if props["LoadState"] == "not-found" {
			continue
		}
		if item.jar == "" || !safePath.MatchString(jar) {
			return fmt.Errorf("Java 服务目录不受支持: %s", jar)
		}
		start, stop := filepath.Join(unitDir, item.name+"start.sh"), filepath.Join(unitDir, item.name+"stop.sh")
		if !slices.Contains(strings.Fields(props["ExecStart"]), start) {
			return fmt.Errorf("无法确认 Java 服务归属: %s", item.name)
		}
		mounts := []string{p.rebase(jar), p.Target}
		if item.java != "" {
			mounts = append(mounts, p.rebase(absolute(item.java)))
		}
		if err := p.addService(item.name, props, "/bin/bash", mounts); err != nil {
			return err
		}
		for _, file := range []struct{ path, expected string }{
			{start, "cd " + jar + ";chmod u+x " + item.name + ".sh;./" + item.name + ".sh start"},
			{stop, "cd " + jar + ";chmod u+x " + item.name + ".sh;./" + item.name + ".sh stop"},
			{filepath.Join(jar, item.name+".sh"), ""},
		} {
			f, err := readManaged(file.path)
			if err != nil {
				return err
			}
			if file.expected != "" && strings.TrimSpace(string(f.Before)) != file.expected {
				return fmt.Errorf("Java 服务使用自定义启动或停止脚本: %s", file.path)
			}
			f.After = []byte(p.rewrite(string(f.Before)))
			if file.expected == "" && !bytes.Equal(f.Before, f.After) {
				f.After, err = p.rewriteJavaScript(f.Before, item)
				if err != nil {
					return fmt.Errorf("%s: %w", file.path, err)
				}
			}
			if p.rebase(f.Path) != f.Path || !bytes.Equal(f.Before, f.After) {
				p.Files = append(p.Files, f)
			}
		}
	}
	return nil
}

func (p *inventory) rewriteJavaScript(data []byte, item project) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	if !strings.HasPrefix(string(data), "#!/bin/bash\nexport JAVA_HOME=") ||
		!strings.Contains(string(data), "\nAPP_NAME="+item.name+".jar\n") ||
		!strings.Contains(string(data), "\n  \"start\")") {
		return nil, fmt.Errorf("无法识别 JarMaster 生成的 Java 脚本")
	}
	for i, line := range lines {
		replaced := p.rewrite(line)
		if line == replaced {
			continue
		}
		switch {
		case strings.HasPrefix(line, "export JAVA_HOME="):
		case strings.HasPrefix(strings.TrimSpace(line), "nohup ") && strings.Contains(line, "-jar ${APP_NAME}"):
			// User-supplied JVM and application arguments are checked in
			// SQLite separately. Only generated paths may be rewritten here.
			begin, rest, found := strings.Cut(line, " -jar ")
			args, log, redirect := strings.Cut(rest, " >> ")
			if !found || !redirect {
				return nil, fmt.Errorf("无法识别 Java 启动行")
			}
			start := strings.Index(begin, "nohup \"")
			if start == -1 {
				return nil, fmt.Errorf("无法识别 Java 可执行路径")
			}
			end := strings.IndexByte(begin[start+7:], '"')
			if end < 0 || p.rewrite(begin[start+7+end:]) != begin[start+7+end:] {
				return nil, fmt.Errorf("Java 自定义参数引用了旧路径")
			}
			if p.rewrite(args) != args {
				updated, err := p.rewriteWARParameter(item)
				if err != nil || updated == item.after || strings.TrimSpace(args) != "${APP_NAME} "+item.after {
					return nil, fmt.Errorf("Java 自定义参数引用了旧路径")
				}
				args = strings.Replace(args, item.after, updated, 1)
			}
			replaced = p.rewrite(begin) + " -jar " + args + " >> " + p.rewrite(log)
		default:
			return nil, fmt.Errorf("Java 自定义脚本引用了旧路径")
		}
		lines[i] = replaced
	}
	return []byte(strings.Join(lines, "\n")), nil
}

func (p *inventory) prepareServiceFiles() error {
	for i := range p.Files {
		file := &p.Files[i]
		if len(file.After) > 0 || !strings.HasSuffix(file.Path, ".service") {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(file.Path), ".service")
		index := slices.IndexFunc(p.Services, func(s service) bool { return s.Name == name })
		if index == -1 {
			return fmt.Errorf("未识别的服务定义: %s", file.Path)
		}
		var mounts []string
		for _, path := range p.Services[index].Mounts {
			if !safePath.MatchString(path) {
				return fmt.Errorf("服务路径不受支持: %s", path)
			}
			if path != "/" && !slices.Contains(mounts, path) {
				mounts = append(mounts, path)
			}
		}
		lines := strings.Split(string(file.Before), "\n")
		for i, line := range lines {
			key, _, _ := strings.Cut(strings.TrimSpace(line), "=")
			out := p.rewrite(line)
			if line == out {
				continue
			}
			switch key {
			case "ConditionFileIsExecutable", "ExecStart", "ExecReload", "ExecStop", "WorkingDirectory", "RequiresMountsFor":
				if strings.HasSuffix(line, "\\") || strings.Contains(line, "%") {
					return fmt.Errorf("服务使用不受支持的路径表达式: %s", file.Path)
				}
				lines[i] = out
			default:
				return fmt.Errorf("无法改写服务 %s 中的 %s 路径", name, key)
			}
		}
		extra := "[Unit]\nAssertPathIsMountPoint=/home\nRequiresMountsFor=" + strings.Join(mounts, " ") + "\n"
		file.After = []byte(strings.Replace(strings.Join(lines, "\n"), "[Unit]\n", extra, 1))
		if !bytes.Contains(file.After, []byte(extra)) {
			return fmt.Errorf("无法修改服务定义: %s", file.Path)
		}
	}
	return nil
}

func (p *inventory) checkUnitReferences(before bool) error {
	for _, root := range []string{unitDir, "/run/systemd/system", "/usr/lib/systemd/system"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == root && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if !d.Type().IsRegular() {
				if d.Type()&os.ModeSymlink != 0 {
					link, err := filepath.EvalSymlinks(path)
					if err == nil && p.rebase(link) != link {
						return fmt.Errorf("系统服务链接指向旧目录: %s", path)
					}
				}
				return nil
			}
			if before && slices.ContainsFunc(p.Files, func(f change) bool { return f.Path == path }) {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if p.rewrite(string(raw)) != string(raw) {
				return fmt.Errorf("系统服务或脚本仍依赖旧路径: %s", path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *inventory) checkComponentReferences() error {
	for _, c := range p.Components {
		for key, target := range c.Paths {
			if p.rebase(target) == target && !inside(target, p.Target) {
				if err := p.checkExternal(target); err != nil {
					return err
				}
			}
			path := target
			for _, m := range p.Moves {
				if inside(target, m.To) {
					path = m.From + strings.TrimPrefix(target, m.To)
					break
				}
			}
			var paths []string
			switch key {
			case "CONF_DIR", "CREDENTIALS":
				if key == "CREDENTIALS" {
					continue
				}
				paths = []string{path}
			case "PREFIX":
				paths = []string{filepath.Join(path, "bin"), filepath.Join(path, "rootfs/etc")}
			case "DATA_DIR":
				switch c.Name {
				case "postgres":
					paths = []string{filepath.Join(path, "data/postgresql.conf"), filepath.Join(path, "data/postgresql.auto.conf"), filepath.Join(path, "data/pg_hba.conf")}
				}
			}
			for _, root := range paths {
				err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
					if err != nil {
						if file == root && os.IsNotExist(err) {
							return nil
						}
						return err
					}
					if !d.Type().IsRegular() || strings.HasPrefix(filepath.Base(file), ".install-layout-") {
						return nil
					}
					raw, err := os.ReadFile(file)
					if err != nil {
						return err
					}
					if p.rewrite(string(raw)) != string(raw) {
						return fmt.Errorf("组件配置引用待迁移路径，请先处理: %s", file)
					}
					return nil
				})
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *inventory) checkProjectReferences() error {
	db, err := openDatabase(legacyRoot, "ro")
	if err != nil {
		return err
	}
	defer db.Close()
	list, err := projects(db)
	if err != nil {
		return err
	}
	for _, project := range list {
		if project.jar == "" {
			continue
		}
		path := absolute(project.jar)
		if !safePath.MatchString(path) {
			return fmt.Errorf("部署目录包含不受支持的路径: %s", path)
		}
		if err := filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				if file == path && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if d.Type()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(file)
				if err == nil && p.rebase(resolved) != resolved && p.rebase(file) == file {
					return fmt.Errorf("外部部署文件链接依赖旧路径: %s", file)
				}
				return nil
			}
			if !d.Type().IsRegular() || slices.ContainsFunc(p.Files, func(f change) bool { return f.Path == file }) {
				return nil
			}
			switch strings.ToLower(filepath.Ext(file)) {
			case ".yml", ".yaml", ".properties", ".xml", ".json", ".conf", ".sh", ".env":
				raw, err := os.ReadFile(file)
				if err != nil {
					return err
				}
				if p.rewrite(string(raw)) != string(raw) {
					return fmt.Errorf("部署文件引用待迁移路径，请先调整: %s", file)
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
