# DropRelay 标准化发版与多架构产物分发手册 (RELEASE.md)

本文档定义了 **DropRelay 临时中转站 (`drop-relay`)** 的 GitHub 仓库初始化规范、语义化版本（SemVer）发版标准作业流程（SOP）、6 大平台纯静态二进制构建矩阵与 SHA-256 校验方法，以及 **GitHub Container Registry (GHCR)** / **Docker Hub** 多架构容器镜像分发策略。

```mermaid
flowchart LR
    Tag["git tag -a v1.0.0\ngit push origin v1.0.0"] --> WF[".github/workflows/release.yml"]
    WF --> Gate["质量门禁\ngo test -race & JS check"]
    Gate --> Bin["CGO_ENABLED=0 交叉编译\n6 平台静态包 + checksums.txt"]
    Gate --> Img["Docker Buildx 多架构构建\nlinux/amd64 + linux/arm64"]
    Bin --> Rel["GitHub Releases\n自动创建发布页与上传资产"]
    Img --> GHCR["GHCR 零配置默认推送\nghcr.io/sakurajimmai/drop-relay"]
    Img -. "配置 DOCKERHUB_* 时开启" .-> DHub["Docker Hub 可选双推\n<user>/drop-relay"]
```

---

## 一、GitHub 仓库创建与品牌命名指引

### 1.1 仓库命名方案（首选推荐 + 3 款精选备选）

为兼顾开源社区辨识度、极客审美以及 GitHub URL / 二进制产物 / OCI 容器镜像命名的一致性，推荐采用全小写连字符（kebab-case）规范：

| 方案级别 | 仓库名称 | 风格定位 | 命名解析与适用场景 | 对应 GHCR 镜像地址 |
|---|---|---|---|---|
| **当前启用** | **`drop-relay`** | **拖拽投递 + 空投飞传 + 临时中转** | `Drop`（全屏拖拽投递 / 局域网空投飞传）+ `Relay`（临时中转站），浓缩临时网盘与跨屏飞传两大核心能力，仓库 URL、二进制 `drop-relay` 与容器镜像名高度统一。 | `ghcr.io/sakurajimmai/drop-relay` |
| 备选方案 A | **`temp-relay`** | **直白精准风（搜索友好向）** | 精准直译「临时中转」（Temporary Relay），用途直观清晰。 | `ghcr.io/sakurajimmai/temp-relay` |
| 备选方案 B | **`snap-relay`** | **轻快现代风（极客效率向）** | `Snap`（秒传、剪贴板截图贴图、阅后即焚）+ `Relay`（中转），突出快速即焚体验。 | `ghcr.io/sakurajimmai/snap-relay` |
| 备选方案 C | **`flash-relay`** | **极速快传风（自托管社区向）** | 强化「闪电中转、到期擦除、零落盘飞传」的通用 Self-Hosted 开源工具属性。 | `ghcr.io/sakurajimmai/flash-relay` |

> **归属账号与镜像命名说明**：本文档与 [README.md](README.md) 已绑定至 GitHub 仓库 **[`SakurajimMai/drop-relay`](https://github.com/SakurajimMai/drop-relay)**（OCI 容器镜像路径按规范统一使用全小写 `ghcr.io/sakurajimmai/drop-relay`）；若 Fork 至其他账号或改用备选仓库名，同步替换对应账号与仓库名即可。

### 1.2 GitHub About 一句话简介（中英双语模板）

在 GitHub 仓库主页右侧点击 **About ⚙️**，可按目标受众直接复制以下任一简介填入 **Description**：

- **中文版（国内团队 / 中文开源展示）**：
  ```text
  单二进制免登录文件/图片/文本临时中转与局域网 WebRTC P2P 飞传中心，内置六合一多云存储、SQLite/MySQL 双引擎、操作审计与三模式 MCP 服务。
  ```
- **英文版（全球化开源社区标准，≤ 350 字符）**：
  ```text
  Single-binary, zero-login temporary file/image/text relay & LAN WebRTC P2P transfer hub in Go — with 6-in-1 cloud storage, SQLite/MySQL, audit logs, and tri-mode MCP server.
  ```
- **中英双语组合版（推荐，兼顾 GitHub 搜索权重与中文可读性）**：
  ```text
  Single-binary temporary file/image/text relay & LAN WebRTC P2P transfer hub with 6-in-1 storage & MCP server | 单二进制免登录临时中转与局域网飞传中心
  ```

### 1.3 推荐 GitHub Topics 标签

在 **About ⚙️ -> Topics** 中建议配置以下高相关度标签（提升 GitHub Topic 页面与搜索引擎曝光率）：

- **核心必选标签（9 项）**：
  `file-transfer` `temporary-storage` `webrtc` `p2p` `mcp-server` `golang` `self-hosted` `s3` `sqlite`
- **扩展高热标签（按需补充，GitHub 最多支持 20 个）**：
  `file-sharing` `burn-after-reading` `cloudflare-r2` `mysql` `single-binary` `docker` `model-context-protocol`

### 1.4 GitHub Actions 权限确认与首次推送

1. **确认 Actions 工作流写权限**：
   - `.github/workflows/release.yml` 已按最小权限原则内置声明 job 级 `permissions`（`contents: write` 用于创建 GitHub Release 并上传二进制资产，`packages: write` 用于推送 GHCR 多架构镜像）。
   - 若你的 GitHub 组织或个人账户启用了严格的默认只读限制，请前往仓库 **`Settings` -> `Actions` -> `General` -> `Workflow permissions`**，确保允许工作流申请写权限，或直接勾选 **`Read and write permissions`** 并点击 **Save**。
2. **设置 GHCR 镜像为公开免登录拉取（首次发版后执行一次）**：
   - 首次触发 Release 工作流推送镜像后，进入仓库主页右侧 **Packages** -> 点击 `drop-relay` -> 右下角 **`Package settings`** -> **`Danger Zone` -> `Change visibility`** -> 选择 **`Public`**，即可允许任何服务器免登录直接 `docker pull`。
3. **关联远端仓库并推送主干代码**：
   ```bash
   git remote add origin https://github.com/SakurajimMai/drop-relay.git
   git branch -M main
   git push -u origin main
   ```

---

## 二、语义化版本 (SemVer) 标准化发版流程

项目严格遵循 [Semantic Versioning 2.0.0](https://semver.org/lang/zh-CN/) 语义化版本规范，所有正式发布标签均以小写 `v` 开头：

- **`vMAJOR.MINOR.PATCH`**（例如 `v1.0.0`、`v1.1.0`、`v1.1.2`）：正式生产版本，自动构建 6 平台二进制、创建正式 GitHub Release，并推送 `:vX.Y.Z` 与 `:latest` 多架构容器镜像。
- **`vMAJOR.MINOR.PATCH-rc.N` / `-beta.N`**（例如 `v1.2.0-rc.1`）：预发布测试版本，适合在重大架构升级前进行灰度验证。

### 2.1 发版前本地质量门禁自检（Pre-release Checklist）

在打标签前，请在仓库根目录执行完整的单元测试、并发竞态检测与前端语法校验：

```bash
# 1. 纯 Go 零 CGO 编译/单测验证 + 并发竞态检测
CGO_ENABLED=0 go test -count=1 ./...
go test -race -count=1 ./...

# 2. 内嵌前端静态脚本语法检查
for f in web/static/js/*.js; do node --check "$f"; done

# 3. 本地纯静态构建与健康探针冒烟测试
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -h

# 4. 检查工作区确保无未提交变更或临时敏感文件
git status
```

### 2.2 提交变更、创建附注标签并推送触发自动发版

`.github/workflows/release.yml` 监听 `v*` 标签推送事件。完成代码合入后，按以下步骤发布新版本：

```bash
# 1. 提交发版前的最后变更并推送到 main 分支
git add -A
git commit -m "chore(release): prepare for v1.0.0 release"
git push origin main

# 2. 创建附注标签（Annotated Tag，务必使用 -a 携带版本说明）
git tag -a v1.0.0 -m "Release v1.0.0: multi-arch static binaries, 6-in-1 storage, SQLite/MySQL & tri-mode MCP hub"

# 3. 推送标签至 GitHub，自动触发 .github/workflows/release.yml
git push origin v1.0.0
```

> **本地已有同名未推送标签的处理技巧**：
> 若本地仓库在补充 CI/CD 工作流或文档前曾提前打过本地 `v1.0.0` 标签（尚未对外公开发布），可在推送远端前执行 `git tag -fa v1.0.0 -m "Release v1.0.0: ..."` 将标签更新指向最新 `HEAD` 提交，再执行 `git push origin v1.0.0`。对于**已经对外正式发布**的版本，切勿强制覆盖旧标签，应递增补丁号发布 `v1.0.1`。

---

## 三、自动构建产物矩阵与 SHA-256 校验规范

### 3.1 6 大平台纯静态二进制构建矩阵

所有预编译产物均基于 `CGO_ENABLED=0` 纯静态交叉编译（采用纯 Go SQLite 驱动 `modernc.org/sqlite` 并通过 `go:embed` 内嵌全部前端静态资源），**无需在目标机器安装 Go、Node.js、SQLite 动态库或 glibc 运行时**，解压即用：

| 目标操作系统 | CPU 架构 | `GOOS` / `GOARCH` | GitHub Release 产物包文件名 | 包内可执行文件 | 典型适用环境 |
|---|---|---|---|---|---|
| **Linux** | x86_64 (64-bit) | `linux` / `amd64` | `drop-relay_<version>_linux_amd64.tar.gz` | `drop-relay` | 主流云服务器、物理机、PVE/ESXi 虚拟机、WSL2、Alpine/Debian/CentOS |
| **Linux** | ARM64 (AArch64) | `linux` / `arm64` | `drop-relay_<version>_linux_arm64.tar.gz` | `drop-relay` | AWS Graviton、Oracle ARM、树莓派 4/5、鲲鹏/飞腾 ARM 服务器、软路由 |
| **macOS** | Intel (x86_64) | `darwin` / `amd64` | `drop-relay_<version>_darwin_amd64.tar.gz` | `drop-relay` | Intel 芯片 MacBook / iMac / Mac mini |
| **macOS** | Apple Silicon | `darwin` / `arm64` | `drop-relay_<version>_darwin_arm64.tar.gz` | `drop-relay` | Apple M1 / M2 / M3 / M4 系列 Mac |
| **Windows** | x64 (64-bit) | `windows` / `amd64` | `drop-relay_<version>_windows_amd64.zip` | `drop-relay.exe` | Windows 10 / 11 (x64)、Windows Server 2019/2022/2025 |
| **Windows** | ARM64 | `windows` / `arm64` | `drop-relay_<version>_windows_arm64.zip` | `drop-relay.exe` | Windows 11 on ARM、Surface Pro (Snapdragon) |
| **校验清单** | 全平台通用 | — | `checksums.txt` | — | 记录上述全部 6 个归档包的 **SHA-256** 哈希摘要 |

> 注：`<version>` 与触发构建的 Git 版本标签对应（如 `v1.0.0`，具体文件名以 GitHub Releases 页面 Assets 列表为准）。

### 3.2 各平台 SHA-256 完整性校验与冒烟验证

发版完成或生产环境部署前，应始终通过 `checksums.txt` 验证二进制归档包未被篡改或损坏。

#### 1) Linux 校验与静态二进制验证

```bash
OWNER="SakurajimMai"
VERSION="v1.0.0"
ARCH="amd64"   # ARM64 设备请改为 arm64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# 仅下载单个平台包时使用 --ignore-missing（若已下载全部 6 个包可直接运行 sha256sum -c checksums.txt）
sha256sum --ignore-missing -c checksums.txt
# 预期输出: drop-relay_v1.0.0_linux_amd64.tar.gz: OK

# 解压并验证纯静态编译属性与健康检查探针
tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
ldd ./drop-relay || true   # 预期提示: not a dynamic executable（零动态库依赖）

# 后台启动测试并调用内置 -healthcheck 探针验证
./drop-relay -addr 127.0.0.1:8090 -data ./tmp-verify-data &
APP_PID=$!
sleep 1
./drop-relay -healthcheck -addr 127.0.0.1:8090 && echo "✅ Healthcheck OK"
kill "${APP_PID}" && rm -rf ./tmp-verify-data
```

#### 2) macOS 校验与 Gatekeeper 首次放行

```bash
OWNER="SakurajimMai"
VERSION="v1.0.0"
ARCH="arm64"   # Intel Mac 请改为 amd64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# 使用 macOS 内置 shasum 校验目标包 SHA-256
grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -
# 预期输出: drop-relay_v1.0.0_darwin_arm64.tar.gz: OK

tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
# 移除浏览器/curl 下载可能附带的 macOS 隔离属性，避免首次执行弹窗拦截
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data
```

#### 3) Windows PowerShell 校验与启动

```powershell
$Owner = "SakurajimMai"
$Version = "v1.0.0"
$Arch = "amd64"   # ARM64 设备请改为 arm64
$ZipFile = "drop-relay_${Version}_windows_${Arch}.zip"

Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/$ZipFile" -OutFile $ZipFile
Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/checksums.txt" -OutFile "checksums.txt"

# 计算本地 SHA-256 并与 checksums.txt 比对
$ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLower()
$ExpectedLine = Select-String -Path "checksums.txt" -Pattern $ZipFile
if ($ExpectedLine -and $ExpectedLine.Line.ToLower().StartsWith($ActualHash)) {
    Write-Host "✅ SHA-256 Verified: $ZipFile ($ActualHash)" -ForegroundColor Green
} else {
    throw "❌ SHA-256 Mismatch for $ZipFile!"
}

Expand-Archive -Path $ZipFile -DestinationPath . -Force
.\drop-relay.exe -addr :8090 -data .\data
```

---

## 四、多架构容器镜像分发（GHCR 零配置 + Docker Hub 可选双推）

发版流水线通过 **QEMU + Docker Buildx** 自动构建基于 `alpine:3.21` 加固运行时的 **`linux/amd64` 与 `linux/arm64` 双架构 OCI 镜像**（内置 `ca-certificates`、`tzdata`、非特权用户 `droprelay:10001` 与 `/app/drop-relay -healthcheck` 原生健康探针）。

### 4.1 GitHub Container Registry (GHCR) — 零配置自动推送

无需配置任何外部密钥，`.github/workflows/release.yml` 直接利用 GitHub Actions 内置临时令牌 `secrets.GITHUB_TOKEN` 自动认证并推送至 GHCR：

- **镜像仓库地址**：`ghcr.io/sakurajimmai/drop-relay`（注意账号名在 OCI Registry 中始终为全小写 `sakurajimmai`）
- **自动生成标签**：
  - `ghcr.io/sakurajimmai/drop-relay:v1.0.0`（精确版本标签，推荐生产环境固定版本）
  - `ghcr.io/sakurajimmai/drop-relay:latest`（最新正式版滚动标签）

**发版后多架构 Manifest 与容器运行验证**：

```bash
# 1. 检查远端镜像 Manifest 是否同时包含 linux/amd64 与 linux/arm64
docker buildx imagetools inspect ghcr.io/sakurajimmai/drop-relay:v1.0.0

# 2. 拉取并启动容器，验证内置 HEALTHCHECK 状态变为 (healthy)
docker run -d --name drop-relay-verify \
  -p 8090:8090 \
  -v "$(pwd)/data:/data" \
  ghcr.io/sakurajimmai/drop-relay:v1.0.0

docker ps --filter "name=drop-relay-verify"
```

### 4.2 可选开启 Docker Hub 自动双推（Repository Variable + Secret）

工作流支持**按需开启 Docker Hub 双仓库同步分发**。未配置以下变量时，工作流会自动跳过 Docker Hub 登录与推送步骤，不影响 GHCR 与 GitHub Release 正常发布；一旦配置完成，下次推送 `v*` 标签即自动双推至 `ghcr.io/sakurajimmai/drop-relay` 与 `docker.io/<dockerhub_username>/drop-relay`：

1. **在 Docker Hub 创建专用 Access Token**：
   - 登录 [Docker Hub](https://hub.docker.com/) -> 右上角头像 **`Account Settings`** -> **`Security`** -> **`Personal Access Tokens`** -> **`Generate new token`**。
   - 填写描述（如 `drop-relay-github-actions`），权限选择 **`Read & Write`**（或 `Read, Write, Delete`），复制生成的 Token（仅显示一次，请勿使用 Docker Hub 登录明文密码）。
2. **在 GitHub 仓库配置 Variable 与 Secret**：
   - 打开 GitHub 仓库 **`Settings` -> `Secrets and variables` -> `Actions`**：
   - 切换到 **`Variables`** 页签 -> 点击 **`New repository variable`**：
     - **Name**：`DOCKERHUB_USERNAME`
     - **Value**：你的 Docker Hub 用户名（例如 `yourdockerid`）
   - 切换到 **`Secrets`** 页签 -> 点击 **`New repository secret`**：
     - **Name**：`DOCKERHUB_TOKEN`
     - **Secret**：粘贴第 1 步生成的 Docker Hub Personal Access Token
3. **验证双推结果**：
   - 推送新版本标签（或在 Actions 页面对已有标签的 `Release` 工作流点击 **Re-run all jobs**）后，用户即可从任一镜像源就近拉取：
     ```bash
     # 从 GHCR 拉取
     docker pull ghcr.io/sakurajimmai/drop-relay:latest

     # 或从 Docker Hub 拉取（开启双推后）
     docker pull <dockerhub-username>/drop-relay:latest
     ```
