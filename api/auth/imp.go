package auth

import (
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/sessionutil"
	"net/http"

	"github.com/gin-gonic/gin"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginHandler POST /api/auth/login
func LoginHandler(c *gin.Context) {
	req := resultutil.BindJSON[loginRequest](c)
	if req == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	if req.Username == "" || req.Password == "" {
		resultutil.ErrorResultWithMsg("用户名或密码不能为空").WriteJSON(c)
		return
	}
	if !sessionutil.ValidateCredentials(req.Username, req.Password) {
		c.JSON(http.StatusUnauthorized, resultutil.ErrorResultWithMsg("用户名或密码错误"))
		return
	}
	sessionID, err := sessionutil.Create(req.Username)
	if err != nil {
		resultutil.ErrorResultWithMsg("创建会话失败").WriteJSON(c)
		return
	}
	sessionutil.SetSessionCookie(c, sessionID)
	resultutil.OkResult().
		Add("sessionId", sessionID).
		Add("username", req.Username).
		WriteJSON(c)
}

// LogoutHandler POST /api/auth/logout
func LogoutHandler(c *gin.Context) {
	sessionID := sessionutil.ExtractSessionID(c.Request)
	_ = sessionutil.Delete(sessionID)
	sessionutil.ClearSessionCookie(c)
	resultutil.OkResult().WriteJSON(c)
}

// MeHandler POST /api/auth/me
func MeHandler(c *gin.Context) {
	username, err := sessionutil.AuthenticateRequest(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, resultutil.ErrorResultWithMsg("未登录"))
		return
	}
	resultutil.OkResult().
		Add("username", username).
		WriteJSON(c)
}
