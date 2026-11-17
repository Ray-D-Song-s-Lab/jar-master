package migrate

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	_ "modernc.org/sqlite"

	"jarmaster-go/util/postgresbackuputil"
)

const databaseFile = "run/database/manage.db"
const customYAML = "run/resources/application-custom.yml"

type settings map[string]map[string]string

var componentFields = map[string]string{
	"PREFIX": "installPath", "DATA_DIR": "dataPath", "CONF_DIR": "confPath",
	"LOG_DIR": "logPath", "CERTS_DIR": "certsPath", "WWW_DIR": "wwwPath",
}

func (s settings) componentPath(name string, loc location) string {
	if loc.key == "CREDENTIALS" && name == "rabbitmq" && s[name]["confPath"] != "" {
		return filepath.Join(filepath.Dir(s[name]["confPath"]), "credentials")
	}
	if v := s[name][componentFields[loc.key]]; v != "" {
		if filepath.IsAbs(v) {
			return filepath.Clean(v)
		}
		return filepath.Join(legacyRoot, v)
	}
	return loc.from
}

func yamlKeys(node *yaml.Node, fn func(string, *yaml.Node) error) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("配置必须为 YAML 映射")
	}
	seen := map[string]bool{}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Kind != yaml.ScalarNode || key.Value == "<<" || seen[key.Value] {
			return fmt.Errorf("配置包含不明确或重复的键")
		}
		seen[key.Value] = true
		if err := fn(key.Value, node.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func yamlSettings(path string, visit func(string, string, *yaml.Node) error) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&doc); err != nil || len(doc.Content) != 1 {
		return nil, fmt.Errorf("无法读取配置: %s", path)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("配置包含多个 YAML 文档: %s", path)
	}
	err = yamlKeys(doc.Content[0], func(section string, node *yaml.Node) error {
		switch section {
		case "mysql", "postgres", "redis", "rabbitmq", "nginx":
		default:
			return nil
		}
		return yamlKeys(node, func(key string, value *yaml.Node) error {
			if key == "backup" && (section == "mysql" || section == "postgres") {
				return yamlKeys(value, func(k string, v *yaml.Node) error {
					if k == "backupDir" {
						return visit(section, k, v)
					}
					return nil
				})
			}
			switch key {
			case "installPath", "dataPath", "confPath", "logPath", "certsPath", "wwwPath", "tlsCAFile":
				if section == "redis" && key == "confPath" {
					return nil
				}
				return visit(section, key, value)
			}
			return nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("配置 %s: %w", path, err)
	}
	return yaml.Marshal(&doc)
}

func readSettings(root string) (settings, error) {
	result := settings{}
	for _, rel := range []string{"run/resources/application.yml", customYAML} {
		path := filepath.Join(root, rel)
		if _, err := readManaged(path); err != nil {
			return nil, err
		}
		if _, err := yamlSettings(path, func(section, key string, node *yaml.Node) error {
			if node.Kind != yaml.ScalarNode || (node.Tag != "!!str" && node.Tag != "!!null") {
				return fmt.Errorf("%s.%s 应为路径字符串", section, key)
			}
			if result[section] == nil {
				result[section] = map[string]string{}
			}
			result[section][key] = ""
			if node.Tag != "!!null" {
				result[section][key] = strings.TrimSpace(node.Value)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (p *inventory) inspectSettings(config settings) error {
	for _, values := range config {
		for _, value := range values {
			if value == "" {
				continue
			}
			path := absolute(value)
			if p.rebase(path) == path {
				if err := p.checkExternal(path); err != nil {
					return err
				}
				p.external(path)
			}
		}
	}
	return nil
}

func (p *inventory) checkExternal(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && p.rebase(resolved) != resolved {
		return fmt.Errorf("保留的外部路径指向待迁移目录: %s", path)
	}
	for _, m := range p.Moves {
		if inside(m.From, path) || inside(m.To, path) || inside(path, m.To) ||
			(err == nil && (inside(m.From, resolved) || inside(resolved, m.To) || inside(m.To, resolved))) {
			return fmt.Errorf("外部路径与待迁移目录重叠: %s", path)
		}
	}
	return nil
}

func absolute(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(legacyRoot, path)
}

func (p *inventory) metadataPath(value string) string {
	if value == "" {
		return value
	}
	path := absolute(value)
	newPath := p.rebase(path)
	if path == newPath && !filepath.IsAbs(value) {
		return path // A relative external path was relative to the old working directory.
	}
	if !filepath.IsAbs(value) && inside(newPath, p.Target) {
		rel, _ := filepath.Rel(p.Target, newPath)
		return rel
	}
	return newPath
}

func (p *inventory) updateSettings() error {
	for _, rel := range []string{"run/resources/application.yml", customYAML} {
		path := filepath.Join(p.Target, rel)
		out, err := yamlSettings(path, func(section, key string, node *yaml.Node) error {
			if node.Kind != yaml.ScalarNode {
				return fmt.Errorf("路径字段不能使用 YAML 别名: %s.%s", section, key)
			}
			if node.Tag != "!!null" {
				node.Value = p.metadataPath(strings.TrimSpace(node.Value))
			}
			return nil
		})
		if err != nil {
			return err
		}
		// Treat embedded path references in other fields as unsupported rather than
		// silently changing a user command or substituting part of a path.
		if p.rewrite(string(out)) != string(out) {
			return fmt.Errorf("配置包含无法迁移的旧路径引用: %s", path)
		}
		if err := atomicFile(path, out, 0600); err != nil {
			return err
		}
	}
	return nil
}

func openDatabase(root, mode string) (*sql.DB, error) {
	path := filepath.Join(root, databaseFile)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("管理数据库不是普通文件: %s", path)
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}
	if mode == "ro" {
		wal, err := os.Lstat(path + "-wal")
		switch {
		case os.IsNotExist(err):
			uri.RawQuery += "&immutable=1"
		case err != nil:
			return nil, err
		case !wal.Mode().IsRegular():
			return nil, fmt.Errorf("管理数据库 WAL 类型无效")
		default:
			shm, err := os.Lstat(path + "-shm")
			if err != nil || !shm.Mode().IsRegular() {
				return nil, fmt.Errorf("无法以只读方式打开有 WAL 的管理数据库，请先正常停止 JarMaster")
			}
		}
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

type project struct{ id, name, jar, java, kind, after string }

func projects(db *sql.DB) ([]project, error) {
	return projectsFromQuery(db)
}

func projectsFromQuery(db interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]project, error) {
	rows, err := db.Query("SELECT COALESCE(ProjectID,''), COALESCE(ServiceName,''), COALESCE(JarPackagePath,''), COALESCE(JavaHome,''), COALESCE(DepolyType,''), COALESCE(DepolyAfterParam,'') FROM DepolyProject")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []project
	for rows.Next() {
		var p project
		if err := rows.Scan(&p.id, &p.name, &p.jar, &p.java, &p.kind, &p.after); err != nil {
			return nil, err
		}
		if p.name != "" && !safeName.MatchString(p.name) {
			return nil, fmt.Errorf("不支持的部署服务名: %s", p.name)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// rewriteWARParameter only changes the generated WAR base directory. Other
// embedded paths remain subject to the existing custom-argument check.
func (p *inventory) rewriteWARParameter(item project) (string, error) {
	value := item.after
	if p.rewrite(value) == value {
		return value, nil
	}
	if item.kind != "war" || item.jar == "" || len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return "", fmt.Errorf("服务 %s 的启动参数包含无法识别的旧路径", item.name)
	}
	parts := strings.Split(value[1:len(value)-1], "★")
	if len(parts) != 6 || parts[0] != item.name || parts[4] != item.name || parts[1] != absolute(item.jar) {
		return "", fmt.Errorf("WAR 服务 %s 的启动参数不符合生成格式", item.name)
	}
	parts[1] = p.rebase(parts[1])
	updated := "\"" + strings.Join(parts, "★") + "\""
	if p.rewrite(updated) != updated {
		return "", fmt.Errorf("WAR 服务 %s 的其他参数含旧路径", item.name)
	}
	return updated, nil
}

type dbPaths struct {
	table, columns string
}

var pathColumns = []dbPaths{
	{"DepolyProject", "JarPackagePath JavaHome"},
	{"DepolyUploadVersion", "VersionPath"},
	{"DepolyConfig", "ConfigValue"},
	{"MySQLBackupSet", "BackupDir"},
	{"MySQLBackupRun", "Path ManifestPath"},
	{"PostgresBackupSet", "BackupDir"},
	{"PostgresBackupRun", "Path ManifestPath"},
	{"PostgresBackupTablespace", "OriginalPath BackupPath"},
}

func (p *inventory) updateDatabase() error {
	db, err := openDatabase(p.Target, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	list, err := projectsFromQuery(tx)
	if err != nil {
		return err
	}
	for _, item := range list {
		updated, err := p.rewriteWARParameter(item)
		if err != nil {
			return err
		}
		if updated != item.after {
			if _, err := tx.Exec("UPDATE DepolyProject SET DepolyAfterParam = ? WHERE ProjectID = ? AND DepolyAfterParam = ?", updated, item.id, item.after); err != nil {
				return err
			}
		}
	}
	for _, table := range pathColumns {
		for _, column := range strings.Fields(table.columns) {
			where := " WHERE " + column + " IS NOT NULL AND " + column + " != ''"
			if table.table == "DepolyConfig" {
				where += " AND ConfigID = 'JAVA_HOME'"
			}
			rows, err := tx.Query("SELECT DISTINCT " + column + " FROM " + table.table + where)
			if err != nil {
				return err
			}
			var values []string
			for rows.Next() {
				var value string
				if err := rows.Scan(&value); err != nil {
					_ = rows.Close()
					return err
				}
				values = append(values, value)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()
			// Use one expression for all values so overlapping input/output
			// values cannot be rewritten again by a later update.
			for _, value := range values {
				newValue := p.metadataPath(value)
				if newValue == value {
					continue
				}
				if _, err := tx.Exec("UPDATE "+table.table+" SET "+column+" = ?"+where+" AND "+column+" = ?", newValue, value); err != nil {
					return err
				}
			}
		}
	}
	for _, item := range []struct{ table, columns string }{
		{"DepolyProject", "DepolyBeforeParam,DepolyAfterParam"},
		{"ExecuteCommand", "CommandContent"},
		{"DepolyConfig", "ConfigValue"},
	} {
		for _, field := range strings.Split(item.columns, ",") {
			rows, err := tx.Query("SELECT COALESCE(" + field + ",'') FROM " + item.table)
			if err != nil {
				return err
			}
			for rows.Next() {
				var text string
				if err := rows.Scan(&text); err != nil {
					_ = rows.Close()
					return err
				}
				if p.rewrite(text) != text {
					_ = rows.Close()
					return fmt.Errorf("管理数据库的 %s.%s 含旧路径，请先调整自定义命令", item.table, field)
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()
		}
	}
	var integrity string
	if err := tx.QueryRow("PRAGMA quick_check").Scan(&integrity); err != nil || integrity != "ok" {
		return fmt.Errorf("迁移后的管理数据库未通过完整性检查")
	}
	if err := p.updateBackupManifests(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *inventory) updateBackupManifests(tx *sql.Tx) error {
	for _, table := range []string{"MySQLBackup", "PostgresBackup"} {
		for _, kind := range []string{"Set", "Run"} {
			column, condition := "BackupDir", "Status IN ('active','completed')"
			if kind == "Run" {
				column, condition = "Path, COALESCE(ManifestPath,'')", "Status = 'success'"
			}
			rows, err := tx.Query("SELECT " + column + " FROM " + table + kind + " WHERE " + condition)
			if err != nil {
				return err
			}
			for rows.Next() {
				var path string
				var manifest string
				fields := []any{&path}
				if kind == "Run" {
					fields = append(fields, &manifest)
				}
				if err := rows.Scan(fields...); err != nil {
					_ = rows.Close()
					return err
				}
				resolve := func(path string) string {
					if !filepath.IsAbs(path) {
						return filepath.Join(p.Target, path)
					}
					return path
				}
				for _, file := range []string{path, manifest} {
					if file != "" {
						if _, err := os.Stat(resolve(file)); err != nil {
							_ = rows.Close()
							return fmt.Errorf("无法验证现有备份路径 %s: %w", resolve(file), err)
						}
					}
				}
				if table == "PostgresBackup" && kind == "Set" && path != "" {
					if err := p.updatePGManifest(resolve(path)); err != nil {
						_ = rows.Close()
						return err
					}
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()
		}
	}
	return nil
}

func (p *inventory) updatePGManifest(root string) error {
	manifest, err := postgresbackuputil.ReadBackupManifest(root)
	if err != nil {
		return fmt.Errorf("无法验证 PostgreSQL 备份清单 %s: %w", root, err)
	}
	changed := false
	rebase := func(value string) string {
		next := p.rebase(value)
		changed = changed || value != next
		return next
	}
	manifest.WALDir = rebase(manifest.WALDir)
	for i := range manifest.Runs {
		relocate := func(path string) (string, error) {
			next := rebase(path)
			if !filepath.IsAbs(next) {
				if next != "" && !inside(filepath.Join(root, next), root) {
					return "", fmt.Errorf("备份清单路径越界: %s", root)
				}
				return next, nil
			}
			if !inside(next, root) {
				return "", fmt.Errorf("备份清单路径不属于当前备份集: %s", root)
			}
			changed = true
			return filepath.Rel(root, next)
		}
		var err error
		if manifest.Runs[i].Path, err = relocate(manifest.Runs[i].Path); err != nil {
			return err
		}
		if manifest.Runs[i].NativeManifest, err = relocate(manifest.Runs[i].NativeManifest); err != nil {
			return err
		}
	}
	for i, mapping := range manifest.TablespaceMappings {
		left, right, ok := strings.Cut(mapping, "=")
		if !ok {
			return fmt.Errorf("无法解析 PostgreSQL 备份表空间映射: %s", root)
		}
		manifest.TablespaceMappings[i] = rebase(left) + "=" + rebase(right)
	}
	for _, file := range []string{manifest.Recovery.InstructionsSh, manifest.Recovery.InstructionsPS1} {
		if file != "" && !slices.Contains([]string{"restore-instructions.sh", "restore-instructions.ps1"}, file) {
			return fmt.Errorf("无法识别的备份恢复脚本: %s", root)
		}
	}
	if !changed {
		return nil
	}
	if !inside(root, p.Target) {
		return fmt.Errorf("外部备份清单引用了待搬迁路径，需要先处理: %s", root)
	}
	if err := postgresbackuputil.WriteBackupManifest(root, manifest); err != nil {
		return err
	}
	return postgresbackuputil.EnsureRestoreInstructions(root, filepath.Base(root), "")
}
