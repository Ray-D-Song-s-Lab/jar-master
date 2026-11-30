package versionutil

import (
	"runtime/debug"
	"strings"
)

// Version is injected at build time via:
// -ldflags "-X jarmaster-go/util/versionutil.Version=v0.1.40"
var Version = ""

// Current returns the normalized JarMaster version string.
func Current() string {
	if v := normalize(Version); v != "" {
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok && info != nil {
		if v := normalize(info.Main.Version); v != "" && v != "(devel)" {
			return v
		}
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" && setting.Value != "" {
				rev := setting.Value
				if len(rev) > 7 {
					rev = rev[:7]
				}
				return "dev-" + rev
			}
		}
	}
	return "dev"
}

func normalize(value string) string {
	v := strings.TrimSpace(value)
	if v == "" || v == "(devel)" {
		return ""
	}
	if v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}
