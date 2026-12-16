package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientReloginOn401(t *testing.T) {
	var loginCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			loginCount.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "success",
				"data": map[string]any{"sessionId": "fresh-token", "username": "admin"},
			})
		case "/api/project/list":
			if r.Header.Get("Authorization") != "Bearer fresh-token" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"code": -1, "msg": "未登录"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "msg": "success",
				"data": map[string]any{"obj": []any{}},
			})
		}
	}))
	defer srv.Close()

	cl := &Client{
		BaseURL:  srv.URL,
		Token:    "expired-token",
		Username: "admin",
		Password: "secret",
		HTTP:     srv.Client(),
	}
	data, err := cl.PostJSON(context.Background(), "/api/project/list", nil)
	if err != nil {
		t.Fatalf("PostJSON failed: %v", err)
	}
	if loginCount.Load() != 1 {
		t.Fatalf("expected 1 relogin, got %d", loginCount.Load())
	}
	if _, ok := data["obj"]; !ok {
		t.Fatalf("unexpected data: %v", data)
	}
}

func TestClientUploadChunkedAndSSEAndDownload(t *testing.T) {
	var chunksSeen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/depoly/upload":
			_ = r.ParseMultipartForm(10 << 20)
			chunksSeen = append(chunksSeen, r.FormValue("chunkIndex")+"/"+r.FormValue("chunkCount"))
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "success", "data": map[string]any{}})
		case "/api/nginx/install/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: progress\ndata: {\"message\":\"step 1\"}\n\n")
			fmt.Fprint(w, "event: complete\ndata: {\"success\":true,\"output\":\"done\"}\n\n")
		case "/api/pfmanage/download":
			w.Header().Set("Content-Disposition", `attachment; filename="test.txt"`)
			_, _ = w.Write([]byte("hello world"))
		}
	}))
	defer srv.Close()

	cl := &Client{BaseURL: srv.URL, Token: "tok", HTTP: srv.Client()}

	// Chunked upload (10 bytes with 4-byte chunk size -> 3 chunks)
	tmpFile := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(tmpFile, []byte("0123456789"), 0644); err != nil {
		t.Fatal(err)
	}
	upRes, err := cl.UploadChunked(context.Background(), "/api/depoly/upload", "p1", tmpFile, 4, nil)
	if err != nil {
		t.Fatalf("UploadChunked failed: %v", err)
	}
	if upRes["chunkCount"] != 3 || strings.Join(chunksSeen, ",") != "0/3,1/3,2/3" {
		t.Fatalf("unexpected chunks: res=%v seen=%v", upRes, chunksSeen)
	}

	// SSE
	var events []string
	sseRes, err := cl.PostSSE(context.Background(), "/api/nginx/install/stream", nil, func(ev SSEEvent) {
		events = append(events, ev.Event)
	})
	if err != nil {
		t.Fatalf("PostSSE failed: %v", err)
	}
	if sseRes["success"] != true || strings.Join(events, ",") != "progress,complete" {
		t.Fatalf("unexpected SSE result: res=%v events=%v", sseRes, events)
	}

	// Download
	outFile := filepath.Join(t.TempDir(), "downloaded.txt")
	dlRes, err := cl.Download(context.Background(), http.MethodGet, "/api/pfmanage/download", map[string]string{"projectID": "p1"}, nil, outFile)
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	content, err := os.ReadFile(outFile)
	if err != nil || string(content) != "hello world" || dlRes["sizeBytes"] != int64(11) {
		t.Fatalf("unexpected download: content=%q res=%v err=%v", string(content), dlRes, err)
	}
}
