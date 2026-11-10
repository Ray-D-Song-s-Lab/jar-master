package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"jarmaster-go/util/diskutil"
)

var errInitCancelled = errors.New("已取消安装")

// DirectRunWarning explains that a no-argument launch does not register a service.
func DirectRunWarning() string {
	return "警告：直接运行不会将 JarMaster 注册为系统服务，请使用 init 命令。"
}

func confirmInstallDiskSpace(path string, space diskutil.Space, lookupErr error, in io.Reader, out io.Writer, interactive bool) error {
	if lookupErr != nil {
		return lookupErr
	}
	if !space.Checked || !diskutil.BelowMin(space.FreeBytes) {
		return nil
	}
	location := "根目录"
	if path != "/" {
		location = fmt.Sprintf("安装目录 %s 所在分区", path)
	}
	warning := fmt.Sprintf("%s可用容量过小（当前 %s，建议至少 %d GiB）", location, diskutil.FormatGiB(space.FreeBytes), diskutil.MinFreeBytes>>30)
	if !interactive {
		_, err := fmt.Fprintln(out, "警告："+warning+"，继续安装。")
		return err
	}
	ok, err := ConfirmYN(in, out, warning+"，是否继续安装？[Y/N] ")
	if err != nil {
		return err
	}
	if !ok {
		return errInitCancelled
	}
	return nil
}

// ConfirmInstallDiskSpace checks the selected layout's filesystem. The legacy
// layout uses the root filesystem for components and data by default.
func ConfirmInstallDiskSpace(layoutRoot string) error {
	path := layoutRoot
	if path == "" {
		path = "/"
	}
	space, err := diskutil.Free(path)
	return confirmInstallDiskSpace(path, space, err, os.Stdin, os.Stderr, IsStdinTerminal())
}
