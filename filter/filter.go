package filter

import (
	"github.com/gin-gonic/gin"
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/redisutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/sessionutil"
	"net/http"
	"strings"
)

func CROSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "*")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "*")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(200)
			return
		}
		c.Next()
	}
}

// SessionMiddleware validates session cookie or Bearer token for protected routes.
func SessionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		setContextPathCookie(c)

		path := normalizePath(c.Request.URL.Path)
		if isPublicPath(path) {
			c.Next()
			return
		}

		if !needsSession(path) {
			c.Next()
			return
		}

		if _, err := sessionutil.AuthenticateRequest(c); err != nil {
			c.JSON(http.StatusUnauthorized, resultutil.ErrorResultWithMsg("未登录"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func setContextPathCookie(c *gin.Context) {
	cookie := &http.Cookie{
		Name:     "jarmanage-contextPath",
		Value:    configutil.GetConfigValue("contextpath"),
		Path:     "/",
		MaxAge:   2147483647,
		HttpOnly: false,
		Raw:      configutil.GetConfigValue("contextpath"),
	}
	http.SetCookie(c.Writer, cookie)
}

func normalizePath(path string) string {
	contextPath := configutil.GetConfigValue("contextpath")
	if contextPath != "/" {
		path = strings.TrimPrefix(path, contextPath)
	}
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

// isPublicPath returns true for routes that never require session.
func isPublicPath(path string) bool {
	if path == "/api/auth/login" {
		return true
	}
	return false
}

// needsSession returns true when the path requires a valid session.
func needsSession(path string) bool {
	return strings.HasPrefix(path, "/api/") ||
		strings.HasPrefix(path, "/websocket/") ||
		strings.HasPrefix(path, "/sp/")
}

// RedisOpenCheckMiddleware Redis连接检查中间件，对应Java的 RedisOpenCheckFilter
// 仅拦截旧版 /pages/redis/ 路径；React /console/redis 由前端页面内处理不可用状态
func RedisOpenCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		contextPath := configutil.GetConfigValue("contextpath")
		legacyRedisPath := contextPath + "pages/redis/"

		if !strings.HasPrefix(c.Request.URL.Path, legacyRedisPath) {
			c.Next()
			return
		}

		cfg := configutil.GetRedisConfig()
		if cfg.Open {
			if !redisutil.CheckConnect() {
				c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"error/603")
				c.Abort()
				return
			}
			c.Next()
		} else {
			c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"error/602")
			c.Abort()
			return
		}
	}
}
