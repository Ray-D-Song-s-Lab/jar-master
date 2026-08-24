// Package dbutil talks to the MySQL and PostgreSQL instances JarMaster
// installs. It only covers what the console needs: verifying that the stored
// credentials really work, and rotating the superuser password.
package dbutil

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Engine identifies which database a Target points at.
type Engine string

const (
	EngineMySQL    Engine = "mysql"
	EnginePostgres Engine = "postgres"
)

// Timeout bounds every connection attempt and statement. The console polls
// status frequently, so a hung instance must not stall the request.
const Timeout = 5 * time.Second

// Target is a connection to one instance.
type Target struct {
	Engine    Engine
	Host      string
	Port      string
	User      string
	Password  string
	TLSMode   string
	TLSCAFile string
	// Database is optional; PostgreSQL falls back to the "postgres" maintenance
	// database, MySQL connects without selecting one.
	Database string
}

// BinlogHealth describes the source-server settings required for file based
// point-in-time recovery. Retention is expressed in seconds; zero means that
// automatic purging is disabled when AutoPurge is false.
type BinlogHealth struct {
	Enabled          bool
	AutoPurge        bool
	RetentionSeconds int64
}

// PostgresBackupHealth is the read-only preflight used before enabling and
// running PostgreSQL physical backups.
type PostgresBackupHealth struct {
	MajorVersion            int
	WalLevel                string
	ArchiveMode             string
	ArchiveCommand          string
	SummarizeWAL            bool
	WALSummaryKeepTime      string
	WALSummaryAvailable     bool
	WALSummaryCount         int64
	ArchiverFailedCount     int64
	ArchiverLastFailedWAL   string
	ArchiverLastFailedAt    string
	ArchiverLastArchivedWAL string
	ArchiverLastArchivedAt  string
	ReplicationRole         bool
	MaxWALSenders           int64
	MaxReplicationSlots     int64
}

func PostgreSQLCurrentWALLSN(target Target) (string, error) {
	if target.Engine != EnginePostgres {
		return "", errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var lsn string
	if err := db.QueryRowContext(ctx, "SELECT pg_current_wal_lsn()::text").Scan(&lsn); err != nil {
		return "", err
	}
	return lsn, nil
}

// PostgresReplicationSlotStatus describes the server-side state of a physical
// replication slot. active_pid is the WAL sender that currently owns the
// slot, when one exists.
type PostgresReplicationSlotStatus struct {
	Exists    bool
	Active    bool
	ActivePID int64
}

// PostgreSQLReplicationSlotStatus reads the state of a replication slot
// without changing it. A missing slot is returned as Exists=false and a nil
// error so callers can distinguish it from a connection/query failure.
func PostgreSQLReplicationSlotStatus(target Target, slot string) (PostgresReplicationSlotStatus, error) {
	if target.Engine != EnginePostgres {
		return PostgresReplicationSlotStatus{}, errors.New("目标不是 PostgreSQL")
	}
	if strings.TrimSpace(slot) == "" {
		return PostgresReplicationSlotStatus{}, errors.New("缺少 PostgreSQL replication slot 名称")
	}
	db, err := target.open()
	if err != nil {
		return PostgresReplicationSlotStatus{}, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	var status PostgresReplicationSlotStatus
	var activePID sql.NullInt64
	err = db.QueryRowContext(ctx, `
		SELECT active, active_pid::bigint
		FROM pg_replication_slots
		WHERE slot_name = $1`, slot).Scan(&status.Active, &activePID)
	if errors.Is(err, sql.ErrNoRows) {
		return PostgresReplicationSlotStatus{}, nil
	}
	if err != nil {
		return PostgresReplicationSlotStatus{}, err
	}
	status.Exists = true
	if activePID.Valid {
		status.ActivePID = activePID.Int64
	}
	return status, nil
}

func PostgreSQLServerVersion(target Target) (string, error) {
	if target.Engine != EnginePostgres {
		return "", errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var version string
	if err := db.QueryRowContext(ctx, "SHOW server_version").Scan(&version); err != nil {
		return "", err
	}
	return strings.TrimSpace(version), nil
}

type PostgresTablespace struct {
	OID        string
	Name       string
	Location   string
	BackupPath string
}

// PostgresInstanceInfo is the small identity surface needed before a physical
// restore is allowed to control a local service.
type PostgresInstanceInfo struct {
	DataDirectory string
	Port          string
}

// PostgreSQLInstanceInfo reads the server-reported data directory and port.
// The caller can compare these values with its out-of-band service
// configuration before stopping or replacing a cluster.
func PostgreSQLInstanceInfo(target Target) (PostgresInstanceInfo, error) {
	if target.Engine != EnginePostgres {
		return PostgresInstanceInfo{}, errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return PostgresInstanceInfo{}, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var info PostgresInstanceInfo
	if err := db.QueryRowContext(ctx, "SHOW data_directory").Scan(&info.DataDirectory); err != nil {
		return PostgresInstanceInfo{}, err
	}
	if err := db.QueryRowContext(ctx, "SHOW port").Scan(&info.Port); err != nil {
		return PostgresInstanceInfo{}, err
	}
	return info, nil
}

func PostgreSQLSystemIdentifier(target Target) (string, error) {
	if target.Engine != EnginePostgres {
		return "", errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var identifier string
	if err := db.QueryRowContext(ctx, "SELECT system_identifier::text FROM pg_control_system()").Scan(&identifier); err != nil {
		return "", err
	}
	return identifier, nil
}

func PostgreSQLInRecovery(target Target) (bool, error) {
	if target.Engine != EnginePostgres {
		return false, errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return false, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var inRecovery bool
	if err := db.QueryRowContext(ctx, "SELECT pg_is_in_recovery()").Scan(&inRecovery); err != nil {
		return false, err
	}
	return inRecovery, nil
}

func (t Target) address() string {
	host := t.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, t.Port)
}

// dsn renders the driver specific connection string. Both branches delegate
// escaping to the driver or to net/url, because the generated passwords contain
// characters like "+" and "/".
func (t Target) dsn() (driver string, dsn string, err error) {
	if t.Port == "" {
		return "", "", errors.New("缺少数据库端口")
	}
	switch t.Engine {
	case EngineMySQL:
		config := mysqldriver.NewConfig()
		config.Net = "tcp"
		config.Addr = t.address()
		config.User = t.User
		config.Passwd = t.Password
		config.DBName = t.Database
		config.Timeout = Timeout
		config.ReadTimeout = Timeout
		config.WriteTimeout = Timeout
		config.AllowNativePasswords = true
		if strings.TrimSpace(t.TLSMode) != "" && t.TLSMode != "disabled" {
			tlsName, err := mysqlTLSConfigName(t)
			if err != nil {
				return "", "", err
			}
			config.TLSConfig = tlsName
		}
		return "mysql", config.FormatDSN(), nil
	case EnginePostgres:
		database := t.Database
		if database == "" {
			database = "postgres"
		}
		sslMode, err := postgresSSLMode(t)
		if err != nil {
			return "", "", err
		}
		endpoint := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(t.User, t.Password),
			Host:   t.address(),
			Path:   "/" + database,
		}
		endpoint.RawQuery = url.Values{
			"sslmode":         {sslMode},
			"connect_timeout": {fmt.Sprintf("%d", int(Timeout.Seconds()))},
		}.Encode()
		if sslMode == "verify-ca" || sslMode == "verify-full" {
			query := endpoint.Query()
			query.Set("sslrootcert", strings.TrimSpace(t.TLSCAFile))
			endpoint.RawQuery = query.Encode()
		}
		return "pgx", endpoint.String(), nil
	}
	return "", "", fmt.Errorf("不支持的数据库类型: %s", t.Engine)
}

func postgresSSLMode(target Target) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(target.TLSMode))
	if mode == "" || mode == "disabled" {
		return "disable", nil
	}
	switch mode {
	case "required":
		return "require", nil
	case "verify-ca":
		if strings.TrimSpace(target.TLSCAFile) == "" {
			return "", errors.New("PostgreSQL TLS 模式 verify-ca 必须配置 CA 文件")
		}
		return "verify-ca", nil
	case "verify-identity":
		if strings.TrimSpace(target.TLSCAFile) == "" {
			return "", errors.New("PostgreSQL TLS 模式 verify-identity 必须配置 CA 文件")
		}
		return "verify-full", nil
	default:
		return "", fmt.Errorf("不支持的 PostgreSQL TLS 模式: %s", mode)
	}
}

func mysqlTLSConfigName(target Target) (string, error) {
	mode := strings.TrimSpace(target.TLSMode)
	if mode == "required" {
		return "skip-verify", nil
	}
	if mode != "verify-ca" && mode != "verify-identity" {
		return "", fmt.Errorf("不支持的 MySQL TLS 模式: %s", mode)
	}
	caPEM, err := os.ReadFile(strings.TrimSpace(target.TLSCAFile))
	if err != nil {
		return "", fmt.Errorf("读取 MySQL TLS CA 文件失败: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return "", errors.New("MySQL TLS CA 文件不包含有效证书")
	}
	tlsConfig := &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	if mode == "verify-identity" {
		tlsConfig.ServerName = strings.TrimSpace(target.Host)
	} else {
		tlsConfig.InsecureSkipVerify = true // verify-ca validates the chain, not the hostname.
	}
	key := fmt.Sprintf("jarmaster-%x", sha256.Sum256([]byte(mode+"\x00"+target.TLSCAFile+"\x00"+target.Host)))
	if err := mysqldriver.RegisterTLSConfig(key, tlsConfig); err != nil {
		return "", err
	}
	return key, nil
}

// open returns a single-connection handle. The console issues a couple of
// statements at a time, so a pool would only keep idle sockets around.
func (t Target) open() (*sql.DB, error) {
	driver, dsn, err := t.dsn()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	return db, nil
}

// Ping verifies that the instance is reachable and the credentials are valid.
func Ping(target Target) error {
	db, err := target.open()
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	return db.PingContext(ctx)
}

// Available reports reachability without surfacing the reason, for the status
// endpoint.
func Available(target Target) bool {
	return Ping(target) == nil
}

// PostgreSQLBackupHealth reads the server settings required by PG17 native
// physical backups. It intentionally does not mutate configuration or WAL.
func PostgreSQLBackupHealth(target Target) (PostgresBackupHealth, error) {
	if target.Engine != EnginePostgres {
		return PostgresBackupHealth{}, errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return PostgresBackupHealth{}, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	var version string
	if err := db.QueryRowContext(ctx, "SHOW server_version_num").Scan(&version); err != nil {
		return PostgresBackupHealth{}, err
	}
	major, err := strconv.Atoi(version)
	if err != nil {
		return PostgresBackupHealth{}, fmt.Errorf("无法解析 PostgreSQL 版本: %w", err)
	}
	var health PostgresBackupHealth
	health.MajorVersion = major / 10000
	if err := db.QueryRowContext(ctx, "SELECT current_setting('wal_level'), current_setting('archive_mode'), current_setting('archive_command'), current_setting('summarize_wal')::boolean, current_setting('wal_summary_keep_time'), current_setting('max_wal_senders')::bigint, current_setting('max_replication_slots')::bigint").Scan(&health.WalLevel, &health.ArchiveMode, &health.ArchiveCommand, &health.SummarizeWAL, &health.WALSummaryKeepTime, &health.MaxWALSenders, &health.MaxReplicationSlots); err != nil {
		return PostgresBackupHealth{}, err
	}
	var failedCount, archivedCount sql.NullInt64
	var failedWAL, archivedWAL, failedAt, archivedAt sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT failed_count, last_failed_wal, last_failed_time::text, archived_count, last_archived_wal, last_archived_time::text FROM pg_stat_archiver`).Scan(&failedCount, &failedWAL, &failedAt, &archivedCount, &archivedWAL, &archivedAt); err != nil {
		return PostgresBackupHealth{}, err
	}
	health.ArchiverFailedCount = failedCount.Int64
	health.ArchiverLastFailedWAL = failedWAL.String
	health.ArchiverLastFailedAt = failedAt.String
	health.ArchiverLastArchivedWAL = archivedWAL.String
	health.ArchiverLastArchivedAt = archivedAt.String
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(rolreplication OR rolsuper, false) FROM pg_roles WHERE rolname = current_user").Scan(&health.ReplicationRole); err != nil {
		return PostgresBackupHealth{}, err
	}
	var summaryCount int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pg_available_wal_summaries()").Scan(&summaryCount); err != nil {
		return PostgresBackupHealth{}, fmt.Errorf("读取 WAL summary 失败: %w", err)
	}
	health.WALSummaryCount = summaryCount
	health.WALSummaryAvailable = true
	return health, nil
}

// PostgreSQLTablespaces returns user tablespace locations. pg_default and
// pg_global have an empty location and are deliberately excluded.
func PostgreSQLTablespaces(target Target) ([]PostgresTablespace, error) {
	if target.Engine != EnginePostgres {
		return nil, errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT oid::text, spcname, pg_tablespace_location(oid) FROM pg_tablespace WHERE pg_tablespace_location(oid) <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []PostgresTablespace
	for rows.Next() {
		var item PostgresTablespace
		if err := rows.Scan(&item.OID, &item.Name, &item.Location); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// SwitchPostgreSQLWAL closes the current WAL segment so the archiver has a
// completed file to copy to the independent backup directory.
func SwitchPostgreSQLWAL(target Target) (string, error) {
	if target.Engine != EnginePostgres {
		return "", errors.New("目标不是 PostgreSQL")
	}
	db, err := target.open()
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var lsn string
	if err := db.QueryRowContext(ctx, "SELECT pg_switch_wal()::text").Scan(&lsn); err != nil {
		return "", err
	}
	return lsn, nil
}

// BinlogStatus returns the current binary log file and position.
func BinlogStatus(target Target) (file string, position string, err error) {
	db, err := target.open()
	if err != nil {
		return "", "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	row := db.QueryRowContext(ctx, "SHOW BINARY LOG STATUS")
	var pos uint64
	var binlogDoDB, binlogIgnoreDB, executedGTIDSet sql.NullString
	if err := row.Scan(&file, &pos, &binlogDoDB, &binlogIgnoreDB, &executedGTIDSet); err != nil {
		row = db.QueryRowContext(ctx, "SHOW MASTER STATUS")
		var posNull sql.NullInt64
		if err2 := row.Scan(&file, &posNull, &binlogDoDB, &binlogIgnoreDB); err2 != nil {
			return "", "", err
		}
		if posNull.Valid {
			pos = uint64(posNull.Int64)
		}
	}
	return file, fmt.Sprintf("%d", pos), nil
}

// ServerVariable reads a single global status variable.
func ServerVariable(target Target, name string) (string, error) {
	query, err := globalVariableQuery(name)
	if err != nil {
		return "", err
	}
	db, err := target.open()
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	row := db.QueryRowContext(ctx, query)
	var value string
	if err := row.Scan(&value); err != nil {
		return "", err
	}
	return value, nil
}

// globalVariableQuery builds the only statement form accepted by MySQL for
// global system variables. SHOW VARIABLES cannot use a prepared placeholder.
func globalVariableQuery(name string) (string, error) {
	if name == "" {
		return "", errors.New("缺少 MySQL 系统变量名")
	}
	for _, r := range name {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", fmt.Errorf("MySQL 系统变量名包含非法字符: %s", name)
		}
	}
	return "SELECT @@GLOBAL." + name, nil
}

// MySQLBinlogHealth reads only server state; it never changes source settings.
func MySQLBinlogHealth(target Target) (BinlogHealth, error) {
	if target.Engine != EngineMySQL {
		return BinlogHealth{}, errors.New("目标不是 MySQL")
	}
	logBin, err := ServerVariable(target, "log_bin")
	if err != nil {
		return BinlogHealth{}, err
	}
	autoPurge, err := ServerVariable(target, "binlog_expire_logs_auto_purge")
	if err != nil {
		return BinlogHealth{}, err
	}
	retention, err := ServerVariable(target, "binlog_expire_logs_seconds")
	if err != nil {
		return BinlogHealth{}, err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(retention), 10, 64)
	if err != nil {
		return BinlogHealth{}, fmt.Errorf("无法解析 binlog 保留期: %w", err)
	}
	return BinlogHealth{
		Enabled:          strings.EqualFold(strings.TrimSpace(logBin), "ON") || strings.TrimSpace(logBin) == "1",
		AutoPurge:        strings.EqualFold(strings.TrimSpace(autoPurge), "ON") || strings.TrimSpace(autoPurge) == "1",
		RetentionSeconds: seconds,
	}, nil
}

// FlushBinaryLogs closes the current binary log so it can be safely archived.
func FlushBinaryLogs(target Target) error {
	db, err := target.open()
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	_, err = db.ExecContext(ctx, "FLUSH BINARY LOGS")
	return err
}

// BinaryLogs lists the binary logs currently retained on the source server.
func BinaryLogs(target Target) ([]string, error) {
	db, err := target.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SHOW BINARY LOGS")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// The column count depends on the server version: MySQL 8 adds Encrypted
	// next to Log_name and File_size. Only the first column is needed, so scan
	// whatever else the server returns into throwaway destinations.
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, errors.New("SHOW BINARY LOGS 未返回任何列")
	}
	var logs []string
	for rows.Next() {
		var name sql.NullString
		dest := make([]any, len(columns))
		dest[0] = &name
		for index := 1; index < len(columns); index++ {
			dest[index] = new(sql.RawBytes)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if strings.TrimSpace(name.String) != "" {
			logs = append(logs, name.String)
		}
	}
	return logs, rows.Err()
}

// ChangePassword rotates the password of the connecting superuser. Neither
// engine accepts a bind parameter in the password clause, so the value is
// validated by ValidatePassword and then quoted literally.
func ChangePassword(target Target, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	if err := validateIdentifier(target.User); err != nil {
		return err
	}

	db, err := target.open()
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	for _, statement := range passwordStatements(target, newPassword) {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("修改密码失败: %w", err)
		}
	}
	return nil
}

func passwordStatements(target Target, newPassword string) []string {
	if target.Engine == EngineMySQL {
		// The bundle creates the superuser twice: bound to localhost and to '%'.
		// Rotating only one of them would leave a stale password behind.
		return []string{
			fmt.Sprintf("ALTER USER '%s'@'localhost' IDENTIFIED BY '%s'", target.User, newPassword),
			fmt.Sprintf("ALTER USER IF EXISTS '%s'@'%%' IDENTIFIED BY '%s'", target.User, newPassword),
			"FLUSH PRIVILEGES",
		}
	}
	return []string{
		fmt.Sprintf("ALTER ROLE \"%s\" WITH PASSWORD '%s'", target.User, newPassword),
	}
}

// ValidatePassword rejects values that cannot be embedded safely in the ALTER
// statements above, and enforces a minimum length while at it.
func ValidatePassword(password string) error {
	if len(password) < 8 || len(password) > 64 {
		return errors.New("密码长度必须在 8 到 64 个字符之间")
	}
	for _, r := range password {
		switch {
		case r == '\'' || r == '"' || r == '\\' || r == '`':
			return errors.New("密码不能包含引号或反斜杠")
		case r == ' ':
			return errors.New("密码不能包含空格")
		case r < 0x21 || r > 0x7E:
			return errors.New("密码只能包含可打印的 ASCII 字符")
		}
	}
	return nil
}

// validateIdentifier guards the account name, which also ends up inside the
// statement text.
func validateIdentifier(name string) error {
	if name == "" {
		return errors.New("缺少数据库账号")
	}
	for _, r := range name {
		isAllowed := r == '_' || r == '-' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAllowed {
			return fmt.Errorf("数据库账号包含非法字符: %s", name)
		}
	}
	return nil
}
