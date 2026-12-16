package nativeservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func setupNativeFileTestRouter(t *testing.T, rootDir string, syncCalled *[]string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerFileRoutes(r.Group("/api/native-services/files"), func(id string) (string, error) {
		if id != "svc-1" {
			return "", errors.New("服务不存在")
		}
		return rootDir, nil
	}, func(id, targetPath string) error {
		if syncCalled != nil {
			*syncCalled = append(*syncCalled, targetPath)
		}
		return nil
	})
	return r
}

func postJSON(t *testing.T, r *gin.Engine, path string, payload map[string]any) map[string]any {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal %s: %v (body=%s)", path, err, w.Body.String())
	}
	return resp
}

func uploadMultipart(t *testing.T, r *gin.Engine, id, prefix, fileName, content string) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("id", id)
	_ = mw.WriteField("prefix", prefix)
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(fw, content)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/native-services/files/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal upload: %v (body=%s)", err, w.Body.String())
	}
	return resp
}

func TestNativeServiceFilesCRUDAndSecurity(t *testing.T) {
	serviceDir := t.TempDir()
	dataDir := filepath.Join(serviceDir, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "conf"), 0755); err != nil {
		t.Fatal(err)
	}
	// Simulate sensitive sibling file outside DataDir (e.g. environment)
	if err := os.WriteFile(filepath.Join(serviceDir, "environment"), []byte("SECRET=1"), 0600); err != nil {
		t.Fatal(err)
	}

	var synced []string
	r := setupNativeFileTestRouter(t, dataDir, &synced)

	// 1. Upload new file
	up1 := uploadMultipart(t, r, "svc-1", "conf", "app.yaml", "port: 8080\n")
	if up1["code"] != float64(0) {
		t.Fatalf("upload 1 failed: %v", up1)
	}
	if up1["data"].(map[string]any)["overwritten"] != false {
		t.Fatalf("expected overwritten=false, got %v", up1["data"])
	}
	if len(synced) != 1 {
		t.Fatalf("expected syncOwner called once, got %d", len(synced))
	}

	// 2. Overwrite file
	up2 := uploadMultipart(t, r, "svc-1", "conf", "app.yaml", "port: 9090\n")
	if up2["code"] != float64(0) || up2["data"].(map[string]any)["overwritten"] != true {
		t.Fatalf("upload overwrite failed: %v", up2)
	}

	// 3. List
	listed := postJSON(t, r, "/api/native-services/files/list", map[string]any{"id": "svc-1", "prefix": "conf"})
	if listed["code"] != float64(0) {
		t.Fatalf("list failed: %v", listed)
	}
	items := listed["data"].(map[string]any)["obj"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["fileName"] != "app.yaml" {
		t.Fatalf("unexpected list items: %v", items)
	}

	// 4. Detail
	detail := postJSON(t, r, "/api/native-services/files/detail", map[string]any{"id": "svc-1", "prefix": "conf", "fileName": "app.yaml"})
	if detail["code"] != float64(0) || detail["data"].(map[string]any)["obj"] != "port: 9090\n" {
		t.Fatalf("detail failed: %v", detail)
	}

	// 5. Download
	req := httptest.NewRequest(http.MethodGet, "/api/native-services/files/download?id=svc-1&prefix=conf&fileName=app.yaml", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "port: 9090\n" {
		t.Fatalf("download failed: status=%d body=%q", w.Code, w.Body.String())
	}

	// 6. Security: block path traversal to ../environment
	badList := postJSON(t, r, "/api/native-services/files/list", map[string]any{"id": "svc-1", "prefix": ".."})
	if badList["code"] == float64(0) {
		t.Fatalf("expected traversal list to fail: %v", badList)
	}
	badDetail := postJSON(t, r, "/api/native-services/files/detail", map[string]any{"id": "svc-1", "prefix": "..", "fileName": "environment"})
	if badDetail["code"] == float64(0) {
		t.Fatalf("expected traversal detail to fail: %v", badDetail)
	}

	// 7. Delete
	del := postJSON(t, r, "/api/native-services/files/delete", map[string]any{"id": "svc-1", "prefix": "conf", "fileName": "app.yaml"})
	if del["code"] != float64(0) {
		t.Fatalf("delete failed: %v", del)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "conf", "app.yaml")); !os.IsNotExist(err) {
		t.Fatalf("file should be deleted, err=%v", err)
	}
}
