//go:build !linux

package privilegeutil

// ValidateServiceInstallPath is a no-op on systems without SELinux.
func ValidateServiceInstallPath() error {
	return nil
}
