package postgresbackuputil

import (
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestResolveModeAndTargetKind(t *testing.T) {
	if mode, err := ResolveMode(""); err != nil || mode != ModePhysical {
		t.Fatalf("auto mode = %q, %v; want physical", mode, err)
	}
	if mode, err := ResolveMode("physical"); err != nil || mode != ModePhysical {
		t.Fatalf("physical mode = %q, %v", mode, err)
	}
	if _, err := ResolveMode("logical"); err == nil {
		t.Fatal("logical mode was accepted")
	}
	if !IsLocalTarget(dbutil.Target{Host: "localhost"}) || !IsLocalTarget(dbutil.Target{Host: "::1"}) || !IsLocalTarget(dbutil.Target{Host: "127.0.0.1"}) {
		t.Fatal("loopback target was classified as remote")
	}
	if !IsRemoteTarget(dbutil.Target{Host: "db.example.com"}) {
		t.Fatal("remote target was classified as local")
	}
}
