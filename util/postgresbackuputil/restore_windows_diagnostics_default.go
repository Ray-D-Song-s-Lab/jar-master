//go:build windows && !headless_integration

package postgresbackuputil

import "path/filepath"

// The diagnostic restore command is deliberately limited to the headless
// integration binary. Release builds keep using PostgreSQL's direct COPY
// command and do not create extra diagnostic files in PGDATA.
func windowsRestoreCommand(_ string, walDir string) (string, error) {
	// Keep the path native for cmd.exe's COPY builtin. Escape it only at the
	// PostgreSQL configuration layer; PostgreSQL removes that escaping before
	// invoking the command.
	walPattern := filepath.Join(walDir, "%f")
	return escapeWindowsRecoveryConfigValue("copy /Y \"" + walPattern + "\" \"%p\""), nil
}

func windowsRestoreDiagnostics(_, _, _ string) {}

func windowsRestoreFailureDiagnostics(_, _ string, _ error) {}
