package privilegeutil

import "testing"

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
