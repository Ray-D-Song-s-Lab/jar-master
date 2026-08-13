//go:build !windows

package cli

// ShowAutoInitResult is only displayed for Windows double-click launches.
func ShowAutoInitResult(success bool, message string) {}
