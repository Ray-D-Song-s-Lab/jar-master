# Linux /home 集中安装

安装目录必须是 root 管理的专用目录，推荐 `/home/jarmaster`。其他位置的新安装继续使用原来的组件默认目录。已有安装可按[停机迁移流程](#迁移已有安装)搬迁。

## 安装

先用 `findmnt --target /home` 和 `df -h / /home` 确认空间确实来自目标分区。程序所在分区需要可写、允许执行，并支持逐文件 SELinux 标签；不支持 NFS/CIFS、`noexec` 或固定 `context=` 的集中安装。不要为了安装程序全局关闭 SELinux 或放宽个人家目录权限。

在 SELinux 已启用的系统预装 `policycoreutils`、`policycoreutils-python-utils`（CentOS 7 为 `policycoreutils-python`），保证 `getenforce`、`semanage`、`restorecon`、`matchpathcon` 可用。

下载对应架构程序后执行：

```bash
sudo install -d -o root -g root -m 0755 /home/jarmaster
sudo install -o root -g root -m 0755 ./jarmaster-linux-amd64 /home/jarmaster/jarmaster-linux-amd64
cd /home/jarmaster
sudo ./jarmaster-linux-amd64 init
```

初始化会报告分区和剩余空间。如果与 `/` 同属一个分区，会提示 `/home` 路径不能增加可用容量。初始化成功后访问控制台；在支持自动安装组件的平台，安装弹窗与 CLI 留空的路径都使用以下布局：

| 内容 | 相对于程序所在目录的位置 |
| --- | --- |
| 组件程序、rootfs、JRE | `run/components/<组件>/` |
| 数据（含 PG WAL 归档） | `run/data/<组件>/` |
| 配置、证书、凭据 | `run/conf/<组件>/` |
| 日志 | `run/logs/` |
| 数据库备份 | `run/backups/<数据库>/` |

MySQL 和 PG 仍在各自支持的平台、架构上工作；集中布局不会增加组件原本不支持的架构。服务定义、部署服务启动脚本和 systemd 的系统元数据仍位于系统目录。

`run/install-layout.json` 记录布局版本与绝对目录。升级时保留此文件与整个 `run`，在原位置替换 root 所有的程序并执行初始化。已有安装通过迁移命令生成此文件。发现同名服务属于其他位置时会拒绝接管。

## 迁移已有安装

首版面向 Ubuntu 24.04 和 AlmaLinux 9 上的 `/opt/jarmaster` 标准安装。先在原位置升级并重启到带迁移功能的版本，再把同一个程序复制到专用目录外，例如 `/root/jarmaster-migrate`。需要 `rsync`、systemd、独立且持久挂载的 `/home`，以及充足的目标空间。迁移程序应从 `/opt/jarmaster` 和目标目录之外运行。

```bash
cd /root
./jarmaster-migrate migrate plan --target /home/jarmaster
# 确认预检输出后停止外部应用、数据库客户端及运维脚本的写入
./jarmaster-migrate migrate apply --target /home/jarmaster --confirm-downtime
./jarmaster-migrate migrate status
./jarmaster-migrate migrate commit
```

`apply` 停止服务、复制和验证数据，随后保持停机。目标中会保留管理数据库、部署文件和已有备份链。预检会列出留在原地的自定义目录，遇到无法安全保留的服务覆盖、活动 PG 外部表空间或未知路径依赖会停止。复制和校验时间随数据量增长。停机期间保留 `/var/lib/jarmaster-migration` 中的迁移记录，重启后可用 `status` 查看阶段。

提交前遇到故障可运行 `./jarmaster-migrate migrate rollback` 恢复旧服务。提交后从新路径启动服务，旧副本继续保留。确认业务可用、历史备份可恢复、增量备份能继续后，再执行 `./jarmaster-migrate migrate cleanup --confirm-delete` 回收根分区空间。

迁移验收在可销毁的虚拟机上执行 `sudo -E bash scripts/headless-test/run-linux.sh --layout migration --platform ubuntu --keep`。AlmaLinux 9 使用 `--platform alma9` 且保持 SELinux Enforcing。Actions 的 `migration` 输入使用 `jarmaster-ubuntu2404-migration` 和 `jarmaster-alma9-selinux` Runner。测试保留目标实例以便重启验证，完成后销毁测试虚拟机。

## 权限、重装与卸载

只对本次安装的专用目录注册持久化 SELinux 文件标签规则。程序被替换后重新应用对应标签，普通启动不会递归扫描数据库和历史备份。工具缺失、规则冲突、`ProtectHome` 或挂载限制都会显示具体错误。

数据目录由组件账户使用；凭据与含密码配置限制为 root 可读写。组件安装记录保存在持久化配置目录的 `.install-layout-<服务名>` 中。普通组件卸载只删除运行环境，保留数据、配置、凭据及安装记录；显式 `--purge-data` 才允许清空记录中匹配的数据。重装时沿用原路径和凭据，不会重新设置已有数据库密码。

## 验收及发布门槛

本地检查：`go test ./...`、`pnpm --dir web check`、`pnpm --dir web build`；五个组件各执行 `bash tests/install-layout-test.sh`。root 所有权初始化用 `sudo env "PATH=$PATH" go test ./util/installlayout -run TestInitializeHomeProcess -count=1 -v` 验证，该测试使用假的服务和标签命令，不修改主机策略。

在可丢弃的 Ubuntu/AlmaLinux 9 虚拟机上执行 Headless。测试拒绝覆盖已有同名服务。构建需提供原有 `DEFAULT_PWD`，不得为绕过构建加入占位密码。

```bash
sudo -E bash scripts/headless-test/run-linux.sh --platform ubuntu --layout home --binary build/jarmaster-linux-amd64
```

AlmaLinux 9 验收要求 `getenforce` 为 `Enforcing`，且 `/home` 是独立、可执行的本地文件系统。工作流的 `selinux_home` 输入需要标签为 `jarmaster-alma9-selinux` 的专用自建 Runner；不能以普通 Ubuntu CI 代替。

需要重启机器验证时，给上述命令加 `--keep`，记录输出的安装目录、服务和端口；在虚拟机上重新应用该专用目录的标签后重启，验证所有服务可用、测试数据仍在，以及数据库备份和恢复继续通过。`--keep` 会保留服务和数据，只适用于可销毁的测试虚拟机；验收完成后销毁该虚拟机。

发布顺序：五个组件的新包分别完成安装/重装/卸载及 SELinux 验收，发布不可变版本与 SHA256SUMS；再更新 JarMaster 的组件下载版本，重新构建并完成 Ubuntu 两种布局、Windows 和 AlmaLinux Headless。旧组件包缺少 `install-layout.sh` 时，JarMaster 会明确拒绝 `/home` 安装，不能仅发布新的 JarMaster 二进制。

在 Enforcing、重启与真实备份恢复验证完成前，此功能不能视为已完成发布验收。集中存储不会自动扩容，也不保证备份增长永远不耗尽空间。
