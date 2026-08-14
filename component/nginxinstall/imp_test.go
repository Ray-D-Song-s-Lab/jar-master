package nginxinstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The generated main configuration must not carry a server block of its own,
// otherwise the seeded default site and the operator's files would both try to
// own port 80.
func TestMainConfIncludesConfDirOnly(t *testing.T) {
	conf := MainConf()
	if !strings.Contains(conf, "include conf.d/*.conf;") {
		t.Errorf("nginx.conf = %q, want it to include conf.d", conf)
	}
	if strings.Contains(conf, "server {") {
		t.Errorf("nginx.conf = %q, want no inline server block", conf)
	}
	if !strings.Contains(conf, "include       mime.types;") {
		t.Errorf("nginx.conf = %q, want the bundled mime types", conf)
	}
}

func TestDefaultSiteConfUsesRequestedPort(t *testing.T) {
	site := DefaultSiteConf("8080")
	if !strings.Contains(site, "listen       8080;") {
		t.Errorf("default.conf = %q, want it to listen on 8080", site)
	}
	if !strings.Contains(site, "root  html;") {
		t.Errorf("default.conf = %q, want the site root inside the install", site)
	}
}

// The archive's top level directory carries the version, so the installer has
// to find nginx.exe rather than assume a name.
func TestFindPackageDirStripsVersionedTopLevel(t *testing.T) {
	extract := t.TempDir()
	nested := filepath.Join(extract, "nginx-1.30.4")
	if err := os.MkdirAll(filepath.Join(nested, "conf"), 0755); err != nil {
		t.Fatalf("create package dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "nginx.exe"), []byte("binary"), 0644); err != nil {
		t.Fatalf("write nginx.exe: %v", err)
	}

	found, err := findPackageDir(extract)
	if err != nil {
		t.Fatalf("findPackageDir: %v", err)
	}
	if found != nested {
		t.Errorf("found = %q, want %q", found, nested)
	}

	if _, err := findPackageDir(t.TempDir()); err == nil {
		t.Error("findPackageDir succeeded on an archive without nginx.exe, want an error")
	}
}

// A reinstall upgrades the binary but must not throw away the site or the
// configuration the operator wrote.
func TestCopyTreeKeepsOperatorFiles(t *testing.T) {
	source := t.TempDir()
	destination := t.TempDir()
	write := func(root, relative, content string) {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	write(source, "nginx.exe", "new binary")
	write(source, "html/index.html", "packaged page")
	write(source, "conf/mime.types", "packaged mime types")
	write(destination, "nginx.exe", "old binary")
	write(destination, "html/index.html", "my site")

	if err := copyTree(source, destination); err != nil {
		t.Fatalf("copyTree: %v", err)
	}
	read := func(relative string) string {
		data, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		return string(data)
	}
	if got := read("nginx.exe"); got != "new binary" {
		t.Errorf("nginx.exe = %q, want it upgraded", got)
	}
	if got := read("html/index.html"); got != "my site" {
		t.Errorf("index.html = %q, want the operator's page kept", got)
	}
	if got := read("conf/mime.types"); got != "packaged mime types" {
		t.Errorf("mime.types = %q, want the packaged file installed", got)
	}
}

func TestResolveOptionsRejectsUnusableValues(t *testing.T) {
	if _, err := ResolveOptions(Options{InstallPath: "/opt/网站"}); err == nil {
		t.Error("ResolveOptions accepted a Chinese path, want an error")
	}
	if _, err := ResolveOptions(Options{Port: "0"}); err == nil {
		t.Error("ResolveOptions accepted port 0, want an error")
	}
	options, err := ResolveOptions(Options{})
	if err != nil {
		t.Fatalf("ResolveOptions: %v", err)
	}
	if options.Port != DefaultPort {
		t.Errorf("port = %q, want the default %q", options.Port, DefaultPort)
	}
	if !filepath.IsAbs(options.InstallPath) {
		t.Errorf("installPath = %q, want an absolute path", options.InstallPath)
	}
}
