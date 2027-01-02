<div align="center">

<p><img src="./docs/assets/icon.svg" width="128" alt="DropRelay"></p>

# DropRelay (drop-relay)

<p><b>Zero-login temporary file, image &amp; text burn-after-read relay, LAN WebRTC P2P transfer hub, and tri-mode MCP server in a single static Go binary.</b></p>

<p>
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><img src="https://img.shields.io/badge/version-1.2.12-ff7b29?style=flat-square&labelColor=27272a" alt="version 1.2.12"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-MIT-52525b?style=flat-square&labelColor=27272a" alt="MIT License"></a>
  <a href="./go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B%20%C2%B7%20CGO__ENABLED%3D0-52525b?style=flat-square&labelColor=27272a" alt="Go 1.26+ CGO_ENABLED=0"></a>
  <a href="https://github.com/SakurajimMai/drop-relay/pkgs/container/drop-relay"><img src="https://img.shields.io/badge/GHCR-linux%2Famd64%20%C2%B7%20arm64-52525b?style=flat-square&labelColor=27272a" alt="GHCR multi-arch"></a>
  <a href="#quick-start"><img src="https://img.shields.io/badge/platform-Linux%20%C2%B7%20macOS%20%C2%B7%20Windows-52525b?style=flat-square&labelColor=27272a" alt="Linux · macOS · Windows"></a>
</p>

<p>
  <a href="https://sakurajimmai.github.io/drop-relay/"><b>🌐 Official Website</b></a> &nbsp;·&nbsp;
  <a href="https://www.denlu.top"><b>🚀 Live Station (denlu.top)</b></a> &nbsp;·&nbsp;
  <a href="https://github.com/SakurajimMai/drop-relay/releases/latest"><b>📱 Android APK Download</b></a>
</p>

<p>
  <a href="./README.md">简体中文</a> &nbsp;·&nbsp; <b>English</b>
</p>

<p>
  <a href="#architecture-overview"><b>Architecture</b></a> &nbsp;·&nbsp;
  <a href="#feature-matrix"><b>Features</b></a> &nbsp;·&nbsp;
  <a href="#relay-lifecycle--physical-destruction"><b>Security</b></a> &nbsp;·&nbsp;
  <a href="#quick-start"><b>Quick Start</b></a> &nbsp;·&nbsp;
  <a href="#client-integration"><b>Integration</b></a> &nbsp;·&nbsp;
  <a href="#console--configuration"><b>Console</b></a> &nbsp;·&nbsp;
  <a href="#development--testing"><b>Development</b></a> &nbsp;·&nbsp;
  <a href="./RELEASE.en.md"><b>Release Guide</b></a>
</p>

</div>

---

DropRelay is a self-hosted **temporary file / image / text relay station and LAN cross-device P2P transfer hub**: it unifies streaming temporary file drops, clipboard screenshot galleries, byte-exact burn-after-read notes, zero-disk LAN WebRTC direct transfers, 6-in-1 pluggable cloud object storage, runtime hot-switchable SQLite / MySQL persistence, and redacted audit logging into a single static Go executable — while natively exposing Streamable HTTP, SSE, and CLI Stdio **MCP (Model Context Protocol)** endpoints so browsers, phones, and AI agents share the same **4-digit extraction PIN** workflow.

- **Multilingual Workspace (Light/Dark SVG Theme Toggle + 7-Day TTL + Stealth Admin)**: Seven public views — Files (`/pan`), Image Gallery (`/img`), Burn-After-Read Text (`/txt`), LAN P2P (`/p2p`), MCP Onboarding (`/mcp-hub`), Feedback (`/feedback`), and User Guide (`/docs`) — defaulting to a crisp Light Mode with instant SVG Dark/Light theme switching and up to **3-day / 7-day** auto-wipe TTLs; paired with a **stealth-routed Admin Console** (fixed `/admin` is permanently disabled and returns `404`; accessed strictly via an auto-generated `/panel-<random>` path or custom `ADMIN_PATH`), with **automatic browser-language detection** and **8-language zero-reload UI switching** (**English**, **简体中文**, **日本語**, **한국어**, **繁體中文**, **Español**, **Français**, **Deutsch**).
- **Zero-Dependency Single Binary**: Built with `CGO_ENABLED=0`, pure-Go SQLite (`modernc.org/sqlite`), and `go:embed` static assets — zero external CDNs, zero Node.js/glibc runtime dependencies, ready for air-gapped intranets.
- **Anti-Brute-Force & Data Sovereignty**: First boot without `ADMIN_PASSWORD` auto-generates a 16-character strong random password printed once in startup logs (no weak default credentials), backed by progressive exponential IP lockouts; protect `<DATA_DIR>/drop-relay.db`, `db_config.json`, and local relay directories.

## Table of Contents

- [Architecture Overview](#architecture-overview)
- [Feature Matrix](#feature-matrix)
- [Relay Lifecycle & Physical Destruction](#relay-lifecycle--physical-destruction)
- [Quick Start](#quick-start)
- [Client Integration](#client-integration)
- [Console & Configuration](#console--configuration)
- [Directory Structure](#directory-structure)
- [Development & Testing](#development--testing)
- [Security & Privacy](#security--privacy)
- [License](#license)

---

## Architecture Overview

<p align="center">
  <img src="./docs/assets/architecture.en.svg" alt="DropRelay Architecture Overview: Web Relay UI, LAN P2P Devices, AI MCP Clients & Admin Console → Single-Binary Go Core (HTTP Gateway, Auth & Quotas, Relay Lifecycle Engine, WebSocket P2P Hub, Redacted Audit Service) → 6-in-1 Pluggable Storage & SQLite/MySQL Databases" width="100%">
</p>

```mermaid
flowchart LR
    subgraph Clients["Entrypoints & Clients"]
        A["Web Relay Workspace<br/>/pan · /img · /txt · /p2p · /mcp-hub · /feedback · /docs"]
        B["AI Agents (Tri-Mode MCP)<br/>/mcp · /mcp/sse · drop-relay -mcp-stdio"]
        C["Stealth Admin Console /panel-&lt;random&gt;<br/>Quotas · Storage · Database · Tokens · Audit"]
    end

    subgraph Core["Go Server Core (Single Binary · CGO_ENABLED=0 · Default :8090)"]
        Router["HTTP Gateway & Embedded Assets<br/>go:embed web/static · -healthcheck"]
        Auth["Auth & Security Boundaries<br/>HMAC Session · Login Rate Limit · vtk_ Keys<br/>Remote local_path Hard Block"]
        Engine["Temporary Relay Engine internal/store<br/>4-Digit PIN · Stream Write & Live ZIP<br/>Anti-Bot Peek · Gallery Lease · RefCount"]
        P2P["LAN P2P Hub internal/p2p<br/>Subnet Auto-Discovery · 6-Digit Pairing<br/>WebRTC Direct + RAM Stream Fallback"]
        Audit["Redacted Audit Trail internal/audit<br/>4 Event Domains · Secret Masking · CSV/JSON"]
    end

    subgraph Backends["Storage & Persistence Backends"]
        S1["6-in-1 Pluggable Storage Drivers<br/>local · s3 · r2 · oss · cos · sftp"]
        S2["Dual SQL Engines (Live Hot-Switch)<br/>SQLite WAL (drop-relay.db) · MySQL 8.0+"]
    end

    A -->|"HTTP Streaming / WebSocket"| Router
    B -->|"JSON-RPC 2.0 · Bearer vtk_*"| Router
    C -->|"HMAC Cookie / Bearer"| Router
    Router --> Auth --> Engine --> S1
    Engine --> S2
    Router --> P2P
    Engine --> Audit --> S2
    Auth --> Audit
```

> Planes & Security Boundary: The public relay data plane (`/api/relay/*`), LAN P2P signaling plane (`/api/p2p/ws`), AI MCP protocol plane (`/mcp`, `/mcp/sse`), and stealth admin control plane (`<ADMIN_PATH>/api/*`) share the in-process quota and lifecycle coordinator (`internal/store`) while enforcing strict per-plane isolation; fixed `/admin` and `/api/admin/*` routes are permanently disabled and return `404` across all methods to defeat automated scanners. Remote HTTP `/mcp` endpoints strictly reject server filesystem paths (`local_path`); to upload files directly from a client machine's disk, run `drop-relay -mcp-stdio` locally as a client subprocess, which reads the client file locally and streams it over HTTP to the DropRelay instance. Multi-arch build and release details are documented in [`RELEASE.en.md`](./RELEASE.en.md).

## Feature Matrix

| Module | Capabilities |
| --- | --- |
| **File Relay (`/pan`)** | **Unrestricted file types** (installers, ISOs, archives, media, engineering bundles) with a **2 GB (`2048 MB`) default single-file limit** and **6 GB (`6144 MB`) default batch limit** (hot-customizable up to 100 GB in the Admin Console); built-in **8 MB chunked resumable upload engine** (automatic exponential-backoff reconnect on weak networks, zero-loss preservation of mid-chunk flushed bytes, manual Pause / Resume / Cancel, cross-reload & server-restart checkpoint recovery, and seamless traversal of 100 MB CDN/proxy request caps); supports multi-file and **whole-folder recursive drag-and-drop uploads**, **selective checkbox batch ZIP download**, and full streaming ZIP archives with SHA-256 digests, TTL, burn-after-read, passwords, and **optional browser Zero-Knowledge End-to-End Encryption (`AES-256-GCM` E2EE with a `#key=` URL fragment and locally generated QR codes. Share the full link or QR code only with the intended recipient, as both include the key)**. |
| **Image Gallery (`/img`)** | Multi-image drag-and-drop plus **`Ctrl + V` direct clipboard screenshot pasting** with instant grid thumbnails; built-in HD gallery, full-screen zoomable lightbox, and 1-click original ZIP download; supports **Zero-Knowledge E2EE encrypted galleries & local ZIP decryption**, and **burn-after-viewing protection** issues a **one-time viewing lease token** so the active recipient loads all thumbnails and lightbox originals while immediately blocking any second extraction. |
| **Burn-After-Read Text (`/txt`)** | Purpose-built scratchpad for temporary code snippets, long credentials, API tokens, and config files; stores and returns **raw byte streams verbatim** so Unicode characters, indentation, escape sequences, and line endings round-trip with 100% fidelity; supports burn-after-read, optional password protection, and **optional `AES-256-GCM` Zero-Knowledge E2EE**. |
| **LAN P2P Drop (`/p2p`)** | Built-in lightweight WebSocket signaling with **opt-in same-LAN auto-discovery & zero-QR/zero-ID automatic P2P pairing** (opted-in devices on the same network auto-discover and connect via P2P automatically while unchecked devices stay invisible; zero reliance on external PeerJS cloud servers); supports **6-digit device IDs**, direct pairing URLs, and mobile QR scan pairing; powered by a **native binary `ArrayBuffer` WebRTC `RTCDataChannel` wire-speed engine with W3C Perfect Negotiation** (plus automatic zero-disk memory relay fallback), **mobile screen-off Wake Lock + wake-up chunk-level auto-resume**, receive-confirmation toggles, broadcast / 1-on-1 direct send, large file drag-and-drop, and clipboard image pasting — **zero bytes written to server disk**. |
| **6-in-1 Cloud Storage** | Built-in drivers for `local` (local disk with zero-byte physical overwrite erasure), `s3` (AWS S3 / MinIO / S3-compatible with Path-Style & Virtual-Hosted modes), `r2` (Cloudflare R2 auto-endpoint from Account ID), `oss` (Alibaba Cloud OSS region auto-endpoint), `cos` (Tencent Cloud COS `BucketName-AppID` auto-endpoint), and `sftp` (SSH password & RSA/Ed25519/ECDSA PEM private key auth with connection pooling and recursive mkdir); **1-click live write-read-delete probe testing and runtime hot-switching** in the Admin Console. |
| **Dual SQL Hot-Switch** | Defaults to pure-Go embedded **SQLite WAL** (`<DataDir>/drop-relay.db`, `busy_timeout=5000ms`, foreign keys, zero external dependencies); optional **MySQL 8.0+** engine (auto-enforces `parseTime=true&charset=utf8mb4&loc=Local` with a `25/10/30m` connection pool); automatic schema migrations on boot, live connection testing, `db_config.json` bootstrap persistence, and **zero-downtime runtime hot-switching** in the Admin Console. |
| **Tri-Mode Native MCP** | Simultaneously serves modern **Streamable HTTP** (`POST/GET/DELETE /mcp` with automatic `2025-03-26` / `2024-11-05` negotiation and `Mcp-Session-Id` management), legacy **HTTP + SSE** (`/mcp/sse` + `/mcp/messages`), and **local CLI Stdio proxy** (`./drop-relay -mcp-stdio`, isolating `stdout` strictly to newline-delimited JSON-RPC frames); ships 7 tools, 2 resources, and 2 workflow prompts. |
| **MCP Onboarding (`/mcp-hub`)** | Visual frontend hub displaying live MCP service & token-enforcement status; paste an optional `vtk_` token to **generate and copy ready-to-use JSON configs** for Cursor, Claude Desktop (both HTTP & Stdio), Cherry Studio, and Cline. |
| **User guide (`/docs`)** | Find instructions for sharing, retrieval, end-to-end encryption, pairing, and MCP. The help icon opens the relevant topic in a new tab so work in progress stays intact. |
| **Guest Feedback Board (`/feedback`)** | Community feature-request and bug-report board built for public deployments; strips client IPs and optional private contact handles from all public responses (**visible strictly to administrators**), supports browser receipt tracking and per-IP anti-spam rate limiting, and lets admins **post official replies, mark suggestions as "Adopted" in 1 click**, and hot-toggle between **Instant Public Wall** and **Pre-Moderation** modes. |
| **Structured Error Codes & Size Guards** | End-to-end client, REST, and MCP size validation across single-file, image, multi-file batch, text byte, and per-IP storage/traffic caps; every error response returns a standardized `error_code` (e.g. `FILE_TOO_LARGE`, `BATCH_TOO_LARGE`, `TEXT_TOO_LARGE`, `IP_ACTIVE_STORAGE_EXCEEDED`, `IP_UPLOAD_TRAFFIC_EXCEEDED`), actionable `hint`, and threshold `details`, backed by `GET /api/error-codes`. |
| **Redacted Audit Trail** | End-to-end logging across admin logins, failures, rate limits, password rotations, policy/storage/DB updates, forced destructions, maintenance sweeps, feedback replies/adoptions, and public/MCP creations, extractions, downloads, burns, and password failures; **automatically masks passwords, DSNs, and cloud SecretKeys**, with category/status/keyword filtering, CSV/JSON export, and automatic retention pruning by days and row limits. |
| **Stealth Admin & Anti-Abuse Security** | Permanently disables `/admin`, `/api/admin/*`, and unprefixed admin assets (all camouflaged as HTTP `404` with zero public links); auto-generates a high-entropy secret entrance path (`/panel-<random>`) and a 16-char strong random initial password on first boot (customizable via `ADMIN_PATH` / `ADMIN_PASSWORD` and **hot-rotatable online**); supports **hot-switchable pickup code entropy modes** (`4d` 4-digit default, `6d` 6-digit 1M space, `6a` 6-char alphanumeric 1B+ space with seamless backward compatibility) plus **per-IP PIN enumeration lockout & per-item password anti-brute-force cooldown**; enforces **4-dimensional per-IP public anti-flood & size quotas**, **P2P WebSocket `Origin` CSWSH validation & per-IP connection caps**, **5-attempt progressive exponential IP lockout** (`5m → 24h`), and SHA-256 hashed `vtk_` MCP API keys. |
| **8-Language Live i18n** | Native offline localization across all 6 public views and the stealth Admin Console in **English (`en`)**, **Simplified Chinese (`zh-CN`)**, **Japanese (`ja`)**, **Korean (`ko`)**, **Traditional Chinese (`zh-TW`)**, **Spanish (`es`)**, **French (`fr`)**, and **German (`de`)**; supports browser locale auto-detection, `?lang=` deep links, and `localStorage` persistence with **instant zero-reload switching** (preserving upload queues and active WebRTC P2P sessions) while strictly protecting user filenames, notes, and tokens from translation. |

## Relay Lifecycle & Physical Destruction

<p align="center">
  <img src="./docs/assets/lifecycle-flow.en.svg" alt="Relay Lifecycle & Anti-Crawler Physical Destruction Flow: Stream & Quota Check → Write Active Storage Backend → Issue 4-Digit PIN → Two-Phase Anti-Crawler Peek → Confirmed Extraction / Stream ZIP → Reference-Counted Zero-Overwrite Physical Erasure" width="100%">
</p>

**6-in-1 Storage Drivers Quick Reference**

| Driver ID | Storage Backend | Key Options & Behavior | Erasure Method |
| --- | --- | --- | --- |
| `local` | Local Filesystem (Default) | Default directory `<DataDir>/items`; atomic temp-file write + rename | Zero-byte physical overwrite + `fsync` + `unlink` |
| `s3` | AWS S3 / MinIO / Compatible | Custom `endpoint`, `region`, and `force_path_style` toggle | Remote `DeleteObject` synchronous removal |
| `r2` | Cloudflare R2 | Derives `<account_id>.r2.cloudflarestorage.com` automatically (`auto` region) | Remote `DeleteObject` synchronous removal |
| `oss` | Alibaba Cloud OSS | Derives Virtual-Hosted domain from `oss-cn-*` region; supports internal endpoints | Remote `DeleteObject` synchronous removal |
| `cos` | Tencent Cloud COS | Supports `BucketName-AppID` (e.g., `drop-relay-1250000000`) and `ap-*` regions | Remote `DeleteObject` synchronous removal |
| `sftp` | Remote SFTP Server | SSH password or RSA / Ed25519 / ECDSA PEM key auth, auto-mkdir, connection reuse | Remote SFTP `Remove` synchronous deletion |

**Anti-Crawler & Physical Cleanup Guarantees**

| Mechanism | How It Works | Problem Solved |
| --- | --- | --- |
| **Two-Phase `Peek → Extract`** | Opening a share link calls read-only `GET /api/relay/{code}` first; quota is consumed only when a human confirms `POST /extract` | Prevents link-preview bots in Telegram, Slack, Discord, WeChat, or Lark from accidentally burning a single-use item |
| **One-Time Gallery Lease** | Extracting a burn-after-viewing `/img` gallery issues a short-lived item-scoped lease token used to load all thumbnails and full images | Lets the legitimate recipient view the entire multi-image gallery and lightbox without 404s while immediately blocking a second recipient |
| **Reference-Counted Streams** | Expired or exhausted items transition to `PendingDelete` (blocking new requests) and wait until in-flight stream `RefCount → 0` before wiping bytes | Prevents large file or multi-file streaming ZIP downloads from being truncated mid-transfer when TTL or max-download count hits zero |
| **Byte-Level Zero-Overwrite** | Before `local` unlink: files ≤ 4 MB are fully overwritten with `0x00`; files > 4 MB overwrite first and last 512 KB headers/trailers + `fsync` | Eliminates recoverable file headers, ZIP central directories, and plaintext secret notes from local disk blocks |
| **Per-Item Backend Binding** | Each item records the storage driver active at upload time in `relay_items` and routes reads/deletes through that driver | Hot-switching storage in the Admin Console from `local` to `r2` or `s3` never orphans unexpired items uploaded to the previous storage backend |

## Quick Start

### 1. Run Official Multi-Arch Container from GHCR (Recommended)

Official OCI images natively support `linux/amd64` and `linux/arm64` (cloud VMs, WSL2, Apple Silicon, Raspberry Pi) with embedded pure-Go SQLite enabled out of the box:

```bash
# Pull the latest stable release (or pin an exact version tag such as :v1.2.12)
docker pull ghcr.io/sakurajimmai/drop-relay:latest

# Start a single container (persists state in ./data, runs as non-root user droprelay:10001)
docker run -d --name drop-relay \
  -p 8090:8090 \
  -e TZ=UTC \
  -e MAX_FILE_MB=2048 \
  -e ADMIN_PASSWORD=yourStrongPassword \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  ghcr.io/sakurajimmai/drop-relay:latest
```

Once running, open:
- **Web Relay & LAN P2P Workspace**: `http://localhost:8090`
- [User guide](http://localhost:8090/docs?lang=en)
- **MCP Client Config Generator**: `http://localhost:8090/mcp-hub`
- **Stealth Admin Console**: Run `docker logs drop-relay` to copy your auto-generated secret entrance URL (e.g. `http://localhost:8090/panel-k8m4x7p2q9w5`, or set `-e ADMIN_PATH=/my-secret-8899`; when `ADMIN_PASSWORD` is omitted, a 16-character strong random initial password is printed once on first boot; `/admin` always returns `404`)

### 2. Download Pre-Built Static Binaries (with SHA-256 Verification)

[GitHub Releases](https://github.com/SakurajimMai/drop-relay/releases/latest) provides zero-dependency `CGO_ENABLED=0` archives for 6 OS/CPU targets, the **pure native Kotlin + Jetpack Compose Android APK (`drop-relay_<version>_android.apk`, see [`android/README.md`](./android/README.md))**, and `checksums.txt`.

**Linux (`amd64` / `arm64`)**

```bash
VERSION="v1.2.12"
ARCH="amd64"   # Use arm64 on ARM64 servers or Raspberry Pi

curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/checksums.txt"
sha256sum --ignore-missing -c checksums.txt

tar -xzf "drop-relay_${VERSION}_linux_${ARCH}.tar.gz"
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

**macOS (Apple Silicon `arm64` / Intel `amd64`)**

```bash
VERSION="v1.2.12"
ARCH="arm64"   # Use amd64 on Intel Macs

curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
curl -fLO "https://github.com/SakurajimMai/drop-relay/releases/download/${VERSION}/checksums.txt"
grep "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz" checksums.txt | shasum -a 256 -c -

tar -xzf "drop-relay_${VERSION}_darwin_${ARCH}.tar.gz"
xattr -d com.apple.quarantine ./drop-relay 2>/dev/null || true
chmod +x ./drop-relay
./drop-relay -addr :8090 -data ./data -admin-password yourStrongPassword
```

**Windows (PowerShell `amd64` / `arm64`)**

```powershell
$Version = "v1.2.12"
$Arch = "amd64"   # Use arm64 on Windows on ARM
$ZipFile = "drop-relay_${Version}_windows_${Arch}.zip"

Invoke-WebRequest "https://github.com/SakurajimMai/drop-relay/releases/download/$Version/$ZipFile" -OutFile $ZipFile
Invoke-WebRequest "https://github.com/SakurajimMai/drop-relay/releases/download/$Version/checksums.txt" -OutFile "checksums.txt"

$ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLower()
if (-not (Select-String -Path "checksums.txt" -Pattern "^$ActualHash\s+\*?$ZipFile$")) {
    throw "SHA-256 verification failed for $ZipFile"
}

Expand-Archive -Path $ZipFile -DestinationPath . -Force
.\drop-relay.exe -addr :8090 -data .\data -admin-password yourStrongPassword
```

### 3. Deploy with Docker Compose (Optional MySQL 8.0+ Profile)

The repository includes a multi-stage [`Dockerfile`](./Dockerfile) and [`docker-compose.yml`](./docker-compose.yml); [`docker-entrypoint.sh`](./docker-entrypoint.sh) automatically fixes `/data` volume ownership before dropping privileges to `droprelay:10001`:

```bash
git clone https://github.com/SakurajimMai/drop-relay.git
cd drop-relay

# Copy the environment template to customize port, upload limits, admin password, or MySQL settings
cp .env.example .env

# Build and start in the background (defaults to embedded SQLite at ./data/drop-relay.db)
docker compose up -d --build
docker compose ps
```

> Using MySQL 8.0+: Set `DB_DRIVER=mysql` and `DB_DSN=droprelay:changeMe@tcp(mysql:3306)/drop_relay?parseTime=true&charset=utf8mb4&loc=Local` in `.env` (or uncomment the `mysql` service in `docker-compose.yml`), or hot-switch online at any time from the Admin Console (`Database Engine` tab).

### 4. Build from Source

```bash
# Requires Go 1.26+ (compiles as a pure-Go static binary with CGO_ENABLED=0)
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -addr :8090 -data ./data -max-file-mb 2048 -max-batch-mb 6144 -admin-password yourStrongPassword
```

### 5. Verify with curl & Built-In Health Probe

```bash
# 1. Native binary healthcheck probe (exits 0 when healthy; also used by container HEALTHCHECK)
./drop-relay -healthcheck -addr 127.0.0.1:8090

# 2. Query public server status and pool watermarks
curl -s http://127.0.0.1:8090/api/stats

# 3. Create a 30-minute burn-after-read text note and receive a 4-digit PIN
curl -s http://127.0.0.1:8090/api/relay/text \
  -H "Content-Type: application/json" \
  -d '{"title":"Temp API handoff","content":"API_KEY=sk-demo-123456","ttl_seconds":1800,"burn_after_read":true}'

# 4. Verify Streamable HTTP MCP handshake (returns Mcp-Session-Id header & server capabilities)
curl -i -s -X POST http://127.0.0.1:8090/mcp \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"curl-check","version":"1.2.12"}}}'
```

## Client Integration

DropRelay exposes standard REST relay endpoints, WebSocket LAN P2P signaling, and tri-mode MCP endpoints (you can also visit `/mcp-hub` on your running instance to copy client configs in one click):

| Protocol / Plane | Method & Path / Command | Auth & Notes |
| --- | --- | --- |
| **MCP Streamable HTTP** | `POST / GET / DELETE /mcp` | Recommended for modern MCP clients; sends `Authorization: Bearer vtk_...` when token auth is required, manages `Mcp-Session-Id` |
| **MCP HTTP + SSE** | `GET /mcp/sse`, `POST /mcp/messages` | Legacy SSE transport compatibility; supports `Authorization: Bearer vtk_...` |
| **MCP Local CLI Stdio** | `drop-relay -mcp-stdio -mcp-url <url>` | Local subprocess proxy (reads `MCP_URL` / `MCP_TOKEN`); **exclusively supports `local_path` uploads from the client filesystem** |
| **Relay REST Data Plane** | `POST /api/relay/upload`, `POST /api/relay/text`, `GET /api/relay/{code}`, `POST /api/relay/{code}/extract` | Shared by Web UI and scripts; pass password or lease token for protected items |
| **Chunked Resumable Upload** | `POST /api/upload/init`, `GET / DELETE /api/upload/{id}`, `POST\|PATCH /api/upload/{id}/chunk`, `POST /api/upload/{id}/complete` | `X-Upload-Token` session auth; 8 MB chunks, marshaled incremental SHA-256, mid-chunk partial byte preservation, idempotent commit & O(1) local rename |
| **File & Streaming ZIP** | `GET /api/relay/{code}/file/{fileID}`, `GET /api/relay/{code}/zip` | Direct single-file stream or on-the-fly multi-file streaming ZIP |
| **LAN P2P Signaling** | `GET /api/p2p/ws` | WebSocket endpoint for subnet discovery, 6-digit pairing, WebRTC SDP/ICE exchange, and RAM stream fallback |
| **Feedback & Error Code Spec** | `GET / POST /api/feedback`, `GET /api/error-codes` | Public feedback submission & wall (private contact stripped); `GET /api/error-codes` serves the machine-readable error catalog |
| **Health & Pool Status** | `GET /api/stats`, `drop-relay -healthcheck` | Unauthenticated readiness check returning upload switch, online P2P count, and pool watermarks |

**1. Cursor / Cline (Streamable HTTP — Recommended)**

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

> When `MCP Service` is left in its default open mode (`mcp_require_token = false`), `headers` can be omitted. For internet-facing deployments, enable **Require Token Auth** in the Admin Console and issue dedicated `vtk_...` keys.

**2. Claude Desktop / Local CLI Stdio Proxy (Supports Uploading Local Client Files via `local_path`)**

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

**Built-In MCP Tools, Resources & Prompts**

| Kind | Name / URI | Description |
| --- | --- | --- |
| Tool | `relay_create_text` | Create a temporary text, code, or secret note (custom TTL, password, burn-after-read) and return its 4-digit PIN & share URL |
| Tool | `relay_extract_text` | Extract raw text by 4-digit PIN (and optional password), reporting remaining hits or immediate burn status |
| Tool | `relay_upload_file` | Upload batches of files (`pan`) or image galleries (`img`), returning PIN, share URL, ZIP link, QR code, and per-file SHA-256 |
| Tool | `relay_inspect` | **Zero-burn peek**: inspect file manifest, sizes, lock state, and remaining TTL seconds without consuming burn-after-read quota |
| Tool | `relay_download_file` | Smart content reader: returns UTF-8 text blocks for text ≤ 5 MB, MCP `image` blocks for images ≤ 5 MB, or direct download links for large binaries without burning quota |
| Tool | `relay_destroy` | Physically erase a relay item early by its 4-digit PIN and free pool quota |
| Tool | `relay_server_status` | Query upload switch, active storage backend, file size limits, and live pool watermarks |
| Resource | `drop-relay://status` | Read-only JSON snapshot of live node quotas, active storage backend, and upload status |
| Resource | `drop-relay://relay/{code}` | Non-destructive public metadata lookup by 4-digit PIN (e.g., `drop-relay://relay/1234`) |
| Prompt | `share-code-or-text` / `extract-by-code` | Guided templates to package & share snippets with a PIN, or safely inspect-then-extract by PIN |

**Nginx Reverse Proxy Reference (Unbuffered Large-File Streaming & P2P WebSocket)**

```nginx
server {
    listen 80;
    server_name relay.example.com;

    # Allow default 2 GB single-file & 6 GB multi-file streaming uploads without gateway disk buffering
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

        # Required for LAN P2P (/api/p2p/ws) WebSocket upgrade and MCP SSE streams
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
}
```

## Console & Configuration

All frontend assets are embedded under `web/static/`, split into the zero-login public workspace (`/`) and the stealth-routed Admin Console (`<ADMIN_PATH>`, auto-generated `/panel-<random>` by default while `/admin` returns `404`), both featuring a live 8-language switcher (and `?lang=en|ja|ko|zh-CN|zh-TW|es|fr|de` URL parameter support):

| View / Tab | Route | Key Capabilities |
| --- | --- | --- |
| File Relay (`Pan`) | `/`, `/pan` | Full-screen multi-file drag-and-drop streaming upload, TTL / max-downloads / password / burn-after-read, 4-digit PIN & QR share, single-file & streaming ZIP download |
| Image Gallery (`Img`) | `/img` | Drag-and-drop images & `Ctrl + V` clipboard screenshot paste, live thumbnail grid, full-screen lightbox, one-time lease burn-after-viewing |
| Text Scratchpad (`Txt`) | `/txt` | Byte-exact temporary storage for code, secrets, and configs, 1-click copy, burn-after-read, password lock |
| LAN P2P (`P2P`) | `/p2p`, `/qq` | Automatic subnet peer discovery, 6-digit device ID / QR pairing, receive-confirmation toggle, live transfer speed, WebRTC direct + RAM stream fallback |
| MCP Hub | `/mcp-hub` | Live MCP status indicator, visual config generator for Cursor / Claude / Cherry Studio / Cline with optional `vtk_` token injection |
| User guide | `/docs` | Files, images, text, access and security, device transfers, feedback, and [MCP tools and examples](http://localhost:8090/docs?lang=en#mcp-hub) |
| Guest Feedback | `/feedback` | Submit feature wishes or bug reports (optional private contact visible only to admin), track local submissions via receipts, browse Adopted suggestions and official admin replies |
| Admin · Overview | `<ADMIN_PATH>` | Real-time file / image / text pool watermarks, total byte usage, online P2P count, per-backend item distribution, 1-click expired sweep or full purge |
| Admin · Active Items | `<ADMIN_PATH>` | Filter all active PINs by module and keyword, inspect download counts, storage backend, and expiry, force-destroy any item immediately |
| Admin · Guest Feedback | `<ADMIN_PATH>` | Inspect visitor feedback with private contact & client IP, post official replies, mark suggestions as Adopted in 1 click, hide/publish entries, and toggle Instant Public vs Pre-Moderation mode |
| Admin · Storage Drivers | `<ADMIN_PATH>` | Configure `local` / `s3` / `r2` / `oss` / `cos` / `sftp` profiles, run live write-read-delete probe tests, and hot-switch active storage |
| Admin · Database Engine | `<ADMIN_PATH>` | Inspect SQLite / MySQL latency, version, pool stats, and table row counts; test connections, save `db_config.json`, and hot-switch at runtime |
| Admin · MCP Service | `<ADMIN_PATH>` | Hot-toggle MCP availability and mandatory Bearer token auth; issue or revoke `vtk_...` tokens with usage counts and last-used timestamps |
| Admin · Audit Logs | `<ADMIN_PATH>` | Filter redacted logs across `admin` / `relay` / `security` / `mcp` by status and keyword, export CSV / JSON, prune by days or clear history |
| Admin · Quotas & Security | `<ADMIN_PATH>` | Toggle maintenance mode, global banner, size caps & audit retention, **hot-rotate the secret admin entrance path** (invalidating the previous URL immediately), and rotate the admin password |

**CLI Flags & Environment Variables Reference**

Environment variables use **clean unprefixed names**. Precedence order: **explicit CLI flags > explicit environment variables > Admin Console persisted settings (`db_config.json` & `admin_kv_settings`) > built-in defaults**.

| CLI Flag | Env Variable | Default | Description |
| --- | --- | --- | --- |
| `-addr` | `ADDR` / `PORT` | `:8090` | HTTP listen address (`PORT=8090` automatically expands to `:8090`) |
| `-data` | `DATA_DIR` | `./data` | Root directory for local item storage, default SQLite DB, and bootstrap config |
| `-max-file-mb` | `MAX_FILE_MB` | `2048` | Initial max single-file size in MB (**2 GB** default, unrestricted file types; hot-adjustable up to 100 GB in Admin Console) |
| `-max-batch-mb` | `MAX_BATCH_MB` | `6144` | Initial max multi-file batch size in MB (**6 GB** default; hot-adjustable in Admin Console) |
| `-ip-upload-limit` | `IP_UPLOAD_LIMIT` | `20` | Max creations/uploads per IP per window across Web & passwordless MCP (`0` = unlimited; hot-adjustable) |
| `-ip-upload-window` | `IP_UPLOAD_WINDOW_SEC` | `60` | Sliding window seconds for per-IP creation frequency & upload traffic limits (`10 ~ 86400`; hot-adjustable) |
| `-ip-max-active` | `IP_MAX_ACTIVE_ITEMS` | `30` | Max concurrent active relay items per IP; freed immediately on expiry/burn/destroy (`0` = unlimited; hot-adjustable) |
| `-ip-max-active-mb` | `IP_MAX_ACTIVE_MB` | `6144` | Max concurrent active storage MB per IP (**6 GB** default; freed immediately on expiry/burn/destroy; `0` = unlimited) |
| `-ip-upload-max-mb` | `IP_UPLOAD_MAX_MB` | `10240` | Max cumulative upload traffic MB per IP within sliding window (**10 GB** default; `0` = unlimited; hot-adjustable) |
| `-admin-path` | `ADMIN_PATH` | Auto-generated `/panel-<random>` | Secret Admin Console URL path (8–64 chars, `/admin` forbidden; persisted on first boot and hot-rotatable online) |
| `-admin-password` | `ADMIN_PASSWORD` | Auto-generated 16-char strong password | Initial Admin Console password (generated & printed once on first boot if unset; superseded once persisted/rotated) |
| — | `SECRET` | Auto-generated | HMAC signing secret for viewing leases and admin sessions (set explicitly for fixed sessions) |
| `-db-driver` | `DB_DRIVER` | `sqlite` | Database engine: `sqlite` (embedded pure-Go WAL) or `mysql` (MySQL 8.0+) |
| `-db-dsn` | `DB_DSN` | `<DataDir>/drop-relay.db` | SQLite file path or standard MySQL DSN connection string |
| `-db-sqlite-path` | `DB_SQLITE_PATH` | `<DataDir>/drop-relay.db` | Custom SQLite database file path (optional) |
| `-db-host` | `DB_HOST` | `127.0.0.1` | MySQL host (used when `DB_DRIVER=mysql` and `DB_DSN` is empty) |
| `-db-port` | `DB_PORT` | `3306` | MySQL port (when `DB_DSN` is empty) |
| `-db-user` | `DB_USER` | — | MySQL username (when `DB_DSN` is empty) |
| `-db-password` | `DB_PASSWORD` | — | MySQL password (when `DB_DSN` is empty) |
| `-db-name` | `DB_NAME` | — | MySQL database name, e.g. `drop_relay` (when `DB_DSN` is empty) |
| `-mcp-stdio` | — | `false` | Run as local MCP Stdio proxy subprocess (all logs routed strictly to `stderr`) |
| `-mcp-url` | `MCP_URL` | `http://127.0.0.1:8090` | Target running DropRelay HTTP server URL for `-mcp-stdio` forwarding |
| `-mcp-token` | `MCP_TOKEN` | — | Optional `vtk_...` Bearer token for `-mcp-stdio` when token auth is enforced |
| `-healthcheck` | — | `false` | Probe local `/api/stats` readiness and exit immediately with status `0` or `1` |

## Directory Structure

```text
drop-relay/
├── main.go                       # Entrypoint: HTTP server lifecycle, graceful shutdown, -healthcheck & -mcp-stdio
├── internal/
│   ├── config/                   # CLI flags & unprefixed env parser (ADDR, DATA_DIR, DB_*, MCP_*, etc.)
│   ├── db/                       # Pure-Go SQLite WAL & MySQL 8.0+ engine manager, schema migrations & hot-switch
│   ├── storage/                  # 6-in-1 pluggable storage drivers (local zero-overwrite, s3, r2, oss, cos, sftp)
│   ├── store/                    # Core relay coordinator: 4-digit PINs, Peek/Extract, gallery leases & ref-counting
│   ├── admin/                    # Password hashing, HMAC sessions, IP login rate limiter, quotas & vtk_ tokens
│   ├── audit/                    # Automatic secret-redacting audit logger, filtering, CSV/JSON export & pruning
│   ├── mcp/                      # Tri-mode MCP server (Streamable HTTP / SSE / CLI Stdio), 7 tools & resources
│   ├── p2p/                      # LAN P2P WebSocket signaling hub, subnet discovery & paired RAM stream fallback
│   ├── qr/                       # Pure-Go zero-dependency vector SVG QR code generator
│   └── server/                   # HTTP router, streaming file/ZIP handlers, admin APIs & integration test suites
├── web/
│   ├── embed.go                  # go:embed static filesystem export
│   └── static/                   # Embedded dark geek-themed workspace (index.html), console (admin.html), 8-locale i18n & JS/CSS
├── docs/
│   └── assets/                   # Vector diagrams (icon.svg, architecture*.svg, lifecycle-flow*.svg, release-pipeline.svg)
├── .github/
│   ├── dependabot.yml            # Automated Go Modules & GitHub Actions dependency updates
│   └── workflows/                # CI quality gate (ci.yml) & 6-platform binary + multi-arch OCI release (release.yml)
├── Dockerfile                    # Multi-stage static cross-build & hardened non-root Alpine image (droprelay:10001)
├── docker-compose.yml            # Single-container compose setup with optional MySQL 8.0 profile
├── docker-entrypoint.sh          # Volume ownership fixup & su-exec privilege drop entrypoint
├── .env.example                  # Unprefixed environment variable template
├── README.md                     # Simplified Chinese documentation
├── README.en.md                  # English documentation
├── RELEASE.md                    # Simplified Chinese release & distribution guide
└── RELEASE.en.md                 # English SemVer SOP, 6-platform artifact matrix & GHCR/Docker Hub guide
```

## Development & Testing

All unit and integration test suites (covering embedded SQLite persistence, in-memory SFTP SSH server mocks, object-storage protocol stubs, `-mcp-stdio` subprocess end-to-end tests, and concurrency race detection) run offline without external databases or network access:

```bash
# 1. Static analysis under pure-Go mode (verifies zero CGO dependency)
CGO_ENABLED=0 go vet ./...

# 2. Full unit & integration test suite without CGO
CGO_ENABLED=0 go test -count=1 ./...

# 3. Re-run full test suite under Go concurrency race detector (-race)
go test -race -count=1 ./...

# 4. Syntax-check all embedded frontend vanilla JS modules (requires Node.js >= 20)
for f in web/static/js/*.js; do node --check "$f"; done

# 5. Build stripped production single-file static binary and inspect CLI flags
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o drop-relay .
./drop-relay -h
```

See [`RELEASE.en.md`](./RELEASE.en.md) for SemVer tagging conventions, 6-platform cross-compilation packaging, and GHCR / Docker Hub multi-arch publishing workflows.

## Security & Privacy

- **Data Directory Isolation**: `<DataDir>/drop-relay.db`, `<DataDir>/db_config.json`, and `<DataDir>/items/` store active relay payloads, hashed credentials, and audit records. Never expose `DATA_DIR` under a public static web root or commit it to Git.
- **Stealth Admin & Brute-Force Protection**: Fixed `/admin`, `/api/admin/*`, and unprefixed admin assets permanently return HTTP `404` with zero public UI links; first boot auto-generates a random `/panel-<random>` entrance path and a 16-char strong random password (matched via SHA-256 constant-time segment comparison and protected by 5-attempt progressive exponential IP lockouts); rotating the password or entrance path in the console takes effect immediately.
- **One-Way Token Hashing**: `vtk_...` MCP API keys issued in the Admin Console display plaintext only once at creation time; only SHA-256 digests and masked prefixes are stored in SQL, and keys can be revoked instantly.
- **Remote Path Hard Block**: Remote HTTP `/mcp` and `/mcp/sse` endpoints strictly reject `local_path` / `file_path` arguments and log a `security` audit event, preventing arbitrary server-side file reads via MCP.
- **Least-Privilege Container**: Official images run on `alpine:3.21` as unprivileged user `droprelay` (`UID/GID 10001`) and enforce `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, and `Referrer-Policy: no-referrer` headers on all responses.

## License

- **Project License**: Released under the **[MIT License](./LICENSE)** (`Copyright (c) 2026 Sakurajima Mai and DropRelay contributors`).
- **Third-Party Dependencies**: Go module dependencies are declared in [`go.mod`](./go.mod) (including `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, `github.com/pkg/sftp`, `golang.org/x/crypto`, and `gorilla/websocket`, all under permissive BSD / MIT / MPL open-source licenses).

<p align="center"><sub>If DropRelay helps your workflow, consider starring the repo or sharing feedback via <a href="https://github.com/SakurajimMai/drop-relay/issues">GitHub Issues</a>.</sub></p>
