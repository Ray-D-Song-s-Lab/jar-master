package websocket

import (
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/sessionutil"
	"jarmanage-go/util/sshutil"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

// SSHHandler WebSSH WebSocket - GET /websocket/ssh
func SSHHandler(c *gin.Context) {
	if _, err := sessionutil.AuthenticateRequest(c); err != nil {
		c.JSON(http.StatusUnauthorized, resultutil.ErrorResultWithMsg("未登录"))
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logutil.Error("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	sessionID := c.Query("sessionId")
	if sessionID == "" {
		sessionID = "ws-" + c.Request.RemoteAddr
	}

	sshutil.InitConnection(sessionID)
	defer sshutil.Close(sessionID)

	// 读取客户端消息
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			logutil.Error("WebSocket read error: %v", err)
			break
		}

		// 处理消息并回复
		sshutil.RecvHandle(message, sessionID, func(data []byte) {
			if writeErr := conn.WriteMessage(websocket.TextMessage, data); writeErr != nil {
				logutil.Error("WebSocket write error: %v", writeErr)
			}
		})
	}
}
