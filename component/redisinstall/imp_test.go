package redisinstall

import (
	"jarmaster-go/util/configutil"
	"strings"
	"testing"
)

func TestRenderRedisConfEnablesAOF(t *testing.T) {
	conf := renderRedisConf("16379", "C:/redis/data", "no", configutil.RedisConfig{Password: "secret123"})
	for _, directive := range []string{"bind 0.0.0.0", "port 16379", "appendonly yes", "appendfsync everysec", "requirepass secret123"} {
		if !strings.Contains(conf, directive) {
			t.Errorf("redis.conf missing %q:\n%s", directive, conf)
		}
	}
}

func TestRenderRedisConfKeepsExplicitBindAddress(t *testing.T) {
	conf := renderRedisConf("16379", "C:/redis/data", "no", configutil.RedisConfig{BindAddress: "127.0.0.1"})
	if !strings.Contains(conf, "bind 127.0.0.1") {
		t.Fatalf("redis.conf = %q, want explicit bind address", conf)
	}
}
