package rabbitmq_test

import (
	"encoding/json"
	"jarmaster-go/util/configutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// callAPIExpectingError posts a JSON body and returns the error message of a
// failed envelope.
func callAPIExpectingError(t *testing.T, router *gin.Engine, path, body string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var envelope struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("%s decode error: %v (body %s)", path, err, recorder.Body.String())
	}
	if envelope.Code == 0 {
		t.Fatalf("%s succeeded, want a rejection (body %s)", path, recorder.Body.String())
	}
	return envelope.Msg
}

func TestInstallRejectsChineseInstallPath(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{})

	msg := callAPIExpectingError(t, router, "/api/rabbitmq/install", `{"installPath":"/opt/我的组件/rabbitmq"}`)
	if !strings.Contains(msg, "不能包含中文") {
		t.Errorf("msg = %q, want it to mention 不能包含中文", msg)
	}

	// The install options must not reach the configuration when validation
	// fails, otherwise a later install would silently use the rejected path.
	if path := configutil.GetRabbitMQConfig().InstallPath; path != "" {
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

func TestInstallStreamRejectsChineseInstallPath(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/rabbitmq/install/stream",
		strings.NewReader(`{"installPath":"/opt/我的组件/rabbitmq"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if !strings.Contains(body, "event: complete") {
		t.Fatalf("body = %q, want a complete event", body)
	}
	if !strings.Contains(body, `不能包含中文`) {
		t.Errorf("body = %q, want it to mention 不能包含中文", body)
	}
	if path := configutil.GetRabbitMQConfig().InstallPath; path != "" {
		t.Errorf("installPath = %q, want it left untouched", path)
	}
}
