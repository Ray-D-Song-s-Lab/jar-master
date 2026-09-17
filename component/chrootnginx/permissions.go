package chrootnginx

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// MakePublicReadable adds the permissions nginx needs to serve a site tree.
// Ownership and existing write or execute bits are preserved. Symlinks and
// special files are skipped so this never changes a target outside the tree.
func MakePublicReadable(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()
		var wanted os.FileMode
		switch {
		case mode.IsDir():
			wanted = mode | 0555
		case mode.IsRegular():
			wanted = mode | 0444
		default:
			return nil
		}
		if wanted == mode {
			return nil
		}
		if err := os.Chmod(path, wanted); err != nil {
			return fmt.Errorf("chmod %s: %w", path, err)
		}
		return nil
	})
}

// RepairWwwPermissions repairs an existing managed site tree during JarMaster
// startup. Other platforms and uninstalled instances have nothing to repair.
func (c Component) RepairWwwPermissions() error {
	if runtime.GOOS != "linux" || !c.IsInstalled() {
		return nil
	}
	wwwDir := c.Current().WwwDir
	resolved, err := filepath.EvalSymlinks(wwwDir)
	if err != nil {
		return fmt.Errorf("resolve nginx site directory %s: %w", wwwDir, err)
	}
	if err := MakePublicReadable(resolved); err != nil {
		return fmt.Errorf("repair nginx site permissions in %s: %w", wwwDir, err)
	}
	return nil
}
