package migrate

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"jarmaster-go/util/maintenance"
)

const (
	migrationRunnerArg    = "--run-migration"
	migrationRunnerPrefix = ".jarmaster-migrate-"
)

func execMigrationRunner() error {
	if err := secureDir("/root"); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("/root", migrationRunnerPrefix)
	if err != nil {
		return err
	}
	bin := filepath.Join(dir, "jarmaster")
	defer removeMigrationRunner(bin)

	src, err := os.Open("/proc/self/exe")
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(bin, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	if copyErr == nil {
		copyErr = dst.Sync()
	}
	if err := errors.Join(copyErr, dst.Close()); err != nil {
		return fmt.Errorf("准备迁移程序失败: %w", err)
	}
	if err := syncDir(dir); err != nil {
		return err
	}
	if err := syncDir("/root"); err != nil {
		return err
	}
	if err := os.Chdir("/"); err != nil {
		return err
	}
	// Replace this process so no copy of the migration CLI keeps using the old executable.
	return syscall.Exec(bin, []string{bin, "migrate", migrationRunnerArg}, os.Environ())
}

func removeMigrationRunner(bin string) {
	_ = os.Remove(bin)
	_ = os.Remove(filepath.Dir(bin))
}

func runAutomaticMigration() error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(bin)
	if filepath.Dir(dir) != "/root" || !strings.HasPrefix(filepath.Base(dir), migrationRunnerPrefix) || filepath.Base(bin) != "jarmaster" {
		return errors.New(usage)
	}
	keepRunner := false
	defer func() {
		if keepRunner {
			fmt.Fprintf(os.Stderr, "迁移程序已保留，可查看状态: %s migrate status\n", bin)
		} else {
			removeMigrationRunner(bin)
		}
	}()

	if err := checkNewMigration(); err != nil {
		return err
	}
	plan, err := discover(defaultTarget)
	if plan != nil {
		plan.print()
	}
	if err != nil {
		return err
	}
	fmt.Print("请暂停外部写入。确认可以停机并迁移请输入 y [默认取消]: ")
	answer := bufio.NewScanner(os.Stdin)
	if !answer.Scan() || !strings.EqualFold(strings.TrimSpace(answer.Text()), "y") {
		if err := answer.Err(); err != nil {
			return err
		}
		fmt.Println("已取消迁移。")
		return nil
	}

	release, err := maintenance.Exclusive()
	if err != nil {
		return err
	}
	defer release()
	if err := checkNewMigration(); err != nil {
		return err
	}
	current, err := discover(defaultTarget)
	if err != nil {
		return err
	}
	slices.Sort(current.External)
	if !slices.Equal(plan.External, current.External) ||
		!slices.EqualFunc(plan.Moves, current.Moves, func(a, b move) bool {
			return a.From == b.From && a.To == b.To && a.Device == b.Device && a.Inode == b.Inode
		}) ||
		!slices.EqualFunc(plan.Services, current.Services, func(a, b service) bool {
			return a.Name == b.Name
		}) {
		return errors.New("等待确认期间迁移范围发生变化，请重新执行 jarmaster migrate")
	}

	t, err := beginMigration(current)
	keepRunner = t != nil
	if err != nil {
		return err
	}
	t.allowCallerCWD = true
	fmt.Printf("开始停机迁移。若迁移被中断，可运行 %s migrate status 查看状态。\n", bin)
	err = t.stage()
	if err == nil {
		err = t.commit()
	}
	if err == nil {
		keepRunner = false
		return nil
	}
	if t.Phase == committed {
		return fmt.Errorf("迁移已进入提交阶段，请检查目标服务，旧副本已保留: %w", err)
	}
	fmt.Fprintf(os.Stderr, "迁移失败，正在恢复旧安装: %v\n", err)
	if rollbackErr := t.rollback(); rollbackErr != nil {
		return errors.Join(err, fmt.Errorf("自动回滚未完成: %w", rollbackErr))
	}
	keepRunner = false
	return fmt.Errorf("迁移失败，已自动回滚并恢复旧安装: %w", err)
}

func migrationCallerPIDs() []int {
	var callers []int
	for pid := os.Getppid(); pid > 1 && !slices.Contains(callers, pid); {
		callers = append(callers, pid)
		status, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
		if err != nil {
			break
		}
		pid = 0
		for line := range strings.SplitSeq(string(status), "\n") {
			if parent, ok := strings.CutPrefix(line, "PPid:"); ok {
				pid, _ = strconv.Atoi(strings.TrimSpace(parent))
				break
			}
		}
	}
	return callers
}
