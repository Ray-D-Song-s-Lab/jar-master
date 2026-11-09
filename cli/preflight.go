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

func lowRootDiskPrompt(freeBytes uint64) string {
	return fmt.Sprintf("根目录可用容量过小（当前 %s，建议至少 200 GiB），是否继续安装？[Y/N] ", diskutil.FormatGiB(freeBytes))
}

func lowRootDiskNonInteractiveWarning(freeBytes uint64) string {
	return fmt.Sprintf("警告：根目录可用容量过小（当前 %s，建议至少 200 GiB），继续安装。", diskutil.FormatGiB(freeBytes))
}

func confirmRootDiskSpace(space diskutil.Space, lookupErr error, in io.Reader, out io.Writer, interactive bool) error {
	if lookupErr != nil {
		return lookupErr
	}
	if !space.Checked || !diskutil.BelowMin(space.FreeBytes) {
		return nil
	}
	if !interactive {
		_, err := fmt.Fprintln(out, lowRootDiskNonInteractiveWarning(space.FreeBytes))
		return err
	}
	ok, err := ConfirmYN(in, out, lowRootDiskPrompt(space.FreeBytes))
	if err != nil {
		return err
	}
	if !ok {
		return errInitCancelled
	}
	return nil
}

// ConfirmRootDiskSpace warns when the root filesystem has less than 200 GiB
// free. Interactive terminals must answer Y to continue; non-TTY sessions
// print the warning and continue so scripts are not blocked.
func ConfirmRootDiskSpace() error {
	space, err := diskutil.RootFree()
	return confirmRootDiskSpace(space, err, os.Stdin, os.Stderr, IsStdinTerminal())
}
