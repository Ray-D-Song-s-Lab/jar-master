// Package chrootredis installs the chroot-packaged Redis bundle produced by
// Ray-D-Song/chroot-redis. The bundle is driven by the same install.sh contract
// as the database bundles, so the install itself is a chrootdb.Kind; this
// package only adds what is specific to Redis: the managed redis.conf and the
// legacy service left behind by the previous zip-based installer.
package chrootredis

import (
	"fmt"
	"jarmaster-go/component/chrootbundle"
	"jarmaster-go/component/chrootdb"
	"jarmaster-go/util/configutil"
	"path/filepath"
)

// Kind describes the chroot-redis bundle.
//
// ListenDefault stays on loopback although upstream defaults to 0.0.0.0: the
// zip installer this replaces wrote "bind 127.0.0.1", and an upgrade must not
// silently expose an existing instance to the network.
var Kind = chrootdb.Kind{
	Bundle: chrootbundle.Bundle{
		Name:             "redis",
		Label:            "Redis",
		ServiceName:      "chroot-redis",
		EngineVersionKey: "redis_package_version",
	},
	Section:         configutil.RedisSection,
	DefaultPrefix:   "/opt/chroot-redis",
	DefaultDataDir:  "/var/lib/chroot-redis/data",
	CredentialsPath: "/etc/chroot-redis/credentials",
	DefaultPort:     "6379",
	DefaultUser:     "default",
	ListenFlag:      "--bind",
	ListenDefault:   "127.0.0.1",
	ConfDirFlag:     "--conf-dir",
	DefaultConfDir:  "/etc/chroot-redis/conf",
	RootfsProbe:     "usr/bin/redis-server",
	CredPasswordKey: "REDIS_PASSWORD",
	PasswordEnvKey:  "CHROOT_REDIS_PASSWORD",
}

// ConfPath returns the redis.conf the bundle bind mounts into the rootfs.
func ConfPath() string {
	return filepath.Join(Kind.DefaultConfDir, "redis.conf")
}

// ValidatePassword rejects passwords the bundle cannot carry. The value ends up
// in a redis.conf "requirepass" directive and in a KEY=VALUE credentials file,
// neither of which quotes it.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("密码长度至少 8 位")
	}
	for _, r := range password {
		switch {
		case r < 0x21 || r > 0x7E:
			return fmt.Errorf("密码只能包含可见 ASCII 字符，且不能含空格")
		case r == '"' || r == '\'' || r == '\\' || r == '#':
			return fmt.Errorf("密码不能包含 \" ' \\ # 字符")
		}
	}
	return nil
}
