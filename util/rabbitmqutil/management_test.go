package rabbitmqutil

import (
	"encoding/json"
	"fmt"
	"jarmaster-go/util/configutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// capture records the last request seen by the stub management API.
type capture struct {
	method string
	path   string
	user   string
	pass   string
	body   map[string]any
}

// newStubBroker starts an HTTP server that mimics the management API and
// points the global RabbitMQ configuration at it.
func newStubBroker(t *testing.T, status int, response string) *capture {
	t.Helper()
	seen := &capture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.method = r.Method
		seen.path = r.URL.EscapedPath()
		seen.user, seen.pass, _ = r.BasicAuth()
		_ = json.NewDecoder(r.Body).Decode(&seen.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	host, port, found := strings.Cut(strings.TrimPrefix(server.URL, "http://"), ":")
	if !found {
		t.Fatalf("unexpected test server URL %q", server.URL)
	}

	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("run", "resources"), 0755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	config := fmt.Sprintf("rabbitmq:\n  open: true\n  host: %s\n  port: 5672\n  managementPort: %s\n  user: admin\n  password: secret\n  vhost: /\n", host, port)
	if err := os.WriteFile(filepath.Join("run", "resources", "application.yml"), []byte(config), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	configutil.Init()
	return seen
}

func TestCheckManagementUsesBasicAuth(t *testing.T) {
	seen := newStubBroker(t, http.StatusOK, `{"rabbitmq_version":"3.13.0"}`)

	if !CheckManagement() {
		t.Fatal("CheckManagement() = false, want true")
	}
	if seen.path != "/api/overview" {
		t.Errorf("path = %q, want /api/overview", seen.path)
	}
	if seen.user != "admin" || seen.pass != "secret" {
		t.Errorf("basic auth = %q/%q, want admin/secret", seen.user, seen.pass)
	}
}

func TestDefaultVHostIsEscaped(t *testing.T) {
	seen := newStubBroker(t, http.StatusOK, `[]`)

	if _, err := Queues(""); err != nil {
		t.Fatalf("Queues() error = %v", err)
	}
	if seen.path != "/api/queues/%2F" {
		t.Errorf("path = %q, want /api/queues/%%2F", seen.path)
	}
}

func TestCreateQueueSendsDeclaration(t *testing.T) {
	seen := newStubBroker(t, http.StatusCreated, ``)

	if err := CreateQueue("/", "orders", true, false, nil); err != nil {
		t.Fatalf("CreateQueue() error = %v", err)
	}
	if seen.method != http.MethodPut || seen.path != "/api/queues/%2F/orders" {
		t.Errorf("request = %s %s, want PUT /api/queues/%%2F/orders", seen.method, seen.path)
	}
	if seen.body["durable"] != true || seen.body["auto_delete"] != false {
		t.Errorf("body = %v, want durable=true auto_delete=false", seen.body)
	}
}

func TestCreateVHostSendsDeclaration(t *testing.T) {
	seen := newStubBroker(t, http.StatusCreated, ``)

	if err := CreateVHost("/dev", "Development"); err != nil {
		t.Fatalf("CreateVHost() error = %v", err)
	}
	if seen.method != http.MethodPut || seen.path != "/api/vhosts/%2Fdev" {
		t.Errorf("request = %s %s, want PUT /api/vhosts/%%2Fdev", seen.method, seen.path)
	}
	if seen.body["description"] != "Development" || seen.body["tags"] != "" {
		t.Errorf("body = %v, want description=Development and empty tags", seen.body)
	}
}

func TestDeleteVHostSendsDeclaration(t *testing.T) {
	seen := newStubBroker(t, http.StatusNoContent, ``)

	if err := DeleteVHost("/dev"); err != nil {
		t.Fatalf("DeleteVHost() error = %v", err)
	}
	if seen.method != http.MethodDelete || seen.path != "/api/vhosts/%2Fdev" {
		t.Errorf("request = %s %s, want DELETE /api/vhosts/%%2Fdev", seen.method, seen.path)
	}
}

func TestDeleteDefaultVHostIsRejected(t *testing.T) {
	seen := newStubBroker(t, http.StatusNoContent, ``)

	if err := DeleteVHost("/"); err == nil || !strings.Contains(err.Error(), "不允许删除") {
		t.Fatalf("DeleteVHost(/) error = %v, want protected-vhost error", err)
	}
	if seen.method != "" {
		t.Errorf("request = %s %s, want no management request", seen.method, seen.path)
	}
}

func TestGetMessagesRequeues(t *testing.T) {
	seen := newStubBroker(t, http.StatusOK, `[{"payload":"hello"}]`)

	messages, err := GetMessages("/", "orders", 5)
	if err != nil {
		t.Fatalf("GetMessages() error = %v", err)
	}
	if len(messages) != 1 || messages[0]["payload"] != "hello" {
		t.Errorf("messages = %v, want one message with payload hello", messages)
	}
	if seen.path != "/api/queues/%2F/orders/get" {
		t.Errorf("path = %q, want /api/queues/%%2F/orders/get", seen.path)
	}
	if seen.body["ackmode"] != "ack_requeue_true" {
		t.Errorf("ackmode = %v, want ack_requeue_true", seen.body["ackmode"])
	}
}

func TestPublishToDefaultExchange(t *testing.T) {
	seen := newStubBroker(t, http.StatusOK, `{"routed":true}`)

	routed, err := Publish("/", "", "orders", "hello", nil)
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if !routed {
		t.Error("routed = false, want true")
	}
	if seen.path != "/api/exchanges/%2F//publish" {
		t.Errorf("path = %q, want /api/exchanges/%%2F//publish", seen.path)
	}
	if seen.body["routing_key"] != "orders" || seen.body["payload_encoding"] != "string" {
		t.Errorf("body = %v, want routing_key=orders payload_encoding=string", seen.body)
	}
}

func TestBindingPathsByDestinationType(t *testing.T) {
	tests := []struct {
		name            string
		destinationType string
		propertiesKey   string
		want            string
	}{
		{"queue", "queue", "orders-key", "/api/bindings/%2F/e/events/q/orders/orders-key"},
		{"exchange", "exchange", "", "/api/bindings/%2F/e/events/e/orders/~"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			seen := newStubBroker(t, http.StatusNoContent, ``)

			err := DeleteBinding("/", "events", "orders", test.destinationType, test.propertiesKey)
			if err != nil {
				t.Fatalf("DeleteBinding() error = %v", err)
			}
			if seen.method != http.MethodDelete || seen.path != test.want {
				t.Errorf("request = %s %s, want DELETE %s", seen.method, seen.path, test.want)
			}
		})
	}
}

func TestUnauthorizedReportsCredentialError(t *testing.T) {
	newStubBroker(t, http.StatusUnauthorized, ``)

	_, err := Overview()
	if err == nil {
		t.Fatal("Overview() error = nil, want authentication error")
	}
	if !strings.Contains(err.Error(), "认证失败") {
		t.Errorf("error = %q, want it to mention 认证失败", err)
	}
	if CheckManagement() {
		t.Error("CheckManagement() = true, want false when credentials are rejected")
	}
}
