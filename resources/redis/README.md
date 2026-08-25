# Redis 安装包约定

Linux 与 Windows 使用两套完全不同的安装包，安装时按运行时 `GOOS-GOARCH` 选择：

| 文件名 | 平台 | 形式 |
|--------|------|------|
| `linux-amd64.tar.gz` | Linux x86_64 | chroot 发行包（Debian 12 rootfs + `install.sh`） |
| `windows-amd64.zip` | Windows x86_64 | msys2 构建的 `redis-server.exe` |

`linux-arm64` 不再提供自动安装：chroot 发行包只构建 amd64，页面会提示改用外部 Redis。

## Linux：chroot-redis

`linux-amd64.tar.gz` 来自 [Ray-D-Song/chroot-redis](https://github.com/Ray-D-Song/chroot-redis) 的 Release（当前 `v0.1.5`，约 65 MB），执行下面的命令下载并按 Release 的 `SHA256SUMS` 校验：

```bash
task fetch-db-res -- --only=redis
```

包内是完整的 Debian 12 rootfs，Redis 通过 chroot 运行，因此不依赖宿主机的 glibc 与 OpenSSL 版本——这正是替换旧 zip 包的原因：旧包直接从官方 Docker 镜像提取 `redis-server`，要求宿主 glibc ≥ 2.38，Ubuntu 22.04、Debian 12、RHEL 8/9 都跑不起来。

安装由包内 `install.sh` 完成，默认落到 `/opt/chroot-redis`（rootfs）、`/var/lib/chroot-redis/data`（数据）、`/etc/chroot-redis/conf`（配置）、`/etc/chroot-redis/credentials`（凭据），注册的 systemd 单元是 `chroot-redis`。JarMaster 默认传 `--bind 0.0.0.0`，也可在安装时指定更窄的绑定地址；v0.1.5 起可选初始密码通过环境变量 `CHROOT_REDIS_PASSWORD` 传入。默认对外监听时必须配合防火墙限制来源地址。

## Windows：msys2 构建

`windows-amd64.zip` 需包含 `redis-server.exe` 以及同目录的 `msys-*.dll`，当前包为 Redis 8.8.1，取自 [redis-windows/redis-windows](https://github.com/redis-windows/redis-windows/releases/tag/8.8.1) 的 `Redis-8.8.1-Windows-x64-msys2.zip`（精简为 exe + 依赖 dll）。官方 Redis 不提供 Windows 预编译包，只能用社区构建。安装后解压到 `run/components/redis/bin/`，服务名 `jarmaster-redis`。

## 按目标嵌入

`task build:windows` / `task build:linux-amd64` / `task build:linux-arm64` 在 `go build` 前生成 `resources/embed/`，只放入当前目标需要的包：

- `windows-amd64`：必须存在 `windows-amd64.zip`，缺失即构建失败。
- `linux-amd64`：`linux-amd64.tar.gz` 缺失只告警，构建出的二进制不含 Redis 自动安装能力。
- `linux-arm64`：不含任何 Redis 安装包。
