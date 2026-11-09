package diskutil

import "fmt"

// MinRootFreeBytes is the recommended free space on the root filesystem for a
// new Linux installation.
const MinRootFreeBytes = 200 << 30

// Space describes free space on the root filesystem when it was checked.
type Space struct {
	FreeBytes uint64
	Checked   bool
}

// BelowMin reports whether free is under the recommended 200 GiB.
func BelowMin(free uint64) bool {
	return free < MinRootFreeBytes
}

// FormatGiB renders a byte count as a one-decimal GiB value.
func FormatGiB(bytes uint64) string {
	return fmt.Sprintf("%.1f GiB", float64(bytes)/float64(1<<30))
}
