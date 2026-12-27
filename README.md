# Open FreeKiosk Cloud

一个轻量化的 **FreeKiosk Cloud** 实现。基于 **Go + GORM** 与 **Laravel Go (`go.laravel.com`)** 构建的轻量本地控制面，搭配 **React + TypeScript + Vite** 蓝白管理面板，实现 FreeKiosk Cloud 的核心功能。

- **后端 (`backend/`)**：Go 1.27+、GORM（`gorm.io/gorm` + 纯 Go SQLite `github.com/glebarez/sqlite`，零 CGO 依赖）、官方 Laravel Go（`go.laravel.com`）与 `github.com/coder/websocket` 实时长连接引擎。
- **前端 (`frontend/`)**：React 19 + TypeScript + Vite 构建的单端口运维控制台，支持 `/admin/ws` 实时推送与断线自动降级。
- **零外部基础设施**：单二进制 + 单文件 SQLite（WAL 模式）即可运行，无需 Redis、PostgreSQL 或消息队列。

---

## 与官方 FreeKiosk Cloud API 及功能对比

下表对照 FreeKiosk 客户端协议（`CloudSyncService.ts` / `CloudCommandService.ts` / `SignagePlaylist.ts` / `DeviceAdminReceiver.kt`）与官方 FreeKiosk Cloud 控制台功能，清晰标出支持状态（`✅` 已支持 / `❌` 暂不支持）：

### 1. 设备通信协议（Device API）

| 能力 / 接口 | 支持状态 | 说明 |
| --- | :---: | --- |
| `POST /api/v1/devices/enroll/` 设备注册 | ✅ | 令牌核验（单次/可复用/TTL）、签发设备 `api_key`、记录 `device_info`（含 `capabilities`、`form_factor`、`android_id`、`serial_number`） |
| `POST /api/v1/devices/{id}/heartbeat/` 心跳与全量遥测 | ✅ | 30 秒心跳、电量/Wi-Fi/以太网/蜂窝/屏幕/存储/内存/时区/离线缓存/`serial_number`/`imei` 上报、配置下发与确认 |
| `GET /api/v1/devices/{id}/commands/` 远程指令队列 | ✅ | 支持客户端全部 16 项指令（`screen_on/off`、`reload`、`screensaver_on/off`、`wake`、`speak`、`play_sound`、`audio_stop`、`reboot`、`clear_cache`、`toast`、`execute_js`、`launch_app`、`screenshot`、`add_wifi_network`） |
| `GET /api/v1/devices/{id}/updates/` 静默 OTA 通道 | ✅ | 支持 FreeKiosk 自更新与第三方受管 APK 无感静默安装（需 Device Owner + HTTPS） |
| `POST /api/v1/commands/{id}/result/` 执行结果回执 | ✅ | 记录指令与 OTA 安装成功/失败结果与耗时 |
| `POST /api/v1/devices/{id}/screenshot/` 远程截屏上传 | ✅ | 支持 multipart/二进制上传，并在设备表与执行记录中直接弹窗预览 |
| `POST /api/v1/devices/{id}/unenroll/` & `force_unenroll` | ✅ | 支持设备主动解绑与云端下发强制解绑 |
| `GET /api/v1/apks/{filename}` 受鉴权 APK 分发 | ✅ | 支持设备 Bearer 鉴权、管理员下载及零接触扫码限时 HMAC 签名链接 |
| `GET /api/v1/devices/{id}/ws` 实时 WebSocket 唤醒 | ✅ | **自建扩展能力**：基于 `coder/websocket` 的原生实时唤醒通道（配合支持 WS 的客户端可实现毫秒级指令/配置下发；标准官方客户端自动无缝走 HTTP 轮询） |
| `GET /api/v1/devices/{id}/playlist/` 数字标牌播放列表 | ❌ | 暂不支持云端数字标牌 Manifest 与分时段排期（`SignagePlaylist`）；心跳主动省略 `playlist_version`，不干扰平板本地媒体播放 |
| `GET /player/youtube/?v=<id>` YouTube 托管播放页 | ❌ | 暂不支持数字标牌 YouTube 播放中转页 |
| 云端媒体素材库与 CDN 分发 | ❌ | 暂不支持在云端上传托管图片/视频素材供标牌离线缓存 |

### 2. 配置托管、漂移纠偏与集群运维

| 能力 | 支持状态 | 说明 |
| --- | :---: | --- |
| 设备分组与批量目标调度（`all` / `group:<id>` / 单机） | ✅ | 支持按站点/区域分组，批量推送 OTA、批量发指令与分组绑定模板 |
| 配置模板（可视化表单 + 高级 JSON 双向切换） | ✅ | 支持多应用排序与自定义名称/图标、悬浮 Home 键、深色主题、媒体模糊填充、允许 Recents / `intent://`、定时重启等全量配置 |
| 托管模式与仅监控模式切换（`managed` / `monitor_only`） | ✅ | 默认采用云端权威托管模式，同时允许按组或单机切回仅监控 + OTA（`sync_action: "none"`） |
| 配置漂移检测（Drift Detection）与自动/手动强制纠偏 | ✅ | 持续子集深度比对模板与设备上报快照，检测本地篡改自动拉回（内置连续 2 次防死循环保护） |
| 设备配置一键反向存为模板（Save as Profile） | ✅ | 从任意已调好设备一键提取规范化配置（可选含加密凭据）并立即绑定开启漂移保护 |
| 配置变更历史、字段级 Diff 与一键回滚 | ✅ | 每台设备自动去重保留最近 50 次配置快照，支持展开查看字段级 `变更前 → 变更后` Diff 并一键回滚 |
| 扁平 / ADB / 本地备份 JSON 自动归一化 | ✅ | 支持直接粘贴 FreeKiosk 本地备份或 ADB 扁平配置，后端自动转换为云端嵌套结构 |
| `sensitive_config` AES-256-GCM 静态加密与远程改 PIN | ✅ | 服务端静态加密存储 MQTT 密码 / REST API Key / Basic Auth 密码，支持单向远程重置管理 PIN |
| 零接触 Android Device Owner Provisioning QR 生成 | ✅ | 自动计算 APK 的 URL-safe Base64 SHA-256（`PACKAGE_CHECKSUM`）、签发限时下载链接并支持预配 Wi-Fi |
| 硬件资产检索（Serial / IMEI / Android ID / IP） | ✅ | 设备表展示硬件序列号徽标并提供即时搜索过滤 |

### 3. 可观测性、告警与实时控制台

| 能力 | 支持状态 | 说明 |
| --- | :---: | --- |
| 管理控制台 `/admin/ws` 实时推送 | ✅ | 首帧鉴权避免 Token 泄露，页面隐藏自动暂停，断线自动退回 HTTP 轮询 |
| 7 天遥测历史趋势图 | ✅ | SVG 折线图展示电量、Wi-Fi 信号强度、剩余存储与剩余内存变化 |
| 告警与通知引擎 | ✅ | 后台每 30 秒巡检离线、恢复上线、低电量、低存储（带冷却去重），支持飞书、企业微信、Slack、Discord、HMAC 签名 Webhook、ntfy 与 SMTP 邮件 |
| 审计日志检索与 UTF-8 CSV 导出 | ✅ | 记录全部操作与设备事件，支持关键词/分类/设备筛选并导出 Excel 友好 CSV |
| 设备能力感知 UI | ✅ | 根据实时上报的 `capabilities` 与 `form_factor` 自动提示或禁用不支持操作（如非 Device Owner 禁用静默 OTA / 重启，TV 隐藏电池） |
| 远程实时视频流 / 远程桌面控制（VNC / Scrcpy） | ❌ | 暂不支持实时屏幕推流或远程触控，当前支持按需远程截屏 |

### 4. 多租户、权限与企业级特性

| 能力 | 支持状态 | 说明 |
| --- | :---: | --- |
| 单租户自托管 + `ADMIN_TOKEN` Bearer 鉴权 | ✅ | 启动自动生成并持久化至 SQLite，开箱即用 |
| 多组织 / 多租户数据隔离（Multi-Organization） | ❌ | 暂不支持 |
| 多管理员账号、RBAC 角色权限、SSO / OAuth2 / OIDC | ❌ | 暂不支持 |
| 订阅计费、设备配额与组织成员邀请 | ❌ | 暂不支持 |
| 多副本水平扩展（PostgreSQL / Redis PubSub） | ❌ | 暂不支持（当前为单机 SQLite + 内存 `WSHub`，基于 GORM 可按需扩展数据库驱动） |

---

## 目录结构

```text
freekiosk-cloud/
├── backend/                           # Go + GORM + Laravel Go (go.laravel.com)
│   ├── main.go                        # HTTP / HTTPS 入口、告警巡检与 SPA 挂载
│   ├── app/
│   │   ├── app.go                     # laravel.New(...) 装配、中间件与服务注册
│   │   ├── models/models.go           # GORM 模型（Device / Group / Profile / Revision / Alert / Audit 等）
│   │   ├── middleware/middleware.go   # 尾斜杠归一化、Admin / Device / 签名下载鉴权
│   │   ├── services/
│   │   │   ├── cloud.go               # SQLite 存储、AES-256-GCM 加解密、APK/截图管理
│   │   │   ├── config_normalizer.go   # ADB / 本地备份扁平配置 → 云端嵌套结构归一化
│   │   │   ├── drift.go               # 漂移子集比对、全量字段 Diff 与去重历史快照
│   │   │   ├── fleet.go               # 分组/模板策略解析、Provisioning QR 校验和与签名
│   │   │   ├── alerts.go              # 30s 告警巡检与飞书/企微/Slack/Discord/Webhook/ntfy/SMTP 投递
│   │   │   └── ws_hub.go              # 设备与管理控制台 WebSocket Hub（coder/websocket）
│   │   └── http/controllers/          # Device API、Admin API、Fleet API 与 WebSocket 控制器
│   ├── routes/
│   │   ├── api.go                     # /api/v1/* FreeKiosk 设备协议路由
│   │   └── bare.go                    # /health、/admin/ws、/admin/* 与 React SPA 回退
│   └── *_test.go                      # 10 组端到端自动化测试（含协议、漂移、告警、WS）
└── frontend/                          # React 19 + TypeScript + Vite 蓝白控制台
    ├── src/
    │   ├── api/client.ts              # Admin REST 客户端与 WS 地址构造
    │   ├── hooks/useAdminWebSocket.ts # /admin/ws 实时连接、首帧鉴权与指数退避重连
    │   ├── components/                # 设备表、分组模板、OTA、APK库、QR码、指令、告警、审计日志
    │   └── styles/app.css
    └── vite.config.ts
```

---

## 快速开始

### 1. 构建前端控制台（单端口运行）

```powershell
cd frontend
npm install
npm run build
```

当 `frontend/dist/index.html` 存在时，Go 后端会自动在同端口（默认 `8787`）直接托管控制台页面，生产环境无需额外部署前端服务。

### 2. 启动 Go 后端

```powershell
cd backend
go run .
```

首次启动会自动初始化 `backend/data/cloud.db`（SQLite WAL 模式），并在终端输出生成的 `Admin token`（也可通过环境变量 `ADMIN_TOKEN` 固定）。浏览器打开 `http://localhost:8787` 粘贴令牌即可登录。

### 开发模式（前后端热更新）

后端监听 `:8787`，Vite 开发服务器监听 `:5173`（已配置 `/admin`、`/api` 的 HTTP 与 WebSocket 代理）：

```powershell
# 终端 1：启动后端
cd backend
$env:ADMIN_TOKEN = "dev-admin-token"
go run .

# 终端 2：启动前端
cd frontend
npm run dev
```

---

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | 监听地址（默认允许局域网设备接入） |
| `PORT` | `8787` | 监听端口 |
| `DATA_DIR` | `./data` | 持久化根目录（存放 `cloud.db`、`apks/`、`screenshots/`） |
| `DB_PATH` | `<DATA_DIR>/cloud.db` | 自定义 SQLite 数据库路径 |
| `ADMIN_TOKEN` | 自动生成并持久化 | `/admin/*` 接口与控制台登录所需的 Bearer 令牌 |
| `ENCRYPTION_KEY` | 自动生成并持久化 | 32 字节 hex/base64 密钥（或口令），用于 AES-256-GCM 加密 `sensitive_config` 与告警通道密钥 |
| `ORG_NAME` | `Open FreeKiosk Cloud` | 设备注册时返回的组织名称与控制台标题 |
| `PUBLIC_BASE_URL` | 根据请求头自动推断 | 对外可达地址（部署在 Caddy / Nginx / Cloudflare Tunnel 后请设为 `https://你的域名`） |
| `TLS_CERT` / `TLS_KEY` | 空 | 可选 PEM 证书与私钥路径，用于直接启用原生 HTTPS |
| `FRONTEND_DIST` | 自动探测 `../frontend/dist` | 编译后的前端静态资源目录 |

---

## 使用与部署注意事项

1. **静默 OTA 与零接触 QR 必须使用 HTTPS**：FreeKiosk 客户端 `ManagedAppInstallerModule` 强制校验证书受信的 `https://` 下载地址。本地测试可使用 `cloudflared tunnel --url http://127.0.0.1:8787` 快速获得受信 HTTPS 并设置 `PUBLIC_BASE_URL`；内网长期部署推荐内网 DNS + Caddy/Let's Encrypt（DNS-01）配合 `TLS_CERT`/`TLS_KEY`。
2. **Device Owner 权限要求**：静默无弹窗安装 APK、远程重启、定时重启、以及上报硬件序列号/IMEI 均需要 FreeKiosk 处于 Device Owner 模式，且原地升级 APK 时须保持相同发布签名密钥。
3. **WebSocket 双向兼容**：`/api/v1/devices/{id}/ws` 为可选加速通道——标准官方 FreeKiosk 客户端可零修改直接以 30 秒 HTTP 轮询接入；搭配带原生 OkHttp WebSocket 客户端的 FreeKiosk 构建则自动升级为毫秒级实时唤醒。

---

## 运行测试

```powershell
# Go 后端全量端到端测试（10 组）
cd backend
go vet ./...
go test -v ./...

# 前端类型检查与生产构建
cd ../frontend
npm run build
```
