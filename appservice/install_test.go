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
