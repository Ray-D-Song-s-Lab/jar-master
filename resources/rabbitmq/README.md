# RabbitMQ 安装包约定

Linux amd64 使用 [chroot-rabbitmq](https://github.com/Ray-D-Song/chroot-rabbitmq) `v0.1.2` 发行包（RabbitMQ 4.2.0，默认启用 `rabbitmq_delayed_message_exchange`）。执行：

```bash
task fetch-db-res -- --only=rabbitmq
```

包通过 Release 的 `SHA256SUMS` 校验并写入 `linux-amd64.tar.gz`。JarMaster 调用包内安装器，默认使用 `/opt/chroot-rabbitmq` 及独立数据、配置、日志目录；应用可使用 `x-delayed-message` 与 `x-delay` 延迟投递。旧 Linux `jarmaster-rabbitmq` 实例不会自动迁移或停止，需先备份 definitions/数据并手动处理端口占用。

Windows 保留原生 RabbitMQ 安装路径；将 `windows-amd64.zip` 放入本目录后，Windows 发行二进制才会嵌入它：

| 文件名 | 平台 |
|--------|------|
| `windows-amd64.zip` | Windows x86_64 |

## Windows zip 内容要求

```
erlang/                              # OTP 运行时（Linux：RPM 解包；Windows：官方 ZIP）
rabbitmq_server-4.2.0/               # RabbitMQ generic-unix / Windows 包
plugins/rabbitmq_delayed_message_exchange-4.2.0.ez
```

Windows 安装后解压到 `run/components/rabbitmq/`，并自动启用 **延时消息插件** `rabbitmq_delayed_message_exchange`。

## 构建命令

```bash
# 仅 Windows 包（本机 Node）
task build-rabbitmq-res:windows
```

版本与下载源见 `scripts/build-rabbitmq-res/manifest.json`（RabbitMQ **4.2.0** + 插件 **4.2.0**）。

Windows zip 被 `.gitignore` 忽略，需本地构建。

Linux chroot 安装默认让 AMQP 监听所有网卡（`0.0.0.0`）；如只需本机访问，可在安装界面将绑定地址改为 `127.0.0.1`，生产环境必须配合防火墙限制来源。

## 按目标嵌入

使用 `task build:windows` 时会校验 `resources/rabbitmq/windows-amd64.zip` 并在 `go build` 前生成 `resources/embed/`。Linux amd64 构建则嵌入已校验的 `linux-amd64.tar.gz`；linux-arm64 不提供内置 RabbitMQ 自动安装。

暂存目录只包含当前目标需要的资源；开发模式仍直接使用 `resources/` 目录。
