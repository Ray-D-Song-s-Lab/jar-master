//go:build !linux && !windows

package privilegeutil

// RelaunchElevatedForServiceCommand is a no-op on platforms without a supported
// system-service elevation mechanism.
func RelaunchElevatedForServiceCommand(args []string) (bool, error) {
	return false, nil
}
