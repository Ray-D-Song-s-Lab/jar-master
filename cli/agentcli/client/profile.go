package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Profile stores connection and session info for a JarMaster server.
type Profile struct {
	Name         string            `json:"name"`
	URL          string            `json:"url"`
	Username     string            `json:"username,omitempty"`
	Password     string            `json:"password,omitempty"` // Only populated when user explicitly opts in via --save-password
	SessionID    string            `json:"sessionId,omitempty"`
	DeviceTokens map[string]string `json:"deviceTokens,omitempty"`
}

// ProfileStore is persisted to ~/.config/jarmaster/profiles.json with 0600 permissions.
type ProfileStore struct {
	ActiveProfile string              `json:"activeProfile"`
	Profiles      map[string]*Profile `json:"profiles"`
}

// ConfigFilePath returns the path to the CLI profile store file.
func ConfigFilePath() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("JARMASTER_CLI_CONFIG")); custom != "" {
		return custom, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "jarmaster", "profiles.json"), nil
}

// LoadProfileStore loads the profile store, returning an empty store if the file does not exist.
func LoadProfileStore() (*ProfileStore, error) {
	path, err := ConfigFilePath()
	if err != nil {
		return &ProfileStore{Profiles: map[string]*Profile{}}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &ProfileStore{Profiles: map[string]*Profile{}}, nil
		}
		return &ProfileStore{Profiles: map[string]*Profile{}}, err
	}
	var store ProfileStore
	if err := json.Unmarshal(data, &store); err != nil {
		return &ProfileStore{Profiles: map[string]*Profile{}}, fmt.Errorf("解析配置文件 %s 失败: %w", path, err)
	}
	if store.Profiles == nil {
		store.Profiles = map[string]*Profile{}
	}
	return &store, nil
}

// SaveProfileStore writes the profile store atomically with 0600 permissions.
func SaveProfileStore(store *ProfileStore) error {
	path, err := ConfigFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Chmod(path, 0600)
	return nil
}

// DiscoverLocalServerURL attempts read-only discovery of a co-located JarMaster server URL
// by inspecting application-custom.yml / application.yml next to the executable or /opt/jarmaster.
func DiscoverLocalServerURL() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "run", "resources", "application-custom.yml"),
			filepath.Join(exeDir, "run", "resources", "application.yml"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "run", "resources", "application-custom.yml"),
			filepath.Join(cwd, "run", "resources", "application.yml"),
		)
	}
	candidates = append(candidates,
		"/opt/jarmaster/run/resources/application-custom.yml",
		"/opt/jarmaster/run/resources/application.yml",
	)

	port := ""
	contextPath := ""
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg struct {
			JarMaster struct {
				Port        string `yaml:"port"`
				ContextPath string `yaml:"contextpath"`
			} `yaml:"jarmaster"`
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			continue
		}
		if port == "" && strings.TrimSpace(cfg.JarMaster.Port) != "" {
			port = strings.TrimSpace(cfg.JarMaster.Port)
		}
		if contextPath == "" && strings.TrimSpace(cfg.JarMaster.ContextPath) != "" {
			contextPath = strings.TrimSpace(cfg.JarMaster.ContextPath)
		}
		if port != "" && contextPath != "" {
			break
		}
	}
	if port == "" {
		return ""
	}
	if contextPath == "" || contextPath == "/" {
		return "http://127.0.0.1:" + port
	}
	if !strings.HasPrefix(contextPath, "/") {
		contextPath = "/" + contextPath
	}
	return "http://127.0.0.1:" + port + strings.TrimRight(contextPath, "/")
}

// NormalizeBaseURL trims trailing slashes and ensures a valid scheme.
func NormalizeBaseURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", errors.New("未指定 JarMaster 服务地址")
	}
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	return strings.TrimRight(u, "/"), nil
}
