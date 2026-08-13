//go:build linux

package privilegeutil

import "testing"

func TestSELinuxHomePathDetection(t *testing.T) {
	for _, path := range []string{"/home/user/jarmaster", "/root/jarmaster", "/home"} {
		if !isUserHomePath(path) {
			t.Fatalf("expected user-home path: %s", path)
		}
	}
	if isUserHomePath("/opt/jarmaster/jarmaster") {
		t.Fatal("/opt must not be treated as a user-home path")
	}
}

func TestRestrictedSELinuxContextDetection(t *testing.T) {
	if !isRestrictedSELinuxContext("unconfined_u:object_r:user_home_t:s0 /home/user/jarmaster") {
		t.Fatal("user_home_t must be restricted")
	}
	if isRestrictedSELinuxContext("system_u:object_r:usr_t:s0 /opt/jarmaster/jarmaster") {
		t.Fatal("usr_t must not be restricted")
	}
}
