# Percona XtraBackup 安装包约定

本目录存放 Linux amd64 的 Percona XtraBackup 压缩包，供 JarMaster MySQL 物理备份使用。

| 文件名 | 平台 |
|--------|------|
| `linux-amd64.tar.gz` | Linux x86_64 |

## 获取

```bash
node scripts/fetch-xtrabackup-res.mjs
```

或从 [Percona XtraBackup 下载页](https://www.percona.com/downloads/percona-xtrabackup/) 下载 **8.4.x** 与 MySQL 8.4 对齐的 `Linux x86_64` minimal 包，重命名为 `linux-amd64.tar.gz` 放入本目录。

解压后 JarMaster 使用 `run/tools/percona-xtrabackup/xtrabackup`（或 `bin/xtrabackup`）。
