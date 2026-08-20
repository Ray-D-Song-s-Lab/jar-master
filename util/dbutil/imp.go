// Package dbutil talks to the MySQL and PostgreSQL instances JarMaster
// installs. It only covers what the console needs: verifying that the stored
// credentials really work, and rotating the superuser password.
package dbutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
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
	Engine   Engine
	Host     string
	Port     string
	User     string
	Password string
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
		return "mysql", config.FormatDSN(), nil
	case EnginePostgres:
		database := t.Database
		if database == "" {
			database = "postgres"
		}
		endpoint := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(t.User, t.Password),
			Host:   t.address(),
			Path:   "/" + database,
		}
		endpoint.RawQuery = url.Values{
			"sslmode":         {"disable"},
			"connect_timeout": {fmt.Sprintf("%d", int(Timeout.Seconds()))},
		}.Encode()
		return "pgx", endpoint.String(), nil
	}
	return "", "", fmt.Errorf("不支持的数据库类型: %s", t.Engine)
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
