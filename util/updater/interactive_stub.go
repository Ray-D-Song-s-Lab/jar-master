//go:build !windows

package updater

// RunInteractiveUpgrade is only meaningful on Windows.
func RunInteractiveUpgrade() (bool, error) { return false, nil }
