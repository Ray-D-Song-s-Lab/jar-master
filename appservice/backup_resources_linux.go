package appservice

import (
	"bytes"
	"fmt"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/databaseutil"
	"jarmaster-go/util/taskexec"
	"os"
	"os/exec"
	"path/filepath"
)

// Legacy global mounts are repaired only when their inode matches a registered
// source. New helpers place all mounts in private namespaces.
func recoverBackupResources(engine string) error {
	kind := chrootdb.MySQL
	table := "MySQLBackupSet"
	cfg := configutil.GetMySQLBackupConfig()
	script := "chroot-mysql-pxb"
	point := "chroot-mysql-backup"
	if engine == "postgres" {
		kind = chrootdb.Postgres
		table = "PostgresBackupSet"
		cfg = configutil.GetPostgresBackupConfig()
		script = "chroot-pg-backup"
		point = "chroot-pg-backup"
	}
	helper := filepath.Join(kind.InstallPath(), "bin", script)
	data, err := os.ReadFile(helper)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Contains(data, []byte("JARMASTER_BACKUP_NS")) {
		return fmt.Errorf("%s 需要升级支持独立挂载恢复的 helper；请先安装备份 helper 补丁", helper)
	}
	root := filepath.Join(kind.InstallPath(), "rootfs")
	backup := absoluteBackupDir(cfg.BackupDir)
	if err := os.MkdirAll(backup, 0700); err != nil {
		return err
	}
	target := filepath.Join(root, "mnt", point)
	if exec.Command("mountpoint", "-q", target).Run() == nil {
		c, err := databaseutil.GetConnection()
		if err != nil {
			return err
		}
		rows, err := c.Query("SELECT BackupDir FROM " + table)
		if err != nil {
			return err
		}
		sources := []string{backup}
		for rows.Next() {
			var p string
			if err = rows.Scan(&p); err != nil {
				rows.Close()
				return err
			}
			sources = append(sources, absoluteBackupDir(p))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		mounted, err := os.Stat(target)
		if err != nil {
			return err
		}
		matched := false
		for _, p := range sources {
			if info, e := os.Stat(p); e == nil && os.SameFile(mounted, info) {
				backup = p
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("unknown legacy backup mount at %s", target)
		}
	}
	args := []string{"--rootfs", root, "--data-dir", kind.DataPath(), "--credentials-file", kind.CredentialsFile(), "--backup-dir", backup}
	if engine == "postgres" {
		args = append(args, "--set-id", "recovery")
	}
	out, err := taskexec.Command(helper, append(args, "recover")...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("backup mount recovery: %w: %s", err, out)
	}
	return nil
}
