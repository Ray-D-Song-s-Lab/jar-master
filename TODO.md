# JarManage 前端功能移植清单

对比范围：`webapp/`（Layui + iframe 多页） vs `web/src/`（React + Ant Design SPA）

## 总览

| 状态 | 数量 | 说明 |
|------|------|------|
| 已完整移植 | 全部模块 | 核心功能与旧版等价 |
| 部分移植 | 0 | — |
| 未移植 | 0 | — |

---

## 一、已完整移植

- [x] **主机管理** — `index.html` + `device/*` → `/devices`
- [x] **动态代理** — `proxy/*` → `/console/proxies`
- [x] **防火墙** — `firewall/*` → `/console/firewall`
- [x] **服务管理** — `service/service_list.html` → `/console/services`
- [x] **项目脚本** — `command/*` → Jar/War 卡片内 `CommandModal`
- [x] **项目配置文件** — `config/*` → Jar/War 卡片内 `ConfigModal`
- [x] **菜单权限** — `main.html` + `menuList` → `console-layout` 动态侧栏
- [x] **远程鉴权** — Basic Auth → `device-target` + `api/client`

---

## 二、部分移植（已全部补齐）

### 控制台框架

- [x] 侧栏 11 项主菜单、面包屑、切换主机
- [x] 多 Tab 并行打开（`console-layout` 可关闭标签页 + 页面缓存）
- [x] **分类管理**、**导入导出** 侧栏入口
- [x] 标题展示 `api/config/system` 返回的 `version`

### 服务器监控 (`machineinfo.html` → `machine-page.tsx`)

- [x] 静态信息、CPU/内存、磁盘表、自动刷新
- [x] **应用配置**：查看标准配置 / 编辑个性化配置
- [x] 接入 `api/app/config/detail`
- [x] 接入 `api/app/config/update`

### Jar 包部署 (`depoly/*` → `project-page.tsx`)

- [x] 列表筛选、增删、上传/安装/启动/停止/卸载
- [x] 先传后更、日志、还原备份、版本管理
- [x] 脚本、配置文件、项目文件
- [x] **已部署项目轻量编辑**（`ProjectInfoModal` + `api/project/detail`）
- [x] **服务地址外链**
- [x] 列表工具栏 **分类配置**、**导入导出** 快捷按钮
- [x] 卡片展示 **JDK 路径**
- [x] **启动中 / 停止中** 时隐藏操作按钮

### War 包部署 (`war/*` → `war-page.tsx`)

- [x] 列表、筛选、增删、War 专属字段、全套部署流
- [x] 脚本、配置、版本管理
- [x] **editinfo 轻量编辑**、**服务地址链接**
- [x] **War 卡片「项目文件」入口**
- [x] War 列表页分类/导入导出入口

### Redis 管理 (`redis/*` → `redis-page.tsx`)

- [x] DB 切换、Key 搜索/添加/删除、清库
- [x] **string** 类型查看/编辑
- [x] **list / set / hash / zset** 表格行级增删改
- [x] 非 string 类型完整编辑
- [x] Key 列表**分页**（`pageSize=15`）
- [x] 接入 `api/redis/addRow`
- [x] 接入 `api/redis/updateRow`
- [x] 接入 `api/redis/deleteRow`
- [x] 接入 `api/redis/updateExpire`

### Nginx 管理 (`nginx/*` → `nginx-page.tsx` + `nginx-files.tsx`)

- [x] 安装目录、nginx.conf 编辑+重载
- [x] 文件列表、目录导航、上传、下载、删除
- [x] 站点文件**在线保存**（`api/nginx/file/update`）
- [x] 文件**压缩/解压**及进度
- [x] 上传进度条

### 系统文件管理 (`filemanagev2/*` → `system-file-page.tsx`)

- [x] 列表、导航、新建、重命名、编辑、上传、下载、删除
- [x] 普通上传、zip 自动解压上传
- [x] 压缩/解压 + `progress` 轮询

### 静态部署 (`staticdepoly/*` → `static-page.tsx`)

- [x] 列表、导航、上传、zip 自动解压、编辑、下载、删除
- [x] 单文件**压缩/解压**

### WebSSH (`webssh/*` → `ssh-page.tsx`)

- [x] 连接表单、xterm + WebSocket、resize
- [x] **凭据 localStorage 持久化**

### 分类管理 (`group/*` → `group-page.tsx`)

- [x] 列表、新增、编辑、删除
- [x] 侧栏入口 + Jar/War 列表页快捷入口

### 导入导出 (`manage/*` → `manage-page.tsx`)

- [x] Jar/War 切换、多选导出、XML 导入（含进度）
- [x] `api/manage/export`、`api/manage/import`、`api/manage/read`
- [x] 侧栏入口 + Jar/War 列表页快捷入口（支持 `?type=jar|war`）

### 版本管理 (`depolyversion/*` → `version-modal.tsx`)

- [x] 列表、还原、删除、编辑 forceKeep/备注
- [x] 编辑前调用 `api/depolyversion/detail`

### 项目文件 / pfmanage (`pfmanage/*` → `project-file-modal.tsx`)

- [x] Jar 卡片「项目文件」入口
- [x] `api/pfmanage/list`、`detail`、只读预览、`download`
- [x] **War 卡片「项目文件」入口**

### 错误页 (`pages/error/*`)

- [x] 路由 `*` → `NotFound`（404）
- [x] **500 / 602 / 603** 定制错误页（`/error/500`、`/error/602`、`/error/603`）

---

## 三、未移植（已全部补齐）

- [x] **应用级配置 AppConfig** — `AppConfigModal`
- [x] **Redis 复合类型编辑子系统** — 集成于 `redis-page.tsx` 行级编辑
- [x] **Nginx 站点文件保存** — `nginx-files.tsx` 编辑保存
- [x] **业务错误页** — `ServerError`、`RedisDisabledError`、`RedisConfigError`

---

## 四、API 接入状态

| API | 状态 |
|-----|------|
| `api/app/config/detail` | 已接入 |
| `api/app/config/update` | 已接入 |
| `api/redis/addRow` | 已接入 |
| `api/redis/updateRow` | 已接入 |
| `api/redis/deleteRow` | 已接入 |
| `api/redis/updateExpire` | 已接入 |
| `api/nginx/file/update` | 已接入 |
| `api/nginx/file/zip` | 已接入 |
| `api/nginx/file/unzip` | 已接入 |
| `api/static/file/zip` | 已接入 |
| `api/static/file/unzip` | 已接入 |
| `api/project/detail` | 已接入（轻量编辑） |
| `api/war/detail` | 已接入（轻量编辑） |
| `api/depolyversion/detail` | 已接入 |

以下编辑场景仍使用列表行内数据（与旧版弹窗预填参数等价，无独立详情请求）：

- `api/group/detail`
- `api/command/detail`
- `api/proxy/detail`