//go:build !linux

package diskutil

// Free skips the filesystem check on non-Linux systems.
func Free(string) (Space, error) {
	return Space{}, nil
}
