# JarMaster

JarMaster 是一个面向服务器的 Web 管理工具，用于部署和维护 Java Jar/War 应用，并集中提供 Redis、RabbitMQ、Nginx、文件、代理、防火墙、系统服务和 WebSSH 管理能力。

应用由 Go 后端和 React 管理界面组成。发布后的单个可执行文件内含前端与运行所需资源；首次启动时会在程序所在目录创建运行数据目录。

## 功能概览

- Jar 包和 War 包的上传、部署、启动、停止、替换、备份与恢复
- 主机状态查看、服务管理、WebSSH，以及设备分组管理
- Redis 与 RabbitMQ 的连接管理；支持为当前机器安装内置 Redis/RabbitMQ（受操作系统与架构限制）
- Nginx 配置及文件管理、静态站点部署和动态代理
- 系统文件、配置文件与静态文件的上传、下载、编辑、压缩和解压
- 防火墙规则管理，以及配置导入导出

## 系统要求

- Linux amd64、Linux arm64 或 Windows amd64
- Windows amd64、Linux amd64 发布包自带 Eclipse Temurin JRE 8 与 JRE 17，无需预装 Java。Linux arm64 当前需配置外部 Java。
- Linux 上以 `root` 身份运行（服务也会配置为 `root` 用户），以便管理服务、文件和防火墙。
- 运行账户应能访问待部署应用、Nginx 和系统服务所在的目录。

> 请勿在未经隔离的公网环境直接暴露管理端口。建议通过防火墙、反向代理、VPN 或内网访问控制保护 JarMaster。

## 快速开始（使用发布包）

1. 下载与目标平台匹配的可执行文件，并放到一个专用目录，例如 `/opt/jarmaster`。
2. 为 Linux 文件赋予执行权限：

   ```bash
   chmod +x jarmaster-linux-amd64
   ```

3. 初始化并启动系统服务：

   ```bash
   sudo ./jarmaster-linux-amd64 init
   ```

4. 默认访问地址为 `http://<服务器地址>:18555/`。初始登录账号为 `admin`，密码为 `abcd@1234`。**请在首次登录后立即修改密码。**

程序启动后会创建以下运行目录：

```text
run/
├── resources/                 # 解压的默认资源与配置
│   ├── application.yml         # 随应用提供的默认配置
│   └── application-custom.yml  # 用户覆盖配置；首次启动时自动生成
└── webapp/                    # React 管理界面及静态部署目录
    └── static/                # 通过“静态部署”上传的站点文件
├── components/
│   └── jre/                    # x64 平台 init 时解压的 JRE 8 与 JRE 17
```

升级发布包时，`application-custom.yml` 会被保留；默认配置和前端静态资源会更新。请备份 `run/` 下的重要运行数据后再升级。

## 配置

优先编辑 `run/resources/application-custom.yml`，不要直接修改 `application.yml`。应用会优先读取自定义配置，未设置的字段回退到默认配置；配置文件变更可被运行中的程序检测到。

下面是首次启动后可作为参考的配置：

```yaml
jarmaster:
  contextpath: /
  port: 18555
  username: admin
  password: 请替换为强密码
  backupcount: 5
  uploadcount: 10
  configFileExt: .yml,.properties,.xml
  watchFileMaxSize: 5
  logFileRoll: true
  logFileRollSize: 10
  logFilekeepFiles: 20
  sessionTTLHours: 24

redis:
  open: true
  host: localhost
  port: 6379
  user: ''
  password: ''

rabbitmq:
  open: true
  host: localhost
  port: 5672
  user: guest
  password: guest
  vhost: /
```

关键字段说明：

| 配置 | 说明 |
| --- | --- |
| `jarmaster.contextpath` | Web 服务的上下文路径；默认 `/`。部署在反向代理子路径时设置为例如 `/jarmaster`。 |
| `jarmaster.port` | HTTP 监听端口，默认 `18555`。 |
| `jarmaster.username` / `password` | 管理界面登录凭据。请务必修改默认值。 |
| `jarmaster.backupcount` | 部署备份的保留数量。 |
| `jarmaster.uploadcount` | 上传版本的保留数量。 |
| `jarmaster.sessionTTLHours` | 登录会话有效期（小时）。 |
| `redis.open` / `rabbitmq.open` | 是否启用对应的管理功能。 |
| `redis.*` / `rabbitmq.*` | 对应服务的连接地址和凭据。 |

如果将 `contextpath` 改为 `/jarmaster`，访问地址相应变为：

```text
http://<服务器地址>:18555/jarmaster/
```

## 安装为系统服务

在可执行文件所在目录运行服务控制命令。Linux 请使用 `sudo`：

```bash
sudo ./jarmaster-linux-amd64 init      # 注册（如需要）并确保服务已启动
sudo ./jarmaster-linux-amd64 install
sudo ./jarmaster-linux-amd64 start
sudo ./jarmaster-linux-amd64 status
sudo ./jarmaster-linux-amd64 restart
sudo ./jarmaster-linux-amd64 stop
sudo ./jarmaster-linux-amd64 uninstall
```

Windows 可以直接双击 `jarmaster-windows-amd64.exe`：接受 UAC 提示后会自动执行 `init`，成功时显示本机访问地址。也可在管理员终端执行 `jarmaster-windows-amd64.exe init`。服务名为 `jarmaster`，显示名为 `JarMaster Service`。

在 SELinux 为 Enforcing 的 Linux 发行版上，请勿从 `/home` 或 `/root` 目录注册服务；请将发布包放在 `/opt/jarmaster` 等系统目录。JarMaster 会在 `init` 或 `install` 前检测此冲突并提示迁移命令。

## 使用流程

1. 登录后先在“服务器监控”检查目标机器状态。
2. 在“Jar包部署”或“War包部署”创建项目，填写部署目录、服务名与端口等信息。
   默认使用内置 JRE 17；旧应用可选择内置 JRE 8。选择“自定义 Java 路径”时，可填写 JRE/JDK 目录或 `java` 可执行文件路径。
3. 上传构建产物并执行安装或替换启动；在项目详情中查看运行日志、备份和版本。
4. 需要外部访问时，在“动态代理”或 Nginx 管理中配置入口，并按需添加防火墙规则。
5. 通过“服务管理”“SSH终端”“文件管理”完成日常运维；执行命令或修改系统文件前请确认目标和权限。

## Redis 与 RabbitMQ

在管理界面中可以配置已有服务的连接信息。若发布包包含适用于当前平台的内置资源，也可以在相应页面执行安装。

RabbitMQ 也可以通过命令行安装，不启动 HTTP 服务：

```bash
sudo ./jarmaster-linux-amd64 install rabbitmq
```

该命令要求 `rabbitmq.open: true`，且只在受支持的操作系统与架构上可用。内置安装完成后会使用配置中的主机和端口；默认 AMQP 端口为 `5672`，管理控制台端口为 `15672`。

## 开发与构建

开发需要 Go `1.26.2`、Node.js 与 pnpm，以及 Task。

```bash
# 启动前端开发服务器（默认代理后端 http://localhost:18555）
task dev:web

# 构建前端后以前台方式启动 Go 服务
task dev

# 构建当前平台发布文件到 build/
task build

# 构建 Windows amd64、Linux amd64 与 Linux arm64 发布文件
task build:all

# 后端测试与前端静态检查
go test ./...
pnpm --dir web check
```

`task build` 会先构建前端，并将资源准备为可嵌入 Go 二进制的形式。内置 JRE 资源统一使用 `resources/jre/jre-{8|17}-{linux|windows}-amd64.tar.gz` 命名；只有在修改 RabbitMQ 安装包时才需要运行 `task build-rabbitmq-res`，该任务在 Linux 上依赖 Podman。

## 项目结构

```text
api/          HTTP 处理器，按业务领域划分
db/           SQLite 数据访问层
svc/          系统服务生命周期管理
depoly/       Jar/War 部署实现
component/    Redis、RabbitMQ 等组件安装器
filter/       CORS、会话认证和 Redis 检查中间件
util/         配置、资源、日志、代理、SSH 等公共能力
resources/    默认配置和平台资源
web/          React 管理界面
scripts/      构建与资源准备脚本
```

## 故障排查

- **无法启动或部署失败**：确认已执行 `jarmaster init` 以解压内置 JRE，并检查项目选择的 Java 运行时；Linux arm64 请填写外部 Java 路径或设置 `JAVA_HOME`。
- **无法登录**：检查 `run/resources/application-custom.yml` 中的用户名和密码，以及访问的上下文路径是否正确。
- **页面打开但接口失败**：确认服务端口已放行、反向代理保留了配置的 `contextpath`，并查看服务日志。
- **Linux 权限错误**：以 `root` 身份运行，并确认部署目录、服务管理和防火墙操作具有相应权限。
- **Redis 页面不可用**：检查 `redis.open`、地址、端口与服务连通性。

## 许可证

本项目采用 [MIT License](LICENSE)。
