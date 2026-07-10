package sshutil

import (
	"encoding/json"
	"fmt"
	"io"
	"jarmanage-go/util/logutil"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSHConfig SSH 连接配置
type SSHConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Command  string `json:"command"`
}

// SSHSession SSH 会话信息
type SSHSession struct {
	Client  *ssh.Client
	Session *ssh.Session
	Stdin   io.WriteCloser
	Stdout  io.Reader
}

// WebSSHMessage WebSSH 客户端消息
type WebSSHMessage struct {
	Operate  string `json:"operate"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Command  string `json:"command"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

var (
	sessionMap sync.Map // sessionId → *SSHSession
)

// InitConnection 初始化 SSH 连接
func InitConnection(sessionID string) {
	sessionMap.Store(sessionID, &SSHSession{})
}

// ConnectToSSH 建立 SSH 连接并创建 PTY
func ConnectToSSH(sessionID string, msg WebSSHMessage, output func([]byte)) error {
	config := &ssh.ClientConfig{
		User: msg.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(msg.Password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	addr := fmt.Sprintf("%s:%s", msg.Host, msg.Port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		logutil.Error("SSH dial error: %v", err)
		return err
	}

	session, err := client.NewSession()
	if err != nil {
		client.Close()
		logutil.Error("SSH new session error: %v", err)
		return err
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}

	// 使用客户端传来的终端尺寸，未提供则使用默认 80×40
	cols := msg.Cols
	rows := msg.Rows
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 40
	}
	if err := session.RequestPty("xterm", cols, rows, modes); err != nil {
		session.Close()
		client.Close()
		logutil.Error("SSH request pty error: %v", err)
		return err
	}

	stdinPipe, _ := session.StdinPipe()
	stdoutPipe, _ := session.StdoutPipe()

	if err := session.Shell(); err != nil {
		session.Close()
		client.Close()
		logutil.Error("SSH shell error: %v", err)
		return err
	}

	ss := &SSHSession{
		Client:  client,
		Session: session,
		Stdin:   stdinPipe,
		Stdout:  stdoutPipe,
	}
	sessionMap.Store(sessionID, ss)

	// 启动 stdout 读取
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ss.Stdout.Read(buf)
			if n > 0 {
				output(buf[:n])
			}
			if err != nil {
				break
			}
		}
	}()

	return nil
}

// TransToSSH 向 SSH 通道发送命令
func TransToSSH(sessionID string, command string) error {
	val, ok := sessionMap.Load(sessionID)
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	ss := val.(*SSHSession)
	if ss.Stdin == nil {
		return fmt.Errorf("stdin not initialized")
	}
	_, err := ss.Stdin.Write([]byte(command))
	return err
}

// Close 关闭 SSH 连接
func Close(sessionID string) {
	val, ok := sessionMap.Load(sessionID)
	if !ok {
		return
	}
	ss := val.(*SSHSession)
	if ss.Session != nil {
		ss.Session.Close()
	}
	if ss.Client != nil {
		ss.Client.Close()
	}
	sessionMap.Delete(sessionID)
}

// ResizePTY 调整终端窗口大小
func ResizePTY(sessionID string, cols, rows int) error {
	val, ok := sessionMap.Load(sessionID)
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	ss := val.(*SSHSession)
	if ss.Session == nil {
		return fmt.Errorf("session not initialized")
	}
	// WindowChange(height, width) → rows=height, cols=width
	return ss.Session.WindowChange(rows, cols)
}

// RecvHandle 接收并处理 WebSSH 客户端消息
func RecvHandle(message []byte, sessionID string, output func([]byte)) {
	var msg WebSSHMessage
	if err := json.Unmarshal(message, &msg); err != nil {
		logutil.Error("SSH recvHandle json error: %v", err)
		return
	}

	switch msg.Operate {
	case "connect":
		if err := ConnectToSSH(sessionID, msg, output); err != nil {
			output([]byte(fmt.Sprintf("\r\nSSH connect failed: %v\r\n", err)))
			Close(sessionID)
		}
	case "command":
		if err := TransToSSH(sessionID, msg.Command); err != nil {
			output([]byte(fmt.Sprintf("\r\ncommand send failed: %v\r\n", err)))
		}
	case "resize":
		if msg.Cols > 0 && msg.Rows > 0 {
			if err := ResizePTY(sessionID, msg.Cols, msg.Rows); err != nil {
				logutil.Error("SSH resize pty error: %v", err)
			}
		}
	}
}
