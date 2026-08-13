package redis_test

import (
	"encoding/json"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/routeutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// newTestRouter points the configuration at a temporary directory and returns a
// router with the real application routes registered. Redis itself is never
// reached: these tests only exercise the validation in front of the installer.
func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("run", "resources"), 0755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	config := "jarmaster:\n  contextpath: /\nredis:\n  open: true\n  host: 127.0.0.1\n  port: 6379\n"
	if err := os.WriteFile(filepath.Join("run", "resources", "application.yml"), []byte(config), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	configutil.Init()

	router := gin.New()
	routeutil.InitRouter(router)
	return router
}

func postInstall(t *testing.T, router *gin.Engine, body string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/redis/install", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var envelope struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode error: %v (body %s)", err, recorder.Body.String())
	}
	if envelope.Code == 0 {
		t.Fatalf("install succeeded, want a rejection (body %s)", recorder.Body.String())
	}
	return envelope.Msg
}

func TestInstallRejectsChineseInstallPath(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, `{"installPath":"/opt/我的组件/redis"}`)
	if !strings.Contains(msg, "不能包含中文") {
		t.Errorf("msg = %q, want it to mention 不能包含中文", msg)
	}

	// The install options must not reach the configuration when validation
	// fails, otherwise a later install would silently use the rejected path.
	if path := configutil.GetRedisConfig().InstallPath; path != "" {
		t.Errorf("installPath = %q, want it left untouched", path)
	}
	saved, err := os.ReadFile(filepath.Join("run", "resources", "application-custom.yml"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read custom config: %v", err)
	}
	if strings.Contains(string(saved), "我的组件") {
		t.Errorf("application-custom.yml = %q, want the rejected path absent", saved)
	}
}

func TestInstallRejectsPathWithSpace(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, `{"installPath":"/opt/my components/redis"}`)
	if !strings.Contains(msg, "不能包含空格") {
		t.Errorf("msg = %q, want it to mention 不能包含空格", msg)
	}
}

// A named ACL user is meaningless without a password, so the pair is rejected
// before anything is persisted.
func TestInstallRejectsUserWithoutPassword(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, `{"user":"jarmaster"}`)
	if !strings.Contains(msg, "必须同时设置密码") {
		t.Errorf("msg = %q, want it to mention 必须同时设置密码", msg)
	}
	if user := configutil.GetRedisConfig().User; user != "" {
		t.Errorf("user = %q, want it left untouched", user)
	}
}
