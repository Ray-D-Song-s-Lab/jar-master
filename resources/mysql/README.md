# MySQL 安装包约定

本目录只存放一个文件：

| 文件名 | 平台 |
|--------|------|
| `linux-amd64.tar.gz` | Linux x86_64 |

MySQL 自动安装**只支持 `linux-amd64`**。其他目标平台构建时不会嵌入该包，页面上的安装按钮也会被禁用。

## 获取安装包

```bash
task fetch-db-res -- --only=mysql
```

脚本从 [Ray-D-Song/chroot-mysql](https://github.com/Ray-D-Song/chroot-mysql) 的 Release 下载 `chroot-mysql-<tag>-linux-amd64.tar.gz`，用同一 Release 的 `SHA256SUMS` 校验后改名写入本目录。默认 tag 写在 `scripts/fetch-db-res.mjs` 顶部，可用 `--mysql-tag=v0.1.1` 覆盖；私有仓库或触发限流时设置 `GITHUB_TOKEN` 环境变量。

当前默认版本：`v0.1.11`（MySQL Community Server 8.4.11、Percona XtraBackup 8.4，Debian 12 bookworm chroot 运行环境）。v0.1.5 起 `install.sh` 支持 `--password` 或环境变量 `CHROOT_MYSQL_PASSWORD` 指定新实例 root 密码。

## 包内容

上游用 `tar --numeric-owner -czf` 打包，顶层是带版本号的目录：

```
chroot-mysql-v0.1.11-linux-amd64/
  install.sh uninstall.sh status.sh README.md manifest.json
  bin/chroot-mysql-run
  bin/chroot-mysql-pxb
  systemd/chroot-mysql.service.in
  rootfs/            # Debian 12 + MySQL 8.4，含 usr/sbin/mysqld
```

JarMaster 解包后执行其中的 `install.sh`，参数为 `--prefix`、`--data-dir`、`--port`、`--bind-address`、`--service-name`、`--credentials-file`；可选初始密码通过环境变量 `CHROOT_MYSQL_PASSWORD` 传入（不传则随机生成）。安装完成后只保留 `manifest.json`（用于显示版本），解包目录整个删除。

## 注意

- 该包会被 `.gitignore` 的 `linux-*` 规则忽略，不进入版本库。
- 嵌入后 `linux-amd64` 产物会显著变大；不需要数据库自动安装就不要执行 `task fetch-db-res`，构建脚本在缺包时只提示、不失败。
- 安装需要 root 权限与可用的 systemd。
