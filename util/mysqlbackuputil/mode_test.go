package mysqlbackuputil

import (
	"net"
	"testing"

	"jarmaster-go/util/dbutil"
)

func TestResolveMode(t *testing.T) {
	cases := []struct {
		name     string
		platform string
		target   dbutil.Target
		request  string
		want     BackupMode
		wantErr  bool
	}{
		{name: "auto loopback", platform: "linux", target: dbutil.Target{Host: "127.0.0.1"}, want: ModePhysical},
		{name: "auto localhost", platform: "linux", target: dbutil.Target{Host: "localhost"}, want: ModePhysical},
		{name: "auto remote", platform: "linux", target: dbutil.Target{Host: "db.example.com"}, want: ModeLogical},
		{name: "explicit logical local", platform: "linux", target: dbutil.Target{Host: "127.0.0.1"}, request: "logical", want: ModeLogical},
		{name: "physical remote", platform: "linux", target: dbutil.Target{Host: "10.0.0.8"}, request: "physical", wantErr: true},
		{name: "windows auto logical", platform: "windows", target: dbutil.Target{Host: "127.0.0.1"}, want: ModeLogical},
		{name: "windows physical rejected", platform: "windows", target: dbutil.Target{Host: "127.0.0.1"}, request: "physical", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveMode(tc.platform, tc.target, tc.request)
			if tc.wantErr {
				if err == nil {
					t.Fatal("ResolveMode succeeded, want an error")
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("ResolveMode = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestIsLocalTarget(t *testing.T) {
	previous := localInterfaceAddrs
	localInterfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.2.205")}}, nil
	}
	t.Cleanup(func() { localInterfaceAddrs = previous })

	for _, host := range []string{"", "localhost", "127.0.0.1", "::1", "[::1]"} {
		if !IsLocalTarget(dbutil.Target{Host: host}) {
			t.Errorf("IsLocalTarget(%q) = false", host)
		}
	}
	if IsLocalTarget(dbutil.Target{Host: "192.168.1.10"}) {
		t.Error("IsLocalTarget(remote IP) = true")
	}
	if !IsLocalTarget(dbutil.Target{Host: "192.168.2.205"}) {
		t.Error("IsLocalTarget(local interface IP) = false")
	}
}

func TestResolveModeTreatsLocalInterfaceAsPhysical(t *testing.T) {
	previous := localInterfaceAddrs
	localInterfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.2.205")}}, nil
	}
	t.Cleanup(func() { localInterfaceAddrs = previous })

	mode, err := ResolveMode("linux", dbutil.Target{Host: "192.168.2.205"}, "auto")
	if err != nil || mode != ModePhysical {
		t.Fatalf("ResolveMode(local interface) = %q, %v; want physical", mode, err)
	}
}
