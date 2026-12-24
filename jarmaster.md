---
title: JarMaster 怎么部署
aliases: [JarMaster, jarmaster, Jarmaster, JARMaster, JarMaster服务]
description: Linux/Windows 发 Jar，并装 Redis/RabbitMQ
---

文件名：

- `jarmaster-linux-amd64`
- `jarmaster-windows-amd64.exe`

下载 URL 文档未记载。不要从源码现场编译来当生产入口。

主工作：服务可打开 → 登录 → 部署一个 Jar 并能访问 → 装好 Redis 能读写键值 → RabbitMQ 的 AMQP 与管理页可用 → 能看运行日志。只看到「服务已启动」不算完成。

## Linux

### 把服务跑起来

全新安装时选择 root 管理的专用目录。下面以独立数据盘上的 `/data/jarmaster` 为例，先确认 `/data` 已挂载、可写且允许执行。组件默认随程序安装在该目录的 `run/` 下，显式指定的路径优先。详见 [Linux 集中存储与重装](docs/home-install-linux.md)。

```shell
findmnt --target /data
sudo install -d -o root -g root -m 755 /data/jarmaster
sudo install -o root -g root -m 700 ./jarmaster-linux-amd64 /data/jarmaster/
cd /data/jarmaster
sudo ./jarmaster-linux-amd64 init
```

集中安装检查程序所在分区的可用容量。小于 200 GiB 时会出现以下提示。

```text
安装目录 /data/jarmaster 所在分区可用容量过小（当前 …，建议至少 200 GiB），是否继续安装？[Y/N]
```

输入 `Y` 或 `N`。非 TTY（脚本）会打印警告并继续。答 `N` 会取消。

不要无参数直接运行二进制。那样会警告未注册为服务：

```text
警告：直接运行不会将 JarMaster 注册为系统服务，请使用 init 命令。
```

可重复执行 `init`：已安装则保持可访问，不会报重复安装错误。

**成功：** 终端打印（路径随安装目录变化）：

```text
内置 JRE 8 已就绪: /data/jarmaster/run/components/jre/8
内置 JRE 17 已就绪: /data/jarmaster/run/components/jre/17
JarMaster 服务已启动，访问 http://127.0.0.1:18555/
```

linux-arm64 没有内置 JRE，会打印：

```text
当前平台不包含内置 JRE；部署 Java 应用时请填写自定义 Java 路径或配置 JAVA_HOME。
JarMaster 服务已启动，访问 http://127.0.0.1:18555/
```

浏览器打开该地址，标签页标题为 `JarMaster`。改过端口或 context path 后，用新地址。默认端口 `18555`，context path `/`。

Linux 服务命令需要 root 权限。全新安装应看到“集中存储已启用”，并确认 `run/install-layout.json` 的 `root` 与程序所在目录一致。未标记的旧安装保留原路径。

### 登录

打开 `http://127.0.0.1:18555/`。用户名填 `admin`（登录框默认已填）。初始密码向管理员申请，或看安装目录：

- `run/resources/application.yml` 的 `jarmaster.password`
- 若改过个性化配置，以 `run/resources/application-custom.yml` 为准

不要把密码抄进工单或知识库。

点 **登录**。成功提示「登录成功」。

- 还没有远程主机时，会直接进本机控制台。
- 有主机列表时：选 **本机** → **进入管理**。

改管理员密码：左侧 **服务器监控** → **编辑个性化配置**，改 `jarmaster.password`，保存。右上角 **退出** 后再登录。改端口或 `contextpath` 后，用新 URL 访问。

### 部署并打开一个 Jar

1. 左侧 **Jar包部署** → **新增项目**。
2. 填：
   - **项目名称**：任意可识别名称。
   - **服务名称**：必填；会成为系统服务名，以及磁盘上的 `{服务名称}.jar`。不要和已有服务重名。
   - **端口号**：应用实际监听的端口（数字）。填了之后卡片上会出现服务地址链接。
   - **Java 运行时**：x64 选 **内置 JRE 17（默认）**；旧应用改 **内置 JRE 8**。linux-arm64 选 **自定义 Java 路径**，填 Java 安装目录或 `java` 可执行文件路径；也可事先导出 `JAVA_HOME`。
   - **服务隔离**：默认 **是**。
   - **前置参数**：默认已有 `-Dfile.encoding=UTF-8`，按应用需要改。
   - **后置参数** / **所属分类** / **服务依赖** / **部署备注**：可空。
3. **保存**，提示「保存成功」。卡片状态 **未上传**。
4. **上传**，选 `.jar`。提示「上传成功」，状态 **未安装**。包落在安装目录 `run/depoly/{服务名称}/{服务名称}.jar`。
5. **安装** → 「安装成功」，状态 **已停止**。
6. **启动** → 「启动成功」，状态 **运行中**（过渡态会显示 **启动中**）。
7. 点卡片上的 **服务地址**（`{机器IP}:{端口}`），浏览器应打开应用。本机也可用 `http://127.0.0.1:{端口}/`。
8. 点 **日志**，看 **运行日志**。可开「自动刷新」。

停 / 再起 / 卸：运行中点 **停止**；已停止点 **启动** 或 **卸载**。换版本：运行中点 **先传后更**，上传新包，停服务后点 **替换启动**。已停止时可 **还原备份** 或 **版本管理**。

命令行只能启动**已经建好的**项目（不会替你建项目、传包）。`projectID` 在库 `run/database/manage.db` 表 `DepolyProject` 的 `ProjectID`，控制台卡片不展示该 ID：

```shell
cd /data/jarmaster
sudo ./jarmaster-linux-amd64 start jar <projectID>
```

成功原文：

```text
Jar 服务已启动: status=… installed=…
```

**War：** 左侧 **War包部署** → **新增项目**，同样填名称、服务名、Java 运行时；另填 **上下文路径**（默认 `/`）、初始/最大内存。上传 `.war` → **安装** → **启动**。按配置的上下文路径访问。包在 `run/depoly-war/{服务名称}/`。

### 安装 Redis 并能读写

**linux-amd64** 可装内置 chroot Redis。左侧 **Redis管理**。若显示「未侦测到可用 Redis 服务」：

1. 点 **安装 Redis**。
2. 弹窗可留空用默认：
   - 安装路径：`/data/jarmaster/run/components/redis`（约 200 MB）
   - 数据目录：`/data/jarmaster/run/data/redis`
   - 端口：`6379`
   - 绑定地址：`0.0.0.0`（只本机可改 `127.0.0.1`；对公网必须配防火墙）
   - 访问密码：留空则用发行包默认密码；未注入时安装脚本生成随机密码。密码写入 `requirepass`，也可稍后在页面改。
3. 点安装。解包约 1–3 分钟，需 root。
4. 提示「Redis 安装成功」。连接状态 **可用**，组件 **已安装**，系统服务 **运行中**（单元 `chroot-redis`）。

读写键值：

1. 左侧库列表选一个 DB。
2. **添加 Key** → 填 Key、类型选 `string`、过期 `-1` 为永久、填值 → **保存**，提示「添加成功」。
3. 对该 Key **查看/编辑**，应看到刚写入的值。

点 **查看凭据** 可看地址、密码、凭据文件（默认 `/data/jarmaster/run/conf/redis/credentials`）。不要把密码写进文档。

命令行等价（在 `/data/jarmaster`，参数省略则用默认；`--password` 会出现在命令历史和进程列表，优先用控制台）：

```shell
sudo ./jarmaster-linux-amd64 install redis \
  --port 6379 \
  --listen 0.0.0.0
```

成功原文：

```text
Redis 安装成功: <host>:<port> (available=true)
```

后面可能有 `--- 安装输出 ---`。

**已有外部 Redis：** 同一页填 **Redis 地址**、**Redis 端口**、**访问密码**（留空表示沿用已保存的）→ **保存并重连**。成功提示「连接配置已保存，Redis 连接成功」，然后同样管理键值。

**linux-arm64：** 不能自动安装。按钮会提示当前系统不支持。改填外部 Redis 连接，或向管理员申请别的机器。

### 安装 RabbitMQ

**linux-amd64** 可装内置 chroot RabbitMQ。左侧 **RabbitMQ**。未侦测到服务时：

1. 点 **安装 RabbitMQ（含延时插件）**。
2. 弹窗默认可留空或按需改：
   - 安装路径：`/data/jarmaster/run/components/rabbitmq`
   - 数据路径：`/data/jarmaster/run/data/rabbitmq`
   - 配置路径：`/data/jarmaster/run/conf/rabbitmq/conf`
   - 日志路径：`/data/jarmaster/run/logs/rabbitmq`
   - AMQP 端口：`5672`
   - 管理端口：`15672`
   - 绑定地址：`0.0.0.0`（只本机改 `127.0.0.1`）
   - admin 初始密码：留空用发行包默认密码；未注入则生成随机密码，写入 root-only 凭据文件。Linux chroot 固定用户 `admin`。
3. 冷启动约 3–4 分钟。

**成功：** 提示「RabbitMQ 安装成功」。页面：连接状态 **可用**、管理接口 **可用**、延时消息插件 **已启用**。进入管理控制台后点 **查看凭据**，用管理地址打开管理页（默认 `http://<host>:15672`）。命令行成功原文：

```text
RabbitMQ 安装成功: <host>:<port> (available=true delayedPlugin=true)
```

```shell
sudo ./jarmaster-linux-amd64 install rabbitmq \
  --port 5672 \
  --management-port 15672 \
  --bind-address 0.0.0.0
```

**已有外部 broker：** 填主机、AMQP 端口、管理端口、用户、密码、vhost → 保存测试。内置默认账号 `admin`。

Broker 通但管理接口不通时，页面会提示：确认 `rabbitmq_management`、管理端口（默认 15672）监听且防火墙未拦、用户名密码正确、插件启用后管理口可能晚于 AMQP 就绪。

**linux-arm64：** 不提供内置自动安装，接外部 RabbitMQ。

旧 Linux 上的 `jarmaster-rabbitmq` / `jarmaster-redis` **不会**自动迁移或停止；重装内置组件前要自己处理端口占用和数据。

### 马上会挡住的失败

- **沿用旧布局** 时，先检查旧服务和 `run/` 内容。全新重装请选择空目录，并先确认旧服务已卸载。
- **权限、挂载或 SELinux 检查失败** 时，按提示核对安装目录和父目录的属主、权限、挂载选项和安全标签。不要放宽个人家目录权限或关闭 SELinux。
- **非 root：** `jarmaster 在 Linux 上必须以 root 用户运行，请执行: sudo ./jarmaster-linux-arm64 init`（arm64 文案；amd64 同样加 `sudo`）。
- **直接运行没 `init`：** 只警告、不注册服务，浏览器打不开稳定入口。
- **linux-arm64 发 Jar 没填 Java：** `当前平台未内置 JRE；请填写自定义 Java 路径或配置 JAVA_HOME`。自定义路径无效会报 `自定义 Java 路径无效`。
- **安装路径含中文、非 ASCII、空格：** 控制台当场拒绝。
- **18555 / 应用端口 / 6379 / 5672 / 15672 被占：** 页面或日志给出原因；换端口或停掉占用方。无效端口、重复服务名、无效路径会明确报错，不应把 JarMaster 搞挂。

## Windows

### 把服务跑起来

双击 `jarmaster-windows-amd64.exe`。UAC 选 **是**。工作目录就是 exe 所在目录，没有强制安装路径。

弹窗标题 **JarMaster**，成功文案：

```text
JarMaster 服务已启动，访问 http://127.0.0.1:18555/
```

失败弹窗标题 **JarMaster 初始化失败**。浏览器打开该地址，标签为 `JarMaster`。

可再双击一次：服务保持可访问，不报重复安装。

### 登录、发 Jar、看日志

与 Linux 控制台相同：`admin` + 初始密码（见 exe 目录 `run/resources/application.yml` 的 `jarmaster.password`，或向管理员申请）→ **Jar包部署** → 新增 → 上传 `.jar` → **安装** → **启动** → 打开服务地址 → **日志**。

x64 初始化后已带 JRE 8 / JRE 17，不必另装 Java。默认 **内置 JRE 17**。

管理员命令行（会抬 UAC），在 exe 目录：

```shell
jarmaster-windows-amd64.exe start jar <projectID>
```

`projectID` 来源同 Linux：`run/database/manage.db`。

### 安装 Redis 并能读写

左侧 **Redis管理** → **安装 Redis**。Windows 走 zip + WinSW，不是 chroot。

弹窗：**安装路径**（默认 exe 目录下 `run/components/redis`）、绑定地址（默认 `0.0.0.0`）、密码（写入 `requirepass`；填用户名时还会建同密码 ACL 用户）。路径不能含中文、非 ASCII、空格。

成功提示「Redis 安装成功」，连接 **可用**。服务名 `jarmaster-redis`。同样 **添加 Key** 做读写。

```shell
jarmaster-windows-amd64.exe install redis
```

成功原文同 Linux：`Redis 安装成功: <host>:<port> (available=…)`。

已有 Redis：填地址/端口/密码 → **保存并重连**。

### 安装 RabbitMQ

左侧 **RabbitMQ** → **安装 RabbitMQ（含延时插件）**。Windows 解压到 `run/components/rabbitmq/`，服务名 `jarmaster-rabbitmq`，自动启用延时插件。默认 AMQP `5672`、管理口 `15672`、用户 `admin`。冷启动约 3–4 分钟。

成功：连接 **可用**、管理接口 **可用**、延时消息插件 **已启用**。点 **查看凭据** 打开管理页。

```shell
jarmaster-windows-amd64.exe install rabbitmq
```

成功原文：`RabbitMQ 安装成功: <host>:<port> (available=… delayedPlugin=…)`。

Windows 不提供内置 MySQL / PostgreSQL 自动安装。

### 马上会挡住的失败

- **UAC 选「否」：** 服务不会注册，弹失败或没有任何服务。
- **18555 或应用端口被占：** 等就绪超时：`JarMaster 服务已发出启动请求，但 http://127.0.0.1:18555/ 在 30s 内未就绪`。换端口（个性化配置里的 `jarmaster.port`）或释放端口。
- **Redis/RabbitMQ 安装路径含中文或空格：** 表单拒绝。
- **自定义 Java 路径填错：** `自定义 Java 路径无效`。

## 查阅表

### 默认入口与路径

| 项 | 值 |
| --- | --- |
| 控制台 | `http://127.0.0.1:18555/` |
| 服务名 | `jarmaster`（显示名 JarMaster Service） |
| Linux 安装目录 | root 管理的专用目录，例如 `/data/jarmaster`，服务以 root 运行 |
| 管理员用户名 | `admin` |
| 配置 | `run/resources/application.yml`，覆盖用 `run/resources/application-custom.yml` |
| 库 | `run/database/manage.db` |
| 内置 JRE | `run/components/jre/8`、`run/components/jre/17`（仅 linux-amd64 / windows-amd64） |
| Jar 目录 | `run/depoly/{服务名称}/` |
| War 目录 | `run/depoly-war/{服务名称}/` |

### 配置键（`application.yml` / 个性化配置）

| 键 | 默认 | 含义 |
| --- | --- | --- |
| `jarmaster.port` | `18555` | HTTP 端口 |
| `jarmaster.contextpath` | `/` | 控制台前缀 |
| `jarmaster.username` | `admin` | 登录名 |
| `jarmaster.password` | （向管理员申请） | 登录密码 |
| `jarmaster.sessionTTLHours` | `24` | 会话 |
| `redis.host` / `redis.port` | `localhost` / `6379` | Redis |
| `redis.bindAddress` | `0.0.0.0` | 安装时 bind |
| `rabbitmq.host` / `port` / `managementPort` | `localhost` / `5672` / `15672` | RabbitMQ |
| `rabbitmq.user` / `vhost` | `admin` / `/` | 默认账号与 vhost |
| `mysql.port` | `3306` | 仅查阅；自动安装见下表 |
| `postgres.port` | `5432` | 同上 |
| `nginx.port` | （空则安装器用默认 `80`） | 同上 |

### 平台能力

| 能力 | linux-amd64 | linux-arm64 | windows-amd64 |
| --- | --- | --- | --- |
| JarMaster 服务 + 控制台 | 是 | 是 | 是 |
| 内置 JRE 8/17 | 是 | 否，要外部 Java | 是 |
| 内置 Redis | chroot，服务 `chroot-redis` | 否，接外部 | zip，服务 `jarmaster-redis` |
| 内置 RabbitMQ + 延时插件 | chroot，服务 `chroot-rabbitmq` | 否，接外部 | zip，服务 `jarmaster-rabbitmq` |
| 内置 MySQL | chroot `/data/jarmaster/run/components/mysql`，服务 `chroot-mysql`，用户 `root` | 否 | 否 |
| 内置 PostgreSQL | chroot `/data/jarmaster/run/components/postgres`，服务 `chroot-pg`，用户 `postgres` | 否 | 否 |
| 内置 Nginx | chroot `/data/jarmaster/run/components/nginx`，服务 `chroot-nginx`，站点 `/data/jarmaster/run/data/nginx/www` | 否 | zip，服务 `jarmaster-nginx`，默认口 `80` |

Linux 集中安装时，Redis、RabbitMQ、MySQL 和 PostgreSQL 的凭据默认保存在 `run/conf/<组件>/credentials`，仅 root 可读写。

MySQL / PostgreSQL / Nginx 不在最短路径里。linux-amd64 可在左侧 **MySQL** / **PostgreSQL** / **Nginx管理** 安装；解包约 2–5 分钟（库）或按页面提示。命令行：

```shell
sudo ./jarmaster-linux-amd64 install mysql
sudo ./jarmaster-linux-amd64 install postgres
sudo ./jarmaster-linux-amd64 install nginx
```

成功原文分别类似：`MySQL 安装成功: <host>:<port> (available=… user=root)`、`PostgreSQL 安装成功: … user=postgres`、`Nginx 安装成功`。

### 命令行安装旗标

`install redis`：`--install-path` `--data-path` `--port` `--listen` `--password`

`install rabbitmq`：`--install-path` `--data-path` `--conf-path` `--log-path` `--port` `--management-port` `--bind-address` `--password`

`install mysql` / `install postgres`：`--install-path` `--data-path` `--port` `--listen` `--password`（仅 linux-amd64）

`install nginx`：`--install-path` `--conf-dir` `--certs-dir` `--www-dir` `--log-dir` `--port`

空旗标 = 组件默认路径/端口。`--password` 会进历史和进程列表。

服务控制（均需提权）：`init` `start` `stop` `restart` `uninstall`。成功：`Service start successful` 这类原文；`init` 见上文。

## 升级

**Windows：** 双击一份**不同路径**的新 exe（已提权）。若本机已注册 `jarmaster` 服务，会停服务、覆盖已注册的那份 exe，再对目标路径执行 `init --windows-auto-init`。双击**正在使用的那份**则不会走覆盖。

**Linux** 原地升级时，保留完整的 `run/` 及布局记录，停服后在原目录替换程序并执行 `init`。旧布局不会自动迁移。

## 卸载

在安装目录、提权后：

```shell
sudo ./jarmaster-linux-amd64 stop
sudo ./jarmaster-linux-amd64 uninstall
```

Windows：

```shell
jarmaster-windows-amd64.exe uninstall
```

成功：`Service uninstall successful`。Windows 会先停服务再删注册。

该命令卸载 JarMaster 及独立备份服务。请先备份，单独卸载部署的应用和中间件。Linux 操作顺序见 [旧安装与全新重装](docs/home-install-linux.md#旧安装与全新重装)。
