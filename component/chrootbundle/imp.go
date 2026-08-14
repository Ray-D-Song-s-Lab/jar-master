// Package chrootbundle runs the chroot-packaged release bundles produced by the
// Ray-D-Song/chroot-* projects. Every bundle ships a Debian 12 rootfs plus an
// install.sh that registers a systemd unit, so locating the archive, unpacking
// it, streaming the script output, recording the manifest and controlling the
// unit are identical across components. Only the script's flags differ, and
// those stay with the component packages that know them.
package chrootbundle

import (
	"fmt"
	"jarmaster-go/util/platformutil"
	"os"
	"path/filepath"
	"runtime"
)

// Bundle is the part of a component that the shared install machinery needs.
// Components embed it and add their own paths and flags.
type Bundle struct {
	// Name is the resource directory and API path segment, e.g. "mysql".
	Name string
	// Label is the human readable name used in messages, e.g. "MySQL".
	Label string
	// ServiceName is the systemd unit the bundle registers.
	ServiceName string
	// EngineVersionKey is the manifest.json field carrying the upstream package
	// version, e.g. "mysql_package_version".
	EngineVersionKey string
	// ServiceActions lists the systemd verbs ControlService accepts. Empty means
	// the default start/stop/restart set; nginx adds reload on top.
	ServiceActions []string
}

// ArchName returns the normalized CPU architecture used in bundle filenames.
func ArchName() string {
	switch runtime.GOARCH {
	case "amd64", "x86_64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return runtime.GOARCH
	}
}

// TargetName returns "{os}-{arch}", e.g. linux-amd64.
func TargetName() string {
	return runtime.GOOS + "-" + ArchName()
}

// CanInstall reports whether auto-install is supported here. The upstream
// bundles carry a Debian amd64 rootfs and require systemd, so Linux amd64 is
// the only target.
func CanInstall() bool {
	return TargetName() == "linux-amd64"
}

// PlatformName returns the deploy platform identifier for the status API.
func PlatformName() string {
	return platformutil.GetDepolyPlatform() + "/" + ArchName()
}

// BundleName is the install package file name of the only supported target.
func BundleName() string {
	return "linux-amd64.tar.gz"
}

// StateDir is where JarMaster keeps its own per-component files, currently only
// the manifest copied out of the bundle.
func (b Bundle) StateDir() string {
	return filepath.Join("run", "components", b.Name)
}

// BundlePath locates the install package, preferring the copy unpacked from the
// embedded resources at startup.
func (b Bundle) BundlePath() (string, error) {
	name := BundleName()
	candidates := []string{
		filepath.Join("run", "resources", b.Name, name),
		filepath.Join("resources", b.Name, name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s 安装包不存在，请将 %s 放入 resources/%s/ 目录（可执行 task fetch-db-res -- --only=%s）",
		b.Label, name, b.Name, b.Name)
}

// RootfsInstalled reports whether the bundle rootfs has been unpacked into
// prefix. probe is a path below <prefix>/rootfs that only the unpacked bundle
// provides.
func (b Bundle) RootfsInstalled(prefix, probe string) bool {
	_, err := os.Stat(filepath.Join(prefix, "rootfs", filepath.FromSlash(probe)))
	return err == nil
}
