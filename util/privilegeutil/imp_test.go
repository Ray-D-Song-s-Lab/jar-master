package privilegeutil

import (
	"strings"
	"testing"
)

func TestNeedsServicePrivilege(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "empty", args: nil, want: false},
		{name: "status", args: []string{"status"}, want: false},
		{name: "init", args: []string{"init"}, want: true},
		{name: "install", args: []string{"install"}, want: true},
		{name: "rabbitmq install", args: []string{"install", "rabbitmq"}, want: true},
		{name: "start", args: []string{"start"}, want: true},
		{name: "stop", args: []string{"stop"}, want: true},
		{name: "restart", args: []string{"restart"}, want: true},
		{name: "uninstall", args: []string{"uninstall"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NeedsServicePrivilege(tt.args); got != tt.want {
				t.Fatalf("NeedsServicePrivilege(%v) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func TestLinuxInstallDirWarningFor(t *testing.T) {
	tests := []struct {
		name string
		exe  string
		want bool
	}{
		{name: "recommended dir", exe: "/opt/jarmaster/jarmaster-linux-amd64", want: false},
		{name: "opt root", exe: "/opt/jarmaster", want: true},
		{name: "headless test dir", exe: "/opt/jarmaster-headless-1/jarmaster", want: true},
		{name: "tmp", exe: "/tmp/jarmaster-linux-amd64", want: true},
		{name: "home", exe: "/home/user/jarmaster-linux-amd64", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := linuxInstallDirWarningFor(tt.exe)
			if (got != "") != tt.want {
				t.Fatalf("linuxInstallDirWarningFor(%q) = %q, want warning=%v", tt.exe, got, tt.want)
			}
			if tt.want {
				if !strings.Contains(got, RecommendedLinuxInstallDir) || !strings.Contains(got, tt.exe) {
					t.Fatalf("warning missing install example: %q", got)
				}
			}
		})
	}
}
