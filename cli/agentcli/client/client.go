package client

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"jarmaster-go/cli/agentcli/framework"
)

const DefaultChunkSize = 5 << 20 // 5 MiB

// Client handles authenticated HTTP, multipart, chunked upload, download, SSE, and WebSocket calls.
type Client struct {
	BaseURL     string
	Token       string
	Username    string
	Password    string
	ProfileName string
	DeviceName  string
	HTTP        *http.Client
	Store       *ProfileStore
	SaveSession bool
}

// FromContext constructs a Client from GlobalOptions, ProfileStore, and optional --device switching.
func FromContext(c *framework.Context, requireAuth bool) (*Client, error) {
	store, _ := LoadProfileStore()
	profileName := c.Global.Profile
	if profileName == "" {
		profileName = store.ActiveProfile
	}
	var prof *Profile
	if profileName != "" {
		prof = store.Profiles[profileName]
	}

	rawURL := c.Global.URL
	if rawURL == "" && prof != nil {
		rawURL = prof.URL
	}
	if rawURL == "" {
		rawURL = DiscoverLocalServerURL()
	}
	if rawURL == "" {
		rawURL = "http://127.0.0.1:8080"
	}
	baseURL, err := NormalizeBaseURL(rawURL)
	if err != nil {
		return nil, framework.UsageError(err.Error(), "通过 --url、JARMASTER_URL 或 `jarmaster auth login` 指定服务地址")
	}

	token := c.Global.Token
	if token == "" && prof != nil {
		token = prof.SessionID
	}
	username := c.Global.Username
	if username == "" && prof != nil {
		username = prof.Username
	}
	password := c.Global.Password
	if password == "" && prof != nil {
		password = prof.Password
	}

	timeout := c.Global.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if c.Global.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
	}

	cl := &Client{
		BaseURL:     baseURL,
		Token:       token,
		Username:    username,
		Password:    password,
		ProfileName: profileName,
		DeviceName:  "localhost",
		HTTP:        &http.Client{Timeout: timeout, Transport: transport},
		Store:       store,
		SaveSession: prof != nil,
	}

	// Auto-login if we have credentials but no token yet.
	if requireAuth && cl.Token == "" && cl.Username != "" && cl.Password != "" {
		if _, err := cl.Login(c.Ctx, cl.Username, cl.Password); err != nil {
			return nil, err
		}
	}

	// Switch to remote device if --device is set and not localhost.
	if dev := strings.TrimSpace(c.Global.Device); dev != "" && dev != "localhost" {
		if err := cl.switchToDevice(c.Ctx, dev); err != nil {
			return nil, err
		}
	}

	c.Target = &framework.TargetInfo{
		Profile: cl.ProfileName,
		URL:     cl.BaseURL,
		Device:  cl.DeviceName,
	}
	return cl, nil
}

// apiEnvelope matches resultutil.Result.
type apiEnvelope struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Data map[string]any `json:"data"`
}

func (c *Client) endpointURL(path string, query map[string]string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	full := c.BaseURL + path
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			if v != "" {
				q.Set(k, v)
			}
		}
		if encoded := q.Encode(); encoded != "" {
			full += "?" + encoded
		}
	}
	return full
}

func (c *Client) applyAuth(req *http.Request) {
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

// Login authenticates against /api/auth/login and stores the session token in memory (and profile if applicable).
func (c *Client) Login(ctx context.Context, username, password string) (map[string]any, error) {
	payload, _ := json.Marshal(map[string]string{
		"username": username,
		"password": password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL("/api/auth/login", nil), bytes.NewReader(payload))
	if err != nil {
		return nil, framework.NetworkError(err.Error(), "")
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, framework.NetworkError(fmt.Sprintf("连接 %s 失败: %v", c.BaseURL, err), "请检查 JarMaster 服务是否已启动以及 --url 是否正确")
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var env apiEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, framework.AuthError("用户名或密码错误", "")
		}
		return nil, framework.APIError(resp.StatusCode, -1, fmt.Sprintf("登录响应解析失败 (HTTP %d)", resp.StatusCode), "")
	}
	if resp.StatusCode == http.StatusUnauthorized || env.Code != 0 {
		msg := env.Msg
		if msg == "" {
			msg = "登录失败"
		}
		return nil, framework.AuthError(msg, "请检查用户名和密码")
	}
	if sid, ok := env.Data["sessionId"].(string); ok && sid != "" {
		c.Token = sid
		c.Username = username
		c.persistToken(sid)
	}
	return env.Data, nil
}

func (c *Client) persistToken(sessionID string) {
	if !c.SaveSession || c.Store == nil || c.ProfileName == "" {
		return
	}
	if prof, ok := c.Store.Profiles[c.ProfileName]; ok && prof != nil {
		prof.SessionID = sessionID
		_ = SaveProfileStore(c.Store)
	}
}

func (c *Client) tryRelogin(ctx context.Context) bool {
	if c.Username == "" || c.Password == "" {
		return false
	}
	_, err := c.Login(ctx, c.Username, c.Password)
	return err == nil
}

// switchToDevice resolves a managed remote device via the primary server and switches the client target.
func (c *Client) switchToDevice(ctx context.Context, selector string) error {
	data, err := c.PostJSON(ctx, "/api/device/list", map[string]any{})
	if err != nil {
		return err
	}
	rawList, _ := data["obj"].([]any)
	var matched map[string]any
	for _, item := range rawList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["deviceID"].(string)
		name, _ := m["deviceName"].(string)
		if strings.EqualFold(id, selector) || strings.EqualFold(name, selector) {
			matched = m
			break
		}
	}
	if matched == nil {
		return framework.UsageError(fmt.Sprintf("未找到设备: %s", selector), "运行 `jarmaster device list` 查看可用设备")
	}
	addr, _ := matched["deviceVisitAddress"].(string)
	devID, _ := matched["deviceID"].(string)
	devName, _ := matched["deviceName"].(string)
	devUser, _ := matched["deviceUserName"].(string)
	devPass, _ := matched["devicePassword"].(string)
	normAddr, err := NormalizeBaseURL(addr)
	if err != nil {
		return framework.UsageError(fmt.Sprintf("设备 %s 访问地址无效: %v", devName, err), "")
	}

	c.BaseURL = normAddr
	c.DeviceName = devName
	if c.DeviceName == "" {
		c.DeviceName = devID
	}
	c.Username = devUser
	c.Password = devPass
	c.SaveSession = false
	c.Token = ""

	if c.Store != nil && c.ProfileName != "" {
		if prof := c.Store.Profiles[c.ProfileName]; prof != nil && prof.DeviceTokens != nil {
			if cached := prof.DeviceTokens[devID]; cached != "" {
				c.Token = cached
			}
		}
	}
	if c.Token == "" && devUser != "" && devPass != "" {
		if _, err := c.Login(ctx, devUser, devPass); err != nil {
			return err
		}
		if c.Store != nil && c.ProfileName != "" {
			if prof := c.Store.Profiles[c.ProfileName]; prof != nil {
				if prof.DeviceTokens == nil {
					prof.DeviceTokens = map[string]string{}
				}
				prof.DeviceTokens[devID] = c.Token
				_ = SaveProfileStore(c.Store)
			}
		}
	}
	return nil
}

// PostJSON sends a JSON POST request and unwraps resultutil.Result.
func (c *Client) PostJSON(ctx context.Context, path string, body any) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, framework.UsageError(fmt.Sprintf("序列化请求体失败: %v", err), "")
	}

	doOnce := func() (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(path, nil), bytes.NewReader(payload))
		if err != nil {
			return nil, nil, framework.NetworkError(err.Error(), "")
		}
		req.Header.Set("Content-Type", "application/json;charset=utf-8")
		c.applyAuth(req)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, nil, framework.NetworkError(fmt.Sprintf("请求 %s 失败: %v", path, err), "请检查网络连接或增大 --timeout")
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw, nil
	}

	resp, raw, err := doOnce()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
		resp, raw, err = doOnce()
		if err != nil {
			return nil, err
		}
	}
	return parseAPIResponse(resp.StatusCode, raw)
}

// GetJSON sends a GET request and unwraps resultutil.Result.
func (c *Client) GetJSON(ctx context.Context, path string, query map[string]string) (map[string]any, error) {
	doOnce := func() (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpointURL(path, query), nil)
		if err != nil {
			return nil, nil, framework.NetworkError(err.Error(), "")
		}
		c.applyAuth(req)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, nil, framework.NetworkError(fmt.Sprintf("请求 %s 失败: %v", path, err), "")
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw, nil
	}
	resp, raw, err := doOnce()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
		resp, raw, err = doOnce()
		if err != nil {
			return nil, err
		}
	}
	return parseAPIResponse(resp.StatusCode, raw)
}

func parseAPIResponse(status int, raw []byte) (map[string]any, error) {
	if status == http.StatusUnauthorized {
		return nil, framework.AuthError("未登录或会话已过期", "请先运行 `jarmaster auth login` 或配置 JARMASTER_USERNAME / JARMASTER_PASSWORD")
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if status >= 200 && status < 300 {
			return map[string]any{"raw": string(raw)}, nil
		}
		return nil, framework.APIError(status, -1, fmt.Sprintf("HTTP %d: %s", status, strings.TrimSpace(string(raw))), "")
	}
	if status < 200 || status >= 300 {
		msg := env.Msg
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", status)
		}
		return nil, framework.APIError(status, env.Code, msg, "")
	}
	if env.Code != 0 {
		msg := env.Msg
		if msg == "" {
			msg = "API 请求失败"
		}
		errObj := framework.APIError(status, env.Code, msg, "")
		if len(env.Data) > 0 {
			errObj.Details = env.Data
		}
		return nil, errObj
	}
	if env.Data == nil {
		return map[string]any{}, nil
	}
	return env.Data, nil
}

// UploadMultipart streams a single local file with extra form fields to a multipart POST endpoint.
func (c *Client) UploadMultipart(ctx context.Context, path, fileField, localPath string, fields map[string]string) (map[string]any, error) {
	if fileField == "" {
		fileField = "file"
	}
	doOnce := func() (*http.Response, []byte, error) {
		f, err := os.Open(localPath)
		if err != nil {
			return nil, nil, framework.UsageError(fmt.Sprintf("无法打开本地文件 %s: %v", localPath, err), "")
		}
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			defer f.Close()
			for k, v := range fields {
				if err := mw.WriteField(k, v); err != nil {
					_ = pw.CloseWithError(err)
					return
				}
			}
			part, err := mw.CreateFormFile(fileField, filepath.Base(localPath))
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			if _, err := io.Copy(part, f); err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			_ = pw.CloseWithError(mw.Close())
		}()

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(path, nil), pr)
		if err != nil {
			return nil, nil, framework.NetworkError(err.Error(), "")
		}
		req.Header.Set("Content-Type", mw.FormDataContentType())
		c.applyAuth(req)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, nil, framework.NetworkError(fmt.Sprintf("上传到 %s 失败: %v", path, err), "")
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw, nil
	}

	resp, raw, err := doOnce()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
		resp, raw, err = doOnce()
		if err != nil {
			return nil, err
		}
	}
	return parseAPIResponse(resp.StatusCode, raw)
}

// UploadChunked splits a local file into chunks and uploads them to /api/depoly/upload.
func (c *Client) UploadChunked(ctx context.Context, path, projectID, localPath string, chunkSize int64, onProgress func(index, total int)) (map[string]any, error) {
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return nil, framework.UsageError(fmt.Sprintf("无法读取文件 %s: %v", localPath, err), "")
	}
	if info.IsDir() {
		return nil, framework.UsageError("上传目标不能是目录: "+localPath, "")
	}
	f, err := os.Open(localPath)
	if err != nil {
		return nil, framework.UsageError(fmt.Sprintf("无法打开文件 %s: %v", localPath, err), "")
	}
	defer f.Close()

	totalSize := info.Size()
	chunkCount := int((totalSize + chunkSize - 1) / chunkSize)
	if chunkCount == 0 {
		chunkCount = 1
	}

	buf := make([]byte, chunkSize)
	var lastData map[string]any
	for i := 0; i < chunkCount; i++ {
		n, readErr := io.ReadFull(f, buf)
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return nil, framework.UsageError(fmt.Sprintf("读取文件分片失败: %v", readErr), "")
		}
		chunkBytes := buf[:n]

		sendChunk := func() (*http.Response, []byte, error) {
			var body bytes.Buffer
			mw := multipart.NewWriter(&body)
			_ = mw.WriteField("projectID", projectID)
			_ = mw.WriteField("chunkCount", strconv.Itoa(chunkCount))
			_ = mw.WriteField("chunkIndex", strconv.Itoa(i))
			part, err := mw.CreateFormFile("file", filepath.Base(localPath))
			if err != nil {
				return nil, nil, err
			}
			_, _ = part.Write(chunkBytes)
			_ = mw.Close()

			req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(path, nil), &body)
			if err != nil {
				return nil, nil, framework.NetworkError(err.Error(), "")
			}
			req.Header.Set("Content-Type", mw.FormDataContentType())
			c.applyAuth(req)
			resp, err := c.HTTP.Do(req)
			if err != nil {
				return nil, nil, framework.NetworkError(fmt.Sprintf("上传分片 %d/%d 失败: %v", i+1, chunkCount, err), "")
			}
			defer resp.Body.Close()
			raw, _ := io.ReadAll(resp.Body)
			return resp, raw, nil
		}

		resp, raw, err := sendChunk()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
			resp, raw, err = sendChunk()
			if err != nil {
				return nil, err
			}
		}
		data, err := parseAPIResponse(resp.StatusCode, raw)
		if err != nil {
			return nil, err
		}
		lastData = data
		if onProgress != nil {
			onProgress(i+1, chunkCount)
		}
	}
	if lastData == nil {
		lastData = map[string]any{}
	}
	lastData["fileName"] = filepath.Base(localPath)
	lastData["sizeBytes"] = totalSize
	lastData["chunkCount"] = chunkCount
	return lastData, nil
}

// Download streams a GET or POST response to outPath (or stdout if outPath == "-").
func (c *Client) Download(ctx context.Context, method, path string, query map[string]string, body any, outPath string) (map[string]any, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, framework.UsageError(err.Error(), "")
		}
	}

	doOnce := func() (*http.Response, error) {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.endpointURL(path, query), reader)
		if err != nil {
			return nil, framework.NetworkError(err.Error(), "")
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json;charset=utf-8")
		}
		c.applyAuth(req)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, framework.NetworkError(fmt.Sprintf("下载 %s 失败: %v", path, err), "")
		}
		return resp, nil
	}

	resp, err := doOnce()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
		resp.Body.Close()
		resp, err = doOnce()
		if err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, framework.AuthError("未登录或会话已过期", "请先运行 `jarmaster auth login`")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, framework.APIError(resp.StatusCode, -1, strings.TrimSpace(string(raw)), "")
	}

	// Detect JSON error response returned with HTTP 200.
	ct := resp.Header.Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		raw, _ := io.ReadAll(resp.Body)
		var env apiEnvelope
		if json.Unmarshal(raw, &env) == nil && env.Code != 0 {
			return nil, framework.APIError(resp.StatusCode, env.Code, env.Msg, "")
		}
		// Valid JSON payload saved as file.
		return saveDownloadedBytes(bytes.NewReader(raw), outPath, resp.Header.Get("Content-Disposition"))
	}

	return saveDownloadedBytes(resp.Body, outPath, resp.Header.Get("Content-Disposition"))
}

func saveDownloadedBytes(r io.Reader, outPath, contentDisposition string) (map[string]any, error) {
	if outPath == "" {
		if _, params, err := mime.ParseMediaType(contentDisposition); err == nil && params["filename"] != "" {
			outPath = filepath.Base(params["filename"])
		} else {
			outPath = "download.bin"
		}
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, framework.UsageError(fmt.Sprintf("创建输出目录失败: %v", err), "")
		}
	}
	f, err := os.Create(outPath)
	if err != nil {
		return nil, framework.UsageError(fmt.Sprintf("创建输出文件 %s 失败: %v", outPath, err), "")
	}
	defer f.Close()
	n, err := io.Copy(f, r)
	if err != nil {
		return nil, framework.NetworkError(fmt.Sprintf("写入文件失败: %v", err), "")
	}
	abs, _ := filepath.Abs(outPath)
	return map[string]any{
		"savedTo":   abs,
		"sizeBytes": n,
	}, nil
}

// SSEEvent represents a single parsed Server-Sent Event.
type SSEEvent struct {
	Event string
	Data  map[string]any
	Raw   string
}

// PostSSE posts JSON to an SSE endpoint and invokes onEvent for each event until stream completion.
func (c *Client) PostSSE(ctx context.Context, path string, body any, onEvent func(SSEEvent)) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, framework.UsageError(err.Error(), "")
	}
	// Streaming installs may take several minutes; lift client timeout if caller didn't set a very long one.
	sseClient := *c.HTTP
	sseClient.Timeout = 0

	doOnce := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(path, nil), bytes.NewReader(payload))
		if err != nil {
			return nil, framework.NetworkError(err.Error(), "")
		}
		req.Header.Set("Content-Type", "application/json;charset=utf-8")
		req.Header.Set("Accept", "text/event-stream")
		c.applyAuth(req)
		resp, err := sseClient.Do(req)
		if err != nil {
			return nil, framework.NetworkError(fmt.Sprintf("SSE 请求 %s 失败: %v", path, err), "")
		}
		return resp, nil
	}

	resp, err := doOnce()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && c.tryRelogin(ctx) {
		resp.Body.Close()
		resp, err = doOnce()
		if err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, framework.AuthError("未登录或会话已过期", "")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, framework.APIError(resp.StatusCode, -1, strings.TrimSpace(string(raw)), "")
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var curEvent string
	var dataLines []string
	var completeData map[string]any
	var progressLog []string

	flush := func() {
		if curEvent == "" && len(dataLines) == 0 {
			return
		}
		raw := strings.Join(dataLines, "\n")
		var parsed map[string]any
		_ = json.Unmarshal([]byte(raw), &parsed)
		ev := SSEEvent{Event: curEvent, Data: parsed, Raw: raw}
		if onEvent != nil {
			onEvent(ev)
		}
		if msg, ok := parsed["message"].(string); ok && msg != "" {
			progressLog = append(progressLog, msg)
		}
		if curEvent == "complete" {
			completeData = parsed
		}
		curEvent = ""
		dataLines = nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "event:") {
			curEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	flush()
	if err := scanner.Err(); err != nil {
		return nil, framework.NetworkError(fmt.Sprintf("读取 SSE 流中断: %v", err), "")
	}

	if completeData != nil {
		if errMsg, ok := completeData["error"].(string); ok && errMsg != "" {
			apiErr := framework.APIError(200, -1, errMsg, "")
			apiErr.Details = completeData
			return nil, apiErr
		}
		if len(progressLog) > 0 {
			completeData["progress"] = progressLog
		}
		return completeData, nil
	}
	return map[string]any{"progress": progressLog}, nil
}

// ExecWebSocketSSH connects to /websocket/ssh, executes a non-interactive command, and collects output.
func (c *Client) ExecWebSocketSSH(ctx context.Context, host string, port int, username, password, cmd string, idleWait time.Duration) (map[string]any, error) {
	if idleWait <= 0 {
		idleWait = 1500 * time.Millisecond
	}
	u, err := url.Parse(c.endpointURL("/websocket/ssh", map[string]string{
		"sessionId": fmt.Sprintf("cli-%d", time.Now().UnixNano()),
	}))
	if err != nil {
		return nil, framework.UsageError(err.Error(), "")
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}

	dialer := *websocket.DefaultDialer
	if tr, ok := c.HTTP.Transport.(*http.Transport); ok && tr.TLSClientConfig != nil {
		dialer.TLSClientConfig = tr.TLSClientConfig
	}
	headers := http.Header{}
	if c.Token != "" {
		headers.Set("Authorization", "Bearer "+c.Token)
	}
	conn, resp, err := dialer.DialContext(ctx, u.String(), headers)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, framework.AuthError("WebSSH 鉴权失败", "请先运行 `jarmaster auth login`")
		}
		return nil, framework.NetworkError(fmt.Sprintf("连接 WebSSH 失败: %v", err), "")
	}
	defer conn.Close()

	connectMsg, _ := json.Marshal(map[string]any{
		"operate":  "connect",
		"host":     host,
		"port":     strconv.Itoa(port),
		"username": username,
		"password": password,
	})
	if err := conn.WriteMessage(websocket.TextMessage, connectMsg); err != nil {
		return nil, framework.NetworkError(fmt.Sprintf("发送 SSH 连接消息失败: %v", err), "")
	}

	// Allow brief handshake time before sending command.
	time.Sleep(400 * time.Millisecond)

	if cmd != "" {
		cmdMsg, _ := json.Marshal(map[string]any{
			"operate": "command",
			"command": cmd + "\n",
		})
		if err := conn.WriteMessage(websocket.TextMessage, cmdMsg); err != nil {
			return nil, framework.NetworkError(fmt.Sprintf("发送 SSH 命令失败: %v", err), "")
		}
	}

	var out strings.Builder
	readCh := make(chan []byte, 32)
	errCh := make(chan error, 1)
	go func() {
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			readCh <- msg
		}
	}()

	idleTimer := time.NewTimer(idleWait)
	defer idleTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return map[string]any{"output": out.String(), "timedOut": true}, nil
		case msg := <-readCh:
			out.Write(msg)
			if !idleTimer.Stop() {
				select {
				case <-idleTimer.C:
				default:
				}
			}
			idleTimer.Reset(idleWait)
		case <-idleTimer.C:
			return map[string]any{"output": out.String()}, nil
		case <-errCh:
			return map[string]any{"output": out.String()}, nil
		}
	}
}
