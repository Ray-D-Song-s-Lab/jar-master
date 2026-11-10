// Package installlayout records the opt-in layout of new Linux home installs.
package installlayout

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const Marker = "run/install-layout.json"

type Record struct {
	Version int    `json:"version"`
	Root    string `json:"root"`
}

func decodeRecord(data []byte, root string) (Record, error) {
	var record Record
	if err := json.Unmarshal(data, &record); err != nil || record.Version != 1 || record.Root != root || !IsHome(root) {
		return Record{}, fmt.Errorf("安装布局记录无效或目录已移动: %s；不支持自动迁移", filepath.Join(root, Marker))
	}
	return record, nil
}

func existingInstallation(root string) (bool, error) {
	for _, path := range []string{"run/database/manage.db", "run/resources/application-custom.yml"} {
		if _, err := os.Stat(filepath.Join(root, path)); err == nil {
			return true, nil
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "run"))
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if len(entries) > 0 {
		return true, nil
	}
	return false, nil
}

var state struct {
	sync.RWMutex
	root string
}

func Root() string {
	state.RLock()
	defer state.RUnlock()
	return state.root
}

func setRoot(root string) {
	state.Lock()
	defer state.Unlock()
	state.root = root
}

// Path leaves legacy and non-Linux defaults untouched. Explicit configuration
// is resolved by callers before consulting these defaults.
func Path(fallback string, parts ...string) string {
	if root := Root(); root != "" {
		return filepath.Join(append([]string{root, "run"}, parts...)...)
	}
	return fallback
}

func IsHome(root string) bool {
	return strings.HasPrefix(filepath.Clean(root), "/home/")
}

// Initialize must run before resource/config initialization, which creates
// the custom config used to distinguish existing installations.
func Initialize(root string, create bool) error {
	setRoot("")
	if runtime.GOOS != "linux" {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(resolved)
	if err != nil {
		return err
	}
	marker := filepath.Join(root, Marker)
	data, err := os.ReadFile(marker)
	if err == nil {
		if _, err := decodeRecord(data, root); err != nil {
			return err
		}
		if err := validateRoot(root); err != nil {
			return err
		}
		if err := validateRoot(filepath.Dir(marker)); err != nil {
			return err
		}
		if err := validateOwnedFile(marker, true); err != nil {
			return err
		}
		setRoot(root)
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	if !create || !IsHome(root) {
		return nil
	}
	if existing, err := existingInstallation(root); err != nil {
		return err
	} else if existing {
		return nil
	}
	if err := validateRoot(root); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Dir(marker)); err == nil {
		if err := validateRoot(filepath.Dir(marker)); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if installed, err := serviceInstalled("jarmaster", root); err != nil {
		return err
	} else if installed {
		return nil
	}
	// The service path check reports capacity after the layout is recorded.
	if err := Prepare(root, false); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0755); err != nil {
		return err
	}
	if err := Relabel(filepath.Dir(marker), false); err != nil {
		return err
	}
	data, _ = json.Marshal(Record{Version: 1, Root: root})
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(marker)
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	setRoot(root)
	return nil
}
