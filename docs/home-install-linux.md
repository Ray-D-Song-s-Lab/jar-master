# Linux 跟随安装目录的集中存储

Linux 全新安装时，JarMaster 默认把组件、配置和业务数据放在**可执行文件所在目录的 `run/` 下**。例如程序放在 `/data/jarmaster` 时，PostgreSQL 的默认数据目录是 `/data/jarmaster/run/data/postgres`。放在 `/home/jarmaster`、`/opt/jarmaster`、`/srv/apps/jarmaster` 等专用目录时规则相同。安装表单、CLI 或已有配置中明确指定的路径优先。Windows 的存储方式保持不变。

## 全新安装

先执行 `findmnt --target /data` 和 `df -hT / /data`，确认目标磁盘实际已挂载且有足够空间。使用 root 管理的专用目录，安装程序、安装目录及父目录均不能允许组或其他用户写入。路径仅用 ASCII 字母、数字、点、下划线、连字符和目录分隔符。不要直接放在 `/`、`/home`、`/opt` 等共享系统目录。程序所在分区需要可写、允许执行，并支持逐文件 SELinux 标签。不支持 NFS/CIFS、`noexec` 或固定 `context=` 的集中安装。不要为了安装程序全局关闭 SELinux 或放宽个人家目录权限。

SELinux 启用时，JarMaster 优先使用系统的 `semanage`、`restorecon` 和 `matchpathcon`。Linux amd64 发行包内置兼容程序，可以通过系统已有的 `libsemanage` 和 `libselinux` 执行缺少的命令。离线服务器具有兼容的运行库时，只需上传 JarMaster 二进制。其他构建请预装相应系统工具。

将对应架构的离线程序传到服务器后，例如在独立的 `/data` 数据盘上安装 Linux amd64 版本，可以执行以下命令。目标目录应为空。

```bash
sudo install -d -o root -g root -m 0755 /data/jarmaster
sudo install -o root -g root -m 0700 ./jarmaster-linux-amd64 /data/jarmaster/jarmaster-linux-amd64
cd /data/jarmaster
sudo ./jarmaster-linux-amd64 init
sudo cat run/install-layout.json
df -hT . run
```

初始化应提示“集中存储已启用”，报告实际分区和剩余容量。确认布局记录中的 `root` 与程序所在目录一致。如果安装目录与 `/` 同属一个文件系统，业务数据仍占用根分区。初始化成功后访问控制台安装所需组件。安装路径留空时使用以下默认位置。

| 内容 | 相对于程序所在目录的位置 |
| --- | --- |
| 组件程序、rootfs、JRE | `run/components/<组件>/` |
| 数据（含 PG WAL 归档） | `run/data/<组件>/` |
| 配置、证书、凭据 | `run/conf/<组件>/` |
| 日志 | `run/logs/` |
| 数据库备份 | `run/backups/<数据库>/` |

MySQL 和 PG 仍在各自支持的平台、架构上工作；集中布局不会增加组件原本不支持的架构。服务定义、部署服务启动脚本和 systemd 的系统元数据仍位于系统目录。

`run/install-layout.json` 记录布局版本与绝对目录。升级时保留此文件与整个 `run`，在原位置替换 root 所有的程序并执行初始化。已有安装通过迁移命令生成此文件。发现同名服务属于其他位置时会拒绝接管。

## 旧安装与全新重装

旧程序直接放在 `/data`、中间件在 `/opt` 时，可使用正式版附件 `uninstall-legacy-linux.sh`。未投产且没有业务数据的机器可直接选择彻底卸载。操作步骤见 [离线重装到 /data/jarmaster](offline-reinstall-linux.md)。

- 原位升级应保留整个 `run/`，包括已有的 `run/install-layout.json`。布局记录不能改名后搬到其他目录使用。
- 没有布局记录但已有非空 `run/` 或同位置的 JarMaster 服务时，初始化保留旧布局，防止升级后数据库指向空目录。其他位置的同名服务需要先卸载。初始化出现“沿用旧布局”时，如果本意是全新重装，先停止安装组件并检查目录及服务。
- 例如旧程序在 `/data/jarmaster-linux-amd64`，旧数据在 `/data/run`，可以在卸载旧服务后将新版安装到全新的 `/data/jarmaster/`。无需格式化数据盘、调整分区、绑定挂载或运行迁移命令。不要把旧 `run/` 或含旧路径的配置文件直接复制到新目录。
- 已投产的环境应先独立备份并验证需要保留的业务数据、配置、凭据和证书，停掉业务写入和备份任务。手动卸载时，先在旧版中卸载已部署的业务服务，然后在原程序所在目录执行 `sudo ./jarmaster-linux-amd64 stop` 和 `sudo ./jarmaster-linux-amd64 uninstall`。该命令卸载管理服务及其备份服务，**不会卸载中间件**。分别使用各组件对应版本的 `uninstall.sh`，核实安装路径并保留旧数据。不要在 chroot 内仍有挂载时递归删除其目录。
- 新组件安装完成后，检查控制台显示的实际路径以及 `df -hT run/components run/data run/logs` 的设备。按业务需要恢复备份，验证数据、访问、备份和重启后的服务状态，再处理旧副本。新目录不会自动继承以前的实例、密码和业务数据。

## 迁移已有安装

以下是独立的旧版停机迁移流程，仅用于迁往单独挂载的 `/home`。全新重装无需执行。支持 Ubuntu 24.04、AlmaLinux 9 和 CentOS 7 上的 `/opt/jarmaster` 标准安装。先在原位置升级并重启到带单命令迁移功能的版本。需要 `rsync`、systemd、独立且持久挂载的 `/home`，以及充足的目标空间。

```bash
cd /opt/jarmaster
sudo ./jarmaster migrate
```

命令先检查 `/home/jarmaster`、显示预计用量及留在原地的自定义路径。确认计划后，暂停外部应用、数据库客户端及运维脚本的写入，再输入 `y` 同意停机。程序会停止服务、复制并验证数据、切换目录，然后启动原来运行的服务。

提交前发生错误时，程序会自动尝试回滚。若进程中断或回滚未完成，从原目录和目标目录之外使用输出中的迁移程序路径执行 `migrate status`，再按阶段处理。提交后目标可能已有新写入，启动失败时应排查目标服务。

旧副本会保留到验收结束。确认业务可用、历史备份可恢复、增量备份能继续后，离开旧目录并删除旧副本以回收根分区空间。

```bash
cd /home/jarmaster
sudo ./jarmaster migrate cleanup --confirm-delete
```

迁移验收在可销毁的虚拟机上执行 `sudo -E bash scripts/headless-test/run-linux.sh --layout migration --platform ubuntu --keep`。AlmaLinux 9 使用 `--platform alma9` 且保持 SELinux Enforcing。Actions 的 `migration` 输入在 GitHub 托管的 Ubuntu Runner 上执行，`selinux_migration` 输入使用 `jarmaster-alma9-selinux` Runner。使用 `--keep` 可保留目标实例进行重启验证，完成后销毁测试虚拟机。

## 权限、重装与卸载

只为安装目录本身、程序、受管理的运行目录及组件路径注册持久化 SELinux 文件标签规则。程序被替换后重新应用对应标签，普通启动不会递归扫描数据库和历史备份。工具缺失、规则冲突、`ProtectHome` 或挂载限制都会显示具体错误。

数据目录由组件账户使用；凭据与含密码配置限制为 root 可读写。组件安装记录保存在持久化配置目录的 `.install-layout-<服务名>` 中。普通组件卸载只删除运行环境，保留数据、配置、凭据及安装记录。显式 `--purge-data` 才允许清空记录中匹配的数据。重装时沿用原路径和凭据，不会重新设置已有数据库密码。

## 验收及发布门槛

本地检查：`go test ./...`、`pnpm --dir web check`、`pnpm --dir web build`；五个组件各执行 `bash tests/install-layout-test.sh`。root 所有权初始化用 `sudo env "PATH=$PATH" go test ./util/installlayout -run TestInitializeLinuxProcess -count=1 -v` 验证，该测试覆盖 /home 和 /opt，使用假的服务和标签命令，不修改主机策略。

在可丢弃的 Ubuntu/AlmaLinux 9 虚拟机上执行 Headless。测试拒绝覆盖已有同名服务。构建需提供原有 `DEFAULT_PWD`，不得为绕过构建加入占位密码。

```bash
sudo -E bash scripts/headless-test/run-linux.sh --platform ubuntu --layout data --binary build/jarmaster-linux-amd64
```

AlmaLinux 9 验收要求 `getenforce` 为 `Enforcing`，且 `/home` 是独立、可执行的本地文件系统。工作流的 `selinux_home` 输入需要标签为 `jarmaster-alma9-selinux` 的专用自建 Runner；不能以普通 Ubuntu CI 代替。

需要重启机器验证时，给上述命令加 `--keep`，记录输出的安装目录、服务和端口；在虚拟机上重新应用该专用目录的标签后重启，验证所有服务可用、测试数据仍在，以及数据库备份和恢复继续通过。`--keep` 会保留服务和数据，只适用于可销毁的测试虚拟机；验收完成后销毁该虚拟机。

发布顺序：五个组件的新包分别完成安装/重装/卸载及 SELinux 验收，发布不可变版本与 SHA256SUMS；再更新 JarMaster 的组件下载版本，重新构建并完成 Ubuntu 旧布局与两种集中安装路径、Windows 和 AlmaLinux Headless。旧组件包缺少 `install-layout.sh` 时，JarMaster 会明确拒绝集中安装，不能仅发布新的 JarMaster 二进制。

在 Enforcing、重启与真实备份恢复验证完成前，此功能不能视为已完成发布验收。集中存储不会自动扩容，也不保证备份增长永远不耗尽空间。
