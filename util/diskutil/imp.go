package diskutil

import "fmt"

// MinFreeBytes is the recommended free space for a new Linux installation.
const MinFreeBytes = 200 << 30

// Space describes free space on the checked filesystem.
type Space struct {
	FreeBytes uint64
	Checked   bool
}

// BelowMin reports whether free is under the recommended 200 GiB.
func BelowMin(free uint64) bool {
	return free < MinFreeBytes
}

// FormatGiB renders a byte count as a one-decimal GiB value.
func FormatGiB(bytes uint64) string {
	return fmt.Sprintf("%.1f GiB", float64(bytes)/float64(1<<30))
}
