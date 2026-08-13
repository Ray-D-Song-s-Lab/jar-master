package pathutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateInstallPath(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantError string
	}{
		{"ascii", "/opt/jarmaster/redis", ""},
		{"chinese", "/opt/我的组件/redis", "不能包含中文"},
		{"fullwidth punctuation", "/opt/redis（备用）", "不能包含中文"},
		{"space", "/opt/my components/redis", "不能包含空格"},
		{"tab", "/opt/red\tis", "不能包含空格"},
		{"latin accent", "/opt/café/redis", "只能包含 ASCII 字符"},
		{"control char", "/opt/red\x01is", "不能包含控制字符"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resolved, err := ValidateInstallPath("Redis ", test.path)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("ValidateInstallPath(%q) error = %v, want nil", test.path, err)
				}
				if resolved != test.path {
					t.Errorf("resolved = %q, want %q", resolved, test.path)
				}
				return
			}
			if err == nil {
				t.Fatalf("ValidateInstallPath(%q) error = nil, want %q", test.path, test.wantError)
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to mention %q", err, test.wantError)
			}
			if !strings.HasPrefix(err.Error(), "Redis ") {
				t.Errorf("error = %q, want it to start with the label", err)
			}
		})
	}
}

func TestValidateInstallPathResolvesRelative(t *testing.T) {
	t.Chdir(t.TempDir())

	resolved, err := ValidateInstallPath("Redis ", "run/components/redis")
	if err != nil {
		t.Fatalf("ValidateInstallPath() error = %v", err)
	}
	if !filepath.IsAbs(resolved) {
		t.Errorf("resolved = %q, want an absolute path", resolved)
	}
	if !strings.HasSuffix(resolved, filepath.Join("run", "components", "redis")) {
		t.Errorf("resolved = %q, want it to end with run/components/redis", resolved)
	}
}

// A relative path is safe on its own but must still be rejected when the
// working directory it resolves against contains Chinese characters.
func TestValidateInstallPathCatchesChineseWorkingDirectory(t *testing.T) {
	base := filepath.Join(t.TempDir(), "我的目录")
	if err := os.MkdirAll(base, 0755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	t.Chdir(base)

	if _, err := ValidateInstallPath("RabbitMQ ", "run/components/rabbitmq"); err == nil {
		t.Fatal("ValidateInstallPath() error = nil, want a Chinese-path rejection")
	} else if !strings.Contains(err.Error(), "不能包含中文") {
		t.Errorf("error = %q, want it to mention 不能包含中文", err)
	}
}
