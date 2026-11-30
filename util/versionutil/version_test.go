package versionutil

import "testing"

func TestNormalizeAndCurrentOverride(t *testing.T) {
	orig := Version
	defer func() { Version = orig }()

	Version = "0.1.40"
	if got := Current(); got != "v0.1.40" {
		t.Fatalf("expected v0.1.40, got %q", got)
	}

	Version = "v0.1.41"
	if got := Current(); got != "v0.1.41" {
		t.Fatalf("expected v0.1.41, got %q", got)
	}

	Version = ""
	if got := Current(); got == "" {
		t.Fatal("expected non-empty fallback version")
	}
}
