package sessionutil

import (
	"crypto/subtle"
	"fmt"
	"jarmaster-go/db/session"
	"jarmaster-go/util/commonutil"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	CookieName       = "jarmaster-session"
	BearerPrefix     = "Bearer "
	defaultTTLHours  = 24
	cleanupInterval  = time.Hour
	ContextKeyUser   = "sessionUsername"
	ContextKeySessID = "sessionID"
)

// Init starts the background cleanup goroutine for expired sessions.
func Init() {
	go func() {
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for range ticker.C {
			if err := session.DeleteExpired(time.Now().Unix()); err != nil {
				logutil.Error("session cleanup error: %v", err)
			}
		}
	}()
	if err := session.DeleteExpired(time.Now().Unix()); err != nil {
		logutil.Error("session initial cleanup error: %v", err)
	}
}

func TTL() time.Duration {
	hours := configutil.GetSessionTTLHours()
	if hours <= 0 {
		hours = defaultTTLHours
	}
	return time.Duration(hours) * time.Hour
}

// ValidateCredentials checks username/password against config.
func ValidateCredentials(username, password string) bool {
	expectedUser := configutil.GetConfigValue("username")
	expectedPass := configutil.GetConfigValue("password")
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(expectedUser)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(expectedPass)) == 1
	return userOK && passOK
}

// Create creates a new session and returns its ID.
func Create(username string) (string, error) {
	now := time.Now()
	sessionID := commonutil.GetNewGuid()
	entity := &session.AuthSession{
		SessionID:    sessionID,
		Username:     username,
		CreatedAt:    session.FormatTime(now),
		ExpiresAt:    session.FormatTime(now.Add(TTL())),
		LastAccessAt: session.FormatTime(now),
	}
	if err := session.Insert(entity); err != nil {
		return "", err
	}
	return sessionID, nil
}

// Get validates and refreshes a session, returning the username.
func Get(sessionID string) (string, error) {
	if sessionID == "" {
		return "", fmt.Errorf("session not found")
	}
	entity, err := session.SelectOne(sessionID)
	if err != nil {
		return "", err
	}
	now := time.Now()
	if err := session.ValidateNotExpired(entity, now); err != nil {
		_ = session.Delete(sessionID)
		return "", err
	}
	newExpires := now.Add(TTL())
	if err := session.UpdateLastAccess(sessionID, session.FormatTime(now), session.FormatTime(newExpires)); err != nil {
		return "", err
	}
	return entity.Username, nil
}

// Delete removes a session.
func Delete(sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return session.Delete(sessionID)
}

// ExtractSessionID reads session ID from Cookie or Authorization Bearer header.
func ExtractSessionID(r *http.Request) string {
	if cookie, err := r.Cookie(CookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, BearerPrefix) {
		return strings.TrimSpace(strings.TrimPrefix(auth, BearerPrefix))
	}
	return ""
}

// SetSessionCookie writes the session cookie to the response.
func SetSessionCookie(c *gin.Context, sessionID string) {
	contextPath := configutil.GetConfigValue("contextpath")
	if contextPath == "" {
		contextPath = "/"
	}
	maxAge := int(TTL().Seconds())
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, sessionID, maxAge, contextPath, "", false, true)
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(c *gin.Context) {
	contextPath := configutil.GetConfigValue("contextpath")
	if contextPath == "" {
		contextPath = "/"
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, "", -1, contextPath, "", false, true)
}

// AuthenticateRequest validates session from gin context request and stores username in context.
func AuthenticateRequest(c *gin.Context) (string, error) {
	sessionID := ExtractSessionID(c.Request)
	username, err := Get(sessionID)
	if err != nil {
		return "", err
	}
	c.Set(ContextKeyUser, username)
	c.Set(ContextKeySessID, sessionID)
	return username, nil
}

// GetContextUsername returns the authenticated username from gin context.
func GetContextUsername(c *gin.Context) string {
	if v, ok := c.Get(ContextKeyUser); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// GetContextSessionID returns the session ID from gin context.
func GetContextSessionID(c *gin.Context) string {
	if v, ok := c.Get(ContextKeySessID); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
