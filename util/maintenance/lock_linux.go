package maintenance

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

const Hold = "/var/lib/jarmaster-migration/hold"

func Check() error {
	if _, err := os.Stat(Hold); err == nil {
		return errors.New("JarMaster 正在迁移，请先执行 migrate status")
	} else if !os.IsNotExist(err) && os.Geteuid() == 0 {
		return err
	}
	return nil
}

// Job keeps the migration from stopping services in the middle of a job.
func Job() (func(), error) {
	if os.Geteuid() != 0 {
		return func() {}, nil
	}
	release, err := lock(unix.LOCK_SH)
	if err != nil {
		return nil, err
	}
	if err := Check(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func Exclusive() (func(), error) { return lock(unix.LOCK_EX) }

func lock(kind int) (func(), error) {
	const dir = "/run/jarmaster-migration"
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	var info unix.Stat_t
	if err := unix.Lstat(dir, &info); err != nil {
		return nil, err
	}
	if info.Uid != 0 || info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Mode&0077 != 0 {
		return nil, fmt.Errorf("迁移锁目录权限不安全: %s", dir)
	}
	fd, err := unix.Open(dir+"/jobs.lock", unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(fd, kind|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errors.New("迁移或管理任务正在运行，请稍后重试")
		}
		return nil, err
	}
	return func() { _ = unix.Close(fd) }, nil
}
