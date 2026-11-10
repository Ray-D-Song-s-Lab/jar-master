package selinuxtools

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// System commands are preferred when already installed.
func CombinedOutput(name string, args ...string) ([]byte, error) {
	switch name {
	case "semanage", "restorecon", "matchpathcon", "getenforce":
		if _, err := exec.LookPath(name); errors.Is(err, exec.ErrNotFound) {
			dir, cleanup, err := extract()
			if err != nil {
				return nil, err
			}
			defer cleanup()
			cmd := exec.Command(filepath.Join(dir, "jarmaster-selinux"), args...)
			cmd.Args[0] = name
			return cmd.CombinedOutput()
		}
	}
	return exec.Command(name, args...).CombinedOutput()
}

func Check() error {
	for _, name := range []string{"semanage", "restorecon", "matchpathcon"} {
		if _, err := exec.LookPath(name); err == nil {
			continue
		}
		out, err := CombinedOutput(name, "--probe")
		if err != nil {
			return fmt.Errorf("SELinux 已启用，无法使用 %s 或系统 SELinux 库: %w: %s", name, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// ComponentPath returns a PATH prefix containing only the missing tools. The
// wrappers exist only for the lifetime of this component's installer process.
func ComponentPath() (string, func(), error) {
	var missing []string
	for _, name := range []string{"semanage", "restorecon", "matchpathcon", "getenforce"} {
		if _, err := exec.LookPath(name); err != nil {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return "", func() {}, nil
	}
	dir, cleanup, err := extract()
	if err != nil {
		return "", nil, err
	}
	for _, name := range missing {
		if err := os.Symlink("jarmaster-selinux", filepath.Join(dir, name)); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	return dir + string(os.PathListSeparator) + os.Getenv("PATH"), cleanup, nil
}

func extract() (string, func(), error) {
	if resources == nil {
		return "", nil, errors.New("此构建未内置 SELinux 兼容程序，请使用 Linux amd64 发行包或安装系统 SELinux 工具")
	}
	data, err := fs.ReadFile(resources, helperPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, errors.New("此构建未内置 SELinux 兼容程序，请使用 Linux amd64 发行包或安装系统 SELinux 工具")
	}
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp("/run", "jarmaster-selinux-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	helper := filepath.Join(dir, "jarmaster-selinux")
	if err := os.WriteFile(helper, data, 0700); err != nil {
		cleanup()
		return "", nil, err
	}
	// A systemd service may be unable to execute a file with /run's default label.
	var label [4096]byte
	size, err := unix.Getxattr("/bin/true", "security.selinux", label[:])
	if err == nil {
		err = unix.Setxattr(helper, "security.selinux", label[:size], 0)
	} else if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
		err = nil
	}
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("设置内置 SELinux 兼容程序的文件标签: %w", err)
	}
	return dir, cleanup, nil
}
