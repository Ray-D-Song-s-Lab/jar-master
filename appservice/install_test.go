package appservice

import (
	"testing"
	"time"
)

func TestWaitForRabbitMQManagementRetriesUntilReady(t *testing.T) {
	attempts := 0
	if !waitForRabbitMQManagement(func() bool {
		attempts++
		return attempts == 3
	}, time.Second, time.Millisecond) {
		t.Fatal("management readiness check did not succeed")
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

func TestWaitForRabbitMQManagementTimesOut(t *testing.T) {
	if waitForRabbitMQManagement(func() bool { return false }, time.Millisecond, time.Millisecond) {
		t.Fatal("management readiness check unexpectedly succeeded")
	}
}

func TestResolveRedisBindAddressDefaultsAndAllowsOverride(t *testing.T) {
	defaultAddress, err := resolveRedisBindAddress("", "")
	if err != nil {
		t.Fatalf("default bind address: %v", err)
	}
	if defaultAddress != "0.0.0.0" {
		t.Fatalf("default bind address = %q, want 0.0.0.0", defaultAddress)
	}
	override, err := resolveRedisBindAddress("127.0.0.1", "0.0.0.0")
	if err != nil {
		t.Fatalf("override bind address: %v", err)
	}
	if override != "127.0.0.1" {
		t.Fatalf("override bind address = %q, want 127.0.0.1", override)
	}
	if _, err := resolveRedisBindAddress("127.0.0.1;rm", ""); err == nil {
		t.Fatal("invalid bind address succeeded")
	}
}
