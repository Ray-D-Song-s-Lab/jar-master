package filter

import (
	"github.com/gin-gonic/gin"
	"jarmanage-go/util/commonutil"
	"jarmanage-go/util/configutil"
	"jarmanage-go/util/redisutil"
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

func LoginMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authorization := c.Request.Header.Get("Authorization")
		authPass := false
		needAuth := false
		username := configutil.GetConfigValue("username")
		password := configutil.GetConfigValue("password")

		if needsAuth(c.Request.URL.Path) {
			needAuth = true
		}

		if authorization != "" {
			user, pass, ok := c.Request.BasicAuth()
			if !(!ok || user != username || pass != password) {
				authPass = true
			}
		}

		if needAuth && !authPass {
			c.Header("WWW-Authenticate", `Basic realm="Realm"`)
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		cookie := &http.Cookie{
			Name:     "jarmanage-contextPath",
			Value:    configutil.GetConfigValue("contextpath"),
			Path:     "/",
			MaxAge:   2147483647,
			HttpOnly: false,
			Raw:      configutil.GetConfigValue("contextpath"),
		}
		http.SetCookie(c.Writer, cookie)
		c.Next()
	}
}

// RedisOpenCheckMiddleware Redis连接检查中间件，对应Java的 RedisOpenCheckFilter
// 拦截旧版 /pages/redis/ 与 React /console/redis 路径
func RedisOpenCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		contextPath := configutil.GetConfigValue("contextpath")
		legacyRedisPath := contextPath + "pages/redis/"
		reactRedisPath := contextPath + "console/redis"

		isLegacyRedis := strings.HasPrefix(c.Request.URL.Path, legacyRedisPath)
		isReactRedis := c.Request.URL.Path == reactRedisPath || strings.HasPrefix(c.Request.URL.Path, reactRedisPath+"/")
		if !isLegacyRedis && !isReactRedis {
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

// needsAuth 判断请求路径是否需要 Basic 认证（兼容可配置 context path）。
func needsAuth(path string) bool {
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
	return strings.HasPrefix(path, "/api") ||
		strings.HasPrefix(path, "/assets") ||
		strings.HasPrefix(path, "/devices") ||
		strings.HasPrefix(path, "/console") ||
		strings.HasPrefix(path, "/error") ||
		path == "/" ||
		strings.HasSuffix(path, "/index.html")
}
