//go:build windows && !headless_integration

package postgresbackuputil

import "path/filepath"

// The diagnostic restore command is deliberately limited to the headless
// integration binary. Release builds keep using PostgreSQL's direct COPY
// command and do not create extra diagnostic files in PGDATA.
func windowsRestoreCommand(_ string, walDir string) (string, error) {
	walPattern := filepath.Join(walDir, "%f")
	return "copy /Y \"" + walPattern + "\" \"%p\"", nil
}

func windowsRestoreDiagnostics(_, _, _ string) {}

func windowsRestoreFailureDiagnostics(_, _ string, _ error) {}
