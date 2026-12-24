package configutil

import (
	"fmt"
	"gopkg.in/yaml.v3"
	"jarmaster-go/util/filelock"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/privatefile"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AppConfig struct {
	JarMaster JarMasterConfig `yaml:"jarmaster"`
	Redis     RedisConfig     `yaml:"redis"`
	RabbitMQ  RabbitMQConfig  `yaml:"rabbitmq"`
	MySQL     DatabaseConfig  `yaml:"mysql"`
	Postgres  DatabaseConfig  `yaml:"postgres"`
	Nginx     NginxConfig     `yaml:"nginx"`
}

type JarMasterConfig struct {
	ContextPath      string `yaml:"contextpath"`
	Port             string `yaml:"port"`
	Username         string `yaml:"username"`
	Password         string `yaml:"password"`
	BackupCount      int    `yaml:"backupcount"`
	UploadCount      int    `yaml:"uploadcount"`
	ConfigFileExt    string `yaml:"configFileExt"`
	WatchFileMaxSize int    `yaml:"watchFileMaxSize"`
	LogFileRoll      bool   `yaml:"logFileRoll"`
	LogFileRollSize  int    `yaml:"logFileRollSize"`
	LogFileKeepFiles int    `yaml:"logFilekeepFiles"`
	SessionTTLHours  int    `yaml:"sessionTTLHours"`
}

// RedisConfig has the same shape as the other chroot-packaged components.
// BindAddress is serialized only for Redis, because Redis installers on both
// platforms need the same listener override while MySQL/PostgreSQL use their
// engine-specific listen fields.
type RedisConfig = DatabaseConfig

const DefaultRedisBindAddress = "0.0.0.0"

type RabbitMQConfig struct {
	Open           bool   `yaml:"open"`
	Host           string `yaml:"host"`
	Port           string `yaml:"port"`
	ManagementPort string `yaml:"managementPort"`
	InstallPath    string `yaml:"installPath"`
	DataPath       string `yaml:"dataPath"`
	ConfPath       string `yaml:"confPath"`
	LogPath        string `yaml:"logPath"`
	BindAddress    string `yaml:"bindAddress"`
	User           string `yaml:"user"`
	Password       string `yaml:"password"`
	VHost          string `yaml:"vhost"`
}

// InstallRootOrDefault returns the configured install directory, falling back
// to the bundled default under run/components.
func (c RabbitMQConfig) InstallRootOrDefault(fallback string) string {
	if root := strings.TrimSpace(c.InstallPath); root != "" {
		return root
	}
	return fallback
}

// UserOrDefault returns the configured broker account, falling back to admin.
func (c RabbitMQConfig) UserOrDefault() string {
	if c.User == "" {
		return "admin"
	}
	return c.User
}

// PasswordOrDefault returns the configured broker password.
func (c RabbitMQConfig) PasswordOrDefault() string {
	return c.Password
}

// HostOrDefault returns the configured host, falling back to loopback.
func (c RabbitMQConfig) HostOrDefault() string {
	if c.Host == "" {
		return "127.0.0.1"
	}
	return c.Host
}

// PortOrDefault returns the configured AMQP port, falling back to 5672.
func (c RabbitMQConfig) PortOrDefault() string {
	if c.Port == "" {
		return "5672"
	}
	return c.Port
}

// ManagementPortOrDefault returns the configured management port, falling
// back to the plugin default 15672.
func (c RabbitMQConfig) ManagementPortOrDefault() string {
	if c.ManagementPort == "" {
		return "15672"
	}
	return c.ManagementPort
}

// VHostOrDefault returns the configured virtual host, falling back to "/".
func (c RabbitMQConfig) VHostOrDefault() string {
	if c.VHost == "" {
		return "/"
	}
	return c.VHost
}

// ManagementBaseURL returns the root URL of the RabbitMQ management HTTP API.
func (c RabbitMQConfig) ManagementBaseURL() string {
	return "http://" + net.JoinHostPort(c.HostOrDefault(), c.ManagementPortOrDefault())
}

// NginxConfig records where an installed Nginx keeps its files. Nginx has no
// account or connection of its own, so it does not share DatabaseConfig: what
// matters is the set of directories the configuration and site file editors
// operate on. The values are written by the installer and differ between the
// Linux chroot bundle and the Windows package.
type NginxConfig struct {
	InstallPath string `yaml:"installPath"`
	ConfPath    string `yaml:"confPath"`
	CertsPath   string `yaml:"certsPath"`
	WwwPath     string `yaml:"wwwPath"`
	LogPath     string `yaml:"logPath"`
	Port        string `yaml:"port"`
}

// InstallPathOrDefault returns the configured install directory, falling back
// to the upstream default of the current platform's installer.
func (c NginxConfig) InstallPathOrDefault(fallback string) string {
	return firstNonEmpty(c.InstallPath, fallback)
}

// ConfPathOrDefault returns the directory holding the site *.conf files.
func (c NginxConfig) ConfPathOrDefault(fallback string) string {
	return firstNonEmpty(c.ConfPath, fallback)
}

// CertsPathOrDefault returns the TLS certificate directory.
func (c NginxConfig) CertsPathOrDefault(fallback string) string {
	return firstNonEmpty(c.CertsPath, fallback)
}

// WwwPathOrDefault returns the site content directory.
func (c NginxConfig) WwwPathOrDefault(fallback string) string {
	return firstNonEmpty(c.WwwPath, fallback)
}

// LogPathOrDefault returns the access and error log directory.
func (c NginxConfig) LogPathOrDefault(fallback string) string {
	return firstNonEmpty(c.LogPath, fallback)
}

// PortOrDefault returns the port the installer seeded the default site with.
func (c NginxConfig) PortOrDefault(fallback string) string {
	return firstNonEmpty(c.Port, fallback)
}

func firstNonEmpty(value, fallback string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return fallback
}

// DatabaseBackupConfig controls scheduled database backup and restore behavior.
// Compress and LinuxThrottleMBps are MySQL-specific; PostgreSQL uses physical
// plain-directory backups and its Mode is limited to auto/physical.
type DatabaseBackupConfig struct {
	Enabled                    bool   `yaml:"enabled"`
	Mode                       string `yaml:"mode,omitempty"`
	BackupDir                  string `yaml:"backupDir"`
	FullIntervalDays           int    `yaml:"fullIntervalDays"`
	FullAtHour                 int    `yaml:"fullAtHour"`
	IncrementalIntervalMinutes int    `yaml:"incrementalIntervalMinutes"`
	RetainFullSets             int    `yaml:"retainFullSets"`
	Compress                   bool   `yaml:"compress,omitempty"`
	LinuxThrottleMBps          int    `yaml:"linuxThrottleMBps,omitempty"`
	StopServiceOnRestore       bool   `yaml:"stopServiceOnRestore"`
}

// MySQLBackupConfig is kept as an alias so existing callers and persisted
// configuration migrations continue to compile unchanged.
type MySQLBackupConfig = DatabaseBackupConfig
type PostgresBackupConfig = DatabaseBackupConfig

const (
	mySQLBackupMinIncrementalMinutes = 5
	mySQLBackupMaxIncrementalMinutes = 60
	defaultMySQLBackupDir            = "run/backups/mysql"
	defaultPostgresBackupDir         = "run/backups/postgres"
)

// WithDefaultsFor returns backup settings with unset fields filled in.
func (c DatabaseBackupConfig) WithDefaultsFor(defaultDir string) DatabaseBackupConfig {
	out := c
	if strings.TrimSpace(out.Mode) == "" {
		out.Mode = "auto"
	}
	if strings.TrimSpace(out.BackupDir) == "" {
		out.BackupDir = defaultDir
	}
	if out.FullIntervalDays <= 0 {
		out.FullIntervalDays = 7
	}
	if out.FullAtHour < 0 || out.FullAtHour > 23 {
		out.FullAtHour = 2
	}
	if out.IncrementalIntervalMinutes <= 0 {
		out.IncrementalIntervalMinutes = mySQLBackupMinIncrementalMinutes
	}
	if out.RetainFullSets <= 0 {
		out.RetainFullSets = 4
	}
	return out
}

// WithDefaults returns MySQL-compatible defaults.
func (c DatabaseBackupConfig) WithDefaults() DatabaseBackupConfig {
	return c.WithDefaultsFor(defaultMySQLBackupDir)
}

// Validate checks backup configuration before persisting or enabling schedules.
func (c DatabaseBackupConfig) Validate() error {
	normalized := c.WithDefaults()
	if normalized.Mode != "auto" && normalized.Mode != "physical" && normalized.Mode != "logical" {
		return fmt.Errorf("MySQL 备份模式必须是 auto、physical 或 logical")
	}
	if normalized.IncrementalIntervalMinutes < mySQLBackupMinIncrementalMinutes ||
		normalized.IncrementalIntervalMinutes > mySQLBackupMaxIncrementalMinutes {
		return fmt.Errorf("增量备份间隔必须在 %d–%d 分钟之间", mySQLBackupMinIncrementalMinutes, mySQLBackupMaxIncrementalMinutes)
	}
	if normalized.FullIntervalDays < 1 {
		return fmt.Errorf("全量备份周期至少为 1 天")
	}
	if normalized.FullAtHour < 0 || normalized.FullAtHour > 23 {
		return fmt.Errorf("全量备份时刻必须在 0–23 之间")
	}
	if normalized.RetainFullSets < 1 {
		return fmt.Errorf("至少保留 1 套全量备份")
	}
	if normalized.LinuxThrottleMBps != 0 && (normalized.LinuxThrottleMBps < 10 || normalized.LinuxThrottleMBps > 10000 || normalized.LinuxThrottleMBps%10 != 0) {
		return fmt.Errorf("Linux 备份 I/O 限速必须为 0 或 10–10000 之间的 10 的倍数（MB/s）")
	}
	if strings.TrimSpace(normalized.BackupDir) == "" {
		return fmt.Errorf("备份目录不能为空")
	}
	return nil
}

// ValidatePostgres checks the PostgreSQL-specific backup settings. PostgreSQL
// deliberately does not expose a logical mode because WAL cannot be replayed
// into a logical dump; both supported modes use the native physical chain.
func (c DatabaseBackupConfig) ValidatePostgres() error {
	normalized := c.WithDefaultsFor(defaultPostgresBackupDir)
	if normalized.Mode != "auto" && normalized.Mode != "physical" {
		return fmt.Errorf("PostgreSQL 备份模式必须是 auto 或 physical")
	}
	if err := normalized.validateCommonBackupSettings(); err != nil {
		return err
	}
	return nil
}

func (c DatabaseBackupConfig) validateCommonBackupSettings() error {
	normalized := c.WithDefaultsFor(c.BackupDir)
	if normalized.IncrementalIntervalMinutes < mySQLBackupMinIncrementalMinutes ||
		normalized.IncrementalIntervalMinutes > mySQLBackupMaxIncrementalMinutes {
		return fmt.Errorf("增量备份间隔必须在 %d–%d 分钟之间", mySQLBackupMinIncrementalMinutes, mySQLBackupMaxIncrementalMinutes)
	}
	if normalized.FullIntervalDays < 1 {
		return fmt.Errorf("全量备份周期至少为 1 天")
	}
	if normalized.FullAtHour < 0 || normalized.FullAtHour > 23 {
		return fmt.Errorf("全量备份时刻必须在 0–23 之间")
	}
	if normalized.RetainFullSets < 1 {
		return fmt.Errorf("至少保留 1 套全量备份")
	}
	if strings.TrimSpace(normalized.BackupDir) == "" {
		return fmt.Errorf("备份目录不能为空")
	}
	return nil
}

func ValidateMySQLTLS(mode, caFile string) error {
	return ValidateDatabaseTLS("MySQL", mode, caFile)
}

// ValidateDatabaseTLS validates the shared connection TLS settings for either
// supported database engine.
func ValidateDatabaseTLS(label, mode, caFile string) error {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = "disabled"
	}
	if mode != "disabled" && mode != "required" && mode != "verify-ca" && mode != "verify-identity" {
		return fmt.Errorf("%s TLS 模式必须是 disabled、required、verify-ca 或 verify-identity", label)
	}
	if (mode == "verify-ca" || mode == "verify-identity") && strings.TrimSpace(caFile) == "" {
		return fmt.Errorf("%s TLS 模式 %s 必须配置 CA 文件", label, mode)
	}
	return nil
}

// ValidateBindAddress validates the address list accepted by the Redis
// installer. Redis allows one or more addresses separated by spaces; the
// value is written directly into redis.conf, so reject every other character.
func ValidateBindAddress(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("绑定地址不能为空")
	}
	for _, r := range value {
		if !(r == '.' || r == ':' || r == '_' || r == '-' || r == ' ' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return fmt.Errorf("绑定地址只能包含字母、数字与 . : _ - 字符，多个地址用空格分隔")
		}
	}
	return nil
}

// DatabaseConfig describes a chroot-packaged database component. MySQL and
// PostgreSQL are installed by the same machinery and only differ in defaults,
// so they share one shape.
type DatabaseConfig struct {
	Open      bool   `yaml:"open"`
	Host      string `yaml:"host"`
	Port      string `yaml:"port"`
	TLSMode   string `yaml:"tlsMode,omitempty"`
	TLSCAFile string `yaml:"tlsCAFile,omitempty"`
	// InstallPath is the chroot rootfs prefix, DataPath the persistent cluster
	// directory. Both live outside the JarMaster working directory.
	InstallPath string `yaml:"installPath"`
	DataPath    string `yaml:"dataPath"`
	BindAddress string `yaml:"bindAddress,omitempty"`
	// ServiceName is used by the Windows PostgreSQL adapter. It is deliberately
	// kept on the connection section because it identifies the controlled
	// instance rather than a backup job.
	ServiceName      string               `yaml:"serviceName,omitempty"`
	User             string               `yaml:"user"`
	Password         string               `yaml:"password"`
	Backup           DatabaseBackupConfig `yaml:"backup"`
	backupConfigured bool
}

// HostOrDefault returns the configured host, falling back to loopback.
func (c DatabaseConfig) HostOrDefault() string {
	if host := strings.TrimSpace(c.Host); host != "" {
		return host
	}
	return "127.0.0.1"
}

// PortOrDefault returns the configured port, falling back to the component
// default passed by the caller.
func (c DatabaseConfig) PortOrDefault(fallback string) string {
	if port := strings.TrimSpace(c.Port); port != "" {
		return port
	}
	return fallback
}

// InstallPathOrDefault returns the configured rootfs prefix, falling back to
// the upstream default location.
func (c DatabaseConfig) InstallPathOrDefault(fallback string) string {
	if path := strings.TrimSpace(c.InstallPath); path != "" {
		return path
	}
	return fallback
}

// DataPathOrDefault returns the configured data directory, falling back to the
// upstream default location.
func (c DatabaseConfig) DataPathOrDefault(fallback string) string {
	if path := strings.TrimSpace(c.DataPath); path != "" {
		return path
	}
	return fallback
}

// UserOrDefault returns the configured superuser, falling back to the account
// the install script creates.
func (c DatabaseConfig) UserOrDefault(fallback string) string {
	if user := strings.TrimSpace(c.User); user != "" {
		return user
	}
	return fallback
}

const (
	defaultConfigPath = "run/resources/application.yml"
	customConfigPath  = "run/resources/application-custom.yml"
)

var (
	mu             sync.RWMutex
	defaultConfig  *AppConfig
	defaultModTime time.Time
	customConfig   *AppConfig
	customModTime  time.Time
)

// Init loads configuration files at startup.
func Init() {
	defaultConfig, defaultModTime = loadConfig(defaultConfigPath)
	customConfig, customModTime = loadConfig(customConfigPath)
	if customConfig == nil {
		copyFile(defaultConfigPath, customConfigPath)
		customConfig, customModTime = loadConfig(customConfigPath)
	}
	if customConfig == nil {
		customConfig = defaultConfig
	}
	if installlayout.Root() != "" {
		// The release template also contains component credentials.
		for _, path := range []string{defaultConfigPath, customConfigPath} {
			if err := os.Chmod(path, 0600); err != nil && !(path == defaultConfigPath && os.IsNotExist(err)) {
				panic(fmt.Errorf("保护含凭据的配置文件失败: %w", err))
			}
		}
	}
}

// loadConfig reads and parses a YAML config file, returning the parsed config
// and its last modification time.
func loadConfig(path string) (*AppConfig, time.Time) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, time.Time{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}
	}
	var config AppConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		logutil.Error("Failed to parse config %s: %v", path, err)
		return nil, time.Time{}
	}
	var sections map[string]map[string]interface{}
	if err := yaml.Unmarshal(data, &sections); err == nil {
		_, config.MySQL.backupConfigured = sections[MySQLSection]["backup"]
		_, config.Postgres.backupConfigured = sections[PostgresSection]["backup"]
	}
	return &config, info.ModTime()
}

// needsReload checks whether any config file has been modified on disk
// since it was last loaded. This is a fast check using only os.Stat.
func needsReload() bool {
	if info, err := os.Stat(defaultConfigPath); err == nil {
		if !info.ModTime().Equal(defaultModTime) {
			return true
		}
	}
	if info, err := os.Stat(customConfigPath); err == nil {
		if !info.ModTime().Equal(customModTime) {
			return true
		}
	}
	return false
}

// reloadIfNeeded re-reads config files that have changed on disk.
// Must be called with mu write lock held.
func reloadIfNeeded() {
	if info, err := os.Stat(defaultConfigPath); err == nil {
		if !info.ModTime().Equal(defaultModTime) {
			if cfg, mt := loadConfig(defaultConfigPath); cfg != nil {
				defaultConfig = cfg
				defaultModTime = mt
			}
		}
	}
	if info, err := os.Stat(customConfigPath); err == nil {
		if !info.ModTime().Equal(customModTime) {
			if cfg, mt := loadConfig(customConfigPath); cfg != nil {
				customConfig = cfg
				customModTime = mt
			}
		}
	}
}

// ensureFresh checks if config files have changed and reloads them if needed.
// Uses double-checked locking: fast path reads modTime without lock,
// only acquires write lock when a reload is actually needed.
func ensureFresh() {
	mu.RLock()
	pinned := snapshotPinned
	mu.RUnlock()
	if pinned {
		return
	}
	if !needsReload() {
		return
	}
	mu.Lock()
	reloadIfNeeded()
	mu.Unlock()
}

// GetConfigValue returns the value of a configuration key by name.
// It always reads the latest file content from disk (reloading if the file
// has been modified), then falls back from custom config to default config.
func GetConfigValue(name string) string {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil {
		if v := getFieldValue(&customConfig.JarMaster, name); v != "" {
			return v
		}
	}
	if defaultConfig != nil {
		if v := getFieldValue(&defaultConfig.JarMaster, name); v != "" {
			return v
		}
	}
	return ""
}

// GetRedisConfig returns the Redis configuration, always reading the latest
// file content from disk.
func GetRedisConfig() RedisConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil && customConfig.Redis.Host != "" {
		return customConfig.Redis
	}
	if defaultConfig != nil {
		return defaultConfig.Redis
	}
	return RedisConfig{}
}

// GetRabbitMQConfig returns the RabbitMQ configuration.
func GetRabbitMQConfig() RabbitMQConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil && customConfig.RabbitMQ.Host != "" {
		return customConfig.RabbitMQ
	}
	if defaultConfig != nil {
		return defaultConfig.RabbitMQ
	}
	return RabbitMQConfig{}
}

// GetMySQLBackupConfig returns normalized MySQL backup settings.
func GetMySQLBackupConfig() MySQLBackupConfig {
	database := GetMySQLConfig()
	backup := database.Backup
	if !database.backupConfigured {
		backup.Enabled = true
		backup.FullAtHour = 2
		backup.StopServiceOnRestore = true
	}
	return backup.WithDefaultsFor(defaultMySQLBackupDir)
}

// UpdateMySQLBackupConfig persists MySQL backup settings.
func UpdateMySQLBackupConfig(backup MySQLBackupConfig) error {
	backup = backup.WithDefaultsFor(defaultMySQLBackupDir)
	if err := backup.Validate(); err != nil {
		return err
	}
	return UpdateCustomConfig(map[string]interface{}{
		MySQLSection: map[string]interface{}{
			"backup": databaseBackupSectionMap(backup),
		},
	})
}

// GetPostgresBackupConfig returns normalized PostgreSQL backup settings.
func GetPostgresBackupConfig() PostgresBackupConfig {
	database := GetPostgresConfig()
	backup := database.Backup
	// Older custom configuration files predate the PostgreSQL backup section.
	// Seed the documented defaults only for that completely absent section;
	// once the user saves it, false remains a valid explicit boolean choice.
	if !database.backupConfigured {
		backup.Enabled = true
		backup.FullAtHour = 2
		backup.StopServiceOnRestore = true
	}
	return backup.WithDefaultsFor(defaultPostgresBackupDir)
}

// UpdatePostgresBackupConfig persists PostgreSQL backup settings.
func UpdatePostgresBackupConfig(backup PostgresBackupConfig) error {
	backup = backup.WithDefaultsFor(defaultPostgresBackupDir)
	if err := backup.ValidatePostgres(); err != nil {
		return err
	}
	return UpdateCustomConfig(map[string]interface{}{
		PostgresSection: map[string]interface{}{
			"backup": postgresBackupSectionMap(backup),
		},
	})
}

// GetMySQLConfig returns the MySQL configuration.
func GetMySQLConfig() DatabaseConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil && (customConfig.MySQL.Host != "" || customConfig.MySQL.backupConfigured) {
		return customConfig.MySQL
	}
	if defaultConfig != nil {
		return defaultConfig.MySQL
	}
	return DatabaseConfig{}
}

// GetPostgresConfig returns the PostgreSQL configuration.
func GetPostgresConfig() DatabaseConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil && (customConfig.Postgres.Host != "" || customConfig.Postgres.backupConfigured) {
		return customConfig.Postgres
	}
	if defaultConfig != nil {
		return defaultConfig.Postgres
	}
	return DatabaseConfig{}
}

// GetDatabaseConfig returns the configuration of the section named by the
// component ("mysql", "postgres" or "redis").
func GetDatabaseConfig(section string) DatabaseConfig {
	switch section {
	case MySQLSection:
		return GetMySQLConfig()
	case RedisSection:
		return GetRedisConfig()
	default:
		return GetPostgresConfig()
	}
}

// GetNginxConfig returns the Nginx paths recorded by the installer. Unlike the
// database sections there is no host to key on, so any populated field in the
// custom file means it owns the section.
func GetNginxConfig() NginxConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil && customConfig.Nginx != (NginxConfig{}) {
		return customConfig.Nginx
	}
	if defaultConfig != nil {
		return defaultConfig.Nginx
	}
	return NginxConfig{}
}

// GetFullConfig returns the complete AppConfig, always reading the latest
// file content from disk.
func GetFullConfig() *AppConfig {
	ensureFresh()

	mu.RLock()
	defer mu.RUnlock()

	if customConfig != nil {
		return customConfig
	}
	return defaultConfig
}

// UpdateCustomConfig updates the custom configuration in memory and persists
// it to the application-custom.yml file on disk.
func UpdateCustomConfig(data map[string]interface{}) error {
	lock, err := filelock.Try(customConfigPath + ".lock")
	if err != nil {
		return fmt.Errorf("配置正在更新，请重试: %w", err)
	}
	defer lock.Close()
	mu.Lock()
	defer mu.Unlock()
	reloadIfNeeded()

	if customConfig == nil {
		customConfig = &AppConfig{}
	}
	if jm, ok := data["jarmaster"].(map[string]interface{}); ok {
		if v, ok := jm["contextpath"].(string); ok {
			customConfig.JarMaster.ContextPath = v
		}
		if v, ok := jm["port"].(string); ok {
			customConfig.JarMaster.Port = v
		}
		if v, ok := jm["username"].(string); ok {
			customConfig.JarMaster.Username = v
		}
		if v, ok := jm["password"].(string); ok {
			customConfig.JarMaster.Password = v
		}
		if v, ok := jm["backupcount"].(int); ok {
			customConfig.JarMaster.BackupCount = v
		}
		if v, ok := jm["uploadcount"].(int); ok {
			customConfig.JarMaster.UploadCount = v
		}
		if v, ok := jm["configFileExt"].(string); ok {
			customConfig.JarMaster.ConfigFileExt = v
		}
	}
	if rd, ok := data[RedisSection].(map[string]interface{}); ok {
		applyDatabaseSection(&customConfig.Redis, rd)
	}
	if mq, ok := data["rabbitmq"].(map[string]interface{}); ok {
		if v, ok := mq["open"].(bool); ok {
			customConfig.RabbitMQ.Open = v
		}
		if v, ok := mq["host"].(string); ok {
			customConfig.RabbitMQ.Host = v
		}
		if v, ok := mq["port"].(string); ok {
			customConfig.RabbitMQ.Port = v
		}
		if v, ok := mq["managementPort"].(string); ok {
			customConfig.RabbitMQ.ManagementPort = v
		}
		if v, ok := mq["installPath"].(string); ok {
			customConfig.RabbitMQ.InstallPath = v
		}
		if v, ok := mq["dataPath"].(string); ok {
			customConfig.RabbitMQ.DataPath = v
		}
		if v, ok := mq["confPath"].(string); ok {
			customConfig.RabbitMQ.ConfPath = v
		}
		if v, ok := mq["logPath"].(string); ok {
			customConfig.RabbitMQ.LogPath = v
		}
		if v, ok := mq["bindAddress"].(string); ok {
			customConfig.RabbitMQ.BindAddress = v
		}
		if v, ok := mq["password"].(string); ok {
			customConfig.RabbitMQ.Password = v
		}
		if v, ok := mq["user"].(string); ok {
			customConfig.RabbitMQ.User = v
		}
		if v, ok := mq["vhost"].(string); ok {
			customConfig.RabbitMQ.VHost = v
		}
	}
	if db, ok := data[MySQLSection].(map[string]interface{}); ok {
		applyDatabaseSection(&customConfig.MySQL, db)
	}
	if db, ok := data[PostgresSection].(map[string]interface{}); ok {
		applyDatabaseSection(&customConfig.Postgres, db)
		// PostgreSQL physical backups are always plain directories; discard
		// obsolete MySQL-only fields when the section is next rewritten.
		customConfig.Postgres.Backup.Compress = false
		customConfig.Postgres.Backup.LinuxThrottleMBps = 0
	}
	if ng, ok := data[NginxSection].(map[string]interface{}); ok {
		applyNginxSection(&customConfig.Nginx, ng)
	}
	dataBytes, err := yaml.Marshal(customConfig)
	if err != nil {
		return err
	}
	if err := privatefile.Write(customConfigPath, dataBytes); err != nil {
		return err
	}
	// Update modTime to match the freshly written file, so subsequent reads
	// won't unnecessarily reload it.
	if info, err := os.Stat(customConfigPath); err == nil {
		customModTime = info.ModTime()
	}
	return nil
}

// Section names of the components sharing DatabaseConfig in application.yml.
const (
	MySQLSection    = "mysql"
	PostgresSection = "postgres"
	RedisSection    = "redis"
)

// NginxSection is the application.yml key of the Nginx paths.
const NginxSection = "nginx"

func applyDatabaseSection(target *DatabaseConfig, data map[string]interface{}) {
	if v, ok := data["open"].(bool); ok {
		target.Open = v
	}
	if v, ok := data["host"].(string); ok {
		target.Host = v
	}
	if v, ok := data["port"].(string); ok {
		target.Port = v
	}
	if v, ok := data["tlsMode"].(string); ok {
		target.TLSMode = v
	}
	if v, ok := data["tlsCAFile"].(string); ok {
		target.TLSCAFile = v
	}
	if v, ok := data["installPath"].(string); ok {
		target.InstallPath = v
	}
	if v, ok := data["dataPath"].(string); ok {
		target.DataPath = v
	}
	if v, ok := data["bindAddress"].(string); ok {
		target.BindAddress = v
	}
	if v, ok := data["serviceName"].(string); ok {
		target.ServiceName = v
	}
	if v, ok := data["user"].(string); ok {
		target.User = v
	}
	if v, ok := data["password"].(string); ok {
		target.Password = v
	}
	if backup, ok := data["backup"].(map[string]interface{}); ok {
		target.backupConfigured = true
		applyDatabaseBackupSection(&target.Backup, backup)
	}
}

func applyDatabaseBackupSection(target *DatabaseBackupConfig, data map[string]interface{}) {
	if v, ok := data["enabled"].(bool); ok {
		target.Enabled = v
	}
	if v, ok := data["mode"].(string); ok {
		target.Mode = v
	}
	if v, ok := data["backupDir"].(string); ok {
		target.BackupDir = v
	}
	if v, ok := data["fullIntervalDays"].(int); ok {
		target.FullIntervalDays = v
	}
	if v, ok := data["fullAtHour"].(int); ok {
		target.FullAtHour = v
	}
	if v, ok := data["incrementalIntervalMinutes"].(int); ok {
		target.IncrementalIntervalMinutes = v
	}
	if v, ok := data["retainFullSets"].(int); ok {
		target.RetainFullSets = v
	}
	if v, ok := data["compress"].(bool); ok {
		target.Compress = v
	}
	if v, ok := data["linuxThrottleMBps"].(int); ok {
		target.LinuxThrottleMBps = v
	}
	if v, ok := data["stopServiceOnRestore"].(bool); ok {
		target.StopServiceOnRestore = v
	}
}

func databaseBackupSectionMap(cfg DatabaseBackupConfig) map[string]interface{} {
	return map[string]interface{}{
		"enabled":                    cfg.Enabled,
		"mode":                       cfg.Mode,
		"backupDir":                  cfg.BackupDir,
		"fullIntervalDays":           cfg.FullIntervalDays,
		"fullAtHour":                 cfg.FullAtHour,
		"incrementalIntervalMinutes": cfg.IncrementalIntervalMinutes,
		"retainFullSets":             cfg.RetainFullSets,
		"compress":                   cfg.Compress,
		"linuxThrottleMBps":          cfg.LinuxThrottleMBps,
		"stopServiceOnRestore":       cfg.StopServiceOnRestore,
	}
}

func postgresBackupSectionMap(cfg DatabaseBackupConfig) map[string]interface{} {
	return map[string]interface{}{
		"enabled":                    cfg.Enabled,
		"mode":                       cfg.Mode,
		"backupDir":                  cfg.BackupDir,
		"fullIntervalDays":           cfg.FullIntervalDays,
		"fullAtHour":                 cfg.FullAtHour,
		"incrementalIntervalMinutes": cfg.IncrementalIntervalMinutes,
		"retainFullSets":             cfg.RetainFullSets,
		"stopServiceOnRestore":       cfg.StopServiceOnRestore,
	}
}

func databaseSectionMap(cfg DatabaseConfig) map[string]interface{} {
	return databaseSectionMapFor(MySQLSection, cfg)
}

func databaseSectionMapFor(section string, cfg DatabaseConfig) map[string]interface{} {
	m := map[string]interface{}{
		"open":        cfg.Open,
		"host":        cfg.Host,
		"port":        cfg.Port,
		"tlsMode":     cfg.TLSMode,
		"tlsCAFile":   cfg.TLSCAFile,
		"installPath": cfg.InstallPath,
		"dataPath":    cfg.DataPath,
		"user":        cfg.User,
		"password":    cfg.Password,
	}
	if section == RedisSection && strings.TrimSpace(cfg.BindAddress) != "" {
		m["bindAddress"] = strings.TrimSpace(cfg.BindAddress)
	}
	if section == PostgresSection && strings.TrimSpace(cfg.ServiceName) != "" {
		m["serviceName"] = strings.TrimSpace(cfg.ServiceName)
	}
	if cfg.Backup != (DatabaseBackupConfig{}) || cfg.Backup.Enabled || cfg.backupConfigured {
		if section == PostgresSection {
			m["backup"] = postgresBackupSectionMap(cfg.Backup)
		} else {
			m["backup"] = databaseBackupSectionMap(cfg.Backup)
		}
	}
	return m
}

func applyNginxSection(target *NginxConfig, data map[string]interface{}) {
	if v, ok := data["installPath"].(string); ok {
		target.InstallPath = v
	}
	if v, ok := data["confPath"].(string); ok {
		target.ConfPath = v
	}
	if v, ok := data["certsPath"].(string); ok {
		target.CertsPath = v
	}
	if v, ok := data["wwwPath"].(string); ok {
		target.WwwPath = v
	}
	if v, ok := data["logPath"].(string); ok {
		target.LogPath = v
	}
	if v, ok := data["port"].(string); ok {
		target.Port = v
	}
}

// UpdateNginxInstall persists the directories an Nginx install uses. It runs
// before the installer, which reads the paths back from the configuration.
func UpdateNginxInstall(cfg NginxConfig) error {
	return UpdateCustomConfig(map[string]interface{}{
		NginxSection: map[string]interface{}{
			"installPath": cfg.InstallPath,
			"confPath":    cfg.ConfPath,
			"certsPath":   cfg.CertsPath,
			"wwwPath":     cfg.WwwPath,
			"logPath":     cfg.LogPath,
			"port":        cfg.Port,
		},
	})
}

// UpdateDatabaseInstall persists the install location and port chosen for a
// database install. It must run before the installer, which reads the paths
// back from the configuration. Connection credentials are read from the
// credentials file after install completes.
func UpdateDatabaseInstall(section, installPath, dataPath, port string) error {
	cfg := GetDatabaseConfig(section)
	cfg.InstallPath = installPath
	cfg.DataPath = dataPath
	cfg.Port = port
	return UpdateCustomConfig(map[string]interface{}{section: databaseSectionMapFor(section, cfg)})
}

// UpdateDatabaseConnection persists the full connection settings of a database
// component, keeping the open flag of the current configuration.
func UpdateDatabaseConnection(section string, cfg DatabaseConfig) error {
	cfg.Open = GetDatabaseConfig(section).Open
	return UpdateCustomConfig(map[string]interface{}{section: databaseSectionMapFor(section, cfg)})
}

// UpdateRabbitMQInstall persists the install location and credentials chosen
// for a RabbitMQ install, for the same reason as UpdateDatabaseInstall.
func UpdateRabbitMQInstall(installPath, user, password string) error {
	cfg := GetRabbitMQConfig()
	cfg.InstallPath, cfg.User, cfg.Password = installPath, user, password
	return UpdateRabbitMQInstallOptions(cfg)
}

// UpdateRabbitMQInstallOptions persists all locations and bootstrap values.
func UpdateRabbitMQInstallOptions(cfg RabbitMQConfig) error {
	return UpdateCustomConfig(map[string]interface{}{
		"rabbitmq": map[string]interface{}{
			"open":           cfg.Open,
			"host":           cfg.Host,
			"port":           cfg.Port,
			"managementPort": cfg.ManagementPort,
			"installPath":    cfg.InstallPath,
			"dataPath":       cfg.DataPath,
			"confPath":       cfg.ConfPath,
			"logPath":        cfg.LogPath,
			"bindAddress":    cfg.BindAddress,
			"user":           cfg.User,
			"password":       cfg.Password,
			"vhost":          cfg.VHost,
		},
	})
}

// UpdateRabbitMQConnection persists the RabbitMQ connection settings,
// including the management API port and credentials.
func UpdateRabbitMQConnection(host, port, managementPort, user, password, vhost string) error {
	cfg := GetRabbitMQConfig()
	return UpdateCustomConfig(map[string]interface{}{
		"rabbitmq": map[string]interface{}{
			"open":           cfg.Open,
			"host":           host,
			"port":           port,
			"managementPort": managementPort,
			"installPath":    cfg.InstallPath,
			"dataPath":       cfg.DataPath,
			"confPath":       cfg.ConfPath,
			"logPath":        cfg.LogPath,
			"bindAddress":    cfg.BindAddress,
			"user":           user,
			"password":       password,
			"vhost":          vhost,
		},
	})
}

func getFieldValue(config *JarMasterConfig, name string) string {
	switch name {
	case "contextpath":
		return config.ContextPath
	case "port":
		return config.Port
	case "username":
		return config.Username
	case "password":
		return config.Password
	case "backupcount":
		return strconv.Itoa(config.BackupCount)
	case "uploadcount":
		return strconv.Itoa(config.UploadCount)
	case "configFileExt":
		return config.ConfigFileExt
	case "watchFileMaxSize":
		return strconv.Itoa(config.WatchFileMaxSize)
	case "logFileRoll":
		return strconv.FormatBool(config.LogFileRoll)
	case "logFileRollSize":
		return strconv.Itoa(config.LogFileRollSize)
	case "logFilekeepFiles":
		return strconv.Itoa(config.LogFileKeepFiles)
	case "sessionTTLHours":
		return strconv.Itoa(config.SessionTTLHours)
	}
	return ""
}

// GetSessionTTLHours returns configured session TTL in hours.
func GetSessionTTLHours() int {
	mu.RLock()
	defer mu.RUnlock()
	if customConfig != nil && customConfig.JarMaster.SessionTTLHours > 0 {
		return customConfig.JarMaster.SessionTTLHours
	}
	if defaultConfig != nil && defaultConfig.JarMaster.SessionTTLHours > 0 {
		return defaultConfig.JarMaster.SessionTTLHours
	}
	return 0
}

func copyFile(src, dst string) {
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	os.WriteFile(dst, data, configFileMode())
}

func configFileMode() os.FileMode {
	if installlayout.Root() != "" {
		return 0600
	}
	return 0644
}
