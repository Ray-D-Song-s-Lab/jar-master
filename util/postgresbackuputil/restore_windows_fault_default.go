//go:build windows && !headless_integration

package postgresbackuputil

// windowsRestoreStartFault is intentionally inert in normal Windows builds.
// The headless integration binary supplies the marker-file implementation.
func windowsRestoreStartFault(string) error { return nil }
