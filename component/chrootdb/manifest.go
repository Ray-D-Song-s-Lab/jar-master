package chrootdb

import (
	"encoding/json"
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

func (k Kind) manifestPath() string {
	return filepath.Join(k.StateDir(), "manifest.json")
}

// ReadManifest returns the recorded versions. A missing or unreadable manifest
// is not an error: installs made before this file existed, or instances the
// operator installed by hand, simply report empty versions.
func (k Kind) ReadManifest() Manifest {
	data, err := os.ReadFile(k.manifestPath())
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
	if value, ok := raw[k.EngineVersionKey].(string); ok {
		manifest.EngineVersion = value
	}
	return manifest
}
