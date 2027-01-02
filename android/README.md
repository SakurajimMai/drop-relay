# DropRelay Android (`com.droprelay.app`)

DropRelay 官方 **100% 纯原生 Kotlin 2.2 + Jetpack Compose + Material 3** Android 客户端（无 WebView 套壳、无跨端桥接运行时），与 DropRelay Web / Go 服务端在协议层逐字节兼容。

## 模块架构

- **`:droprelay-kit`（纯 JVM 21 核心协议与零知识加密 SDK，零 `android.*` 依赖）**
  - **`DropRelayE2ee`**：与 Web 端 `ViE2EE`（`web/static/js/e2ee.js`）完全兼容的 NIST SP 800-38D `AES-256-GCM` 引擎，支持 `#key=` 链接片段解析、`DRM1.` 元数据信封、`DRT1.` 阅后即焚文本信封以及 `DRE2EE01` 4 MiB 分段流式文件加解密（支持任意偏移区间按需加密与恒定内存流式解密）。
  - **`DropRelayClient`**：支持 `/api/stats`（单 IP 四维配额）、8 MiB → 16 MiB → 32 MiB 自适应分片断点续传（`/api/upload/*` + `X-Chunk-SHA256` 校验 + 断网续传）、提取与预览、流式解密下载、多文件本地零知识打包 `.zip`、主动物理销毁以及游客建议反馈墙（`/api/feedback` + `X-Feedback-Receipts` 回执追踪）。
  - **`LocalQrCodec` & `ShareLinkParser`**：基于 ZXing Core 的纯本地离线二维码生成与解码引擎（含 `#key=` 的加密链接二维码仅在手机内存生成与解析，绝不经过网络），自动识别 4/6 位提取码、加密分享链接与 6 位 P2P 配对链接。
  - **`P2pProtocol`**：60 KiB 二进制分片帧（`0x44 0x52 0x01`）打包解包器与英文随机设备昵称生成器。
- **`:app`（Jetpack Compose + Material 3 原生客户端，`minSdk 26` / `targetSdk 36`）**
  - **五大原生分区**：**快传（文件 / 图片 / 阅后即焚文本）** · **取件（本地解密 / 图库预览 / 保存至 `Downloads/DropRelay`）** · **飞传（WebRTC DataChannel `vitoolbox-p2p` + WebSocket 零落盘极速中转双通道）** · **建议反馈墙** · **节点与四维 IP 配额设置**。
  - **Kettu 双主题与 8 语种**：1:1 同步 Web 端 Kettu 浅色默认/深色双主题设计令牌（`--kt-*`），内置 8 种语言零重载切换并默认静默跟随系统语言。
  - **系统级深度集成**：支持从任意 App 通过系统「分享 → DropRelay」（`ACTION_SEND` / `ACTION_SEND_MULTIPLE`）一键投递文件、多图或文本；内置 CameraX 实时扫码与相册二维码截图离线识别；本地传输历史与凭据通过 **Android Keystore `AES-256-GCM`** 硬件级密钥加密存储。

## 本地编译与测试

环境要求：**JDK 21** + **Android SDK 36**（`platforms;android-36`、`build-tools;36.0.0`）。

```bash
cd android

# 1. 运行纯 JVM 核心协议与 E2EE 单元测试 + App 单元测试
./gradlew :droprelay-kit:test :app:testDebugUnitTest

# 2. 生成 RSA-4096 正式签名密钥（首次执行，自动写入 gitignored 的 keystore.properties）
./scripts/generate-keystore.sh --write-local

# 3. 编译 Debug APK 与 R8 混淆签名的 Release APK
DROPRELAY_REQUIRE_RELEASE_SIGNING=1 ./gradlew :app:assembleDebug :app:assembleRelease
```

### 自定义默认服务器地址

工程默认预置正式环境地址 `http://154.88.65.173:8090`（安装后也可随时在「设置 → 服务器节点」中添加、测速并切换任意自建实例）。若希望在编译期覆盖默认预置地址：

```bash
DROPRELAY_SERVER_URL="https://drop.example.com" ./gradlew :app:assembleRelease
```

## GitHub Actions 自动签名发布 Secrets

在 GitHub 仓库 `Settings -> Secrets and variables -> Actions` 中配置以下 Secrets（可通过 `gh secret set` 一键写入），推送 `v*` 标签时将自动编译、签名、执行 `apksigner` 验签并随服务端二进制一同发布至 GitHub Releases：

- `ANDROID_KEYSTORE_BASE64`：`base64 -w 0 android/release/drop-relay-release.p12`
- `ANDROID_KEYSTORE_PASSWORD`：密钥库密码
- `ANDROID_KEY_ALIAS`：密钥别名（默认 `drop-relay-release`）
- `ANDROID_KEY_PASSWORD`：密钥密码
- （可选仓库 Variable）`DROPRELAY_SERVER_URL`：覆盖打包预置的默认服务器地址
