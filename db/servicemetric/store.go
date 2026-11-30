package servicemetric

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	ServiceJar    = "jar"
	ServiceWar    = "war"
	ServiceNative = "native"
	Retention     = 72 * time.Hour
	DefaultDBPath = "run/database/metrics.db"
)

type Sample struct {
	ServiceType string
	ServiceID   string
	TS          int64
	CPUPercent  float64
	MemBytes    uint64
}

type Preview struct {
	TS         int64   `json:"ts"`
	CPUPercent float64 `json:"cpuPercent"`
	MemBytes   uint64  `json:"memBytes"`
}

type Point struct {
	TS     int64   `json:"ts"`
	CPUAvg float64 `json:"cpuAvg"`
	CPUMax float64 `json:"cpuMax"`
	MemAvg uint64  `json:"memAvg"`
	MemMax uint64  `json:"memMax"`
}

type Store struct {
	db *sql.DB
	mu sync.Mutex
}

var (
	defaultMu    sync.Mutex
	defaultStore *Store
)

// Default opens or returns the singleton metrics store at run/database/metrics.db.
func Default() (*Store, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultStore != nil {
		return defaultStore, nil
	}
	store, err := Open(DefaultDBPath)
	if err != nil {
		return nil, err
	}
	defaultStore = store
	return defaultStore, nil
}

// Open opens a dedicated SQLite metrics database and ensures its schema exists.
func Open(path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("创建监控指标目录失败: %w", err)
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	uri := url.URL{Scheme: "file", Path: slash}
	q := uri.Query()
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	uri.RawQuery = q.Encode()

	conn, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("打开监控指标数据库失败: %w", err)
	}
	conn.SetMaxOpenConns(1)

	const ddl = `
	CREATE TABLE IF NOT EXISTS service_metrics (
		service_type TEXT NOT NULL,
		service_id   TEXT NOT NULL,
		ts           INTEGER NOT NULL,
		cpu_percent  REAL NOT NULL,
		mem_bytes    INTEGER NOT NULL,
		PRIMARY KEY (service_type, service_id, ts)
	) WITHOUT ROWID;`
	if _, err := conn.Exec(ddl); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("初始化监控指标表失败: %w", err)
	}
	return &Store{db: conn}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) InsertBatch(samples []Sample) error {
	if s == nil || len(samples) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO service_metrics (service_type, service_id, ts, cpu_percent, mem_bytes) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, sample := range samples {
		if _, err := stmt.Exec(sample.ServiceType, sample.ServiceID, sample.TS, sample.CPUPercent, int64(sample.MemBytes)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) PruneBefore(cutoffUnix int64) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM service_metrics WHERE ts < ?`, cutoffUnix)
	return err
}

func (s *Store) QueryHistory(serviceType, serviceID string, fromUnix, toUnix int64, maxPoints int) ([]Point, error) {
	if s == nil {
		return nil, nil
	}
	if maxPoints <= 0 {
		maxPoints = 180
	}
	if toUnix < fromUnix {
		toUnix = fromUnix
	}
	span := max(int64(1), toUnix-fromUnix)
	bucket := max(int64(10), (span+int64(maxPoints)-1)/int64(maxPoints))

	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT (ts / ?) * ? AS bucket_ts,
		       ROUND(AVG(cpu_percent), 2),
		       ROUND(MAX(cpu_percent), 2),
		       CAST(ROUND(AVG(mem_bytes)) AS INTEGER),
		       MAX(mem_bytes)
		FROM service_metrics
		WHERE service_type = ? AND service_id = ? AND ts >= ? AND ts <= ?
		GROUP BY bucket_ts
		ORDER BY bucket_ts ASC
	`, bucket, bucket, serviceType, serviceID, fromUnix, toUnix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := make([]Point, 0)
	for rows.Next() {
		var p Point
		var memAvg, memMax int64
		if err := rows.Scan(&p.TS, &p.CPUAvg, &p.CPUMax, &memAvg, &memMax); err != nil {
			return nil, err
		}
		if memAvg > 0 {
			p.MemAvg = uint64(memAvg)
		}
		if memMax > 0 {
			p.MemMax = uint64(memMax)
		}
		points = append(points, p)
	}
	return points, rows.Err()
}

func Key(serviceType, serviceID string) string {
	return serviceType + ":" + serviceID
}

// QueryRecentPreviews returns downsampled points since sinceUnix keyed by "type:id".
func (s *Store) QueryRecentPreviews(sinceUnix int64, maxPointsPerService int) (map[string][]Preview, error) {
	if s == nil {
		return nil, nil
	}
	if maxPointsPerService <= 0 {
		maxPointsPerService = 24
	}
	nowUnix := time.Now().Unix()
	span := max(int64(10), nowUnix-sinceUnix)
	bucket := max(int64(10), (span+int64(maxPointsPerService)-1)/int64(maxPointsPerService))

	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT service_type, service_id, (ts / ?) * ? AS bucket_ts,
		       ROUND(AVG(cpu_percent), 2),
		       CAST(ROUND(AVG(mem_bytes)) AS INTEGER)
		FROM service_metrics
		WHERE ts >= ?
		GROUP BY service_type, service_id, bucket_ts
		ORDER BY bucket_ts ASC
	`, bucket, bucket, sinceUnix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]Preview)
	for rows.Next() {
		var stype, sid string
		var p Preview
		var mem int64
		if err := rows.Scan(&stype, &sid, &p.TS, &p.CPUPercent, &mem); err != nil {
			return nil, err
		}
		if mem > 0 {
			p.MemBytes = uint64(mem)
		}
		k := Key(stype, sid)
		list := out[k]
		if len(list) >= maxPointsPerService {
			list = append(list[1:], p)
		} else {
			list = append(list, p)
		}
		out[k] = list
	}
	return out, rows.Err()
}
