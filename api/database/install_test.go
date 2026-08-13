package database_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jarmaster-go/util/configutil"
	"jarmaster-go/util/routeutil"

	"github.com/gin-gonic/gin"
)

// newTestRouter points the configuration at a temporary directory and registers
// the real routes. No database is ever reached: these tests cover the
// validation that runs before the installer unpacks anything.
func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("run", "resources"), 0755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	config := "jarmaster:\n  contextpath: /\n" +
		"mysql:\n  open: true\n  host: 127.0.0.1\n  port: 3306\n  user: root\n" +
		"postgres:\n  open: true\n  host: 127.0.0.1\n  port: 5432\n  user: postgres\n"
	if err := os.WriteFile(filepath.Join("run", "resources", "application.yml"), []byte(config), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	configutil.Init()

	router := gin.New()
	routeutil.InitRouter(router)
	return router
}

func postJSON(t *testing.T, router *gin.Engine, path, body string) (int, string, map[string]any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var envelope struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode %s: %v (body %s)", path, err, recorder.Body.String())
	}
	return envelope.Code, envelope.Msg, envelope.Data
}

func postInstall(t *testing.T, router *gin.Engine, kind, body string) string {
	t.Helper()
	code, msg, _ := postJSON(t, router, "/api/"+kind+"/install", body)
	if code == 0 {
		t.Fatalf("install succeeded, want a rejection (msg %s)", msg)
	}
	return msg
}

func TestInstallRejectsChineseInstallPath(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, "mysql", `{"installPath":"/opt/我的数据库/mysql"}`)
	if !strings.Contains(msg, "不能包含中文") {
		t.Errorf("msg = %q, want it to mention 不能包含中文", msg)
	}

	// A rejected path must not reach the configuration, otherwise the next
	// install would silently reuse it.
	if path := configutil.GetMySQLConfig().InstallPath; path != "" {
		t.Errorf("installPath = %q, want it left untouched", path)
	}
	saved, err := os.ReadFile(filepath.Join("run", "resources", "application-custom.yml"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read custom config: %v", err)
	}
	if strings.Contains(string(saved), "我的数据库") {
		t.Errorf("application-custom.yml = %q, want the rejected path absent", saved)
	}
}

func TestInstallRejectsDataPathWithSpace(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, "postgres", `{"dataPath":"/var/lib/pg data"}`)
	if !strings.Contains(msg, "不能包含空格") {
		t.Errorf("msg = %q, want it to mention 不能包含空格", msg)
	}
	if path := configutil.GetPostgresConfig().DataPath; path != "" {
		t.Errorf("dataPath = %q, want it left untouched", path)
	}
}

func TestInstallRejectsInvalidPortAndListen(t *testing.T) {
	router := newTestRouter(t)

	if msg := postInstall(t, router, "mysql", `{"port":"70000"}`); !strings.Contains(msg, "1-65535") {
		t.Errorf("msg = %q, want it to mention the port range", msg)
	}
	// install.sh only accepts a narrow character set for the listen address, so
	// a typo should fail before the rootfs is unpacked.
	if msg := postInstall(t, router, "postgres", `{"listen":"127.0.0.1;rm"}`); !strings.Contains(msg, "监听地址") {
		t.Errorf("msg = %q, want it to mention 监听地址", msg)
	}
}

func TestInstallRejectsWeakCustomPassword(t *testing.T) {
	router := newTestRouter(t)

	msg := postInstall(t, router, "mysql", `{"password":"short"}`)
	if !strings.Contains(msg, "8 到 64") {
		t.Errorf("msg = %q, want it to mention the length requirement", msg)
	}
}

func TestStatusReportsInstallLocationsAndPlatform(t *testing.T) {
	router := newTestRouter(t)

	code, msg, data := postJSON(t, router, "/api/postgres/status", `{}`)
	if code != 0 {
		t.Fatalf("status failed: %s", msg)
	}
	if data["open"] != true {
		t.Errorf("open = %v, want true", data["open"])
	}
	// Nothing is installed in the temporary directory, and no credentials are
	// stored, so the page must fall back to the install panel.
	if data["installed"] != false || data["available"] != false {
		t.Errorf("installed = %v, available = %v, want both false", data["installed"], data["available"])
	}
	if data["defaultInstallPath"] != "/opt/chroot-pg" {
		t.Errorf("defaultInstallPath = %v, want /opt/chroot-pg", data["defaultInstallPath"])
	}
	if data["defaultDataPath"] != "/var/lib/chroot-pg/data" {
		t.Errorf("defaultDataPath = %v, want /var/lib/chroot-pg/data", data["defaultDataPath"])
	}
	if data["serviceName"] != "chroot-pg" {
		t.Errorf("serviceName = %v, want chroot-pg", data["serviceName"])
	}
	if data["user"] != "postgres" || data["port"] != "5432" {
		t.Errorf("user = %v, port = %v, want postgres/5432", data["user"], data["port"])
	}
}

func TestConnectionSaveValidatesAndPersists(t *testing.T) {
	router := newTestRouter(t)

	if code, msg, _ := postJSON(t, router, "/api/mysql/connection/save", `{"host":"","port":"3306"}`); code == 0 {
		t.Errorf("empty host accepted, want a rejection")
	} else if !strings.Contains(msg, "主机地址") {
		t.Errorf("msg = %q, want it to mention the host", msg)
	}

	// Saving must succeed even though the instance is unreachable: the form is
	// also how an operator points the console at a database elsewhere.
	code, msg, data := postJSON(t, router, "/api/mysql/connection/save",
		`{"host":"127.0.0.1","port":"3307","user":"root","password":"s3cret-pass"}`)
	if code != 0 {
		t.Fatalf("connection save failed: %s", msg)
	}
	if data["available"] != false {
		t.Errorf("available = %v, want false for an unreachable instance", data["available"])
	}
	saved := configutil.GetMySQLConfig()
	if saved.Host != "127.0.0.1" || saved.Port != "3307" || saved.Password != "s3cret-pass" {
		t.Errorf("saved = %+v, want the submitted connection", saved)
	}
}

func TestServiceRejectsUnknownAction(t *testing.T) {
	router := newTestRouter(t)

	code, msg, _ := postJSON(t, router, "/api/mysql/service", `{"action":"reload"}`)
	if code == 0 {
		t.Fatal("unknown action accepted, want a rejection")
	}
	if !strings.Contains(msg, "不支持的操作") && !strings.Contains(msg, "仅 Linux") {
		t.Errorf("msg = %q, want it to reject the action", msg)
	}
}
