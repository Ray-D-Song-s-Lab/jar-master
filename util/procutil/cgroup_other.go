//go:build !linux

package procutil

// CgroupPIDs returns nil on platforms without Linux cgroups.
func CgroupPIDs(controlGroup string) []int32 {
	return nil
}
