package databaseutil

import (
	"database/sql"
	"fmt"
	convertutil "jarmaster-go/util/converutil"
	"jarmaster-go/util/filelock"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/logutil"
	_ "modernc.org/sqlite" // SQLite 驱动
	"os"
	"reflect"
	"strings"
	"sync"
	"time"
)

// ---------- 数据结构 ----------

// SqlModel 对应 Java 的 SqlModel
type SqlModel struct {
	SQL    string
	Params []interface{}
}

// ---------- 数据库连接 ----------

var (
	db   *sql.DB
	once sync.Once
	mu   sync.Mutex
)

// GetConnection 获取 SQLite 数据库连接（连接池模式，复用连接）
func GetConnection() (*sql.DB, error) {
	var err error
	once.Do(func() {
		dir := "run/database"
		if stat, e := os.Stat(dir); os.IsNotExist(e) {
			if e = os.Mkdir(dir, os.ModePerm); e != nil {
				err = fmt.Errorf("创建数据库目录失败: %w", e)
				return
			}
		} else if e != nil {
			err = fmt.Errorf("检查数据库目录失败: %w", e)
			return
		} else if !stat.IsDir() {
			err = fmt.Errorf("%s 不是目录", dir)
			return
		}

		dbPath := dir + "/manage.db"
		if installlayout.Root() != "" {
			if e := os.Chmod(dir, 0700); e != nil {
				err = e
				return
			}
		}
		db, err = sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
		if err != nil {
			err = fmt.Errorf("打开数据库失败: %w", err)
			return
		}
		db.SetMaxOpenConns(1) // SQLite 建议单写连接
	})
	if err != nil {
		return nil, err
	}
	return db, nil
}

// 执行非查询 SQL（内部使用）
func execSQL(sql string, args ...interface{}) error {
	conn, err := GetConnection()
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	_, err = conn.Exec(sql, args...)
	if err != nil {
		logutil.Error("execSQL error: %v, sql: %s", err, sql)
	}
	return err
}

// ---------- 公开执行 SQL 的方法 ----------

// ExecuteSQL 执行无参数 SQL（用于初始化等）
func ExecuteSQL(sql string) {
	if err := execSQL(sql); err != nil {
		logutil.Error("ExecuteSQL error: %v", err)
	}
}

// ExecuteSQLWithParams 执行带参数 SQL（对应原 executeSQL(sql, params)）
func ExecuteSQLWithParams(sql string, params []string) {
	args := make([]interface{}, len(params))
	for i, p := range params {
		args[i] = p
	}
	if err := execSQL(sql, args...); err != nil {
		logutil.Error("ExecuteSQLWithParams error: %v", err)
	}
}

// ExecuteSQLWithArgs 执行带参数 SQL 并返回错误。
func ExecuteSQLWithArgs(sql string, args ...interface{}) error {
	return execSQL(sql, args...)
}

// ExecuteSQLForQueryInt 执行查询并返回第一列的整数值（对应原方法）
func ExecuteSQLForQueryInt(sql string) int {
	conn, err := GetConnection()
	if err != nil {
		logutil.Error("ExecuteSQLForQueryInt 获取连接失败: %v", err)
		return -1
	}
	mu.Lock()
	defer mu.Unlock()
	var result int
	err = conn.QueryRow(sql).Scan(&result)
	if err != nil {
		logutil.Error("ExecuteSQLForQueryInt 查询失败: %v, sql: %s", err, sql)
		return -1
	}
	return result
}

// ---------- 初始化数据库 ----------

// InitDataBase 创建数据库文件并初始化表结构（对应原 initDataBase）
func InitDataBase() error {
	if err := os.MkdirAll("run/database", 0700); err != nil {
		return err
	}
	var schemaLock *os.File
	var lockErr error
	for i := 0; i < 50; i++ {
		schemaLock, lockErr = filelock.Try("run/database/schema.lock")
		if lockErr == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if lockErr != nil {
		return lockErr
	}
	defer schemaLock.Close()
	conn, err := GetConnection()
	if err != nil {
		return err
	}

	// 建表语句（SQLite 语法，CLOB 改为 TEXT，VARCHAR 可用 TEXT）
	tables := []string{
		`CREATE TABLE IF NOT EXISTS DepolyProject (
			ProjectID TEXT PRIMARY KEY,
			ProjectName TEXT,
			ServiceName TEXT,
			JarPackagePath TEXT,
			DepolyPort TEXT,
			DepolyBeforeParam TEXT,
			DepolyAfterParam TEXT,
			CreateDate TEXT,
			LastDepolyDate TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS DepolyConfig (
			ConfigID TEXT PRIMARY KEY,
			ConfigValue TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS DepolyProxy (
			ProxyID TEXT PRIMARY KEY,
			ProxyName TEXT,
			ProxyRoutePattern TEXT,
			ProxyTargetUrl TEXT,
			ProxyRemark TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS FireWallRule (
			RuleID TEXT PRIMARY KEY,
			RuleName TEXT,
			RuleProtocol TEXT,
			RulePort TEXT,
			RuleAction TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS ExecuteCommand (
			CommandID TEXT PRIMARY KEY,
			ProjectID TEXT,
			CommandName TEXT,
			CommandContent TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS DepolyGroup (
			GroupID TEXT PRIMARY KEY,
			GroupName TEXT,
			SortNum INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS DepolyUploadVersion (
			VersionID TEXT PRIMARY KEY,
			ProjectID TEXT,
			VersionName TEXT,
			VersionPath TEXT,
			ForceKeep TEXT,
			VersionRemark TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS DeviceManage (
			DeviceID TEXT PRIMARY KEY,
			DeviceName TEXT,
			DeviceVisitAddress TEXT,
			DeviceUserName TEXT,
			DevicePassword TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS AuthSession (
			SessionID TEXT PRIMARY KEY,
			Username TEXT NOT NULL,
			CreatedAt INTEGER NOT NULL,
			ExpiresAt INTEGER NOT NULL,
			LastAccessAt INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS MySQLBackupSet (
			SetID TEXT PRIMARY KEY,
			StartedAt TEXT,
			FullCompletedAt TEXT,
			Status TEXT,
			Platform TEXT,
			BackupDir TEXT,
			LastLSN TEXT,
			BinlogFile TEXT,
			BinlogPosition TEXT,
			Compressed BOOLEAN
		)`,
		`CREATE TABLE IF NOT EXISTS MySQLBackupRun (
			RunID TEXT PRIMARY KEY,
			SetID TEXT,
			Type TEXT,
			Status TEXT,
			StartedAt TEXT,
			FinishedAt TEXT,
			Path TEXT,
			SizeBytes INTEGER,
			ErrorMsg TEXT,
			ToLSN TEXT,
			BinlogFile TEXT,
			BinlogPosition TEXT,
			BinlogStartFile TEXT,
			BinlogStartPosition TEXT,
			BinlogEndFile TEXT,
			BinlogEndPosition TEXT,
			ManifestPath TEXT,
			Checksum TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS PostgresBackupSet (
			SetID TEXT PRIMARY KEY,
			StartedAt TEXT,
			FullCompletedAt TEXT,
			Status TEXT,
			Mode TEXT,
			Format TEXT,
			BackupDir TEXT,
			SourceHost TEXT,
			SourcePort TEXT,
			SourceUser TEXT,
			SourceTLSMode TEXT,
			ServerVersion TEXT,
			SystemIdentifier TEXT,
			ReplicationSlot TEXT,
			ManualRestore BOOLEAN,
			LastLSN TEXT,
			WALHealthy BOOLEAN,
			ErrorMsg TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS PostgresBackupRun (
			RunID TEXT PRIMARY KEY,
			SetID TEXT,
			Type TEXT,
			Status TEXT,
			StartedAt TEXT,
			FinishedAt TEXT,
			Path TEXT,
			SizeBytes INTEGER,
			BaseRunID TEXT,
			ManifestPath TEXT,
			BackupStartLSN TEXT,
			BackupEndLSN TEXT,
			ErrorMsg TEXT,
			SystemIdentifier TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS PostgresBackupTablespace (
			RunID TEXT,
			OID TEXT,
			Name TEXT,
			OriginalPath TEXT,
			BackupPath TEXT
		)`,
	}

	for _, s := range tables {
		if err := execSQL(s); err != nil {
			return fmt.Errorf("创建表失败: %w", err)
		}
	}

	// 动态添加列（SQLite 用 ALTER TABLE ADD COLUMN）
	alterColumns := map[string][]struct {
		colName string
		colType string
	}{
		"DepolyProject": {
			{"DependService", "TEXT"},
			{"DepolyRemark", "TEXT"},
			{"DepolyType", "TEXT"},
			{"WarPort", "TEXT"},
			{"InitMemorySize", "TEXT"},
			{"MaxMemorySize", "TEXT"},
			{"ContextPath", "TEXT"},
			{"SkipScan", "TEXT"},
			{"SortNum", "INTEGER"},
			{"GroupGuid", "TEXT"},
			{"JavaHome", "TEXT"},
			{"JavaRuntime", "TEXT"},
			{"NeedWatch", "TEXT"},
		},
		"MySQLBackupRun": {
			{"BinlogStartFile", "TEXT"},
			{"BinlogStartPosition", "TEXT"},
			{"BinlogEndFile", "TEXT"},
			{"BinlogEndPosition", "TEXT"},
			{"ManifestPath", "TEXT"},
			{"Checksum", "TEXT"},
		},
		"MySQLBackupSet": {
			{"Compressed", "BOOLEAN"},
		},
		"PostgresBackupSet": {
			{"Mode", "TEXT"},
			{"Format", "TEXT"},
			{"SourceHost", "TEXT"},
			{"SourcePort", "TEXT"},
			{"SourceUser", "TEXT"},
			{"SourceTLSMode", "TEXT"},
			{"ServerVersion", "TEXT"},
			{"ReplicationSlot", "TEXT"},
			{"ManualRestore", "BOOLEAN"},
		},
	}

	for table, cols := range alterColumns {
		for _, c := range cols {
			exists, err := columnExistsInSQLite(conn, table, c.colName)
			if err != nil {
				return fmt.Errorf("检查列 %s.%s 失败: %w", table, c.colName, err)
			}
			if !exists {
				sql := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, c.colName, c.colType)
				if err := execSQL(sql); err != nil {
					return fmt.Errorf("添加列 %s 失败: %w", c.colName, err)
				}
			}
		}
	}

	return nil
}

// columnExistsInSQLite 通过 PRAGMA table_info 检查列是否存在
func columnExistsInSQLite(db *sql.DB, tableName, columnName string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", tableName))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	// PRAGMA table_info 返回：cid, name, type, notnull, dflt_value, pk
	var cid int
	var name, colType string
	var notnull int
	var dfltValue, pk sql.NullString

	for rows.Next() {
		if err := rows.Scan(&cid, &name, &colType, &notnull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, columnName) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ---------- SQL 构建器（对应 Java SQLBuilder） ----------

// BuildInsertSQL 根据结构体构建 INSERT SQL 和参数（对应 buildInsertSQL）
func BuildInsertSQL(tableName string, entity interface{}) (SqlModel, error) {
	val := reflect.ValueOf(entity)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return SqlModel{}, fmt.Errorf("entity 必须是结构体或结构体指针")
	}
	typ := val.Type()

	var columns []string
	var placeholders []string
	var params []interface{}

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() { // 跳过非导出字段
			continue
		}
		columns = append(columns, field.Name)
		placeholders = append(placeholders, "?")
		// 将字段值转换为字符串（如同原 ConvertUtil.convert2String）
		params = append(params, convertutil.Convert2String(val.Field(i)))
	}

	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		tableName,
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "))
	return SqlModel{SQL: sql, Params: params}, nil
}

// BuildUpdateSQL 根据结构体构建 UPDATE SQL 和参数，使用 fieldName 作为 WHERE 条件
// 注意：原 Java 代码在 WHERE 子句中直接拼接值，这里改为参数化防止注入
func BuildUpdateSQL(tableName string, entity interface{}, idFieldName string) (SqlModel, error) {
	val := reflect.ValueOf(entity)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return SqlModel{}, fmt.Errorf("entity 必须是结构体或结构体指针")
	}
	typ := val.Type()

	var setClauses []string
	var params []interface{}
	var idValue interface{}

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		fieldVal := val.Field(i)
		// 如果是主键字段，暂存值，不加入 SET 子句
		if strings.EqualFold(field.Name, idFieldName) {
			idValue = convertutil.Convert2String(fieldVal)
			continue
		}
		setClauses = append(setClauses, fmt.Sprintf("%s = ?", field.Name))
		params = append(params, convertutil.Convert2String(fieldVal))
	}

	if idValue == nil {
		return SqlModel{}, fmt.Errorf("未找到id字段: %s", idFieldName)
	}

	// 将主键值作为最后一个参数（WHERE 子句）
	params = append(params, idValue)
	sql := fmt.Sprintf("UPDATE %s SET %s WHERE %s = ?",
		tableName,
		strings.Join(setClauses, ", "),
		idFieldName)
	return SqlModel{SQL: sql, Params: params}, nil
}

// ---------- 实体查询（泛型 + 反射） ----------

// SelectOne 查询单条记录并映射到结构体，无结果返回 nil（对应原 selectOne）
func SelectOne[T any](tableName, fieldName, fieldValue string) (*T, error) {
	sql := fmt.Sprintf("SELECT * FROM %s WHERE %s = ?", tableName, fieldName)
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()

	rows, err := conn.Query(sql, fieldValue)
	if err != nil {
		return nil, fmt.Errorf("查询失败: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	if rows.Next() {
		var entity T
		scanTargets, err := buildScanTargets(&entity, columns)
		if err != nil {
			return nil, err
		}
		if err := rows.Scan(scanTargets...); err != nil {
			return nil, fmt.Errorf("扫描行失败: %w", err)
		}
		return &entity, nil
	}
	return nil, rows.Err()
}

// SelectList 查询列表（不带排序）
func SelectList[T any](tableName, where string) ([]T, error) {
	return selectListInternal[T](tableName, where, "")
}

// SelectListWithOrder 查询列表（带 ORDER BY）
func SelectListWithOrder[T any](tableName, where, orderBy string) ([]T, error) {
	return selectListInternal[T](tableName, where, orderBy)
}

// SelectListWithOrderAndPage 查询列表（带 ORDER BY、LIMIT 和 OFFSET）。
func SelectListWithOrderAndPage[T any](tableName, where, orderBy string, limit, offset int) ([]T, error) {
	if limit < 0 {
		limit = 0
	}
	if offset < 0 {
		offset = 0
	}
	sql := fmt.Sprintf("SELECT * FROM %s WHERE %s", tableName, where)
	if orderBy != "" {
		sql += " ORDER BY " + orderBy
	}
	sql += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	return selectListQuery[T](sql)
}

// SelectCount 查询符合条件的记录数。
func SelectCount(tableName, where string) (int, error) {
	sql := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", tableName, where)
	conn, err := GetConnection()
	if err != nil {
		return 0, err
	}
	mu.Lock()
	defer mu.Unlock()

	var count int
	if err := conn.QueryRow(sql).Scan(&count); err != nil {
		return 0, fmt.Errorf("查询数量失败: %w", err)
	}
	return count, nil
}

func selectListInternal[T any](tableName, where, orderBy string) ([]T, error) {
	sql := fmt.Sprintf("SELECT * FROM %s WHERE %s", tableName, where)
	if orderBy != "" {
		sql += " ORDER BY " + orderBy
	}
	return selectListQuery[T](sql)
}

func selectListQuery[T any](sql string) ([]T, error) {
	conn, err := GetConnection()
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()

	rows, err := conn.Query(sql)
	if err != nil {
		return nil, fmt.Errorf("查询失败: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	list := make([]T, 0)
	for rows.Next() {
		var entity T
		scanTargets, err := buildScanTargets(&entity, columns)
		if err != nil {
			return nil, err
		}
		if err := rows.Scan(scanTargets...); err != nil {
			return nil, fmt.Errorf("扫描行失败: %w", err)
		}
		list = append(list, entity)
	}
	return list, rows.Err()
}

// nullableScanner 实现 sql.Scanner，将 NULL 转换为空串，非 NULL 正常赋值
type nullableScanner struct {
	ptr *string
}

func (ns *nullableScanner) Scan(value interface{}) error {
	if value == nil {
		*ns.ptr = ""
		return nil
	}
	switch v := value.(type) {
	case string:
		*ns.ptr = v
	case []byte:
		*ns.ptr = string(v)
	default:
		*ns.ptr = fmt.Sprint(v)
	}
	return nil
}

// buildScanTargets 根据列名与结构体字段名（大小写不敏感）构建扫描指针切片
func buildScanTargets(entity interface{}, columns []string) ([]interface{}, error) {
	val := reflect.ValueOf(entity).Elem()
	typ := val.Type()

	// 建立字段名到大写形式的映射
	fieldMap := make(map[string]int)
	for i := 0; i < typ.NumField(); i++ {
		fieldMap[strings.ToUpper(typ.Field(i).Name)] = i
	}

	targets := make([]interface{}, len(columns))
	for i, col := range columns {
		colUpper := strings.ToUpper(col)
		if idx, ok := fieldMap[colUpper]; ok {
			fieldVal := val.Field(idx)
			if !fieldVal.CanAddr() {
				return nil, fmt.Errorf("字段 %s 不可寻址", col)
			}
			// 处理可能的数据类型转换（SQLite 驱动默认返回 int64, float64, string, []byte, bool, time.Time）
			// 这里需要根据结构体字段类型进行扫描，Scan 能够自动处理常见转换
			// string 字段用 nullableScanner 兜底 NULL → ""，避免 Scan 报错
			if fieldVal.Kind() == reflect.String {
				targets[i] = &nullableScanner{ptr: fieldVal.Addr().Interface().(*string)}
			} else {
				targets[i] = fieldVal.Addr().Interface()
			}
		} else {
			// 列名在结构体中无对应字段，使用临时变量丢弃
			var discard sql.NullString
			targets[i] = &discard
		}
	}
	return targets, nil
}

// ---------- 便捷的插入与更新 ----------

// Insert 根据实体插入记录（对应原 insert(tableName, entity)）
func Insert[T any](tableName string, entity T) error {
	model, err := BuildInsertSQL(tableName, entity)
	if err != nil {
		return err
	}
	return execSQL(model.SQL, model.Params...)
}

// Update 根据主键字段更新记录（对应原 update(tableName, entity, fieldName)）
func Update[T any](tableName string, entity T, idFieldName string) error {
	model, err := BuildUpdateSQL(tableName, entity, idFieldName)
	if err != nil {
		return err
	}
	return execSQL(model.SQL, model.Params...)
}
