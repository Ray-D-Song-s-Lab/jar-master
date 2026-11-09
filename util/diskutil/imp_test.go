package diskutil

import "testing"

func TestBelowMin(t *testing.T) {
	tests := []struct {
		name string
		free uint64
		want bool
	}{
		{name: "zero", free: 0, want: true},
		{name: "just under", free: MinRootFreeBytes - 1, want: true},
		{name: "exactly 200 GiB", free: MinRootFreeBytes, want: false},
		{name: "above", free: MinRootFreeBytes + 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BelowMin(tt.free); got != tt.want {
				t.Fatalf("BelowMin(%d) = %v, want %v", tt.free, got, tt.want)
			}
		})
	}
}

func TestFormatGiB(t *testing.T) {
	if got := FormatGiB(MinRootFreeBytes); got != "200.0 GiB" {
		t.Fatalf("FormatGiB(200 GiB) = %q", got)
	}
	if got := FormatGiB(100 << 30); got != "100.0 GiB" {
		t.Fatalf("FormatGiB(100 GiB) = %q", got)
	}
}
