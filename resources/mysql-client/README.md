# MySQL 客户端工具（Windows）

本目录存放 Windows amd64 的 MySQL 客户端 zip，供 mysqldump / mysql / mysqlbinlog 备份与恢复使用。

| 文件名 | 平台 |
|--------|------|
| `windows-amd64.zip` | Windows x86_64 |

## 内容

zip 根目录应包含：

- `mysqldump.exe`
- `mysql.exe`
- `mysqlbinlog.exe`
- `libcrypto-3-x64.dll`
- `libssl-3-x64.dll`

可从 MySQL Community Server 8.4 Windows 安装包中提取 `bin` 目录下上述文件并打包。两个 OpenSSL DLL 是客户端运行时依赖。

JarMaster 解压到 `run/tools/mysql-client/`。
