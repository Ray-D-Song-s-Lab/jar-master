## 介绍

**JarManage** 是基于 Go 开发的可视化部署平台，单二进制运行，内存占用低（日常约 20MB），适配大部分 Windows / Linux 环境。

支持在线创建项目、上传 Jar/War 包、自动备份、配置启动参数、注册系统服务、查看启动日志等功能。

扩展功能包括：服务器监控、Redis 管理、Nginx 管理、文件管理、静态部署、动态代理、防火墙管理、系统服务管理、Web SSH、多主机统一管理。

## 快速开始

### 下载运行

1. 下载 [最新发行版](https://gitee.com/code2roc/jar-manage/releases/) 或自行编译（见下方「开发构建」）
2. 将二进制放到目标目录，注册并启动系统服务：

```shell
# Linux 示例
./jarmanage-linux-amd64 install
./jarmanage-linux-amd64 start
```

```shell
# Windows 示例（管理员 CMD）
jarmanage-windows-amd64.exe install
jarmanage-windows-amd64.exe start
```

3. 访问 http://localhost:8555/
4. 默认账号：`admin` / `abcd@1234`

也可直接运行二进制（前台模式，不注册系统服务）：

```shell
./jarmanage-linux-amd64
```

### 服务管理

安装为系统服务后：

- **Windows**：可在「服务」管理器中管理，服务名 `jarmanage`
- **Linux**：`systemctl start|stop|restart|status jarmanage`

命令行控制：

```shell
jarmanage-linux-amd64 install      # 注册系统服务
jarmanage-linux-amd64 start        # 启动
jarmanage-linux-amd64 stop         # 停止
jarmanage-linux-amd64 restart      # 重启
jarmanage-linux-amd64 uninstall    # 卸载服务
```

## 技术说明

| 项目 | 说明 |
|------|------|
| 语言/框架 | Go + Gin |
| 数据存储 | SQLite（`run/database/`） |
| 运行时目录 | 二进制同级 `run/` 目录 |
| 系统服务 | [kardianos/service](https://github.com/kardianos/service) |
| 打包体积 | 约 50–60 MB |
| 内存占用 | 常规 20 MB 以下 |

## 功能列表

- **Jar 包部署**：上传、安装、启停、日志、备份恢复、版本管理
- **War 包部署**：内嵌 Tomcat 代理部署 War 应用
- **服务器监控**：CPU、内存、磁盘信息
- **Redis 管理**：Key 浏览与多类型数据编辑
- **Nginx 管理**：配置与部署目录文件管理
- **文件管理**：系统文件浏览、上传下载、压缩解压
- **静态部署**：静态站点托管
- **动态代理**：反向代理配置
- **防火墙管理**：Windows / Linux 防火墙规则
- **服务管理**：系统服务启停
- **SSH 终端**：Web 版 SSH
- **主机管理**：多 JarManage 实例统一纳管

## 开发构建

需要 Go 1.26+ 和 [Task](https://taskfile.dev/)。

```shell
# 本地开发运行（前台，修改 webapp/resources 后重启生效）
task dev

# 交叉编译全平台（默认任务）
task

# 或显式调用
task build:all

# 仅编译当前平台
task build:local
```

产物输出到 `build/` 目录，包含 `jarmanage-windows-amd64.exe`、`jarmanage-linux-amd64`、`jarmanage-linux-arm64`。

开发模式下，若源码目录存在 `resources/` 和 `webapp/`，会优先从磁盘拷贝到 `run/`；生产环境从二进制内嵌资源解压。

## 注意事项

- **部署 Java 应用**：JarManage 本身无需 JDK，但被管理的 Jar/War 项目仍需要目标机安装 JDK 并配置 `JAVA_HOME`
- **War 部署**：使用内嵌的 `waragent.jar`（Tomcat 9），无需单独安装 Tomcat
- **路径**：部署目录路径可含中文，但不要包含空格