// Package backupjobs is the durable boundary between the UI and database workers.
package backupjobs

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/privatefile"
)

const Protocol = 1
const activeSQL = "('queued','running','finalizing','recovery_required')"

type Request struct {
	Engine                  string `json:"engine"`
	Action                  string `json:"action"`
	SetID                   string `json:"setID,omitempty"`
	PointInTime             string `json:"pointInTime,omitempty"`
	TargetMismatchConfirmed bool   `json:"targetMismatchConfirmed,omitempty"`
	RequestID               string `json:"requestID"`
}
type Task struct {
	Protocol int `json:"protocol"`
	Request
	ID       string `json:"taskID"`
	Status   string `json:"status"`
	Message  string `json:"message"`
	Error    string `json:"error"`
	Created  string `json:"created"`
	Finished string `json:"finished"`
}
type Worker struct {
	Engine    string `json:"engine"`
	Protocol  int    `json:"protocol"`
	Heartbeat int64  `json:"heartbeat"`
	PID       int    `json:"pid"`
	Version   string `json:"version"`
	Error     string `json:"error"`
}

func ValidEngine(engine string) bool { return engine == "mysql" || engine == "postgres" }
func Init() error {
	c, err := databaseutil.GetConnection()
	if err != nil {
		return err
	}
	_, err = c.Exec(`CREATE TABLE IF NOT EXISTS BackupTask(id TEXT PRIMARY KEY,engine TEXT NOT NULL,status TEXT NOT NULL,request_key TEXT NOT NULL,record BLOB NOT NULL,UNIQUE(engine,request_key));
 CREATE UNIQUE INDEX IF NOT EXISTS backup_one_active ON BackupTask(engine) WHERE status IN ('queued','running','finalizing','recovery_required');
 CREATE TABLE IF NOT EXISTS BackupDrain(engine TEXT PRIMARY KEY,draining INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS BackupWorker(engine TEXT PRIMARY KEY,record BLOB NOT NULL);`)
	return err
}
func Directory(id string) string { return filepath.Join("run", "backup-tasks", id) }
func ValidID(id string) bool     { _, err := uuid.Parse(id); return err == nil }
func Get(id string) (Task, error) {
	var task Task
	if !ValidID(id) {
		return task, errors.New("任务 ID 无效")
	}
	c, err := databaseutil.GetConnection()
	if err != nil {
		return task, err
	}
	var raw []byte
	if err = c.QueryRow("SELECT record FROM BackupTask WHERE id=?", id).Scan(&raw); err != nil {
		return task, err
	}
	err = json.Unmarshal(raw, &task)
	return task, err
}
func Save(task Task) error {
	raw, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return databaseutil.ExecuteSQLWithArgs("UPDATE BackupTask SET status=?,record=? WHERE id=?", task.Status, raw, task.ID)
}
func Tasks(engine string, active bool) ([]Task, error) {
	c, err := databaseutil.GetConnection()
	if err != nil {
		return nil, err
	}
	q := "SELECT record FROM BackupTask WHERE engine=?"
	if active {
		q += " AND status IN " + activeSQL
	}
	q += " ORDER BY rowid DESC"
	if !active {
		q += " LIMIT 100"
	}
	rows, err := c.Query(q, engine)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Task
	for rows.Next() {
		var raw []byte
		var t Task
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
func WorkerStatus(engine string) (Worker, error) {
	var w Worker
	c, err := databaseutil.GetConnection()
	if err != nil {
		return w, err
	}
	var raw []byte
	if err = c.QueryRow("SELECT record FROM BackupWorker WHERE engine=?", engine).Scan(&raw); err != nil {
		return w, err
	}
	err = json.Unmarshal(raw, &w)
	return w, err
}
func Heartbeat(w Worker) error {
	w.Heartbeat = time.Now().Unix()
	w.Protocol = Protocol
	w.PID = os.Getpid()
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return databaseutil.ExecuteSQLWithArgs("INSERT INTO BackupWorker(engine,record) VALUES(?,?) ON CONFLICT(engine) DO UPDATE SET record=excluded.record", w.Engine, raw)
}
func Available(engine string) bool {
	w, err := WorkerStatus(engine)
	return err == nil && w.Protocol == Protocol && time.Now().Unix()-w.Heartbeat < 15 && w.Error == ""
}
func Submit(req Request, scheduled bool) (Task, error) {
	var t Task
	if !ValidEngine(req.Engine) {
		return t, errors.New("无效的数据库类型")
	}
	if req.Action == "full" || req.Action == "incremental" {
		enabled := configutil.GetMySQLBackupConfig().Enabled
		if req.Engine == "postgres" {
			enabled = configutil.GetPostgresBackupConfig().Enabled
		}
		if !enabled {
			return t, errors.New("备份未启用")
		}
	}
	switch req.Action {
	case "full", "incremental", "restore", "delete", "wal-sync", "acknowledge-recovery":
	default:
		return t, errors.New("无效的备份操作")
	}
	if req.RequestID == "" {
		req.RequestID = uuid.NewString()
	}
	if len(req.RequestID) > 128 {
		return t, errors.New("requestID 过长")
	}
	c, err := databaseutil.GetConnection()
	if err != nil {
		return t, err
	}
	var raw []byte
	err = c.QueryRow("SELECT record FROM BackupTask WHERE engine=? AND request_key=?", req.Engine, req.RequestID).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &t)
		if t.Action != req.Action || t.SetID != req.SetID || t.PointInTime != req.PointInTime || t.TargetMismatchConfirmed != req.TargetMismatchConfirmed {
			return Task{}, errors.New("requestID 已被其他请求使用")
		}
		return t, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return t, err
	}
	if !scheduled && !Available(req.Engine) {
		return t, errors.New("独立备份服务不可用，请检查 jarmaster-backup-" + req.Engine)
	}
	if req.Action != "restore" {
		table := "MySQL"
		if req.Engine == "postgres" {
			table = "Postgres"
		}
		var restoring int
		if err := c.QueryRow("SELECT count(*) FROM " + table + "BackupSet WHERE Status='restoring'").Scan(&restoring); err != nil {
			return t, err
		}
		if restoring > 0 {
			return t, errors.New("数据库存在中断的恢复操作，请先检查现场")
		}
	}
	t = Task{Protocol: Protocol, Request: req, ID: uuid.NewString(), Status: "queued", Created: time.Now().Format(time.RFC3339Nano)}
	if err := privatefile.Dir(Directory(t.ID)); err != nil {
		return Task{}, err
	}
	snapshot, err := configutil.CaptureSnapshot()
	if err != nil {
		return Task{}, err
	}
	if err = privatefile.Write(filepath.Join(Directory(t.ID), "config.json"), snapshot); err != nil {
		return Task{}, err
	}
	raw, err = json.Marshal(t)
	if err != nil {
		return Task{}, err
	}
	_, err = c.Exec("INSERT INTO BackupTask(id,engine,status,request_key,record) VALUES(?,?,?,?,?)", t.ID, t.Engine, t.Status, req.RequestID, raw)
	if err != nil {
		os.RemoveAll(Directory(t.ID))
		if strings.Contains(err.Error(), "UNIQUE") {
			var winner []byte
			if e := c.QueryRow("SELECT record FROM BackupTask WHERE engine=? AND request_key=?", req.Engine, req.RequestID).Scan(&winner); e == nil {
				var task Task
				if e = json.Unmarshal(winner, &task); e == nil && task.Action == req.Action && task.SetID == req.SetID && task.PointInTime == req.PointInTime && task.TargetMismatchConfirmed == req.TargetMismatchConfirmed {
					return task, nil
				}
			}
			return Task{}, errors.New("已有备份、恢复或清理任务，请等待完成或处理恢复现场")
		}
		return Task{}, err
	}
	return t, nil
}
func Snapshot(t Task) (func(), error) {
	raw, err := os.ReadFile(filepath.Join(Directory(t.ID), "config.json"))
	if err != nil {
		return nil, err
	}
	return configutil.UseSnapshot(raw)
}
func RemoveCredentials(t Task) error {
	err := os.Remove(filepath.Join(Directory(t.ID), "config.json"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func Finish(t *Task, err error) error {
	t.Finished = time.Now().Format(time.RFC3339Nano)
	t.Status = "succeeded"
	t.Error = ""
	if err != nil {
		t.Status = "failed"
		t.Error = err.Error()
		if t.Action == "restore" {
			t.Status = "recovery_required"
		}
	}
	if e := Save(*t); e != nil {
		return e
	}
	if t.Status == "recovery_required" {
		return nil
	}
	return RemoveCredentials(*t)
}

// A recovery acknowledgement is explicit, authenticated, and never changes database files.
func Acknowledge(engine, id string, statements ...Statement) error {
	t, err := Get(id)
	if err != nil {
		return err
	}
	if t.Engine != engine || t.Status != "recovery_required" {
		return fmt.Errorf("任务不需要恢复确认")
	}
	t.Status = "interrupted"
	t.Message = "管理员已确认现场，允许后续任务"
	if err = TransitionRecovery(t, statements...); err != nil {
		return err
	}
	return RemoveCredentials(t)
}
func TransitionRecovery(t Task, statements ...Statement) error {
	c, err := databaseutil.GetConnection()
	if err != nil {
		return err
	}
	tx, err := c.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	result, err := tx.Exec("UPDATE BackupTask SET status=?,record=? WHERE id=? AND status='recovery_required'", t.Status, raw, t.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("恢复状态已变化，请刷新页面")
	}
	for _, s := range statements {
		if _, err = tx.Exec(s.SQL, s.Args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func SetDraining(engine string, value bool) error {
	return databaseutil.ExecuteSQLWithArgs("INSERT INTO BackupDrain(engine,draining) VALUES(?,?) ON CONFLICT(engine) DO UPDATE SET draining=excluded.draining", engine, value)
}
func Draining(engine string) bool {
	c, err := databaseutil.GetConnection()
	if err != nil {
		return true
	}
	var value bool
	err = c.QueryRow("SELECT draining FROM BackupDrain WHERE engine=?", engine).Scan(&value)
	return err != nil && !errors.Is(err, sql.ErrNoRows) || value
}

func Progress(id, message string) error {
	if len(message) > 4096 {
		message = message[len(message)-4096:]
	}
	return databaseutil.ExecuteSQLWithArgs("UPDATE BackupTask SET record=json_set(record,'$.message',?) WHERE id=?", message, id)
}
