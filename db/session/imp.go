package session

import (
	"fmt"
	"jarmanage-go/util/databaseutil"
	"jarmanage-go/util/logutil"
	"time"
)

type AuthSession struct {
	SessionID    string
	Username     string
	CreatedAt    int64
	ExpiresAt    int64
	LastAccessAt int64
}

func Insert(entity *AuthSession) error {
	sql := `INSERT INTO AuthSession (SessionID, Username, CreatedAt, ExpiresAt, LastAccessAt)
		VALUES (?, ?, ?, ?, ?)`
	return databaseutil.ExecuteSQLWithArgs(sql,
		entity.SessionID, entity.Username, entity.CreatedAt, entity.ExpiresAt, entity.LastAccessAt)
}

func SelectOne(sessionID string) (*AuthSession, error) {
	result, err := databaseutil.SelectOne[AuthSession]("AuthSession", "SessionID", sessionID)
	if err != nil {
		logutil.Error("SelectOne AuthSession error: %v, SessionID: %s", err, sessionID)
	}
	return result, err
}

func UpdateLastAccess(sessionID string, lastAccessAt, expiresAt int64) error {
	sql := `UPDATE AuthSession SET LastAccessAt = ?, ExpiresAt = ? WHERE SessionID = ?`
	return databaseutil.ExecuteSQLWithArgs(sql, lastAccessAt, expiresAt, sessionID)
}

func Delete(sessionID string) error {
	return databaseutil.ExecuteSQLWithArgs(`DELETE FROM AuthSession WHERE SessionID = ?`, sessionID)
}

func DeleteExpired(now int64) error {
	return databaseutil.ExecuteSQLWithArgs(`DELETE FROM AuthSession WHERE ExpiresAt < ?`, now)
}

func FormatTime(t time.Time) int64 {
	return t.Unix()
}

func ParseTime(unix int64) time.Time {
	return time.Unix(unix, 0)
}

func ValidateNotExpired(entity *AuthSession, now time.Time) error {
	if entity == nil {
		return fmt.Errorf("session not found")
	}
	if now.Unix() >= entity.ExpiresAt {
		return fmt.Errorf("session expired")
	}
	return nil
}
