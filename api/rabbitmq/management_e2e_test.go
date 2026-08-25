package rabbitmq_test

import (
	"encoding/json"
	"fmt"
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

// stubBroker answers management API calls with canned payloads keyed by the
// escaped request path, and records every path it was asked for.
type stubBroker struct {
	responses map[string]string
	requests  []string
}

func (s *stubBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.EscapedPath()
	s.requests = append(s.requests, r.Method+" "+path)
	body, ok := s.responses[path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func (s *stubBroker) sawRequest(prefix string) bool {
	for _, request := range s.requests {
		if strings.HasPrefix(request, prefix) {
			return true
		}
	}
	return false
}

// newTestRouter starts a stub broker, points the configuration at it and
// returns a router with the real application routes registered.
func newTestRouter(t *testing.T, responses map[string]string) (*gin.Engine, *stubBroker) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	responses["/api/overview"] = `{"rabbitmq_version":"3.13.0"}`
	broker := &stubBroker{responses: responses}
	server := httptest.NewServer(broker)
	t.Cleanup(server.Close)

	host, port, found := strings.Cut(strings.TrimPrefix(server.URL, "http://"), ":")
	if !found {
		t.Fatalf("unexpected test server URL %q", server.URL)
	}

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("run", "resources"), 0755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	config := fmt.Sprintf("jarmaster:\n  contextpath: /\nrabbitmq:\n  open: true\n  host: %s\n  port: 5672\n  managementPort: %s\n  user: admin\n  password: secret\n  vhost: /\n", host, port)
	if err := os.WriteFile(filepath.Join("run", "resources", "application.yml"), []byte(config), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	configutil.Init()

	router := gin.New()
	routeutil.InitRouter(router)
	return router, broker
}

// callAPI posts a JSON body to a route and returns the decoded data envelope.
func callAPI(t *testing.T, router *gin.Engine, path string, body string) map[string]any {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200", path, recorder.Code)
	}
	var envelope struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("%s decode error: %v (body %s)", path, err, recorder.Body.String())
	}
	if envelope.Code != 0 {
		t.Fatalf("%s code = %d, msg = %s", path, envelope.Code, envelope.Msg)
	}
	return envelope.Data
}

func TestQueueListReturnsManagementFields(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{
		"/api/queues/%2F": `[{"name":"orders","vhost":"/","state":"running","durable":true,"messages":3,"messages_ready":2,"messages_unacknowledged":1,"consumers":0,"node":"rabbit@host"}]`,
	})

	data := callAPI(t, router, "/api/rabbitmq/queues/list", `{"vhost":"/"}`)
	rows, ok := data["rows"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("rows = %v, want one queue", data["rows"])
	}
	// snake_case keys must survive the camelCase conversion at the response
	// boundary, because the frontend types mirror the management API.
	queue := rows[0].(map[string]any)
	for _, key := range []string{"name", "state", "messages_ready", "messages_unacknowledged"} {
		if _, ok := queue[key]; !ok {
			t.Errorf("queue missing key %q, got %v", key, queue)
		}
	}
}

func TestOverviewCombinesNodes(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{
		"/api/nodes": `[{"name":"rabbit@host","running":true,"mem_used":1024}]`,
	})

	data := callAPI(t, router, "/api/rabbitmq/overview", `{}`)
	if _, ok := data["overview"].(map[string]any); !ok {
		t.Errorf("overview = %v, want an object", data["overview"])
	}
	nodes, ok := data["nodes"].([]any)
	if !ok || len(nodes) != 1 {
		t.Fatalf("nodes = %v, want one node", data["nodes"])
	}
}

func TestVHostCreateAndDelete(t *testing.T) {
	router, broker := newTestRouter(t, map[string]string{
		"/api/vhosts/%2Fdev": `{}`,
	})

	callAPI(t, router, "/api/rabbitmq/vhosts/save", `{"name":"/dev","description":"Development"}`)
	if !broker.sawRequest("PUT /api/vhosts/%2Fdev") {
		t.Errorf("requests = %v, want a virtual-host create request", broker.requests)
	}

	callAPI(t, router, "/api/rabbitmq/vhosts/delete", `{"name":"/dev"}`)
	if !broker.sawRequest("DELETE /api/vhosts/%2Fdev") {
		t.Errorf("requests = %v, want a virtual-host delete request", broker.requests)
	}
}

func TestPublishReportsRouting(t *testing.T) {
	router, broker := newTestRouter(t, map[string]string{
		"/api/exchanges/%2F//publish": `{"routed":true}`,
	})

	data := callAPI(t, router, "/api/rabbitmq/exchanges/publish",
		`{"vhost":"/","exchange":"","routingKey":"orders","payload":"hello"}`)
	if data["routed"] != true {
		t.Errorf("routed = %v, want true", data["routed"])
	}
	if !broker.sawRequest("POST /api/exchanges/%2F//publish") {
		t.Errorf("requests = %v, want a publish to the default exchange", broker.requests)
	}
}

func TestBindingDeleteUsesPropertiesKey(t *testing.T) {
	router, broker := newTestRouter(t, map[string]string{
		"/api/bindings/%2F/e/events/q/orders/orders-key": `{}`,
	})

	callAPI(t, router, "/api/rabbitmq/bindings/delete",
		`{"vhost":"/","source":"events","destination":"orders","destinationType":"queue","propertiesKey":"orders-key"}`)
	if !broker.sawRequest("DELETE /api/bindings/%2F/e/events/q/orders/orders-key") {
		t.Errorf("requests = %v, want the binding delete request", broker.requests)
	}
}

func TestMissingNameIsRejected(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/rabbitmq/queues/delete", strings.NewReader(`{"vhost":"/"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if !strings.Contains(recorder.Body.String(), "参数 name 不能为空") {
		t.Errorf("body = %s, want a missing-name error", recorder.Body.String())
	}
}

func TestManagementUnreachableIsReported(t *testing.T) {
	router, _ := newTestRouter(t, map[string]string{})
	// Point the config at a port nothing is listening on.
	if err := configutil.UpdateRabbitMQConnection("127.0.0.1", "5672", "1", "admin", "secret", "/"); err != nil {
		t.Fatalf("update connection: %v", err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/rabbitmq/queues/list", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if !strings.Contains(recorder.Body.String(), "未连接到 RabbitMQ 管理接口") {
		t.Errorf("body = %s, want the management-unreachable message", recorder.Body.String())
	}
}
