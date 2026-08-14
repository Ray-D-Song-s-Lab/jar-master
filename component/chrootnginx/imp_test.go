package chrootnginx

import (
	"strings"
	"testing"
)

// argValue returns the value following flag in an install.sh command line.
func argValue(args []string, flag string) string {
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestInstallArgsCarryEveryDirectory(t *testing.T) {
	options, err := Kind.ResolveOptions(Options{})
	if err != nil {
		t.Fatalf("ResolveOptions: %v", err)
	}
	args := Kind.installArgs("/tmp/pkg/install.sh", options)

	if args[0] != "/tmp/pkg/install.sh" {
		t.Fatalf("args[0] = %q, want the script path first", args[0])
	}
	wanted := map[string]string{
		"--prefix":       Kind.DefaultPrefix,
		"--conf-dir":     Kind.DefaultConfDir,
		"--certs-dir":    Kind.DefaultCertsDir,
		"--www-dir":      Kind.DefaultWwwDir,
		"--log-dir":      Kind.DefaultLogDir,
		"--http-port":    Kind.DefaultPort,
		"--service-name": Kind.ServiceName,
	}
	for flag, want := range wanted {
		if got := argValue(args, flag); got != want {
			t.Errorf("%s = %q, want %q", flag, got, want)
		}
	}
	// The database bundles' flags must never appear: install.sh rejects unknown
	// arguments outright.
	for _, absent := range []string{"--data-dir", "--port", "--credentials-file"} {
		if argValue(args, absent) != "" {
			t.Errorf("args = %v, want no %s", args, absent)
		}
	}
}

func TestResolveOptionsKeepsOverridesAbsolute(t *testing.T) {
	options, err := Kind.ResolveOptions(Options{
		InstallPath: "/srv/nginx",
		ConfDir:     "/srv/nginx-conf/",
		Port:        "8080",
	})
	if err != nil {
		t.Fatalf("ResolveOptions: %v", err)
	}
	if options.InstallPath != "/srv/nginx" {
		t.Errorf("installPath = %q, want /srv/nginx", options.InstallPath)
	}
	// A trailing separator has to be cleaned off, otherwise install.sh creates
	// nested empty directories.
	if options.ConfDir != "/srv/nginx-conf" {
		t.Errorf("confDir = %q, want /srv/nginx-conf", options.ConfDir)
	}
	if options.Port != "8080" {
		t.Errorf("port = %q, want 8080", options.Port)
	}
	// Unset directories keep the upstream defaults rather than being derived
	// from the custom prefix, which is what the bundle documents.
	if options.WwwDir != Kind.DefaultWwwDir {
		t.Errorf("wwwDir = %q, want %q", options.WwwDir, Kind.DefaultWwwDir)
	}
}

func TestResolveOptionsRejectsUnusablePaths(t *testing.T) {
	cases := []struct {
		name    string
		options Options
		want    string
	}{
		{"chinese install path", Options{InstallPath: "/opt/网站"}, "中文"},
		{"space in conf dir", Options{ConfDir: "/etc/my nginx"}, "空格"},
		{"root directory", Options{WwwDir: "/"}, "根目录"},
		{"port out of range", Options{Port: "70000"}, "1-65535"},
		{"port not a number", Options{Port: "http"}, "1-65535"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Kind.ResolveOptions(tc.options); err == nil {
				t.Fatal("ResolveOptions succeeded, want an error")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}
