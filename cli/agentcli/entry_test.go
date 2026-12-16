package agentcli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestShouldHandlePreservesServerAndHeadlessCommands(t *testing.T) {
	serverCases := [][]string{
		nil,
		{},
		{"init"},
		{"init", "--windows-auto-init"},
		{"install"},
		{"install", "nginx", "--port", "80"},
		{"install", "mysql"},
		{"uninstall"},
		{"start"},
		{"start", "jar", "proj-1"},
		{"stop"},
		{"restart"},
		{"migrate", "status"},
		{"backup-service", "status"},
	}
	for _, args := range serverCases {
		if ShouldHandle(args) {
			t.Errorf("ShouldHandle(%v) = true, want false", args)
		}
	}

	cliCases := [][]string{
		{"--help"},
		{"-h"},
		{"help"},
		{"--version"},
		{"schema"},
		{"describe", "project", "list"},
		{"project", "list"},
		{"--json", "project", "list"},
		{"--json", "--limit", "3", "schema"},
		{"--url", "http://127.0.0.1:8080", "--device", "node-2", "project", "list"},
		{"deploy", "release", "proj-1", "-f", "app.jar"},
		{"native-service", "files", "list", "svc-1"},
		{"file", "native-service", "list", "svc-1"},
		{"nginx", "status"},
		{"redis", "keys"},
		{"rabbitmq", "overview"},
		{"mysql", "backup", "list"},
		{"postgres", "backup", "bundle"},
		{"api", "call", "POST", "/api/machine/detail"},
		{"skill", "print"},
	}
	for _, args := range cliCases {
		if !ShouldHandle(args) {
			t.Errorf("ShouldHandle(%v) = false, want true", args)
		}
	}
}

func TestRunSchemaAndDescribe(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := RunWithIO([]string{"--json", "schema", "native-service"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("schema exited %d: %s %s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, out.String())
	}
	if env["ok"] != true {
		t.Fatalf("expected ok=true, got %v", env)
	}

	out.Reset()
	errBuf.Reset()
	code = RunWithIO([]string{"--json", "describe", "native-service", "files", "upload"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("describe exited %d: %s %s", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "/api/native-services/files/upload") {
		t.Fatalf("describe output missing endpoint: %s", out.String())
	}
}
