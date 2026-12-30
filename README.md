# DropRelay 临时中转站 (Temporary File Relay & LAN P2P Hub)

[![CI](https://github.com/SakurajimMai/drop-relay/actions/workflows/ci.yml/badge.svg)](https://github.com/SakurajimMai/drop-relay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/SakurajimMai/drop-relay?display_name=tag&sort=semver)](https://github.com/SakurajimMai/drop-relay/releases/latest)
[![GHCR Multi-Arch](https://img.shields.io/badge/GHCR-linux%2Famd64%20%7C%20arm64-2496ED?logo=docker&logoColor=white)](https://github.com/SakurajimMai/drop-relay/pkgs/container/drop-relay)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B%20(CGO__ENABLED%3D0)-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](https://opensource.org/licenses/MIT)

> **一句话定位**：单二进制、免登录的文件/图片/文本临时中转与局域网 WebRTC P2P 飞传中心，内置六合一多云存储、SQLite/MySQL 双数据库、全链路操作审计与三模式 MCP 智能接入服务。  
> *Single-binary, zero-login temporary file/image/text relay & LAN WebRTC P2P transfer hub in Go — with 6-in-1 cloud storage, SQLite/MySQL, audit logs, and tri-mode MCP server.*
>
> 📌 **仓库标识说明**：官方仓库为 **[`SakurajimMai/drop-relay`](https://github.com/SakurajimMai/drop-relay)**，GHCR 多架构镜像地址为 `ghcr.io/sakurajimmai/drop-relay`（完整发版与双源镜像推送指南详见 [RELEASE.md](RELEASE.md)）。

**DropRelay** 是一款聚焦**「临时中转、即焚快传与跨屏互传」**的**单二进制、免登录、极客暗黑风文件临时中转与局域网飞传中心**，内置 **MCP (Model Context Protocol) 双协议 AI 智能接入服务**、**可视化管理后台 (`/admin`)**、**可插拔多云存储引擎**、**SQLite / MySQL 可切换持久化数据库**与**操作审计日志系统**。所有静态前端资源通过 `go:embed` 内嵌于单个 Go 可执行文件中，零外部 CDN 依赖，内网离线环境同样开箱即用。

## 核心功能模块

1. **小文件临时中转站 (`/pan` / `/`)**
   - 支持点击选择与**全屏拖拽多文件批量上传**（流式直写存储引擎，低内存占用）
   - 自动生成 **4 位数字提取码 + 一键提取链接 + 矢量扫码提取二维码**
   - 支持**单文件下载**与多文件**在线流式 ZIP 打包下载**，自动计算 SHA-256 校验值
   - 支持自定义自动销毁时间（5 分钟 ~ 24 小时）、**下载次数限制 / 阅后即焚**、**可选访问密码保护**与**提前手动物理销毁**

2. **临时图片中转站 (`/img`)**
   - 支持多图拖拽选择与 **`Ctrl + V` 直接粘贴剪贴板截图**，实时缩略图网格预览
   - 支持**阅后自毁保护**（采用一次性浏览租约令牌，确保当前提取者正常加载全部缩略图与灯箱大图，同时立即阻断二次提取）
   - 在线高清画廊 + 全屏灯箱缩放切换 + 一键打包下载原图（ZIP）

3. **文本临时中转站 (`/txt`)**
   - 专为纯文本、长密码、API Token、代码与配置文件设计的临时暂存区
   - 底层原始字节级存储，特殊转义符、换行与多语言字符 100% 原样还原
   - 支持**阅后即焚**（首次提取返回后立即销毁）与访问密码保护

4. **局域网飞传 (`/p2p` / `/qq`)**
   - 内置轻量 WebSocket 信令与**同网段在线设备自动发现**（无需依赖第三方外网 PeerJS 服务，内网离线环境同样可用）
   - 支持 **6 位数字设备 ID 配对**、**专属直连链接**、**手机扫码配对**与**同网设备一键连接**
   - 基于 **WebRTC `RTCDataChannel` 点对点直连 + 内存配对流通道自动回退**，支持群发广播与单设备私聊、拖拽发送大文件及 `Ctrl + V` 粘贴截图实时预览，文件全程不落盘服务器

5. **可视化管理后台 (`/admin`)、6 大可插拔存储后端与数据库引擎**
   - **总览与实时运维**：实时监控各模块容量池、P2P 在线设备数、各存储后端在存分布，支持一键巡检清理过期项或全量清空在存数据。
   - **6 大多云存储引擎在线热切换**（自带连接与读写探针测试，切换生效存储后，历史旧存储引擎上的未过期文件仍可正常提取与到期自动清理）：
     - `local` — **本地磁盘存储**（默认 `<DataDir>/items`，支持零覆写物理安全擦除）
     - `s3` — **S3 兼容对象存储**（AWS S3 / MinIO / 自建对象存储，支持 Path-Style 与 Virtual-Hosted）
     - `r2` — **Cloudflare R2**（填写 Account ID 自动推导 R2 Endpoint，默认 `auto` 区域）
     - `oss` — **阿里云对象存储 OSS**（支持 `oss-cn-hangzhou` 等 Region 自动推导 Virtual-Hosted 域名）
     - `cos` — **腾讯云对象存储 COS**（支持 `BucketName-AppID` 与 `ap-guangzhou` 等 Region 自动推导域名）
     - `sftp` — **SFTP 远程服务器**（支持密码认证与 SSH PEM 私钥认证、连接复用与自动建目录）
   - **SQLite / MySQL 可切换数据库引擎**（`internal/db`，保持 `CGO_ENABLED=0` 纯 Go 单二进制编译）：
     - 默认 `sqlite`：纯 Go 驱动 `modernc.org/sqlite`，数据库文件 `<DataDir>/vitoolbox.db`，启用 WAL、`busy_timeout=5000ms`、外键约束与连接池调优，零外部依赖。
     - 可选 `mysql`：`github.com/go-sql-driver/mysql`，强制补齐 `parseTime=true&charset=utf8mb4&loc=Local`，内置连接池（`MaxOpenConns=25` / `MaxIdleConns=10` / `ConnMaxLifetime=30m`）。
     - 自动建表迁移：`relay_items`、`relay_files`、`admin_kv_settings`、`audit_logs`、`schema_migrations` 及高频查询复合索引；旧版 `metadata.json` 与 `admin_settings.json` 在新库为空时自动无损导入（不删除旧文件）。
     - 管理后台「数据库引擎配置」页签可查看当前引擎类型、连接延迟、版本与各表行数，支持测试连接、保存引导配置（`<DataDir>/db_config.json`）并在目标库可直连时运行时热切换。
   - **操作审计日志**：记录管理员登录/失败/限流、退出、修改密码、策略/存储/数据库配置调整、强制销毁、手动清理、清空全部数据，以及前台创建/提取/下载/阅后即焚/销毁/密码校验失败等事件；支持分类/状态/关键词筛选、分页、CSV/JSON 导出、按天保留或清空历史（清理动作本身也会写入新审计记录），并内置保留天数与最大条数自动裁剪策略。所有详情自动脱敏，不记录明文密码与云存储 SecretKey。
   - **在存中转项管理**：按模块与关键词检索全部在存文件/图片/文本，支持管理员一键强制销毁。
   - **系统策略热更新与安全防护**：无需重启即可动态调整维护模式（暂停/恢复新上传）、站点标题、全局顶部公告、单文件/批次/图片/文本体积上限、池容量配额、TTL 上限与审计日志容量策略；内置 IP 登录防爆破限流与密码修改自动吊销旧会话机制。

6. **原生 MCP (Model Context Protocol) 服务与前台智能接入向导 (`/mcp-hub`)**
   - **纯 Go 零 CGO 三模式传输支持**：
     - **Streamable HTTP 主端点 (`/mcp`)**：完整支持 `POST / GET / DELETE /mcp`、`Mcp-Session-Id` 会话管理与协议版本 `2025-03-26` / `2024-11-05` 自动协商，推荐在 Kettu、Cursor、Windsurf、Cline 等现代客户端中直接粘贴 URL 使用。
     - **HTTP + SSE 兼容端点 (`/mcp/sse` + `/mcp/messages`)**：兼容传统 SSE 模式的 MCP 客户端。
     - **本地 CLI Stdio 代理模式 (`./drop-relay -mcp-stdio`)**：供 Claude Desktop 等桌面客户端以本地子进程方式启动，底层自动转发至运行中的 DropRelay HTTP 实例以获取在线可访问的 **4 位提取码、直链与二维码**，并**独家支持读取客户端本地文件路径 (`local_path`) 直传中转站**（远程 HTTP `/mcp` 严格禁止读取服务端本地路径以防任意文件读取风险；`stdout` 严格仅输出 JSON-RPC 帧）。
   - **7 大实用 MCP 工具 + Resources + Prompts**：
     - `relay_create_text` / `relay_extract_text`：创建与提取临时文本、代码、密钥便签（支持密码保护与阅后即焚）。
     - `relay_upload_file`：批量上传文件 (`pan`) 或图片画廊 (`img`)，返回 4 位提取码、分享链接、ZIP 打包直链、二维码与各文件 SHA-256。
     - `relay_inspect`：不消耗阅后即焚配额查看提取码元数据与文件清单。
     - `relay_download_file`：智能读取文件内容（文本类 ≤5MB 返回 UTF-8 文本块，图片 ≤5MB 返回 MCP `image` 视觉内容块，超大或二进制文件不误焚并返回直链与 ZIP 下载地址）。
     - `relay_destroy` / `relay_server_status`：按提取码提前物理销毁中转数据、查询节点实时配额与上传状态。
     - 内置资源 `vitoolbox://status`、`vitoolbox://relay/{code}` 与快捷提示词 `share-code-or-text`、`extract-by-code`。
   - **前台 `/mcp-hub` 可视化配置生成器与 `/admin` 令牌管理**：
     - 前台左侧导航进入 **「MCP 智能接入」(`/mcp-hub`)** 即可实时查看站点 MCP 状态、一键复制 Kettu / Cursor / Claude Desktop (HTTP & Stdio) / Cherry Studio & Cline 的 JSON 配置。
     - 管理后台 `/admin` **「MCP 服务管理」** 支持热切换 `启用 MCP 服务`、`强制 Token 鉴权`，以及签发/吊销一次性 `vtk_...` 访问令牌（数据库仅存 SHA-256 哈希与脱敏前缀，支持调用次数统计与全链路审计日志追踪 `actor: "mcp:<令牌名>"`）。

## 安全与物理销毁机制

- **字节级零覆写擦除 (`local` 存储驱动)**：本地存储文件到期、达到提取次数上限或手动销毁时，先对磁盘文件执行零字节覆写（4MB 以内全量覆写，大文件覆写首尾各 512KB 文件头与中央目录区）并 `fsync`，随后解除文件系统链接；对象存储与 SFTP 后端自动同步删除远端对象。
- **防聊天预览误焚保护**：通过提取链接打开开启了「阅后即焚」的内容时，采用先 `Peek` 元数据、需真人点击确认后再执行销毁提取的两阶段设计，防止即时通讯软件的 URL 预览爬虫误消耗唯一提取次数。
- **流式传输引用计数**：正在下载中的文件流由引用计数器保护，确保最后一次下载完整传输完毕后立即触发清理；元数据持久化到数据库后重启仍可恢复未过期中转项与引用保护状态。

## 预编译多架构二进制与 GHCR 镜像快速安装

无需安装 Go 或 Node.js 编译环境，可直接拉取 GitHub Container Registry (GHCR) 官方多架构容器镜像，或从 GitHub Releases 下载对应平台的单文件纯静态二进制包即刻运行（完整产物矩阵与发版校验手册见 [RELEASE.md](RELEASE.md)）。

### 1. 拉取 GHCR 多架构镜像一键运行（`linux/amd64` & `linux/arm64`）

```bash
# 拉取最新稳定版镜像（OCI 镜像路径中用户名固定全小写 sakurajimmai，也可固定版本如 :v1.0.0）
docker pull ghcr.io/sakurajimmai/drop-relay:latest

# 单容器一键启动（默认启用内嵌纯 Go SQLite，数据持久化至宿主机 ./data）
docker run -d --name drop-relay \
  -p 8090:8090 \
  -e TZ=Asia/Shanghai \
  -e VITOOLBOX_MAX_FILE_MB=100 \
  -e VITOOLBOX_ADMIN_PASSWORD=yourStrongPassword \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  ghcr.io/sakurajimmai/drop-relay:latest
```

### 2. 下载预编译纯静态二进制与 SHA-256 校验（Linux / macOS / Windows）

GitHub Releases 自动提供 6 大平台 `CGO_ENABLED=0` 纯静态包（`drop-relay_<version>_<os>_<arch>.tar.gz` / `.zip`）及 `checksums.txt` 校验清单：

#### Linux (`amd64` / `arm64`)

```bash
OWNER="SakurajimMai"
VERSION="v1.0.0"
ARCH="amd64"   # ARM64 服务器 / 树莓派请改为 arm64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# SHA-256 完整性校验（已下载全量资产可直接运行 sha256sum -c checksums.txt；仅下载单平台包可加 --ignore-missing）
sha256sum --ignore-missing -c checksums.txt

# 解压并启动
tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

#### macOS (Apple Silicon `arm64` / Intel `amd64`)

```bash
OWNER="SakurajimMai"
VERSION="v1.0.0"
ARCH="arm64"   # Intel Mac 请改为 amd64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# SHA-256 完整性校验
grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -

# 解压、清除首次下载隔离标记并启动
tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

#### Windows (`amd64` / `arm64` PowerShell)

```powershell
$Owner = "SakurajimMai"
$Version = "v1.0.0"
$Arch = "amd64"   # Windows on ARM 请改为 arm64
$ZipFile = "drop-relay_${Version}_windows_${Arch}.zip"

Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/$ZipFile" -OutFile $ZipFile
Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/checksums.txt" -OutFile "checksums.txt"

# SHA-256 完整性校验
$ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLower()
Select-String -Path "checksums.txt" -Pattern "$ActualHash\s+\*?$ZipFile"

# 解压并启动
Expand-Archive -Path $ZipFile -DestinationPath . -Force
.\drop-relay.exe -addr :8090 -data .\data -admin-password yourStrongPassword
```

## Docker & Docker Compose 一键部署（源码构建与编排）

项目内置多阶段构建 [Dockerfile](Dockerfile) 与 [docker-compose.yml](docker-compose.yml)，编译后镜像轻量精简，支持挂载宿主机目录自动修正权限并以非 root 用户（`droprelay:10001`）安全运行，自带原生 `-healthcheck` 健康探针。

```bash
# 1. （可选）复制环境变量模板按需调整端口、单文件上限、管理后台初始密码与数据库引擎
cp .env.example .env

# 2. 一键构建并后台启动（默认使用内嵌 SQLite，数据持久化在 ./data/vitoolbox.db）
docker compose up -d --build

# 3. 查看容器状态与健康检查结果
docker compose ps
docker compose logs -f
```

也可以直接使用 `docker run` 单命令启动：

```bash
docker build -t drop-relay:latest .
docker run -d --name drop-relay \
  -p 8090:8090 \
  -e VITOOLBOX_MAX_FILE_MB=100 \
  -e VITOOLBOX_ADMIN_PASSWORD=yourStrongPassword \
  -e VITOOLBOX_DB_DRIVER=sqlite \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  drop-relay:latest
```

使用 MySQL 8.0+ 时示例：

```bash
docker run -d --name drop-relay \
  -p 8090:8090 \
  -e VITOOLBOX_DB_DRIVER=mysql \
  -e VITOOLBOX_DB_DSN='vitoolbox:changeMe@tcp(127.0.0.1:3306)/vitoolbox?parseTime=true&charset=utf8mb4&loc=Local' \
  -v "$(pwd)/data:/data" \
  drop-relay:latest
```

启动后访问：
- 前台中转站与局域网飞传：`http://localhost:8090`
- 管理控制台：`http://localhost:8090/admin`（未配置 `VITOOLBOX_ADMIN_PASSWORD` 时初始默认密码为 `admin123456`，登录后请立即在「配额策略与安全」中修改）

### Nginx 反向代理参考配置（支持大文件流式上传与 P2P WebSocket 信令）

```nginx
server {
    listen 80;
    server_name relay.example.com;

    # 允许大文件与多文件批次流式直传，避免网关缓冲落盘
    client_max_body_size 320m;
    proxy_request_buffering off;
    proxy_buffering off;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 支持局域网飞传 /api/p2p/ws WebSocket 升级
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
}
```

## 本地源码编译与直接启动

```bash
# 运行全部单元测试与竞态检测（纯 Go，无需 CGO）
CGO_ENABLED=0 go test -race -count=1 ./...

# 前端脚本语法检查
node --check web/static/js/*.js

# 直接运行（默认监听 :8090，数据目录 ./data，默认 SQLite）
go run .

# 编译为独立单文件二进制（已内嵌全部前端与管理后台资源）
CGO_ENABLED=0 go build -o drop-relay .
./drop-relay -addr :8090 -data ./data -max-file-mb 100 -max-batch-mb 300 -admin-password yourStrongPassword
```

### 常用命令行参数与环境变量

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `-addr` | `VITOOLBOX_ADDR` / `PORT` | `:8090` | HTTP 监听地址 |
| `-data` | `VITOOLBOX_DATA_DIR` | `./data` | 临时文件、数据库文件、引导配置与旧版兼容文件存储目录 |
| `-max-file-mb` | `VITOOLBOX_MAX_FILE_MB` | `100` | 初始单文件最大体积 (MB)，支持在 `/admin` 热修改 |
| `-max-batch-mb` | - | `300` | 初始单批次多文件总体积上限 (MB)，支持在 `/admin` 热修改 |
| `-admin-password` | `VITOOLBOX_ADMIN_PASSWORD` | `admin123456` | 管理后台初始密码（若已在后台修改密码，则以持久化密码为准） |
| - | `VITOOLBOX_SECRET` | 随机生成 | 访问令牌与后台会话 HMAC 签名密钥 |
| `-db-driver` | `VITOOLBOX_DB_DRIVER` | `sqlite` | 数据库驱动：`sqlite`（纯 Go 内嵌）或 `mysql` |
| `-db-dsn` | `VITOOLBOX_DB_DSN` | `<DataDir>/vitoolbox.db` | SQLite 文件路径或标准 MySQL DSN |
| `-db-sqlite-path` | `VITOOLBOX_DB_SQLITE_PATH` | - | SQLite 数据库文件路径（可选） |
| `-db-host` | `VITOOLBOX_DB_HOST` | `127.0.0.1` | MySQL 主机（DSN 为空时使用） |
| `-db-port` | `VITOOLBOX_DB_PORT` | `3306` | MySQL 端口 |
| `-db-user` | `VITOOLBOX_DB_USER` | - | MySQL 用户名 |
| `-db-password` | `VITOOLBOX_DB_PASSWORD` | - | MySQL 密码 |
| `-db-name` | `VITOOLBOX_DB_NAME` | `vitoolbox` | MySQL 数据库名 |
| `-mcp-stdio` | - | `false` | 以本地 MCP Stdio 代理子进程模式运行（日志仅写 `stderr`） |
| `-mcp-url` | `VITOOLBOX_MCP_URL` | `http://127.0.0.1:8090` | `-mcp-stdio` 连接的在线 DropRelay 服务地址 |
| `-mcp-token` | `VITOOLBOX_MCP_TOKEN` | - | `-mcp-stdio` 访问令牌（当后台开启强制 Token 鉴权时传入 `vtk_...`） |

## MCP 客户端快速接入示例

你也可以直接打开在线站点的 **`http://localhost:8090/mcp-hub`** 页面，填入访问令牌后可视化一键复制各客户端 JSON 配置。

### 1. Kettu / Cursor / Cline (Streamable HTTP 推荐)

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
> 若管理后台保持默认「免密开放 (`mcp_require_token=false`)」，可省略 `headers` 字段直接连接。

### 2. Claude Desktop / 本地 CLI Stdio 模式（支持上传客户端本地文件 `local_path`）

```json
{
  "mcpServers": {
    "drop-relay": {
      "command": "/path/to/drop-relay",
      "args": [
        "-mcp-stdio",
        "-mcp-url",
        "http://127.0.0.1:8090"
      ],
      "env": {
        "VITOOLBOX_MCP_TOKEN": "vtk_your_optional_token"
      }
    }
  }
}
```

> 数据库配置优先级：显式环境变量 / CLI 参数 > 管理后台保存的 `<DataDir>/db_config.json` 引导配置 > 默认 SQLite `<DataDir>/vitoolbox.db`。
> 在 `/admin`「数据库引擎配置」中可实时查看连接健康度与表行数、测试连接、保存配置，并在目标库可直连时立即热切换（否则提示重启生效）。
