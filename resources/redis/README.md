# Redis 安装包约定

将以下压缩包放入本目录，随应用 `go:embed resources/*` 一并打包。安装时按运行时 `GOOS-GOARCH` 选择对应文件：

| 文件名 | 平台 |
|--------|------|
| `linux-amd64.zip` | Linux x86_64 |
| `linux-arm64.zip` | Linux aarch64 / arm64 |
| `windows-amd64.zip` | Windows x86_64 |

当前支持自动安装的目标：`linux-amd64`、`linux-arm64`、`windows-amd64`。

## zip 内容要求

- **Linux**：包含可执行文件 `redis-server`（可在顶层或 `bin/` 等子目录）
- **Windows**：包含 `redis-server.exe`；若为 msys2 构建，需附带同目录下的 `msys-*.dll`

安装后解压到 `run/components/redis/`，二进制位于 `run/components/redis/bin/`。

## 当前包来源（已放入本目录）

| 文件 | 版本 | 来源 |
|------|------|------|
| `linux-amd64.zip` | Redis 8.8.1 | 官方 Docker 镜像 `redis:8.8.1`（`linux/amd64`，glibc）提取的 `redis-server` |
| `linux-arm64.zip` | Redis 8.8.1 | 官方 Docker 镜像 `redis:8.8.1`（`linux/arm64`，glibc）提取的 `redis-server` |
| `windows-amd64.zip` | Redis 8.8.1 | [redis-windows/redis-windows](https://github.com/redis-windows/redis-windows/releases/tag/8.8.1) 的 `Redis-8.8.1-Windows-x64-msys2.zip`（精简为 exe + 依赖 dll） |

说明：

- 官方 Redis **不提供** Windows 预编译包，Windows 使用社区维护构建。
- Linux 官方通常只提供源码；本仓库的 Linux zip 从官方 Docker 镜像按架构提取，依赖目标机上的 glibc / libssl / libcrypto / libz / libzstd（常见发行版一般自带）。
- **不要**在 arm64 机器上使用 amd64 包，反之亦然。
