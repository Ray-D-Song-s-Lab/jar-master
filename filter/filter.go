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

		if strings.HasPrefix(c.Request.URL.Path, "/api") || strings.HasPrefix(c.Request.URL.Path, "/css") ||
			strings.HasPrefix(c.Request.URL.Path, "/js") || strings.HasPrefix(c.Request.URL.Path, "/images") ||
			strings.HasPrefix(c.Request.URL.Path, "/pages") || strings.HasPrefix(c.Request.URL.Path, "/plugin") ||
			strings.Contains(c.Request.URL.Path, "/main.html") || strings.Contains(c.Request.URL.Path, "/index.html") {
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
// 仅拦截 /pages/redis/ 路径下的请求
func RedisOpenCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		contextPath := configutil.GetConfigValue("contextpath")
		redisPath := contextPath + "pages/redis/"

		// 只检查 /pages/redis/ 路径
		if !strings.HasPrefix(c.Request.URL.Path, redisPath) {
			c.Next()
			return
		}

		cfg := configutil.GetRedisConfig()
		if cfg.Open {
			if !redisutil.CheckConnect() {
				c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"pages/error/603.html")
				c.Abort()
				return
			}
			c.Next()
		} else {
			c.Redirect(http.StatusFound, commonutil.GetRooptPath(c.Request)+"pages/error/602.html")
			c.Abort()
			return
		}
	}
}
