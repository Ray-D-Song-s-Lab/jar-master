# RabbitMQ 安装包约定

将以下压缩包放入本目录。构建发行二进制时，仅当前 `GOOS-GOARCH` 对应的包会被暂存并嵌入；安装时按运行时 `GOOS-GOARCH` 选择对应文件：

| 文件名 | 平台 |
|--------|------|
| `linux-amd64.zip` | Linux x86_64 |
| `linux-arm64.zip` | Linux aarch64 / arm64 |
| `windows-amd64.zip` | Windows x86_64 |

## zip 内容要求

```
erlang/                              # OTP 运行时（Linux：RPM 解包；Windows：官方 ZIP）
rabbitmq_server-4.2.0/               # RabbitMQ generic-unix / Windows 包
plugins/rabbitmq_delayed_message_exchange-4.2.0.ez
```

安装后解压到 `run/components/rabbitmq/`，并自动启用 **延时消息插件** `rabbitmq_delayed_message_exchange`。

## 构建命令

```bash
# 全部（Windows 本机 + Linux 需 Podman）
task build-rabbitmq-res

# 仅 Windows 包（本机 Node）
task build-rabbitmq-res:windows

# 仅 Linux 包（Podman 容器内 rpm2cpio）
task build-rabbitmq-res:linux
```

版本与下载源见 `scripts/build-rabbitmq-res/manifest.json`（RabbitMQ **4.2.0** + 插件 **4.2.0**）。

插件 `.ez` 位于 `resources/rabbitmq/plugins/`，可提交到 Git；平台 zip 被 `.gitignore` 忽略，需本地构建。

## 按目标嵌入

使用 `task build:windows`、`task build:linux-amd64` 或 `task build:linux-arm64` 构建发行包时，会校验当前目标的 `resources/rabbitmq/<target>.zip` 以及对应 Redis 包是否存在，并在 `go build` 前生成 `resources/embed/`。

暂存目录只包含当前目标的 RabbitMQ、Redis zip；其他平台 zip 不会进入该发行二进制。开发模式仍直接使用 `resources/` 目录，便于调试全部平台包。
