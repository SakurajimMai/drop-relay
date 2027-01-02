<div align="center">

<p><img src="./docs/assets/icon.svg" width="128" alt="DropRelay"></p>

# DropRelay（drop-relay）

<p><b>把免登录文件 / 图片 / 文本即焚中转、局域网 WebRTC P2P 飞传与三模式 MCP 智能服务收进单个 Go 静态二进制。</b></p>

<p>
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><img src="https://img.shields.io/badge/version-1.2.12-ff7b29?style=flat-square&labelColor=27272a" alt="version 1.2.12"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-MIT-52525b?style=flat-square&labelColor=27272a" alt="MIT License"></a>
  <a href="./go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B%20%C2%B7%20CGO__ENABLED%3D0-52525b?style=flat-square&labelColor=27272a" alt="Go 1.26+ CGO_ENABLED=0"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/pkgs/container/drop-relay"><img src="https://img.shields.io/badge/GHCR-linux%2Famd64%20%C2%B7%20arm64-52525b?style=flat-square&labelColor=27272a" alt="GHCR multi-arch"></a>
  <a href="#安装与快速开始"><img src="https://img.shields.io/badge/platform-Linux%20%C2%B7%20macOS%20%C2%B7%20Windows-52525b?style=flat-square&labelColor=27272a" alt="Linux · macOS · Windows"></a>
</p>

<p>
  <a href="https://sakurajimmai.github.io/drop-relay/"><b>🌐 官方网站 (Official Website)</b></a> &nbsp;·&nbsp;
  <a href="https://www.denlu.top"><b>🚀 在线正式站 (denlu.top)</b></a> &nbsp;·&nbsp;
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><b>📱 Android 客户端下载</b></a>
</p>

<p>
  <b>简体中文</b> &nbsp;·&nbsp; <a href="./README.en.md">English</a>
</p>

<p>
  <a href="#架构总览"><b>架构</b></a> &nbsp;·&nbsp;
  <a href="#功能一览"><b>功能</b></a> &nbsp;·&nbsp;
  <a href="#中转生命周期与安全销毁"><b>安全</b></a> &nbsp;·&nbsp;
  <a href="#安装与快速开始"><b>安装</b></a> &nbsp;·&nbsp;
  <a href="#客户端接入"><b>接入</b></a> &nbsp;·&nbsp;
  <a href="#面板与设置"><b>面板</b></a> &nbsp;·&nbsp;
  <a href="#开发与测试"><b>开发</b></a> &nbsp;·&nbsp;
  <a href="./RELEASE.md"><b>发版</b></a>
</p>

</div>

---

DropRelay 是一个面向自托管与内网协同的 **临时文件 / 图片 / 文本即焚中转站与局域网跨屏飞传中心**：它把流式临时网盘、剪贴板截图画廊、字节级保真阅后即焚便签、同网段 WebRTC 点对点直传、六合一多云对象存储、SQLite / MySQL 在线热切换数据库以及全链路脱敏审计统一封装进单个纯静态 Go 程序，并原生提供 Streamable HTTP、SSE 与 CLI Stdio 三种 **MCP（Model Context Protocol）** 接入端点，让浏览器、跨屏手机与 AI 智能体共用同一套 **4 位提取码** 工作流。

- **多语言工作台（默认浅色 / 深色双主题 + 隐身后台 + 8 语种自动跟随）**：前台提供文件（`/pan`）、图片（`/img`）、文本（`/txt`）、局域网飞传（`/p2p`）、MCP 接入向导（`/mcp-hub`）、游客反馈（`/feedback`）和使用文档（`/docs`），默认采用清爽浅色模式并配备 SVG 深浅主题即时切换图标，自动销毁时长最高支持 **3 天 / 7 天**；管理控制台默认禁用固定 `/admin`（防扫描统一返回 `404`），采用首次启动自动生成或 `ADMIN_PATH` 自定义的**专属隐藏安全入口**（如 `/panel-k8m4x7p2q9w5`），前后台默认自动跟随浏览器语言并原生支持 **简体中文、English、日本語、한국어、繁體中文、Español、Français、Deutsch** 8 种语言即时无刷新切换。
- **零依赖单二进制**：基于 `CGO_ENABLED=0` 纯 Go SQLite 驱动（`modernc.org/sqlite`）与 `go:embed` 静态打包，无外部 CDN 与动态库依赖，内网离线环境解压即跑。
- **防爆破与多云主权**：首次启动若未指定 `ADMIN_PASSWORD` 将自动生成 16 位随机强密码输出至启动日志（杜绝默认弱口令），并内置指数退避 IP 登录封禁；请妥善保护 `DATA_DIR`（默认 `./data`）下的 `drop-relay.db` 与存储目录。

## 目录

- [架构总览](#架构总览)
- [功能一览](#功能一览)
- [中转生命周期与安全销毁](#中转生命周期与安全销毁)
- [安装与快速开始](#安装与快速开始)
- [客户端接入](#客户端接入)
- [面板与设置](#面板与设置)
- [目录结构](#目录结构)
- [开发与测试](#开发与测试)
- [安全与隐私](#安全与隐私)
- [开源协议](#开源协议)

---

## 架构总览

<p align="center">
  <img src="./docs/assets/architecture.svg" alt="DropRelay 架构总览：前台中转站、局域网 P2P 设备、AI MCP 客户端与管理后台 → 单二进制 Go 核心引擎（路由网关、鉴权配额、中转生命周期调度、WebSocket P2P 信令、脱敏操作审计）→ 六合一可插拔存储与 SQLite/MySQL 双数据库" width="100%">
</p>

```mermaid
flowchart LR
    subgraph Clients["入口与客户端"]
        A["Web 前台中转站<br/>/pan · /img · /txt · /p2p · /mcp-hub · /feedback · /docs"]
        B["AI 智能体（三模式 MCP）<br/>/mcp · /mcp/sse · drop-relay -mcp-stdio"]
        C["隐身管理控制台 /panel-&lt;随机码&gt;<br/>配额 · 存储 · 数据库 · 令牌 · 审计"]
    end

    subgraph Core["Go 服务内核（单二进制 · CGO_ENABLED=0 · 默认 :8090）"]
        Router["HTTP 路由与内嵌静态资源<br/>go:embed web/static · -healthcheck"]
        Auth["鉴权与安全边界<br/>HMAC 会话 · 登录限流 · vtk_ 令牌<br/>远程阻断 local_path"]
        Engine["临时中转引擎 internal/store<br/>4 位提取码 · 流式直写与在线 ZIP<br/>Peek 防误焚 · 画廊租约 · 引用计数"]
        P2P["局域网飞传中心 internal/p2p<br/>同网自动发现 · 6 位配对码<br/>WebRTC 直连 + 内存流回退"]
        Audit["脱敏操作审计 internal/audit<br/>四类事件 · 密钥掩码 · CSV/JSON 导出"]
    end

    subgraph Backends["存储与持久化后端"]
        S1["六合一可插拔存储驱动<br/>local · s3 · r2 · oss · cos · sftp"]
        S2["双数据库引擎（支持热切换）<br/>SQLite WAL (drop-relay.db) · MySQL 8.0+"]
    end

    A -->|"HTTP 流式上传 / WebSocket"| Router
    B -->|"JSON-RPC 2.0 · Bearer vtk_*"| Router
    C -->|"HMAC Cookie / Bearer"| Router
    Router --> Auth --> Engine --> S1
    Engine --> S2
    Router --> P2P
    Engine --> Audit --> S2
    Auth --> Audit
```

> 分层与传输：前台中转数据面（`/api/relay/*`）、局域网飞传信令面（`/api/p2p/ws`）、AI 接入协议面（`/mcp`、`/mcp/sse`）与隐身后台控制面（`<ADMIN_PATH>/api/*`）共享同一个 Go 进程内的存储与配额调度器（`internal/store`），但各自拥有独立的鉴权与安全边界；固定 `/admin` 与 `/api/admin/*` 均硬性禁用并统一返回 `404` 以防自动化扫描探测。远程 HTTP `/mcp` 端点严禁访问服务器本地文件系统路径（`local_path`）；需要直接上传客户端本机文件时，由客户端以本地子进程方式运行 `drop-relay -mcp-stdio`，在客户端侧完成文件读取后再流式转发至中转服务端。多平台发版与双源镜像构建细则见 [`RELEASE.md`](./RELEASE.md)。

## 功能一览

| 模块 | 能力 |
| --- | --- |
| **文件中转站 (`/pan`)** | **不限制任何文件格式类型**（安装包、系统镜像、压缩包、音视频、设计工程文件均可），**默认单文件上限 2 GB（`2048 MB`）**、单批总上限 **6 GB（`6144 MB`）**（管理员可在后台最高调整至 100 GB）；内置 **8 MB 分片断点续传引擎**（弱网断线指数退避自动重连、中途已落盘字节零浪费保留、手动暂停 / 继续、跨刷新与服务端重启后原文件断点秒级匹配续传，且可无感穿透 Cloudflare 100 MB 单请求限制）；支持多文件与**整个文件夹全屏拖拽递归批量流式直传**、**多文件勾选批量 ZIP 打包**及一键全量流式 ZIP 下载，内置增量 SHA-256 校验、自定义 TTL、次数限制、阅后即焚、密码保护与**可选浏览器零知识端到端加密（`AES-256-GCM` E2EE，密钥随 `#key=` 链接片段分享，网页二维码在浏览器内生成。完整链接和二维码均含密钥，请仅发给接收人）**。 |
| **贴图画廊 (`/img`)** | 支持多图拖拽上传与 **`Ctrl + V` 直接粘贴剪贴板截图**，实时网格缩略图预览；内置高清在线画廊、全屏灯箱缩放切换与原图 ZIP 一键打包；支持**零知识端到端加密画廊与本地解密 ZIP**，开启**阅后自毁**后自动签发**一次性浏览租约令牌**，保证当前提取者完整加载全部缩略图与灯箱大图，同时立即阻断后续任何二次提取。 |
| **即焚文本 (`/txt`)** | 面向临时代码片段、长密码、API Key 与配置文件的纯文本暂存区；底层按**原始字节流原样存取**，多语言字符、缩进、特殊转义符与换行符 100% 零损还原；支持阅后即焚、独立访问密码保护与**可选 `AES-256-GCM` 零知识端到端加密**。 |
| **局域网飞传 (`/p2p`)** | 内置轻量 WebSocket 信令与**按需勾选同网自动发现与免扫码自动直连**（同网勾选设备自动互相发现并建立 P2P 直连，未勾选设备互相隐身防打扰），不依赖外网第三方 PeerJS 服务，纯内网离线环境开箱可用；支持 **6 位数字配对码**、直连链接与手机扫码配对；采用 **原生二进制 `ArrayBuffer` 满速 WebRTC `RTCDataChannel` 引擎 + W3C Perfect Negotiation 防冲突握手**，受限网段自动无缝回退内存极速流通道，并支持 **手机熄屏 Screen Wake Lock 防休眠与亮屏精确分片断点续传**、接收前确认开关、群发广播 / 单独发送、大文件拖拽与剪贴板贴图，**文件全程零落盘服务器**。 |
| **六合一多云存储** | 内置 `local`（本地磁盘零字节覆写物理擦除）、`s3`（AWS S3 / MinIO / 自建对象存储，支持 Path-Style 与 Virtual-Hosted）、`r2`（Cloudflare R2，填 Account ID 自动推导端点）、`oss`（阿里云 OSS 地域自动拼装）、`cos`（腾讯云 COS `BucketName-AppID` 推导）与 `sftp`（SSH 密码 / PEM 私钥双认证、连接复用与递归建目录）；后台支持**一键真实读写探针测试与在线热切换**。 |
| **双数据库热切换** | 默认启用纯 Go 内嵌 **SQLite WAL 引擎**（`<DataDir>/drop-relay.db`，`busy_timeout=5000ms`、外键约束与连接池调优，零外部依赖）；可选切换 **MySQL 8.0+**（自动补齐 `parseTime=true&charset=utf8mb4&loc=Local` 与 `25/10/30m` 连接池）；启动自动建表迁移，支持在管理后台测试连接、持久化引导配置（`db_config.json`）并**运行时热切换**。 |
| **三模式原生 MCP** | 同时支持现代 **Streamable HTTP**（`POST/GET/DELETE /mcp`，自动协商 `2025-03-26` / `2024-11-05` 协议与 `Mcp-Session-Id`）、传统 **HTTP + SSE**（`/mcp/sse` + `/mcp/messages`）以及 **本地 CLI Stdio 代理**（`./drop-relay -mcp-stdio`，`stdout` 严格隔离为纯 JSON-RPC 行帧）；内置 7 大工具、2 项资源与 2 套提示词模板。 |
| **MCP 接入向导 (`/mcp-hub`)** | 前台可视化实时展示节点 MCP 开关与鉴权状态，填入可选 `vtk_` 令牌即可**一键生成并复制** Cursor、Claude Desktop（HTTP 与 Stdio 双模式）、Cherry Studio 及 Cline 的标准配置 JSON。 |
| **使用文档 (`/docs`)** | 按主题查看中转、提取、端到端加密、设备配对与 MCP 使用说明。操作页的帮助图标在新标签页中打开对应章节，保留正在编辑的内容。 |
| **游客反馈建议墙 (`/feedback`)** | 面向公益站点共建的游客功能许愿、问题反馈与体验优化留言板；自动脱敏隔离游客 IP 与选填私密联系方式（**仅后台管理员可见，绝不公开泄露**），内置本机回执进度追踪与单 IP 防灌水频率限制；管理员可在后台进行**官方回复、一键标记「已采纳」**，并支持一键热切换「**直接公开上墙**」与「**先审后发**」模式。 |
| **结构化错误码与体积校验** | 前后端与 MCP 全链路对齐单文件、单图、多文件批次、纯文本字节及单 IP 配额实时拦截；所有失败响应统一返回机器可读 `error_code`（如 `FILE_TOO_LARGE`、`BATCH_TOO_LARGE`、`TEXT_TOO_LARGE`、`IP_ACTIVE_STORAGE_EXCEEDED`、`IP_UPLOAD_TRAFFIC_EXCEEDED`）、操作修复提示 `hint` 与阈值 `details`，并提供公开规范字典端点 `GET /api/error-codes`。 |
| **脱敏操作审计** | 全链路记录管理员登录 / 失败 / 限流、密码修改、策略 / 存储 / 数据库变更、强制销毁、清理任务、反馈回复与采纳，以及前台和 MCP 的创建、提取、下载、阅后即焚、密码校验失败等事件；所有密码、DSN 与云存储 SecretKey **自动掩码脱敏**，支持分类 / 状态 / 关键词检索、CSV / JSON 导出及按保留天数与最大条数自动裁剪。 |
| **热策略与防扫描防爆破** | 彻底禁用固定 `/admin` 与 `/api/admin/*`（统一伪装返回 `404` 并移除前台入口链接），支持 `ADMIN_PATH` 自定义或首次启动自动生成随机安全入口并在后台随时热更换；支持**提取码模式在线热切换**（`4d` 默认 4 位数字、`6d` 6 位数字 100 万空间、`6a` 6 位高熵字母数字 10 亿空间，旧码平滑兼容）与**提取端防遍历扫描 + 单码密码连续失败防爆破锁定**；内置**公益场景单 IP 四维防刷与容量配额**（滑动窗口上传频次 + 窗口累计上传流量 MB + 同时在存项数 + 同时在存总空间 MB，Web 与免密 MCP 共享计数并防审计放大）、**P2P WebSocket `Origin` 同源防劫持校验与单 IP 并发连接保护**、**5 次登录失败指数退避 IP 封禁**、密码修改全会话吊销与 `vtk_` 令牌 SHA-256 单向存储。 |
| **八语种无刷新国际化** | 前台六页工作台与隐身管理控制台全量内置 **简体中文 (`zh-CN`)、English (`en`)、日本語 (`ja`)、한국어 (`ko`)、繁體中文 (`zh-TW`)、Español (`es`)、Français (`fr`)、Deutsch (`de`)** 8 种语言包；支持浏览器语言自动识别、`?lang=` 参数直达与本地记忆，**切换语言零页面刷新**（不中断待上传队列与正在进行的 WebRTC P2P 会话），并严格隔离保护用户文件名与便签原文不被误译。 |

## 中转生命周期与安全销毁

<p align="center">
  <img src="./docs/assets/lifecycle-flow.svg" alt="中转生命周期与防误焚物理销毁流程：流式接收校验 → 写入活跃存储驱动 → 签发 4 位提取码 → Peek 防爬虫误焚预检 → 真人确认提取/流式打包 → 引用计数归零后物理零覆写擦除" width="100%">
</p>

**六合一存储驱动速查**

| 驱动标识 | 存储后端 | 典型配置项与特性 | 销毁方式 |
| --- | --- | --- | --- |
| `local` | 本地磁盘存储（默认） | 默认目录 `<DataDir>/items`，原子临时文件写入后重命名 | 零字节物理覆写 + `fsync` + `unlink` |
| `s3` | AWS S3 / MinIO / 兼容存储 | 支持自定义 `endpoint`、`region` 与 `force_path_style` 开关 | 远端 `DeleteObject` 同步擦除 |
| `r2` | Cloudflare R2 | 填写 `account_id` 自动拼装 `<id>.r2.cloudflarestorage.com`，默认 `auto` 区域 | 远端 `DeleteObject` 同步擦除 |
| `oss` | 阿里云对象存储 OSS | 填写 `oss-cn-hangzhou` 等地域自动拼装 Virtual-Hosted 域名，支持内网 Endpoint | 远端 `DeleteObject` 同步擦除 |
| `cos` | 腾讯云对象存储 COS | 支持 `BucketName-AppID`（如 `drop-relay-1250000000`）与 `ap-guangzhou` 等地域推导 | 远端 `DeleteObject` 同步擦除 |
| `sftp` | SFTP 远程服务器 | 支持 SSH 密码与 RSA / Ed25519 / ECDSA PEM 私钥认证，自动建目录与连接保活 | 远程 SFTP `Remove` 同步删除 |

**防误焚与物理清理策略速查**

| 机制 | 工作方式 | 解决的核心痛点 |
| --- | --- | --- |
| **两阶段 `Peek → Extract`** | 打开提取链接时先调 `GET /api/relay/{code}` 只读公开摘要，真人点击提取后再调 `POST /extract` 扣减次数 | 彻底杜绝微信、Telegram、Slack、飞书等聊天软件的 URL 预览爬虫误消耗唯一一次「阅后即焚」配额 |
| **画廊一次性浏览租约** | `/img` 开启阅后自毁并提取成功后签发短时绑定租约 Token，凭租约加载该批次缩略图与原图 | 避免多图画廊刚提取第一张缩略图即触发销毁导致其余图片 404，同时严防他人二次提取提取码 |
| **下载流引用计数保护** | 标记过期或达次数上限时先置 `PendingDelete` 阻断新请求，待所有在途下载流 `RefCount → 0` 后再删底层文件 | 防止大文件或流式多文件 ZIP 下载到一半时因恰好到达 TTL 或下载次数上限而被中途切断 |
| **字节级零覆写擦除** | `local` 驱动删除前：≤ 4 MB 文件全量写零；> 4 MB 大文件对首尾各 512 KB 头部与中央目录区写零并 `fsync` | 降低本地磁盘块残留敏感文件头、ZIP 目录索引与短文本凭证的可恢复风险 |
| **存储引擎历史绑定** | 每个中转项在 `relay_items` 中持久化写入时的驱动类型；后台热切换存储后按项路由读取与销毁 | 在管理后台从 `local` 热切换到 `r2` / `s3` 后，旧引擎上尚未过期的存量提取码依然可正常下载和到期清理 |

## 安装与快速开始

### 1. 拉取 GHCR 多架构镜像一键运行（推荐）

官方镜像原生支持 `linux/amd64` 与 `linux/arm64`（云服务器、WSL2、Apple Silicon、树莓派均可直接拉取），默认启用内嵌纯 Go SQLite，开箱即用：

```bash
# 拉取最新正式版镜像（生产环境也可固定版本标签 :v1.2.12）
docker pull ghcr.io/sakurajimmai/drop-relay:latest

# 单容器启动（数据持久化至宿主机 ./data，容器内以非特权用户 droprelay:10001 运行）
docker run -d --name drop-relay \
  -p 8090:8090 \
  -e TZ=Asia/Shanghai \
  -e MAX_FILE_MB=2048 \
  -e ADMIN_PASSWORD=yourStrongPassword \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  ghcr.io/sakurajimmai/drop-relay:latest
```

启动后即可访问：
- **前台中转站与局域网飞传**：`http://localhost:8090`
- [使用文档](http://localhost:8090/docs)
- **MCP 可视化接入向导**：`http://localhost:8090/mcp-hub`
- **隐身管理控制台**：通过 `docker logs drop-relay` 查看启动日志打印的专属随机入口（如 `http://localhost:8090/panel-k8m4x7p2q9w5`，也可通过 `-e ADMIN_PATH=/my-secret-8899` 自定义；未传 `ADMIN_PASSWORD` 时首次启动日志同时输出一次性 16 位随机强密码；访问 `/admin` 固定返回 `404`）

### 2. 下载预编译纯静态二进制（含 SHA-256 校验）

[GitHub Releases](https://github.com/SakurajimMai/drop-relay/releases/latest) 提供 Linux、macOS、Windows 六大架构的 `CGO_ENABLED=0` 单文件归档包、**纯原生 Kotlin + Jetpack Compose Android 客户端安装包（`drop-relay_<version>_android.apk`，详见 [`android/README.md`](./android/README.md)）** 与 `checksums.txt`，无需安装 Go、Node.js 或 SQLite 运行时。

**Linux（`amd64` / `arm64`）**

```bash
VERSION="v1.2.12"
ARCH="amd64"   # ARM64 服务器或树莓派请改为 arm64

curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/checksums.txt"
sha256sum --ignore-missing -c checksums.txt

tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

**macOS（Apple Silicon `arm64` / Intel `amd64`）**

```bash
VERSION="v1.2.12"
ARCH="arm64"   # Intel Mac 请改为 amd64

curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/checksums.txt"
grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -

tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

**Windows（PowerShell `amd64` / `arm64`）**

```powershell
$Version = "v1.2.12"
$Arch = "amd64"   # Windows on ARM 请改为 arm64
$ZipFile = "drop-relay_${Version}_windows_${Arch}.zip"

Invoke-WebRequest "https://github.com/SakurajimMai/drop-relay/releases/download/$Version/$ZipFile" -OutFile $ZipFile
Invoke-WebRequest "https://github.com/SakurajimMai/drop-relay/releases/download/$Version/checksums.txt" -OutFile "checksums.txt"

$ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLower()
if (-not (Select-String -Path "checksums.txt" -Pattern "^$ActualHash\s+\*?$ZipFile$")) {
    throw "SHA-256 校验失败: $ZipFile"
}

Expand-Archive -Path $ZipFile -DestinationPath . -Force
.\drop-relay.exe -addr :8090 -data .\data -admin-password yourStrongPassword
```

### 3. 使用 Docker Compose 编排（支持联动 MySQL 8.0+）

仓库内置多阶段构建 [`Dockerfile`](./Dockerfile) 与 [`docker-compose.yml`](./docker-compose.yml)，挂载宿主机目录时由 [`docker-entrypoint.sh`](./docker-entrypoint.sh) 自动修正 `/data` 权限并降权运行：

```bash
git clone https://github.com/SakurajimMai/drop-relay.git
cd drop-relay

# 按需复制环境变量模板（可配置端口、单文件上限、管理员初始密码或 MySQL 连接参数）
cp .env.example .env

# 构建并后台启动（默认持久化在 ./data/drop-relay.db）
docker compose up -d --build
docker compose ps
```

> 切换 MySQL 8.0+：在 `.env` 中填入 `DB_DRIVER=mysql` 与 `DB_DSN=droprelay:changeMe@tcp(mysql:3306)/drop_relay?parseTime=true&charset=utf8mb4&loc=Local`（或取消 `docker-compose.yml` 中 `mysql` 服务注释），也可在容器启动后直接进入管理控制台「数据库引擎配置」页签在线测试并热切换。

### 4. 从源码本地编译

```bash
# 需要 Go 1.26+（全程 CGO_ENABLED=0 纯静态编译）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -addr :8090 -data ./data -max-file-mb 2048 -max-batch-mb 6144 -admin-password yourStrongPassword
```

### 5. 用 curl 与内置探针验证

```bash
# 1. 原生二进制健康探针（返回码 0 表示实例就绪，亦用于容器 HEALTHCHECK）
./drop-relay -healthcheck -addr 127.0.0.1:8090

# 2. 查看站点公开状态与配额池水位
curl -s http://127.0.0.1:8090/api/stats

# 3. 创建一个 30 分钟有效、阅后即焚的临时文本便签，返回 4 位提取码
curl -s http://127.0.0.1:8090/api/relay/text \
  -H "Content-Type: application/json" \
  -d '{"title":"临时密钥交接","content":"API_KEY=sk-demo-123456","ttl_seconds":1800,"burn_after_read":true}'

# 4. 验证 Streamable HTTP MCP 协议握手（返回 Mcp-Session-Id 响应头与服务端能力声明）
curl -i -s -X POST http://127.0.0.1:8090/mcp \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"curl-check","version":"1.2.12"}}}'
```

## 客户端接入

DropRelay 同时暴露标准 HTTP 中转接口、WebSocket 局域网信令接口与三模式 MCP 服务端点（你也可以直接打开在线站点的 `/mcp-hub` 页面一键复制客户端配置）：

| 协议 / 通道 | 方法与路径 / 命令 | 鉴权与说明 |
| --- | --- | --- |
| **MCP Streamable HTTP** | `POST / GET / DELETE /mcp` | 推荐现代客户端使用；开启强制鉴权时带 `Authorization: Bearer vtk_...`，自动管理 `Mcp-Session-Id` |
| **MCP HTTP + SSE** | `GET /mcp/sse`、`POST /mcp/messages` | 兼容旧版 SSE 客户端；支持 `Authorization: Bearer vtk_...` |
| **MCP 本地 CLI Stdio** | `drop-relay -mcp-stdio -mcp-url <url>` | 本地子进程模式（读取环境变量 `MCP_URL` / `MCP_TOKEN`），**独家支持 `local_path` 上传客户端本机文件** |
| **中转 REST 数据面** | `POST /api/relay/upload`、`POST /api/relay/text`、`GET /api/relay/{code}`、`POST /api/relay/{code}/extract` | 前台与自动化脚本共用；提取受密码保护项时传入密码或租约令牌 |
| **大文件分片断点续传** | `POST /api/upload/init`、`GET / DELETE /api/upload/{id}`、`POST\|PATCH /api/upload/{id}/chunk`、`POST /api/upload/{id}/complete` | `X-Upload-Token` 会话鉴权；默认 8 MB 分片、增量 SHA-256 序列化、中途断流字节保留、幂等合并提交与本地零拷贝 `Rename` |
| **文件下载 / 流式打包** | `GET /api/relay/{code}/file/{fileID}`、`GET /api/relay/{code}/zip` | 单文件流式直下或多文件在线合成 ZIP 流 |
| **局域网 P2P 信令** | `GET /api/p2p/ws` | WebSocket 升级端点，负责同网设备发现、6 位码配对、WebRTC SDP/ICE 交换与内存流回退 |
| **游客反馈与错误码字典** | `GET / POST /api/feedback`、`GET /api/error-codes` | 游客反馈提交与查询（联系方式严格仅后台可见）；`GET /api/error-codes` 返回全站标准错误码与修复建议字典 |
| **状态与健康检查** | `GET /api/stats`、`drop-relay -healthcheck` | 无需鉴权，返回站点上传开关、P2P 在线数与配额池实时水位 |

**1. Cursor / Cline（Streamable HTTP 推荐）**

```json
{
  "mcpServers": {
    "drop-relay": {
      "type": "streamableHttp",
      "url": "http://127.0.0.1:8090/mcp",
      "headers": {
        "Authorization": "Bearer vtk_your_optional_token"
      }
    }
  }
}
```

> 若管理后台保持默认「免密开放（`mcp_require_token = false`）」，可省略 `headers` 字段直接连接；公网部署建议在管理控制台「MCP 服务管理」开启「强制 Token 鉴权」并签发专用 `vtk_...` 令牌。

**2. Claude Desktop / 本地 CLI Stdio 代理模式（支持直传客户端本地文件 `local_path`）**

```json
{
  "mcpServers": {
    "drop-relay": {
      "command": "/usr/local/bin/drop-relay",
      "args": [
        "-mcp-stdio",
        "-mcp-url",
        "http://127.0.0.1:8090"
      ],
      "env": {
        "MCP_TOKEN": "vtk_your_optional_token"
      }
    }
  }
}
```

**内置 MCP 工具、资源与提示词一览**

| 类型 | 名称 / URI | 功能说明 |
| --- | --- | --- |
| Tool | `relay_create_text` | 创建临时文本、代码或密钥便签（支持自定义 TTL、密码与阅后即焚），返回 4 位提取码与分享直链 |
| Tool | `relay_extract_text` | 按 4 位提取码（及可选密码）原样提取文本内容，精准反馈剩余次数或是否已触发阅后即焚 |
| Tool | `relay_upload_file` | 批量上传文件（`pan`）或图片画廊（`img`），返回提取码、直链、ZIP 打包链接、二维码与各文件 SHA-256 |
| Tool | `relay_inspect` | **零消耗预检**：查看提取码文件清单、大小、加密状态与剩余存活秒数，不扣减阅后即焚次数 |
| Tool | `relay_download_file` | 智能读取中转文件：文本 ≤ 5 MB 返回 UTF-8 文本块，图片 ≤ 5 MB 返回 MCP `image` 视觉内容块，超大或二进制文件不误焚并返回直链 |
| Tool | `relay_destroy` | 按 4 位提取码提前物理擦除中转数据并释放配额 |
| Tool | `relay_server_status` | 查询节点上传开关、当前活跃存储驱动、单文件限制与各池实时容量水位 |
| Resource | `drop-relay://status` | 只读节点实时配额、存储引擎与上传状态 JSON |
| Resource | `drop-relay://relay/{code}` | 按 4 位提取码无损读取公开中转项元数据（例如 `drop-relay://relay/1234`） |
| Prompt | `share-code-or-text` / `extract-by-code` | 一键归档分享代码配置生成提取码、按 4 位提取码自动先检视类型再安全提取 |

**Nginx 反向代理参考配置（支持大文件无缓冲流式直传与 P2P WebSocket）**

```nginx
server {
    listen 80;
    server_name relay.example.com;

    # 允许默认 2 GB 单文件与 6 GB 多文件批次流式直传，关闭网关请求/响应落盘缓冲
    client_max_body_size 6200m;
    proxy_request_buffering off;
    proxy_buffering off;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 支持局域网飞传 /api/p2p/ws WebSocket 升级与 MCP SSE 长连接
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
}
```

## 面板与设置

DropRelay 的前端界面全部内嵌于 `web/static/`，分为免登录前台工作台（`/`）与隐身安全入口管理控制台（`<ADMIN_PATH>`，默认自动生成 `/panel-<随机码>`，固定 `/admin` 返回 `404`），均支持右上角 / 侧栏一键无刷新切换 8 种界面语言（或通过 `?lang=en`、`?lang=ja`、`?lang=ko`、`?lang=zh-CN` 等参数直达）：

| 页面 / 页签 | 路径 | 主要能力 |
| --- | --- | --- |
| 文件中转 Pan | `/`、`/pan` | 多文件全屏拖拽流式上传、自定义 TTL / 次数 / 密码 / 阅后即焚、4 位提取码与二维码分享、单文件与流式 ZIP 提取 |
| 图片画廊 Img | `/img` | 拖拽选图与 `Ctrl + V` 剪贴板截图直贴、高清缩略图网格、全屏灯箱预览、一次性租约阅后自毁 |
| 文本暂存 Txt | `/txt` | 代码 / 密钥 / 配置原始字节保真暂存、一键复制、阅后即焚与密码保护 |
| 局域网飞传 P2P | `/p2p`、`/qq` | 同网在线设备自动发现、6 位设备码 / 扫码配对、接收前确认开关、实时传输速率、WebRTC 直连与内存流自动回退 |
| MCP 智能接入 | `/mcp-hub` | 实时检测站点 MCP 状态、填入 `vtk_` 令牌可视化生成 Cursor / Claude / Cherry Studio / Cline 接入配置 |
| 使用文档 | `/docs` | 文件、图片、文本、提取与安全、设备互传、反馈和 [MCP 工具与示例](http://localhost:8090/docs#mcp-hub) |
| 游客反馈建议 | `/feedback` | 提交功能许愿 / 问题反馈（选填私密联系方式仅管理员可见）、本机回执进度追踪、查看「已采纳」榜单与管理员官方回复 |
| 后台 · 运行总览 | `<ADMIN_PATH>` | 实时监控文件 / 图片 / 文本三池水位、总存储占用、P2P 在线设备数、各存储驱动分布，一键巡检过期项或清空全部在存数据 |
| 后台 · 在存项管理 | `<ADMIN_PATH>` | 按模块与关键词检索全部在存提取码，查看下载进度、所属存储后端与到期时间，支持管理员一键强制物理销毁 |
| 后台 · 游客反馈管理 | `<ADMIN_PATH>` | 查看游客建议与私密联系方式 / 来源 IP，支持弹窗官方回复、一键标记「已采纳」、隐藏 / 公开及切换「直接公开 / 先审后发」模式 |
| 后台 · 存储后端 | `<ADMIN_PATH>` | 在线配置 `local` / `s3` / `r2` / `oss` / `cos` / `sftp` 六套存储参数，支持一键真实写入-读取-删除探针测试与热切换 |
| 后台 · 数据库引擎 | `<ADMIN_PATH>` | 查看当前 SQLite / MySQL 连接延迟、版本、连接池与各表行数，支持连接测试、保存 `db_config.json` 引导配置与运行时热切换 |
| 后台 · MCP 服务管理 | `<ADMIN_PATH>` | 热切换「启用 MCP 服务」与「强制 Token 鉴权」，签发 / 吊销 `vtk_...` 访问令牌并追踪每个令牌的调用次数与最近使用时间 |
| 后台 · 操作审计日志 | `<ADMIN_PATH>` | 按分类（管理 / 中转 / 安全 / MCP）、状态与关键词分页检索脱敏日志，支持导出 CSV / JSON、按天清理或清空历史 |
| 后台 · 配额策略与安全 | `<ADMIN_PATH>` | 热切换维护模式、公告、容量配额与审计保留策略，**在线随机更换后台安全入口路径**（旧路径立即 404 失效）并修改管理员密码 |

**命令行参数与环境变量速查**

环境变量统一采用**无前缀简洁命名**。配置优先级为：**显式 CLI 参数 > 显式环境变量 > 管理后台保存的持久化配置（`db_config.json` 与 `admin_kv_settings`） > 内置默认值**。

| CLI 参数 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `-addr` | `ADDR` / `PORT` | `:8090` | HTTP 服务监听地址（仅设 `PORT=8090` 时自动拼接为 `:8090`） |
| `-data` | `DATA_DIR` | `./data` | 本地文件存储、默认 SQLite 数据库与引导配置的持久化根目录 |
| `-max-file-mb` | `MAX_FILE_MB` | `2048` | 初始单文件最大体积（MB，默认 **2 GB**，不限文件格式类型），启动后可在管理后台热自定义（最高 100 GB） |
| `-max-batch-mb` | `MAX_BATCH_MB` | `6144` | 初始单批次多文件总体积上限（MB，默认 **6 GB**），启动后可在管理后台热自定义 |
| `-ip-upload-limit` | `IP_UPLOAD_LIMIT` | `20` | 单 IP 在统计时间窗口内的最大上传/创建次数（跨网页与免密 MCP 生效，`0` 为不限制，支持后台热调整） |
| `-ip-upload-window` | `IP_UPLOAD_WINDOW_SEC` | `60` | 单 IP 上传频率与流量限流滑动窗口秒数（`10 ~ 86400`，支持后台热调整） |
| `-ip-max-active` | `IP_MAX_ACTIVE_ITEMS` | `30` | 单 IP 允许同时在存的未过期中转项数量上限（旧项到期或销毁后立即释放，`0` 为不限制，支持后台热调整） |
| `-ip-max-active-mb` | `IP_MAX_ACTIVE_MB` | `6144` | 单 IP 允许同时占用的在存总空间上限（MB，默认 **6 GB**，旧项到期或销毁后立即释放，`0` 为不限制，支持后台热调整） |
| `-ip-upload-max-mb` | `IP_UPLOAD_MAX_MB` | `10240` | 单 IP 在统计时间窗口内允许累计上传的总流量上限（MB，默认 **10 GB**，防传完即删刷带宽，`0` 为不限制，支持后台热调整） |
| `-pin-mode` | `PIN_MODE` | `4d` | 新中转项提取码生成模式：`4d`（4 位数字默认）、`6d`（6 位数字）或 `6a`（6 位高熵字母数字），支持后台热切换且历史提取码平滑兼容 |
| `-ip-extract-fail-limit` | `IP_EXTRACT_FAIL_LIMIT` | `15` | 单 IP 在统计窗口内探测无效提取码或输错密码的最大失败次数，超限触发指数退避封禁（跨网页与 MCP 生效，`0` 为不限制） |
| `-ip-extract-window` | `IP_EXTRACT_WINDOW_SEC` | `60` | 单 IP 提取防遍历与密码防爆破滑动时间窗口秒数（`10 ~ 86400`，支持后台热调整） |
| `-admin-path` | `ADMIN_PATH` | 自动生成 `/panel-<随机码>` | 管理控制台专属隐藏入口路径（8~64 位，禁止设为 `/admin`；首次生成后自动持久化并支持后台在线热切换） |
| `-admin-password` | `ADMIN_PASSWORD` | 首次启动自动生成 16 位强密码 | 管理控制台初始密码（未传时首次启动随机生成并打印至日志；一旦落库或后台修改则以数据库哈希为准） |
| — | `SECRET` | 自动随机生成 | 提取租约与后台管理会话的 HMAC 签名密钥（生产多实例或固定会话建议显式配置） |
| `-db-driver` | `DB_DRIVER` | `sqlite` | 数据库驱动：`sqlite`（纯 Go 内嵌 WAL 模式）或 `mysql`（MySQL 8.0+） |
| `-db-dsn` | `DB_DSN` | `<DataDir>/drop-relay.db` | SQLite 数据库文件路径，或标准 MySQL DSN 连接串 |
| `-db-sqlite-path` | `DB_SQLITE_PATH` | `<DataDir>/drop-relay.db` | 自定义 SQLite 数据库文件路径（可选） |
| `-db-host` | `DB_HOST` | `127.0.0.1` | MySQL 主机地址（当 `DB_DRIVER=mysql` 且 `DB_DSN` 为空时生效） |
| `-db-port` | `DB_PORT` | `3306` | MySQL 端口（当 `DB_DSN` 为空时生效） |
| `-db-user` | `DB_USER` | — | MySQL 用户名（当 `DB_DSN` 为空时生效） |
| `-db-password` | `DB_PASSWORD` | — | MySQL 密码（当 `DB_DSN` 为空时生效） |
| `-db-name` | `DB_NAME` | — | MySQL 数据库名，例如 `drop_relay`（当 `DB_DSN` 为空时生效） |
| `-mcp-stdio` | — | `false` | 以本地 MCP Stdio 代理子进程模式运行（日志严格输出至 `stderr`） |
| `-mcp-url` | `MCP_URL` | `http://127.0.0.1:8090` | `-mcp-stdio` 模式转发连接的目标在线 DropRelay 服务地址 |
| `-mcp-token` | `MCP_TOKEN` | — | `-mcp-stdio` 访问令牌（当后台开启强制 Token 鉴权时填入 `vtk_...`） |
| `-healthcheck` | — | `false` | 探测本机 `/api/stats` 健康状态并以退出码 `0` / `1` 立即返回 |

## 目录结构

```text
drop-relay/
├── main.go                       # 程序入口：HTTP 服务生命周期、优雅停机、-healthcheck 与 -mcp-stdio 分发
├── internal/
│   ├── config/                   # CLI 参数与无前缀环境变量解析（ADDR、DATA_DIR、DB_*、MCP_* 等）
│   ├── db/                       # 纯 Go SQLite WAL 与 MySQL 8.0+ 双引擎管理器、自动迁移建表与运行时热切换
│   ├── storage/                  # 六合一可插拔存储驱动（local 零覆写、s3、r2、oss、cos、sftp）与读写探针
│   ├── store/                    # 临时中转核心调度：4 位提取码、Peek/Extract、画廊租约、引用计数与定时清理
│   ├── admin/                    # 管理员密码哈希、HMAC 会话、IP 登录限流、配额策略与 vtk_ 令牌管理
│   ├── audit/                    # 全链路自动脱敏操作审计、分页筛选、CSV/JSON 导出与保留期裁剪
│   ├── mcp/                      # 三模式 MCP 服务端（Streamable HTTP / SSE / CLI Stdio）、7 工具与资源模板
│   ├── p2p/                      # 局域网飞传 WebSocket 信令中心、同网自动发现与内存配对流回退通道
│   ├── qr/                       # 纯 Go 零外部依赖矢量 SVG 二维码生成器
│   └── server/                   # HTTP 路由网关、流式单文件/ZIP 传输处理器、管理 API 与集成测试套件
├── web/
│   ├── embed.go                  # go:embed 静态文件系统导出
│   └── static/                   # 内嵌暗黑极客风前台（index.html）、管理后台（admin.html）、8 语种 i18n 引擎与原生 JS/CSS
├── docs/
│   └── assets/                   # 文档矢量图示（icon.svg、architecture.svg、lifecycle-flow.svg、release-pipeline.svg）
├── .github/
│   ├── dependabot.yml            # Go Modules 与 GitHub Actions 自动更新配置
│   └── workflows/                # CI 质量门禁（ci.yml）与 6 平台二进制 + 双架构镜像自动发版流水线（release.yml）
├── Dockerfile                    # 多阶段纯静态交叉编译与 Alpine 非特权用户（droprelay:10001）加固镜像
├── docker-compose.yml            # 单容器开箱编排与可选 MySQL 8.0 联动模板
├── docker-entrypoint.sh          # 容器挂载目录权限自动修正与 su-exec 降权启动脚本
├── .env.example                  # 无前缀环境变量配置模板（中英双语注释）
├── README.md                     # 简体中文主页文档
├── README.en.md                  # 英文主页文档（English README）
├── RELEASE.md                    # 简体中文 SemVer 发版与多架构镜像分发手册
└── RELEASE.en.md                 # 英文发版与多架构镜像分发手册（English Release Guide）
```

## 开发与测试

项目所有测试套件（含内嵌 SQLite 持久化、SFTP 内存 SSH 服务模拟、对象存储协议桩、MCP 三模式子进程联调与并发竞态测试）均不依赖外部数据库或公网连接，可在离线环境完整运行：

```bash
# 1. 纯静态编译模式静态检查（确认零 CGO 依赖）
CGO_ENABLED=0 go vet ./...

# 2. 纯 Go（CGO_ENABLED=0）全量单元与集成测试
CGO_ENABLED=0 go test -count=1 ./...

# 3. 开启并发竞态检测器（-race）复跑全量测试套件
go test -race -count=1 ./...

# 4. 校验全部内嵌前端原生 JS 脚本语法（需 Node.js >= 20）
for f in web/static/js/*.js; do node --check "$f"; done

# 5. 构建生产级裁剪版单文件静态二进制并核验 CLI 参数说明
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -h
```

完整的语义化版本标签规范、6 平台交叉编译产物说明与容器镜像双源推送流程见 [`RELEASE.md`](./RELEASE.md)。

## 安全与隐私

- **数据目录隔离**：`<DataDir>/drop-relay.db`、`<DataDir>/db_config.json` 与 `<DataDir>/items/` 包含中转文件、配置哈希与审计记录，请勿将 `DATA_DIR` 暴露在公开静态文件目录或提交至版本库。
- **隐身入口与强口令防爆破**：固定 `/admin`、`/api/admin/*` 及未带安全前缀的后台静态资源全部伪装返回 `404`，且前台界面不暴露任何后台链接；首次启动自动生成随机安全入口（如 `/panel-k8m4x7p2q9w5`）与 16 位随机强密码输出至启动日志（并采用 SHA-256 常量时间比对路由段与 5 次失败指数退避 IP 封禁）；在后台修改密码或安全入口路径后立即生效。
- **令牌单向存储**：管理后台签发的 `vtk_...` MCP 访问令牌仅在创建时展示一次明文，数据库仅保存 SHA-256 摘要与脱敏前缀，泄露后可在后台随时一键吊销。
- **远程路径隔离**：远程 HTTP `/mcp` 与 `/mcp/sse` 端点在代码层硬性阻断 `local_path` / `file_path` 参数并记录安全审计事件，彻底防止通过 MCP 探测或读取服务器本机敏感文件。
- **最小权限容器**：官方容器镜像基于 `alpine:3.21`，固定以非 root 用户 `droprelay`（UID/GID `10001`）运行服务进程，默认启用 `X-Content-Type-Options: nosniff`、`X-Frame-Options: SAMEORIGIN` 与 `Referrer-Policy: no-referrer` 响应头。

## 开源协议

- **本项目**：采用 **[MIT License](./LICENSE)** 开源发布（`Copyright (c) 2026 Sakurajima Mai and DropRelay contributors`）。
- **第三方依赖**：Go 运行时依赖声明见 [`go.mod`](./go.mod)（主要包括 `modernc.org/sqlite`、`github.com/go-sql-driver/mysql`、`github.com/pkg/sftp`、`golang.org/x/crypto` 与 `gorilla/websocket`，均采用 BSD / MIT / MPL 等宽松开源许可）。

<p align="center"><sub>如果这个项目对你有帮助，欢迎点亮 Star 或前往 <a href="https://github.com/SakurajimMai/drop-relay/issues">GitHub Issues</a> 反馈问题与想法。</sub></p>
