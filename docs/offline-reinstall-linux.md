# Linux 离线卸载旧服务并重装到 /data/jarmaster

这份操作说明适用于独立挂载 `/data` 的 Rocky Linux 9 x86_64 服务器，旧程序在 `/data/jarmaster-linux-amd64`，四个中间件使用默认的 `/opt/chroot-*` 路径。以下命令以 root 身份执行。在未投产、没有业务数据的机器上可以直接选择彻底卸载。脚本不创建备份。

## 1. 准备正式版

在联网电脑上从同一份 [GitHub Release](https://github.com/Ray-D-Song-s-Lab/jar-master/releases) 下载 `jarmaster-linux-amd64`、`uninstall-legacy-linux.sh` 和 `SHA256SUMS`，传到现场服务器的 `/root/`。不要覆盖旧程序。现场无需外网、Python、rsync 或原来的组件安装包。

```bash
cd /root
sha256sum -c --ignore-missing SHA256SUMS
findmnt --mountpoint /data -o TARGET,SOURCE,FSTYPE,OPTIONS
df -hT / /data
```

确认程序和脚本都显示 `OK`，且 `/data` 是预期的数据盘，开机自动挂载并允许写入和执行。

## 2. 卸载旧服务

先预览彻底卸载会处理的服务、挂载和文件。此步骤只读。

```bash
bash /root/uninstall-legacy-linux.sh --check --purge
```

脚本核对 `jarmaster`、两个可能存在的 `jarmaster-backup-{mysql,postgres}` 服务以及 `chroot-nginx`、`chroot-rabbitmq`、`chroot-redis` 和 `chroot-pg`。未安装的服务跳过。遇到同名新实例、其他组件路径或未知挂载时会中止。RabbitMQ 的数据、配置和日志绑定挂载会先核对实际来源再解除。

**以下两种操作只选一种。** 对于只安装了中间件、可以清空旧环境的机器，确认预览列表中的内容都可删除后执行以下命令。

```bash
bash /root/uninstall-legacy-linux.sh --apply --purge
```

该命令停止并注销匹配的服务，移除组件运行环境、对应的数据、配置、证书、凭据和日志，并删除已确认属于旧安装的 **整个 `/data/run` 和 `/data/jarmaster-linux-amd64`**。删除不可撤销。若只需要卸载服务和组件运行环境，改用 `bash /root/uninstall-legacy-linux.sh --apply`，保留独立数据目录、配置和旧管理程序。

如果脚本中止，按错误提示核查对应服务或挂载，不要直接递归删除 chroot 目录。尤其注意 `/opt/chroot-rabbitmq/rootfs/var/lib/rabbitmq` 的绑定挂载。

## 3. 安装正式版

在未占用的新目录安装，避免继承旧路径。先确认目录不存在，已有目录请核对内容后选择其他专用目录。

```bash
(
  set -eu
  findmnt --mountpoint /data
  mkdir -m 0755 /data/jarmaster
  cd /data/jarmaster
  install -o root -g root -m 0700 /root/jarmaster-linux-amd64 ./jarmaster-linux-amd64
  ./jarmaster-linux-amd64 cli-version
  ./jarmaster-linux-amd64 init
  cat run/install-layout.json
  df -hT . run
)
```

确认输出有“集中存储已启用”，布局记录为 `{"version":1,"root":"/data/jarmaster"}`。如出现“沿用旧布局”，先停止后续安装。登录控制台，修改管理密码，安装 PostgreSQL、Redis、RabbitMQ 和 Nginx。路径使用默认值，组件密码可以分别设置。

## 4. 验收

```bash
cd /data/jarmaster
systemctl show jarmaster chroot-pg chroot-redis chroot-rabbitmq chroot-nginx -p Id -p ActiveState -p ExecStart
df -hT / /data run/components run/data run/conf run/logs
findmnt -T run/components/rabbitmq/rootfs/var/lib/rabbitmq
stat -c '%a %U %n' run/install-layout.json run/resources/application*.yml
```

确认服务均已启动，程序路径在新安装目录内，组件和数据所在设备与 `/data` 相同。布局记录和两个配置文件应归 root 所有，权限为 `600`。systemd 服务定义和系统日志仍会使用系统盘。
