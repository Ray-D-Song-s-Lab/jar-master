//go:build windows && !headless_integration

package postgresbackuputil

import "path/filepath"

// The diagnostic restore command is deliberately limited to the headless
// integration binary. Release builds keep using PostgreSQL's direct COPY
// command and do not create extra diagnostic files in PGDATA.
func windowsRestoreCommand(_ string, walDir string) (string, error) {
	// PostgreSQL parses backslashes as escapes inside single-quoted
	// postgresql.auto.conf values. Forward slashes are accepted by Windows
	// COPY and keep the archive path intact.
	walPattern := filepath.ToSlash(filepath.Join(walDir, "%f"))
	return "copy /Y \"" + walPattern + "\" \"%p\"", nil
}

func windowsRestoreDiagnostics(_, _, _ string) {}

func windowsRestoreFailureDiagnostics(_, _ string, _ error) {}
