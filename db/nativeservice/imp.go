package nativeservice

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const Directory = "run/native-services"
const DatabaseFile = Directory + "/.state/services.db"

type HealthCheck struct {
	Port int    `json:"port"`
	Path string `json:"path"`
}

type Config struct {
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	Autostart bool              `json:"autostart"`
	Health    *HealthCheck      `json:"health"`
}

type Launch struct {
	Version string
	Config  Config
}

type Operation struct {
	ID, Action, Phase, Message, Health, Cause           string
	Started, Finished                                   time.Time
	Target                                              *Launch
	WasInstalled, WasRunning, WasEnabled, NeedsRecovery bool
}

func (op *Operation) Pending() bool {
	return op != nil && op.Phase != "succeeded" && op.Phase != "failed"
}

type Service struct {
	ID, Name, PreviousVersion string
	Draft                     Config
	Active                    *Launch
	Last, Deployment          *Operation
}

type Version struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	SHA256  string    `json:"sha256"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

type Store struct{ db *sql.DB }

func Open(root string, readOnly bool) (*Store, error) {
	path, err := filepath.Abs(filepath.Join(root, DatabaseFile))
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path}
	params := uri.Query()
	params.Set("_pragma", "busy_timeout(5000)")
	if readOnly {
		params.Set("mode", "ro")
	}
	uri.RawQuery = params.Encode()
	conn, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	store := &Store{db: conn}
	if readOnly {
		err = conn.Ping()
	} else {
		// The rollback journal and FULL synchronous writes make each phase
		// durable before we change the operating system service.
		_, err = conn.Exec(`
			PRAGMA synchronous=FULL;
			CREATE TABLE IF NOT EXISTS services (id TEXT PRIMARY KEY, record BLOB NOT NULL);
			CREATE TABLE IF NOT EXISTS versions (
				service_id TEXT NOT NULL, id TEXT NOT NULL, record BLOB NOT NULL,
				PRIMARY KEY(service_id, id)
			);
		`)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Save(service Service) error {
	raw, err := json.Marshal(service)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO services(id, record) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET record=excluded.record", service.ID, raw)
	return err
}

func (s *Store) Get(id string) (Service, error) {
	var service Service
	err := decode(s.db.QueryRow("SELECT record FROM services WHERE id = ?", id), &service)
	return service, err
}

func (s *Store) List() ([]Service, error) {
	return query[Service](s.db, "SELECT record FROM services ORDER BY rowid")
}

func (s *Store) AddVersion(service string, v Version) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO versions(service_id,id,record) VALUES (?,?,?)", service, v.ID, raw)
	return err
}

func (s *Store) Version(service, id string) (Version, error) {
	var v Version
	err := decode(s.db.QueryRow("SELECT record FROM versions WHERE service_id = ? AND id = ?", service, id), &v)
	return v, err
}

func (s *Store) Versions(service string) ([]Version, error) {
	return query[Version](s.db, "SELECT record FROM versions WHERE service_id = ? ORDER BY rowid DESC", service)
}

func (s *Store) DeleteVersion(service, id string) error {
	_, err := s.db.Exec("DELETE FROM versions WHERE service_id = ? AND id = ?", service, id)
	return err
}

func decode(row interface{ Scan(...any) error }, into any) error {
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("读取服务部署记录失败: %w", err)
	}
	return nil
}

func query[T any](conn *sql.DB, statement string, args ...any) ([]T, error) {
	rows, err := conn.Query(statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := decode(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
