//go:build linux

package diskutil

import "testing"

func TestRootFreeLinux(t *testing.T) {
	space, err := RootFree()
	if err != nil {
		t.Fatal(err)
	}
	if !space.Checked {
		t.Fatal("expected root filesystem to be checked on Linux")
	}
}
