package chrootbundle

import (
	"encoding/json"
	"jarmaster-go/util/fileutil"
	"os"
	"path/filepath"
)

// Manifest reports which bundle produced the current install. The bundle ships
// manifest.json; JarMaster keeps a copy because the unpacked bundle, which is
// half a gigabyte of rootfs, is deleted right after the install.
type Manifest struct {
	BundleVersion string `json:"bundleVersion"`
	EngineVersion string `json:"engineVersion"`
}

func (b Bundle) manifestPath() string {
	return filepath.Join(b.StateDir(), "manifest.json")
}

// ReadManifest returns the recorded versions. A missing or unreadable manifest
// is not an error: installs made before this file existed, or instances the
// operator installed by hand, simply report empty versions.
func (b Bundle) ReadManifest() Manifest {
	data, err := os.ReadFile(b.manifestPath())
	if err != nil {
		return Manifest{}
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return Manifest{}
	}
	manifest := Manifest{}
	if value, ok := raw["bundle_version"].(string); ok {
		manifest.BundleVersion = value
	}
	if value, ok := raw[b.EngineVersionKey].(string); ok {
		manifest.EngineVersion = value
	}
	return manifest
}

// saveManifest keeps the bundle version around for the status API. A failure
// here only costs the version display, so it must not fail the install.
func (b Bundle) saveManifest(packageDir string, emit func(string, ...any)) {
	data, err := os.ReadFile(filepath.Join(packageDir, "manifest.json"))
	if err != nil {
		return
	}
	if err := fileutil.InitFolderPath(b.StateDir()); err != nil {
		emit("记录安装包版本失败: %v", err)
		return
	}
	if err := os.WriteFile(b.manifestPath(), data, 0644); err != nil {
		emit("记录安装包版本失败: %v", err)
	}
}
