package framework

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestGuardrailsDryRunAndDangerBlock(t *testing.T) {
	reg := NewRegistry()
	called := false
	reg.Register(&Command{
		Path:      "item delete",
		Summary:   "Delete item",
		Dangerous: true,
		Flags: []FlagSpec{
			{Name: "id", Type: FlagString, Required: true, BodyKey: "id", Description: "Item ID"},
			{Name: "secret", Type: FlagString, Sensitive: true, BodyKey: "secret", Description: "Secret"},
		},
		Endpoints: []EndpointSpec{{Method: "POST", Path: "/api/item/delete"}},
		Run: func(c *Context) (*CommandResult, error) {
			called = true
			return &CommandResult{Data: map[string]any{"deleted": c.StringFlag("id")}}, nil
		},
	})

	// 1. Without --yes -> blocked with ExitDangerous (5)
	var out, errBuf bytes.Buffer
	code := reg.Execute([]string{"--json", "item", "delete", "--id", "42"}, strings.NewReader(""), &out, &errBuf)
	if code != ExitDangerous {
		t.Fatalf("expected exit code %d, got %d (out=%s)", ExitDangerous, code, out.String())
	}
	if called {
		t.Fatal("handler should not have been called without --yes")
	}

	// 2. With --dry-run -> exits 0, masks sensitive flags, does not execute
	out.Reset()
	code = reg.Execute([]string{"--json", "item", "delete", "--id", "42", "--secret", "s3cr3t", "--dry-run"}, strings.NewReader(""), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("dry-run exit code = %d, want 0 (out=%s)", code, out.String())
	}
	if called {
		t.Fatal("handler should not have been called on --dry-run")
	}
	if strings.Contains(out.String(), "s3cr3t") {
		t.Fatalf("dry-run leaked sensitive value: %s", out.String())
	}

	// 3. With --yes -> executes and succeeds
	out.Reset()
	code = reg.Execute([]string{"--json", "item", "delete", "--id", "42", "--yes"}, strings.NewReader(""), &out, &errBuf)
	if code != ExitOK || !called {
		t.Fatalf("expected execution success, code=%d called=%v out=%s", code, called, out.String())
	}
}

func TestFieldsAndLimitProjection(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&Command{
		Path:    "items list",
		Summary: "List items",
		Run: func(c *Context) (*CommandResult, error) {
			return &CommandResult{
				Data: map[string]any{
					"obj": []map[string]any{
						{"id": "1", "name": "a", "extra": "x"},
						{"id": "2", "name": "b", "extra": "y"},
						{"id": "3", "name": "c", "extra": "z"},
					},
				},
			}, nil
		},
	})

	var out, errBuf bytes.Buffer
	code := reg.Execute([]string{"--json", "--fields", "id,name", "--limit", "2", "items", "list"}, strings.NewReader(""), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("exit code = %d, out=%s", code, out.String())
	}
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Meta.Truncated || env.Meta.Total != 3 {
		t.Fatalf("unexpected meta: %+v", env.Meta)
	}
	data := env.Data.(map[string]any)
	obj := data["obj"].([]any)
	if len(obj) != 2 {
		t.Fatalf("expected 2 items, got %d", len(obj))
	}
	first := obj[0].(map[string]any)
	if _, hasExtra := first["extra"]; hasExtra {
		t.Fatalf("expected extra field stripped, got %v", first)
	}
}
