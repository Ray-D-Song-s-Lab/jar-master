package backupjobs

import (
	"encoding/json"
	"errors"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/privatefile"
	"os"
	"path/filepath"
)

type Statement struct {
	SQL  string
	Args []any
}

type outcome struct {
	Statements []Statement
	Files      map[string][]byte
}

var stagedFiles map[string][]byte
var currentTask *Task

func SetCurrent(t *Task) { currentTask = t; stagedFiles = map[string][]byte{} }
func InWorker() bool     { return currentTask != nil }
func UpdateStatement(table string, entity any, key string) (Statement, error) {
	m, e := databaseutil.BuildUpdateSQL(table, entity, key)
	return Statement{SQL: m.SQL, Args: m.Params}, e
}
func InsertStatement(table string, entity any) (Statement, error) {
	m, e := databaseutil.BuildInsertSQL(table, entity)
	return Statement{SQL: m.SQL, Args: m.Params}, e
}
func JournalExists(id string) bool {
	_, e := os.Stat(filepath.Join(Directory(id), "result.json"))
	return e == nil
}

// Commit journals the verified outcome before committing metadata. The SQL is
// generated locally; journals are never accepted through the HTTP interface.
func Commit(statements []Statement) error {
	if currentTask != nil {
		raw, err := json.Marshal(outcome{Statements: statements, Files: stagedFiles})
		if err != nil {
			return err
		}
		if err = privatefile.Write(filepath.Join(Directory(currentTask.ID), "result.json"), raw); err != nil {
			return err
		}
		currentTask.Status = "finalizing"
		if err = Save(*currentTask); err != nil {
			return err
		}
	}
	return apply(statements, stagedFiles)
}
func Replay(t Task) error {
	raw, err := os.ReadFile(filepath.Join(Directory(t.ID), "result.json"))
	if err != nil {
		return err
	}
	var result outcome
	if err = json.Unmarshal(raw, &result); err != nil {
		return err
	}
	if len(result.Statements) == 0 {
		return errors.New("empty backup outcome")
	}
	return apply(result.Statements, result.Files)
}
func apply(statements []Statement, files map[string][]byte) error {
	for path, data := range files {
		if err := privatefile.Write(path, data); err != nil {
			return err
		}
	}
	c, err := databaseutil.GetConnection()
	if err != nil {
		return err
	}
	tx, err := c.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, s := range statements {
		if _, err = tx.Exec(s.SQL, s.Args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Publish backup manifests only after the verified result is durably journalled.
func StageFile(path string, data []byte) error {
	if currentTask != nil && (currentTask.Action == "full" || currentTask.Action == "incremental") {
		path, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		stagedFiles[path] = append([]byte(nil), data...)
		return nil
	}
	return privatefile.Write(path, data)
}
func ReadFile(path string) ([]byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if data, ok := stagedFiles[absolute]; ok {
		return append([]byte(nil), data...), nil
	}
	return os.ReadFile(path)
}
