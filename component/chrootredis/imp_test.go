package chrootredis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Kind values are the contract with upstream install.sh; a typo here only
// surfaces as a failed install on a real machine.
func TestKindMatchesUpstreamContract(t *testing.T) {
	if Kind.ServiceName != "chroot-redis" {
		t.Errorf("service = %q, want chroot-redis", Kind.ServiceName)
	}
	if Kind.ListenFlag != "--bind" || Kind.ConfDirFlag != "--conf-dir" {
		t.Errorf("flags = %q/%q, want --bind/--conf-dir", Kind.ListenFlag, Kind.ConfDirFlag)
	}
	// Upstream defaults to 0.0.0.0; JarMaster keeps the loopback default the
	// previous installer used so an upgrade cannot expose the instance.
	if Kind.ListenDefault != "127.0.0.1" {
		t.Errorf("listen default = %q, want 127.0.0.1", Kind.ListenDefault)
	}
	if Kind.CredUserKey != "" || Kind.CredPasswordKey != "REDIS_PASSWORD" {
		t.Errorf("credential keys = %q/%q, want only REDIS_PASSWORD", Kind.CredUserKey, Kind.CredPasswordKey)
	}
	if want := filepath.Join("/etc/chroot-redis/conf", "redis.conf"); ConfPath() != want {
		t.Errorf("ConfPath = %q, want %q", ConfPath(), want)
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		password string
		valid    bool
	}{
		{"s3cret-value", true},
		{"0123456789abcdef", true},
		{"short7", false},
		{"has space00", false},
		{"quote'value", false},
		{`back\slash`, false},
		{"hash#value", false},
		{"密码密码密码密码", false},
	}
	for _, tc := range cases {
		err := ValidatePassword(tc.password)
		if tc.valid && err != nil {
			t.Errorf("ValidatePassword(%q) = %v, want nil", tc.password, err)
		}
		if !tc.valid && err == nil {
			t.Errorf("ValidatePassword(%q) = nil, want an error", tc.password)
		}
	}
}

// Redis applies the last occurrence of a directive, so every requirepass line
// has to be rewritten, including one an operator added below the managed block.
func TestRewriteRequirePassReplacesEveryDirective(t *testing.T) {
	dir := t.TempDir()
	original := Kind.DefaultConfDir
	Kind.DefaultConfDir = dir
	t.Cleanup(func() { Kind.DefaultConfDir = original })

	content := strings.Join([]string{
		"# BEGIN chroot-redis managed settings",
		"bind 127.0.0.1",
		"requirepass generated0",
		"# END chroot-redis managed settings",
		"",
		"REQUIREPASS operator0",
		"maxmemory 256mb",
	}, "\n") + "\n"
	if err := os.WriteFile(ConfPath(), []byte(content), 0600); err != nil {
		t.Fatalf("write conf: %v", err)
	}

	if err := RewriteRequirePass("rotated1"); err != nil {
		t.Fatalf("RewriteRequirePass: %v", err)
	}
	rewritten, err := os.ReadFile(ConfPath())
	if err != nil {
		t.Fatalf("read conf: %v", err)
	}
	if got := strings.Count(string(rewritten), "requirepass rotated1"); got != 2 {
		t.Errorf("rewritten = %q, want both directives replaced", rewritten)
	}
	if strings.Contains(string(rewritten), "generated0") || strings.Contains(string(rewritten), "operator0") {
		t.Errorf("rewritten = %q, want no old password left", rewritten)
	}
	if !strings.Contains(string(rewritten), "maxmemory 256mb") {
		t.Errorf("rewritten = %q, want unrelated directives kept", rewritten)
	}
	info, err := os.Stat(ConfPath())
	if err != nil {
		t.Fatalf("stat conf: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Errorf("mode = %o, want 600", mode)
	}
}

// A configuration without the directive still has to end up with a password,
// otherwise a restart would drop authentication entirely.
func TestRewriteRequirePassAppendsWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	original := Kind.DefaultConfDir
	Kind.DefaultConfDir = dir
	t.Cleanup(func() { Kind.DefaultConfDir = original })

	if err := os.WriteFile(ConfPath(), []byte("bind 127.0.0.1\n"), 0600); err != nil {
		t.Fatalf("write conf: %v", err)
	}
	if err := RewriteRequirePass("rotated1"); err != nil {
		t.Fatalf("RewriteRequirePass: %v", err)
	}
	rewritten, err := os.ReadFile(ConfPath())
	if err != nil {
		t.Fatalf("read conf: %v", err)
	}
	if want := "bind 127.0.0.1\nrequirepass rotated1\n"; string(rewritten) != want {
		t.Errorf("rewritten = %q, want %q", rewritten, want)
	}
}
