<div align="center">

<p><img src="./docs/assets/icon.svg" width="96" alt="DropRelay Release Guide"></p>

# DropRelay 发版与多架构分发手册（RELEASE.md）

<p><b>SemVer 版本规范、6 平台纯静态二进制构建矩阵、SHA-256 完整性校验与 GHCR / Docker Hub 双架构镜像分发 SOP。</b></p>

<p>
  <a href="https://github.com/SakurajimMai/drop-relay/actions/workflows/release.yml"><img src="https://img.shields.io/badge/workflow-release.yml-ff7b29?style=flat-square&labelColor=27272a" alt="release.yml"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><img src="https://img.shields.io/badge/release-v1.2.11-52525b?style=flat-square&labelColor=27272a" alt="v1.2.11"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/pkgs/container/drop-relay"><img src="https://img.shields.io/badge/GHCR-amd64%20%C2%B7%20arm64-52525b?style=flat-square&labelColor=27272a" alt="GHCR multi-arch"></a>
  <a href="./README.md"><img src="https://img.shields.io/badge/docs-README.md-52525b?style=flat-square&labelColor=27272a" alt="README"></a>
</p>

<p>
  <b>简体中文</b> &nbsp;·&nbsp; <a href="./RELEASE.en.md">English</a>
</p>

<p>
  <a href="#发版流水线总览"><b>流水线</b></a> &nbsp;·&nbsp;
  <a href="#标准化发版流程"><b>发版步骤</b></a> &nbsp;·&nbsp;
  <a href="#多平台产物矩阵与校验"><b>产物校验</b></a> &nbsp;·&nbsp;
  <a href="#多架构容器镜像分发"><b>镜像分发</b></a> &nbsp;·&nbsp;
  <a href="#仓库元数据规范"><b>仓库设置</b></a> &nbsp;·&nbsp;
  <a href="./README.md"><b>返回主页</b></a>
</p>

</div>

---

本文档定义 **DropRelay（[`SakurajimMai/drop-relay`](https://github.com/SakurajimMai/drop-relay)）** 的语义化版本（SemVer）发布标准作业流程（SOP）、6 大平台 `CGO_ENABLED=0` 纯静态二进制打包矩阵、各操作系统下的 `checksums.txt` SHA-256 校验方法，以及 **GitHub Container Registry（GHCR）默认推送 + Docker Hub 可选双推** 配置说明。

## 目录

- [发版流水线总览](#发版流水线总览)
- [标准化发版流程](#标准化发版流程)
- [多平台产物矩阵与校验](#多平台产物矩阵与校验)
- [多架构容器镜像分发](#多架构容器镜像分发)
- [仓库元数据规范](#仓库元数据规范)

---

## 发版流水线总览

<p align="center">
  <img src="./docs/assets/release-pipeline.svg" alt="DropRelay 自动化发版流水线：推送 v* 标签 → 质量门禁（go vet、go test -race、JS 语法检查）→ 6 平台静态二进制交叉编译 + QEMU/Buildx 双架构容器构建 → GitHub Releases 与 GHCR / Docker Hub" width="100%">
</p>

```mermaid
flowchart LR
    subgraph Trigger["触发入口"]
        Tag["git tag -a vX.Y.Z<br/>git push origin vX.Y.Z"]
        Manual["workflow_dispatch<br/>支持无标签构建干跑"]
    end

    subgraph Gate["质量门禁 job: test"]
        Vet["CGO_ENABLED=0 go vet ./...<br/>go test -race -count=1 ./...<br/>node --check web/static/js/*.js"]
    end

    subgraph Build["并行构建矩阵"]
        Bin["job: release-binaries<br/>6 平台静态交叉编译<br/>生成归档包与 checksums.txt"]
        Img["job: release-docker<br/>QEMU + Docker Buildx<br/>linux/amd64 + linux/arm64"]
    end

    subgraph Publish["分发渠道"]
        Rel["GitHub Releases<br/>自动生成 Release Notes 与 7 项资产"]
        GHCR["GHCR 零配置默认推送<br/>ghcr.io/sakurajimmai/drop-relay"]
        DHub["Docker Hub 可选双推<br/>配置 DOCKERHUB_* 后自动启用"]
    end

    Tag --> Vet
    Manual --> Vet
    Vet --> Bin --> Rel
    Vet --> Img --> GHCR
    Img -. "已配置 DOCKERHUB_*" .-> DHub
```

> 干跑与防误发机制：[`.github/workflows/release.yml`](./.github/workflows/release.yml) 支持在 GitHub Actions 页面手动触发 `workflow_dispatch`。当输入参数 `tag` 留空时，流水线仅执行质量门禁、6 平台静态编译（产物上传至临时 Actions Artifact 保留 7 天）与多架构镜像本地构建校验，**不会创建 GitHub Release，也不会向远端镜像仓库推送任何标签**。

## 标准化发版流程

项目严格遵循 [Semantic Versioning 2.0.0](https://semver.org/lang/zh-CN/) 规范，所有正式发布标签均以小写 `v` 开头：

| 标签格式 | 版本类型 | Release 与镜像标签行为 |
| --- | --- | --- |
| `vMAJOR.MINOR.PATCH`（如 `v1.2.0`、`v1.2.11`） | 正式稳定版本 | 创建正式 GitHub Release，并推送 `:vX.Y.Z`、`:X.Y.Z`、`:X.Y` 与 `:latest` 多架构容器镜像 |
| `vMAJOR.MINOR.PATCH-rc.N` / `-beta.N` | 预发布测试版本 | GitHub Release 自动标记为 `Pre-release`，推送精确版本镜像但**不覆盖** `:latest` 标签 |

### 1. 发版前本地质量门禁自检

在打标签前，在仓库根目录依次执行以下完整门禁命令，确保工作区干净且零回归：

```bash
# 1. 纯 Go 零 CGO 编译/单测验证 + 并发竞态检测
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test -count=1 ./...
go test -race -count=1 ./...

# 2. 内嵌前端静态脚本语法检查
for f in web/static/js/*.js; do node --check "$f"; done

# 3. 本地纯静态构建与健康探针冒烟校验
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -h

# 4. 确认工作区无未提交文件或敏感临时配置
git status
```

### 2. 创建附注标签并推送触发自动发版

```bash
# 1. 确保主干代码已同步至 origin/main
git push origin main

# 2. 创建附注标签（Annotated Tag，推荐携带清晰的版本摘要）
git tag -a v1.2.11 -m "release: DropRelay v1.2.11 正式发布"

# 3. 推送标签至 GitHub，自动触发 .github/workflows/release.yml
git push origin v1.2.11
```

> 标签修正原则：若标签仅在本地创建、尚未对外正式分发，可用 `git tag -fa v1.0.0 -m "..."` 更新指向后再推送；对于**已经对外正式发布**且有用户拉取的版本，切勿强推覆盖旧标签，应递增补丁号发布 `v1.0.1`。

## 多平台产物矩阵与校验

### 1. 6 大平台纯静态二进制构建矩阵

所有预编译归档包均采用 `CGO_ENABLED=0` 纯静态编译（内嵌全部前端静态资源与纯 Go SQLite 驱动），并附带 [`README.md`](./README.md)、[`README.en.md`](./README.en.md)、[`LICENSE`](./LICENSE)、[`.env.example`](./.env.example)（Unix 归档另含 [`docker-compose.yml`](./docker-compose.yml)）：

| 目标系统 | CPU 架构 | `GOOS` / `GOARCH` | GitHub Release 资产文件名 | 包内程序 | 典型运行环境 |
| --- | --- | --- | --- | --- | --- |
| **Linux** | x86_64 | `linux` / `amd64` | `drop-relay_<version>_linux_amd64.tar.gz` | `drop-relay` | 云服务器、物理机、PVE / ESXi 虚拟机、WSL2、Alpine / Debian / RHEL |
| **Linux** | ARM64 | `linux` / `arm64` | `drop-relay_<version>_linux_arm64.tar.gz` | `drop-relay` | AWS Graviton、Oracle ARM、树莓派 4 / 5、鲲鹏 / 飞腾 ARM 节点、软路由 |
| **macOS** | Intel | `darwin` / `amd64` | `drop-relay_<version>_darwin_amd64.tar.gz` | `drop-relay` | Intel 芯片 MacBook / iMac / Mac mini |
| **macOS** | Apple Silicon | `darwin` / `arm64` | `drop-relay_<version>_darwin_arm64.tar.gz` | `drop-relay` | Apple M1 / M2 / M3 / M4 系列 Mac |
| **Windows** | x64 | `windows` / `amd64` | `drop-relay_<version>_windows_amd64.zip` | `drop-relay.exe` | Windows 10 / 11 (x64)、Windows Server 2019 / 2022 / 2025 |
| **Windows** | ARM64 | `windows` / `arm64` | `drop-relay_<version>_windows_arm64.zip` | `drop-relay.exe` | Windows 11 on ARM、Surface Pro (Snapdragon) |
| **Android** | ARM64 / ARMv7 / x86_64 | `android` (API 26+) | `drop-relay_<version>_android.apk` | `com.droprelay.app` | 纯原生 Kotlin + Jetpack Compose 客户端（分片续传、E2EE、扫码与 WebRTC P2P） |
| **校验清单** | 全平台通用 | — | `checksums.txt` | — | 上述全部 6 个服务端归档包与 Android 正式签名 APK 的 **SHA-256** 摘要清单 |

### 2. 各平台 SHA-256 完整性校验与冒烟测试

**Linux 校验与静态属性核验**

```bash
OWNER="SakurajimMai"
VERSION="v1.2.11"
ARCH="amd64"   # ARM64 设备请改为 arm64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# 校验 SHA-256（预期输出 OK）
sha256sum --ignore-missing -c checksums.txt

# 解压并核验零动态库依赖与内置 -healthcheck 探针
tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
ldd ./drop-relay || true   # 预期输出: not a dynamic executable

./drop-relay -addr 127.0.0.1:8090 -data ./tmp-verify-data &
APP_PID=$!
sleep 1
./drop-relay -healthcheck -addr 127.0.0.1:8090 && echo "Healthcheck OK"
kill "${APP_PID}" && rm -rf ./tmp-verify-data
```

**macOS 校验与首次执行隔离标记清理**

```bash
OWNER="SakurajimMai"
VERSION="v1.2.11"
ARCH="arm64"   # Intel Mac 请改为 amd64

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -

tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data
```

**Windows PowerShell 校验与启动**

```powershell
$Owner = "SakurajimMai"
$Version = "v1.2.11"
$Arch = "amd64"   # ARM64 设备请改为 arm64
$ZipFile = "drop-relay_${Version}_windows_${Arch}.zip"

Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/$ZipFile" -OutFile $ZipFile
Invoke-WebRequest "https://github.com/$Owner/drop-relay/releases/download/$Version/checksums.txt" -OutFile "checksums.txt"

$ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLower()
$ExpectedLine = Select-String -Path "checksums.txt" -Pattern "^$ActualHash\s+\*?$ZipFile$"
if (-not $ExpectedLine) {
    throw "SHA-256 Mismatch for $ZipFile!"
}
Write-Host "SHA-256 Verified: $ZipFile ($ActualHash)" -ForegroundColor Green

Expand-Archive -Path $ZipFile -DestinationPath . -Force
.\drop-relay.exe -addr :8090 -data .\data
```

## 多架构容器镜像分发

发版流水线通过 **QEMU + Docker Buildx** 构建基于 `alpine:3.21` 的 **`linux/amd64` 与 `linux/arm64` 双架构 OCI 镜像**（内置 `ca-certificates`、`tzdata`、非特权用户 `droprelay:10001` 与 `/app/drop-relay -healthcheck` 健康检查探针）。

### 1. GitHub Container Registry（GHCR · 零配置默认推送）

无需配置任何外部密钥，`.github/workflows/release.yml` 直接利用内置 `secrets.GITHUB_TOKEN` 自动认证并推送至 GHCR（注意 OCI 镜像仓库路径中用户名固定为全小写 `sakurajimmai`）：

- **精确版本镜像**：`ghcr.io/sakurajimmai/drop-relay:v1.2.11`（推荐生产环境锁定版本）
- **滚动稳定版镜像**：`ghcr.io/sakurajimmai/drop-relay:latest`

```bash
# 核验远端多架构 Manifest 是否同时包含 linux/amd64 与 linux/arm64
docker buildx imagetools inspect ghcr.io/sakurajimmai/drop-relay:v1.2.11

# 拉取并验证容器内置 HEALTHCHECK 状态变为 (healthy)
docker run -d --name drop-relay-verify \
  -p 8090:8090 \
  -e ADMIN_PASSWORD=verifyStrongPassword \
  -v "$(pwd)/data:/data" \
  ghcr.io/sakurajimmai/drop-relay:v1.2.11

docker ps --filter "name=drop-relay-verify"
```

> 公开免登录拉取设置：首次发版推送镜像后，可在 GitHub 仓库主页右侧点击 **Packages → `drop-relay` → Package settings → Danger Zone → Change visibility → Public**，使任意外部服务器无需 `docker login` 即可直接 `docker pull`。

### 2. Docker Hub 可选自动双推（Variable + Secret）

流水线支持按需开启 **GHCR + Docker Hub 双源同步分发**。未配置以下项时会自动跳过 Docker Hub 步骤，不影响 GHCR 与 GitHub Release 正常发布：

| 配置位置（`Settings → Secrets and variables → Actions`） | 名称 | 取值说明 |
| --- | --- | --- |
| **Variables**（Repository variable） | `DOCKERHUB_USERNAME` | Docker Hub 用户名（例如 `yourdockerid`） |
| **Secrets**（Repository secret） | `DOCKERHUB_TOKEN` | 在 Docker Hub `Account Settings → Security → Personal Access Tokens` 生成的 `Read & Write` 令牌（请勿填入登录明文密码） |

配置完成后，下次推送 `v*` 标签将同时发布至 `ghcr.io/sakurajimmai/drop-relay` 与 `docker.io/<dockerhub_username>/drop-relay`。

## 仓库元数据规范

新建或迁移仓库时，建议按以下规范保持仓库主页与工作流配置一致：

| 配置项 | 推荐设置 |
| --- | --- |
| **仓库名称** | `drop-relay`（备选命名：`temp-relay`、`snap-relay`、`flash-relay`；与二进制名和 OCI 镜像名保持 kebab-case 统一） |
| **About 简介** | `Single-binary temporary file/image/text relay & LAN WebRTC P2P transfer hub with 6-in-1 storage & MCP server \| 单二进制免登录临时中转与局域网飞传中心` |
| **Topics 标签** | `file-transfer` `temporary-storage` `webrtc` `p2p` `mcp-server` `golang` `self-hosted` `s3` `sqlite` `file-sharing` `burn-after-reading` `cloudflare-r2` `mysql` `single-binary` `docker` `model-context-protocol` |
| **Actions 权限** | `Settings → Actions → General → Workflow permissions` 允许工作流申请写权限（`release.yml` 已按最小权限原则声明 `contents: write` 与 `packages: write`） |

<p align="center"><sub>返回 <a href="./README.md">README.md 项目主页</a> &nbsp;·&nbsp; <a href="./RELEASE.en.md">English Release Guide (RELEASE.en.md)</a> &nbsp;·&nbsp; 查看 <a href="https://github.com/SakurajimMai/drop-relay/releases">GitHub Releases 历史版本</a></sub></p>
