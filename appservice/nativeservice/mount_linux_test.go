package nativeservice

import (
	"strings"
	"testing"

	db "jarmaster-go/db/nativeservice"
)

func TestLinuxUnitMountRequirements(t *testing.T) {
	for _, tc := range []struct{ root, mount string }{
		{"/data/jarmaster", "/data"},
		{"/mnt/volume/apps", "/mnt/volume"},
		{"/home/jarmaster", "/home"},
		{"/opt/jarmaster", ""},
	} {
		unit := string(LinuxUnit(tc.root, "test", db.Launch{Version: "1"}, tc.mount))
		if !strings.Contains(unit, "RequiresMountsFor=\""+tc.root+"/") {
			t.Fatal(unit)
		}
		if tc.mount == "" {
			if strings.Contains(unit, "AssertPathIsMountPoint=") {
				t.Fatal(unit)
			}
		} else if !strings.Contains(unit, "AssertPathIsMountPoint="+tc.mount+"\n") {
			t.Fatal(unit)
		}
	}
}
