package configutil

import (
	"strings"
	"testing"
)

func TestMySQLBackupModeDefaultsAndValidation(t *testing.T) {
	cfg := DatabaseBackupConfig{}
	if got := cfg.WithDefaults().Mode; got != "auto" {
		t.Fatalf("mode = %q, want auto", got)
	}
	if err := (DatabaseBackupConfig{Mode: "invalid"}).Validate(); err == nil || !strings.Contains(err.Error(), "auto") {
		t.Fatalf("Validate invalid mode = %v", err)
	}
}

func TestValidateMySQLTLS(t *testing.T) {
	if err := ValidateMySQLTLS("disabled", ""); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMySQLTLS("verify-ca", ""); err == nil {
		t.Fatal("verify-ca without CA succeeded")
	}
	if err := ValidateMySQLTLS("unknown", ""); err == nil {
		t.Fatal("unknown TLS mode succeeded")
	}
}
