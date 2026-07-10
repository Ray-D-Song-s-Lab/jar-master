# 项目简介

JarManage 是一款 Jar/War 包可视化部署工具，为简化操作步骤、提高实施人员工作效率而生。

支持在线创建项目、上传 Jar/War 包、自动备份、配置启动参数、注册系统服务、查看启动日志等功能，具有以下优点：

- 基于 Go 开发，单二进制部署，无需 JDK 运行平台本身
- 使用 SQLite 存储数据，无外部数据库依赖
- 适配 Windows / Linux 平台
- 部署的项目可自动注册为系统服务，服务器重启后自动恢复
- 运行时内存占用低，常规约 20 MB
- 提供服务器监控、Redis 管理、Nginx 管理、文件管理、静态部署、动态代理、防火墙管理、系统服务管理、SSH 终端等扩展功能

# 环境要求

## 平台适配

<table style="width:350px">
    <tr>
        <td style="width:150px" rowspan="4">Windows平台</td>
    </tr>
     <tr>
        <td style="width:200px">Windows 10</td>
    </tr>
    <tr>
        <td style="width:200px">Windows Server 2012</td>
    </tr>
      <tr>
        <td style="width:200px">Windows Server 2016</td>
    </tr>
      <tr>
        <td style="width:150px" rowspan="11">Linux平台</td>
    </tr>
     <tr>
        <td style="width:200px">CentOS 8</td>
    </tr>
    <tr>
        <td style="width:200px">Red Hat 8</td>
    </tr>
      <tr>
        <td style="width:200px">Fedora 37</td>
    </tr>
     <tr>
        <td style="width:200px">Ubuntu 18</td>
    </tr>
     <tr>
        <td style="width:200px">Debian 10</td>
    </tr>
     <tr>
        <td style="width:200px">OpenEuler 22</td>
    </tr>
    <tr>
        <td style="width:200px">OpenKylin</td>
    </tr>
     <tr>
        <td style="width:200px">KylinServer 10</td>
    </tr>
     <tr>
        <td style="width:200px">UOS Server 20</td>
    </tr>
     <tr>
        <td style="width:200px">UnionTech 20</td>
    </tr>    
</table>

## JarManage 平台本身

- **无需 JDK**：JarManage 为 Go 编译的单二进制，直接运行即可
- **Windows**：建议以管理员权限安装系统服务；部署路径可含中文，但不要带空格
- **Linux**：需要支持 `systemctl`；建议以 root 权限安装系统服务

## 被管理的 Java 项目

通过 JarManage 部署的 **Jar/War 应用**仍需要目标机安装 JDK 并配置 `JAVA_HOME`：

```bash
# Windows 验证
java -version
echo %JAVA_HOME%

# Linux 验证
java -version
echo $JAVA_HOME
```

# 部署使用

## 下载部署

- 下载 [最新发行版](https://gitee.com/code2roc/jar-manage/releases/)

- 注册并启动系统服务（以 Linux amd64 为例）：

```shell
./jarmanage-linux-amd64 install
./jarmanage-linux-amd64 start
```

- 访问 http://localhost:8555/

- 默认用户名：`admin`，密码：`abcd@1234`

- 也可直接前台运行（不注册服务）：

```shell
./jarmanage-linux-amd64
```

- Jar 包管理界面如下

  ![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage20.png)
  
- War 包管理界面如下

  ![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage22.png)

## 系统服务管理

JarManage 内置系统服务支持，无需额外脚本：

```shell
jarmanage-linux-amd64 install      # 注册服务
jarmanage-linux-amd64 start        # 启动
jarmanage-linux-amd64 stop         # 停止
jarmanage-linux-amd64 restart      # 重启
jarmanage-linux-amd64 uninstall    # 卸载
```

- **Windows**：服务名 `jarmanage`，可在系统服务管理器中查看
- **Linux**：`systemctl status jarmanage`

## 项目管理

- 项目信息包括服务名称、项目名称、部署端口、参数配置等
- 前置参数与后置参数会拼接为完整的 Java 启动命令
- Jar 包执行语句：`java [depolyBeforeParam] -jar [jarName] [depolyAfterParam] --server.port=[depolyPort]`

- Jar 包操作界面如下

  ![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManageParam.png)

  Jar 包前置后置参数参考：

  ```
  java [options] -jar file.jar [arguments]

  # 常用系统参数
  -Dserver.port=8081
  -Dspring.profiles.active=dev
  -Dfile.encoding=utf-8

  # 常用 JVM 参数
  -Xms512m -Xmx1024m
  ```

- War 包操作界面如下

  ![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage23.png)

## 行为操作

- 项目信息填写完毕后需要上传部署包
- 上传完毕后点击「安装」再「启动」
- 更新版本可直接上传新包后替换启动，也支持版本还原

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage3.png)

## 配置管理

提供 Jar/War 同级目录配置文件管理，支持 yml、properties、xml 格式，可在线上传/编辑/查看/下载。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage25.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage26.png)

## 日志备份

- 项目启动后自动弹出启动日志并实时刷新
- 上传新部署包时自动备份旧包，默认保留最新 5 个
- 支持备份还原；上传版本默认保留 10 个，可设置强制留存

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage4.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage5.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/UploadVersion1.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/UploadVersion2.png)

# 扩展应用

## 服务器监控

包含服务器信息、CPU、内存、磁盘使用情况。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage12.png)

## Redis 管理

- 支持多 database 的 key 查看搜索
- 支持 string/list/hash/set/zset 类型的增删改及过期时间设置
- 支持清除 db
- Redis 6.0 以下版本开启密码验证后，请将 `redis.user` 置为空

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage14.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage15.png)

## Nginx 管理

提供 Nginx 配置文件及部署目录管理（上传/解压/下载/编辑/保存），需先填写 Nginx 安装路径。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/Nginx1.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/Nginx2.png)

## 文件管理

在 Web 端管理服务器文件，支持浏览、上传、下载、压缩、解压、重命名等操作。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage13.png)

## 静态部署

提供独立静态 HTML 站点部署。例如新建 `test` 文件夹并上传 `index.html`，访问 `http://localhost:8555/static/test/` 即可。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage16.png)

## 动态代理

提供反向代理功能，类似 Nginx 的 `proxy_pass`：

- **访问路由**：JarManage 地址后的虚拟目录（如 `/baidu`）
- **代理路径**：被代理的目标 URL
- **效果**：访问 `http://localhost:8555/baidu` 获取代理路径的响应

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage17.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage18.png)

## 服务管理

查看并启停操作系统上的其他服务（Windows `sc` / Linux `systemctl`），需管理员或 root 权限。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/JarManage19.png)

## 防火墙管理

防火墙规则增删，适配 Windows 防火墙 / firewalld / ufw。仅同步通过平台管理的规则。

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/FireWall1.png)

![](https://code2roc-blog.oss-cn-beijing.aliyuncs.com/blogimage/%E4%BB%8E%E9%9B%B6%E6%9E%84%E5%BB%BA%E5%8F%AF%E8%A7%86%E5%8C%96jar%E5%8C%85%E9%83%A8%E7%BD%B2%E5%B9%B3%E5%8F%B0JarManage/FireWall3.png)

## SSH 终端

提供 Web 版 SSH 终端，通过 WebSocket 连接远程服务器。

## 主机管理

支持将多个 JarManage 管理端统一纳管。访问地址即管理端 Web 地址（如 `http://192.168.1.133:8555/`），各端版本需保持一致。

# 问题解答

## 运行目录

JarManage 启动后会在二进制同级自动创建 `run/` 目录，说明如下：

<table style="width:400px">
    <tr>
        <td style="width:150px">目录名称</td>
        <td style="width:250px">说明</td>
    </tr>
     <tr>
        <td style="width:150px">run/command</td>
        <td style="width:250px">命令执行结果暂存目录</td>
    </tr>
    <tr>
        <td style="width:150px">run/database</td>
        <td style="width:250px">SQLite 数据库文件目录</td>
    </tr>
    <tr>
        <td style="width:150px">run/depoly</td>
        <td style="width:250px">Jar 包部署目录</td>
    </tr>
    <tr>
        <td style="width:150px">run/depoly-war</td>
        <td style="width:250px">War 包部署目录</td>
    </tr>    
    <tr>
        <td style="width:150px">run/logs</td>
        <td style="width:250px">JarManage 运行日志目录</td>
    </tr>
    <tr>
        <td style="width:150px">run/resources</td>
        <td style="width:250px">资源文件及配置文件目录</td>
    </tr>
    <tr>
        <td style="width:150px">run/webapp</td>
        <td style="width:250px">前端页面解压目录</td>
    </tr>
</table>

## 配置文件

`run/resources/application-custom.yml` 用于覆盖默认配置。

**升级后若新增配置项，`application-custom.yml` 不会自动更新，需手动从 `application.yml` 同步新增项。**

```yaml
jarmanage:
  contextpath: /
  port: 8555
  username: admin
  password: abcd@1234
  backupcount: 5
  uploadcount: 10
  configFileExt: .yml,.properties,.xml
  watchFileMaxSize: 5
  menuList: Machine;JarManage;WarManage;Redis;Nginx;File;StaticDepoly;DynamicProxy;FireWall;Service;WebSSH
  logFileRoll: false
  logFileRollSize: 10
  logFilekeepFiles: 20
redis:
  open: true
  host: localhost
  port: 6379
  user:
  password:
```

备注：

- 除 `contextpath` 和 `port` 外，其它配置可动态修改生效
- 日志滚动切换时，Linux 实时生效；Windows 需重新安装服务

<table style="width:350px">
     <tr>
       <td style="width:150px">Machine</td>
        <td style="width:200px">服务器监控</td>
    </tr>
     <tr>
       <td style="width:150px">JarManage</td>
        <td style="width:200px">Jar包部署</td>
    </tr>
     <tr>
       <td style="width:150px">WarManage</td>
        <td style="width:200px">War包部署</td>
    </tr>
     <tr>
       <td style="width:150px">Redis</td>
        <td style="width:200px">Redis管理</td>
    </tr>
     <tr>
       <td style="width:150px">Nginx</td>
        <td style="width:200px">Nginx管理</td>
    </tr>
     <tr>
       <td style="width:150px">File</td>
        <td style="width:200px">文件管理</td>
    </tr>
     <tr>
       <td style="width:150px">StaticDepoly</td>
        <td style="width:200px">静态部署</td>
    </tr>
     <tr>
       <td style="width:150px">DynamicProxy</td>
        <td style="width:200px">动态代理</td>
    </tr>
     <tr>
       <td style="width:150px">FireWall</td>
        <td style="width:200px">防火墙管理</td>
    </tr>
     <tr>
       <td style="width:150px">Service</td>
        <td style="width:200px">服务管理</td>
    </tr>   
     <tr>
       <td style="width:150px">WebSSH</td>
        <td style="width:200px">SSH终端</td>
    </tr>    
</table>

## 开发打包

需要 Go 1.26+ 和 [Task](https://taskfile.dev/)。

```shell
# 交叉编译全平台
task

# 或显式调用
task build:all

# 仅编译当前平台
task build:local
```

开发模式下，源码目录存在 `resources/` 和 `webapp/` 时优先从磁盘拷贝到 `run/`；打包后从二进制内嵌资源解压。

## Nginx 反向代理

使用 Nginx 代理时，若 `location` 配置了路径前缀，`contextpath` 需与之一致：

- **location 不配置目录**

  ```yaml
  jarmanage:
    contextpath: /
  ```

  ```nginx
  server {
      listen 8082;
      server_name 192.168.1.14;
      location / {
          proxy_pass http://192.168.1.14:8555;
          proxy_http_version 1.1;
          proxy_set_header Upgrade $http_upgrade;
          proxy_set_header Connection "upgrade";
          proxy_read_timeout 600s;
          proxy_set_header Host $http_host;
          proxy_set_header X-Real-IP $remote_addr;
      }
  }
  ```

- **location 配置目录**

  ```yaml
  jarmanage:
    contextpath: /jarmanage
  ```

  ```nginx
  server {
      listen 8082;
      server_name 192.168.1.14;
      location /jarmanage {
          proxy_pass http://192.168.1.14:8555/jarmanage;
          proxy_http_version 1.1;
          proxy_set_header Upgrade $http_upgrade;
          proxy_set_header Connection "upgrade";
          proxy_read_timeout 600s;
          proxy_set_header Host $http_host;
          proxy_set_header X-Real-IP $remote_addr;
      }
  }
  ```