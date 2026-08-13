package configutil

import (
	"gopkg.in/yaml.v3"
	"jarmaster-go/util/logutil"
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

type RedisConfig struct {
	Open        bool   `yaml:"open"`
	Host        string `yaml:"host"`
	Port        string `yaml:"port"`
	InstallPath string `yaml:"installPath"`
	User        string `yaml:"user"`
	Password    string `yaml:"password"`
}

// InstallRootOrDefault returns the configured install directory, falling back
// to the bundled default under run/components.
func (c RedisConfig) InstallRootOrDefault(fallback string) string {
	if root := strings.TrimSpace(c.InstallPath); root != "" {
		return root
	}
	return fallback
}

type RabbitMQConfig struct {
	Open           bool   `yaml:"open"`
	Host           string `yaml:"host"`
	Port           string `yaml:"port"`
	ManagementPort string `yaml:"managementPort"`
	InstallPath    string `yaml:"installPath"`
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

// UserOrDefault returns the configured broker account, falling back to guest.
func (c RabbitMQConfig) UserOrDefault() string {
	if c.User == "" {
		return "guest"
	}
	return c.User
}

// PasswordOrDefault returns the configured broker password, falling back to
// guest so a default install stays usable.
func (c RabbitMQConfig) PasswordOrDefault() string {
	if c.Password == "" {
		return "guest"
	}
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
	mu.Lock()
	defer mu.Unlock()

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
	if rd, ok := data["redis"].(map[string]interface{}); ok {
		if v, ok := rd["open"].(bool); ok {
			customConfig.Redis.Open = v
		}
		if v, ok := rd["host"].(string); ok {
			customConfig.Redis.Host = v
		}
		if v, ok := rd["port"].(string); ok {
			customConfig.Redis.Port = v
		}
		if v, ok := rd["installPath"].(string); ok {
			customConfig.Redis.InstallPath = v
		}
		if v, ok := rd["user"].(string); ok {
			customConfig.Redis.User = v
		}
		if v, ok := rd["password"].(string); ok {
			customConfig.Redis.Password = v
		}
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
	dataBytes, err := yaml.Marshal(customConfig)
	if err != nil {
		return err
	}
	if err := os.WriteFile(customConfigPath, dataBytes, 0644); err != nil {
		return err
	}
	// Update modTime to match the freshly written file, so subsequent reads
	// won't unnecessarily reload it.
	if info, err := os.Stat(customConfigPath); err == nil {
		customModTime = info.ModTime()
	}
	return nil
}

// UpdateRedisConnection persists the Redis host and port to application-custom.yml.
func UpdateRedisConnection(host, port string) error {
	cfg := GetRedisConfig()
	return UpdateCustomConfig(map[string]interface{}{
		"redis": map[string]interface{}{
			"open":     cfg.Open,
			"host":     host,
			"port":     port,
			"user":     cfg.User,
			"password": cfg.Password,
		},
	})
}

// UpdateRedisInstall persists the install location and credentials chosen for
// a Redis install. It must run before the installer, which reads both the
// install root and the credentials back from the configuration.
func UpdateRedisInstall(installPath, user, password string) error {
	cfg := GetRedisConfig()
	return UpdateCustomConfig(map[string]interface{}{
		"redis": map[string]interface{}{
			"open":        cfg.Open,
			"host":        cfg.Host,
			"port":        cfg.Port,
			"installPath": installPath,
			"user":        user,
			"password":    password,
		},
	})
}

// UpdateRabbitMQInstall persists the install location and credentials chosen
// for a RabbitMQ install, for the same reason as UpdateRedisInstall.
func UpdateRabbitMQInstall(installPath, user, password string) error {
	cfg := GetRabbitMQConfig()
	return UpdateCustomConfig(map[string]interface{}{
		"rabbitmq": map[string]interface{}{
			"open":           cfg.Open,
			"host":           cfg.Host,
			"port":           cfg.Port,
			"managementPort": cfg.ManagementPort,
			"installPath":    installPath,
			"user":           user,
			"password":       password,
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
	os.WriteFile(dst, data, 0644)
}
