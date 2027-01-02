<div align="center">

<p><img src="./docs/assets/icon.svg" width="96" alt="DropRelay Release Guide"></p>

# DropRelay Release &amp; Distribution Guide (RELEASE.en.md)

<p><b>SemVer release SOP, 6-platform static binary build matrix, SHA-256 verification, and GHCR / Docker Hub multi-arch OCI publishing guide.</b></p>

<p>
  <a href="https://github.com/SakurajimMai/drop-relay/actions/workflows/release.yml"><img src="https://img.shields.io/badge/workflow-release.yml-ff7b29?style=flat-square&labelColor=27272a" alt="release.yml"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><img src="https://img.shields.io/badge/release-v1.2.11-52525b?style=flat-square&labelColor=27272a" alt="v1.2.11"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/pkgs/container/drop-relay"><img src="https://img.shields.io/badge/GHCR-amd64%20%C2%B7%20arm64-52525b?style=flat-square&labelColor=27272a" alt="GHCR multi-arch"></a>
  <a href="./README.en.md"><img src="https://img.shields.io/badge/docs-README.en.md-52525b?style=flat-square&labelColor=27272a" alt="README.en.md"></a>
</p>

<p>
  <a href="./RELEASE.md">简体中文</a> &nbsp;·&nbsp; <b>English</b>
</p>

<p>
  <a href="#release-pipeline-overview"><b>Pipeline</b></a> &nbsp;·&nbsp;
  <a href="#standard-semver-release-workflow"><b>Release SOP</b></a> &nbsp;·&nbsp;
  <a href="#multi-platform-artifact-matrix--verification"><b>Artifacts &amp; SHA-256</b></a> &nbsp;·&nbsp;
  <a href="#multi-arch-container-image-distribution"><b>OCI Images</b></a> &nbsp;·&nbsp;
  <a href="#repository-metadata-conventions"><b>Repo Metadata</b></a> &nbsp;·&nbsp;
  <a href="./README.en.md"><b>Home</b></a>
</p>

</div>

---

This handbook defines the Semantic Versioning (SemVer) release workflow for **DropRelay ([`SakurajimMai/drop-relay`](https://github.com/SakurajimMai/drop-relay))**, the 6-platform `CGO_ENABLED=0` static binary build matrix, per-OS `checksums.txt` SHA-256 integrity verification steps, and **zero-config GitHub Container Registry (GHCR) publishing with optional Docker Hub dual-push**.

## Table of Contents

- [Release Pipeline Overview](#release-pipeline-overview)
- [Standard SemVer Release Workflow](#standard-semver-release-workflow)
- [Multi-Platform Artifact Matrix & Verification](#multi-platform-artifact-matrix--verification)
- [Multi-Arch Container Image Distribution](#multi-arch-container-image-distribution)
- [Repository Metadata Conventions](#repository-metadata-conventions)

---

## Release Pipeline Overview

<p align="center">
  <img src="./docs/assets/release-pipeline.en.svg" alt="DropRelay Automated Release Pipeline: Push v* Tag → Quality Gate (go vet, go test -race, JS syntax check) → 6-Platform Static Cross-Build + QEMU/Buildx Multi-Arch OCI Image Build → GitHub Releases & GHCR / Docker Hub" width="100%">
</p>

```mermaid
flowchart LR
    subgraph Trigger["Release Triggers"]
        Tag["git tag -a vX.Y.Z<br/>git push origin vX.Y.Z"]
        Manual["workflow_dispatch<br/>Supports dry-run without tag"]
    end

    subgraph Gate["Quality Gate (job: test)"]
        Vet["CGO_ENABLED=0 go vet ./...<br/>go test -race -count=1 ./...<br/>node --check web/static/js/*.js"]
    end

    subgraph Build["Parallel Build Jobs"]
        Bin["job: release-binaries<br/>6-platform static cross-build<br/>Archives + checksums.txt"]
        Img["job: release-docker<br/>QEMU + Docker Buildx<br/>linux/amd64 + linux/arm64"]
    end

    subgraph Publish["Distribution Channels"]
        Rel["GitHub Releases<br/>Auto release notes & 7 assets"]
        GHCR["GHCR Zero-Config Push<br/>ghcr.io/sakurajimmai/drop-relay"]
        DHub["Optional Docker Hub Sync<br/>Auto-enabled when DOCKERHUB_* set"]
    end

    Tag --> Vet
    Manual --> Vet
    Vet --> Bin --> Rel
    Vet --> Img --> GHCR
    Img -. "when DOCKERHUB_* configured" .-> DHub
```

> Dry-Run Mode: [`.github/workflows/release.yml`](./.github/workflows/release.yml) can be triggered manually via `workflow_dispatch` in the GitHub Actions tab. When the `tag` input is left blank, the pipeline runs the full quality gate, cross-compiles all 6 platform archives (uploaded as a temporary 7-day Actions Artifact), and validates the multi-arch container build **without creating a GitHub Release or pushing any remote OCI image tags**.

## Standard SemVer Release Workflow

DropRelay strictly follows [Semantic Versioning 2.0.0](https://semver.org/). All release tags start with a lowercase `v`:

| Tag Format | Release Class | GitHub Release & OCI Tagging Behavior |
| --- | --- | --- |
| `vMAJOR.MINOR.PATCH` (e.g. `v1.2.0`, `v1.2.11`) | Production release | Creates an official GitHub Release and pushes `:vX.Y.Z`, `:X.Y.Z`, `:X.Y`, and `:latest` multi-arch OCI tags |
| `vMAJOR.MINOR.PATCH-rc.N` / `-beta.N` | Pre-release | Marks the GitHub Release as `Pre-release` and pushes the exact version image tag **without overwriting** `:latest` |

### 1. Local Pre-Release Quality Gate Checklist

Before cutting a tag, run the full verification suite from the repository root and confirm a clean working tree:

```bash
# 1. Pure-Go zero-CGO static check, unit tests & concurrency race detector
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test -count=1 ./...
go test -race -count=1 ./...

# 2. Embedded frontend vanilla JS syntax check
for f in web/static/js/*.js; do node --check "$f"; done

# 3. Local static production build & CLI smoke check
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -h

# 4. Ensure working tree has no uncommitted changes or temporary secrets
git status
```

### 2. Cut an Annotated Tag & Push to Trigger Release

```bash
# 1. Ensure main branch is pushed to origin
git push origin main

# 2. Create an annotated tag (-a) with a concise summary of changes
git tag -a v1.2.11 -m "release: DropRelay v1.2.11"

# 3. Push the tag to GitHub to trigger .github/workflows/release.yml
git push origin v1.2.11
```

> Tag Immutability Policy: If a tag was only created locally and has not been publicly distributed yet, you may update it with `git tag -fa v1.0.1 -m "..."` prior to pushing. Never force-overwrite a tag that has already been publicly released — bump the patch version (e.g. `v1.0.2`) instead.

## Multi-Platform Artifact Matrix & Verification

### 1. 6-Platform Static Binary Build Matrix

Every release archive is cross-compiled with `CGO_ENABLED=0` (embedding all static web assets and the pure-Go SQLite engine) and bundles [`README.md`](./README.md), [`README.en.md`](./README.en.md), [`LICENSE`](./LICENSE), and [`.env.example`](./.env.example) (Unix tarballs also bundle [`docker-compose.yml`](./docker-compose.yml)):

| Target OS | CPU Arch | `GOOS` / `GOARCH` | GitHub Release Asset Filename | Binary Inside | Typical Environments |
| --- | --- | --- | --- | --- | --- |
| **Linux** | x86_64 | `linux` / `amd64` | `drop-relay_<version>_linux_amd64.tar.gz` | `drop-relay` | Cloud VMs, bare-metal servers, PVE / ESXi, WSL2, Alpine / Debian / RHEL |
| **Linux** | ARM64 | `linux` / `arm64` | `drop-relay_<version>_linux_arm64.tar.gz` | `drop-relay` | AWS Graviton, Oracle ARM, Raspberry Pi 4 / 5, Kunpeng / Phytium ARM nodes |
| **macOS** | Intel | `darwin` / `amd64` | `drop-relay_<version>_darwin_amd64.tar.gz` | `drop-relay` | Intel MacBook / iMac / Mac mini |
| **macOS** | Apple Silicon | `darwin` / `arm64` | `drop-relay_<version>_darwin_arm64.tar.gz` | `drop-relay` | Apple M1 / M2 / M3 / M4 Macs |
| **Windows** | x64 | `windows` / `amd64` | `drop-relay_<version>_windows_amd64.zip` | `drop-relay.exe` | Windows 10 / 11 (x64), Windows Server 2019 / 2022 / 2025 |
| **Windows** | ARM64 | `windows` / `arm64` | `drop-relay_<version>_windows_arm64.zip` | `drop-relay.exe` | Windows 11 on ARM, Surface Pro (Snapdragon) |
| **Android** | ARM64 / ARMv7 / x86_64 | `android` (API 26+) | `drop-relay_<version>_android.apk` | `com.droprelay.app` | Pure native Kotlin + Jetpack Compose client (chunked upload, E2EE, QR & WebRTC P2P) |
| **Checksums** | All platforms | — | `checksums.txt` | — | **SHA-256** digests for all 6 server archives and the signed Android APK above |

### 2. Per-Platform SHA-256 Integrity Verification & Smoke Test

**Linux Verification & Static Linkage Check**

```bash
OWNER="SakurajimMai"
VERSION="v1.2.11"
ARCH="amd64"   # Switch to arm64 on ARM64 hosts

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

# Verify SHA-256 digest (expected output: OK)
sha256sum --ignore-missing -c checksums.txt

# Extract and verify zero dynamic library linkage + built-in -healthcheck probe
tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
ldd ./drop-relay || true   # Expected output: not a dynamic executable

./drop-relay -addr 127.0.0.1:8090 -data ./tmp-verify-data &
APP_PID=$!
sleep 1
./drop-relay -healthcheck -addr 127.0.0.1:8090 && echo "Healthcheck OK"
kill "${APP_PID}" && rm -rf ./tmp-verify-data
```

**macOS Verification & Gatekeeper Quarantine Removal**

```bash
OWNER="SakurajimMai"
VERSION="v1.2.11"
ARCH="arm64"   # Switch to amd64 on Intel Macs

curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/${OWNER}/drop-relay/releases/download/${VERSION}/checksums.txt"

grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -

tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data
```

**Windows PowerShell Verification & Startup**

```powershell
$Owner = "SakurajimMai"
$Version = "v1.2.11"
$Arch = "amd64"   # Switch to arm64 on ARM64 Windows devices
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

## Multi-Arch Container Image Distribution

The release workflow uses **QEMU + Docker Buildx** to publish hardened `alpine:3.21` **`linux/amd64` and `linux/arm64` multi-arch OCI images** (bundling `ca-certificates`, `tzdata`, non-root user `droprelay:10001`, and `/app/drop-relay -healthcheck`).

### 1. GitHub Container Registry (GHCR · Zero-Config Default)

No external secrets are required: `.github/workflows/release.yml` authenticates automatically with `secrets.GITHUB_TOKEN` and publishes to GHCR (note that OCI repository owners are strictly lowercase `sakurajimmai`):

- **Pinned version tag**: `ghcr.io/sakurajimmai/drop-relay:v1.2.11` (recommended for production)
- **Rolling stable tag**: `ghcr.io/sakurajimmai/drop-relay:latest`

```bash
# Inspect remote multi-arch manifest list (confirms both linux/amd64 and linux/arm64)
docker buildx imagetools inspect ghcr.io/sakurajimmai/drop-relay:v1.2.11

# Pull and verify built-in container HEALTHCHECK transitions to (healthy)
docker run -d --name drop-relay-verify \
  -p 8090:8090 \
  -e ADMIN_PASSWORD=verifyStrongPassword \
  -v "$(pwd)/data:/data" \
  ghcr.io/sakurajimmai/drop-relay:v1.2.11

docker ps --filter "name=drop-relay-verify"
```

> Public Anonymous Pulls: After the initial release push, verify package visibility on GitHub under **Packages → `drop-relay` → Package settings → Danger Zone → Change visibility → Public** so external hosts can `docker pull` without authenticating.

### 2. Optional Docker Hub Dual-Push (Variable + Secret)

The workflow supports **automatic dual-push to both GHCR and Docker Hub**. When the settings below are omitted, Docker Hub login and push steps are skipped cleanly without affecting GHCR or GitHub Releases:

| Location (`Settings → Secrets and variables → Actions`) | Name | Value |
| --- | --- | --- |
| **Variables** (Repository variable) | `DOCKERHUB_USERNAME` | Your Docker Hub username (e.g. `yourdockerid`) |
| **Secrets** (Repository secret) | `DOCKERHUB_TOKEN` | A `Read & Write` Personal Access Token generated in Docker Hub `Account Settings → Security → Personal Access Tokens` (do not use your account password) |

Once configured, pushing any `v*` tag publishes multi-arch images simultaneously to `ghcr.io/sakurajimmai/drop-relay` and `docker.io/<dockerhub_username>/drop-relay`.

## Repository Metadata Conventions

When mirroring or migrating the repository, keep the following metadata aligned with the workflow configuration:

| Setting | Recommended Value |
| --- | --- |
| **Repository Name** | `drop-relay` (alternatives: `temp-relay`, `snap-relay`, `flash-relay`; keep binary name and OCI image name in matching kebab-case) |
| **About Description** | `Single-binary temporary file/image/text relay & LAN WebRTC P2P transfer hub with 6-in-1 storage & MCP server \| 单二进制免登录临时中转与局域网飞传中心` |
| **Repository Topics** | `file-transfer` `temporary-storage` `webrtc` `p2p` `mcp-server` `golang` `self-hosted` `s3` `sqlite` `file-sharing` `burn-after-reading` `cloudflare-r2` `mysql` `single-binary` `docker` `model-context-protocol` |
| **Actions Permissions** | Allow job-level write permissions under `Settings → Actions → General → Workflow permissions` (`release.yml` declares minimal `contents: write` and `packages: write`) |

<p align="center"><sub>Back to <a href="./README.en.md">README.en.md (English Home)</a> &nbsp;·&nbsp; <a href="./RELEASE.md">中文发版手册 (RELEASE.md)</a> &nbsp;·&nbsp; <a href="https://github.com/SakurajimMai/drop-relay/releases">GitHub Releases</a></sub></p>
