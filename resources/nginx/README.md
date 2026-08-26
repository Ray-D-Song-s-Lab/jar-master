# Nginx 安装包约定

Linux 与 Windows 使用两套完全不同的安装包，安装时按运行时 `GOOS-GOARCH` 选择：

| 文件名 | 平台 | 形式 |
|--------|------|------|
| `linux-amd64.tar.gz` | Linux x86_64 | chroot 发行包（Debian 12 rootfs + `install.sh`） |
| `windows-amd64.zip` | Windows x86_64 | nginx.org 官方 Windows 构建 |

`linux-arm64` 不提供自动安装：chroot 发行包只构建 amd64，页面会提示改用外部 Nginx。

两个包都由下面的命令下载并校验：

```bash
task fetch-db-res -- --only=nginx
```

## Linux：chroot-nginx

`linux-amd64.tar.gz` 来自 [Ray-D-Song/chroot-nginx](https://github.com/Ray-D-Song/chroot-nginx) 的 Release（当前 `v0.1.1`，nginx 1.30.4，约 55 MB），按 Release 的 `SHA256SUMS` 校验。

包内是完整的 Debian 12 rootfs，nginx 通过 chroot 运行，因此不依赖宿主机的 glibc 与 OpenSSL 版本。安装由包内 `install.sh` 完成，默认落到：

| 宿主机路径 | chroot 内路径 | 用途 |
| --- | --- | --- |
| `/opt/chroot-nginx` | — | rootfs 与启动脚本 |
| `/etc/chroot-nginx/conf.d` | `/etc/nginx/conf.d` | 站点配置 |
| `/etc/chroot-nginx/certs` | `/etc/nginx/certs` | TLS 证书与私钥 |
| `/var/lib/chroot-nginx/www` | `/var/www/html` | 站点文件 |
| `/var/log/chroot-nginx` | `/var/log/nginx` | 访问与错误日志 |

注册的 systemd 单元是 `chroot-nginx`，其 `ExecReload` 会先在一次性 mount namespace 里跑 `nginx -t`，配置有错就拒绝重载而不会弄挂正在运行的 master。停止或重启时，长连接最多等待 3 秒便由 nginx 关闭。rootfs 里的 `/etc/nginx/nginx.conf` 属于发行包，每次安装都会重写，所有自定义配置都写进 `conf.d`。

默认站点使用不带主机地址的 `listen PORT;`，即监听所有 IPv4 网卡。若只需本机访问，请在站点配置中明确写入 `listen 127.0.0.1:PORT;`，并通过防火墙限制对外访问。

master 进程在 chroot 内以 root 运行、worker 降权到 `chroot-nginx` 用户：绑定 80/443 需要 `CAP_NET_BIND_SERVICE`，而 CentOS 7 的 3.10 内核没有 ambient capabilities。

## Windows：nginx.org 官方构建

`windows-amd64.zip` 就是 [nginx.org](https://nginx.org/en/download.html) 的 `nginx-1.30.4.zip`（stable 分支，约 2.7 MB，与 chroot 包内的 nginx 同版本），sha256 写死在 `scripts/fetch-db-res.mjs` 里，因为 nginx.org 只发布 PGP 签名。

JarMaster 解压后剥离顶层的 `nginx-<version>/` 目录，并生成与 Linux 侧一致的布局：

- `<安装目录>/conf/nginx.conf`：每次安装重写，只做全局设置并 `include conf.d/*.conf;`
- `<安装目录>/conf/conf.d`：站点配置，首次安装种入 `default.conf`
- `<安装目录>/conf/certs`：TLS 证书
- `<安装目录>/html`、`<安装目录>/logs`：站点文件与日志

服务通过 WinSW 注册为 `jarmaster-nginx`，停止走 `nginx -s stop`，避免直接杀掉 master 后 worker 仍占着监听端口。官方 Windows 构建是单 worker、`select()` 模型，适合管理与轻量站点，不适合高并发。

## 按目标嵌入

`task build:windows` / `task build:linux-amd64` / `task build:linux-arm64` 在 `go build` 前生成 `resources/embed/`，只放入当前目标需要的包，两个 Nginx 包缺失时都只告警，构建出的二进制不含 Nginx 自动安装能力。
