//go:build !linux

package diskutil

// RootFree skips the root-filesystem check on non-Linux systems.
func RootFree() (Space, error) {
	return Space{}, nil
}
