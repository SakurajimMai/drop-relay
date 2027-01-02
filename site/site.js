/* ==========================================================================
   DropRelay Official Website Runtime (8-Language Zero-Reload i18n, Theme,
   Kettu Custom Language Menu, Interactive Stage, Local QR & Release Sync)
   ========================================================================== */
(function () {
  'use strict';

  var THEME_KEY = 'droprelay_site_theme';
  var LANG_KEY = 'droprelay_site_lang_manual';
  var DEFAULT_VERSION = 'v1.2.12';
  var REPO_SLUG = 'SakurajimMai/drop-relay';
  var LIVE_DEMO_URL = 'https://www.denlu.top';
  var THEME_COLOR_LIGHT = '#f5f6f8';
  var THEME_COLOR_DARK = '#0b0e17';
  var MOBILE_BREAKPOINT = 980;

  var SUPPORTED_LANGS = ['zh-CN', 'en', 'ja', 'ko', 'zh-TW', 'es', 'fr', 'de'];

  var LANG_LABELS = {
    'zh-CN': { full: '简体中文', short: '简中' },
    'en': { full: 'English', short: 'EN' },
    'ja': { full: '日本語', short: 'JA' },
    'ko': { full: '한국어', short: 'KO' },
    'zh-TW': { full: '繁體中文', short: '繁中' },
    'es': { full: 'Español', short: 'ES' },
    'fr': { full: 'Français', short: 'FR' },
    'de': { full: 'Deutsch', short: 'DE' }
  };

  // Compact tuple dictionary: key -> [zh-CN, en, ja, ko, zh-TW, es, fr, de]
  var DICT = {
    meta_title: [
      'DropRelay 官方网站 — 免登录大文件加密中转 · 局域网 P2P 飞传 · 原生 Android 与 MCP 服务',
      'DropRelay — Zero-Login Encrypted File Relay, LAN WebRTC P2P, Native Android & AI MCP Hub',
      'DropRelay 公式 — ログイン不要の暗号化ファイル中継・LAN WebRTC P2P・Android & AI MCP サーバー',
      'DropRelay 공식 사이트 — 무로그인 암호화 파일 릴레이 · LAN WebRTC P2P · 네이티브 Android & AI MCP',
      'DropRelay 官方網站 — 免登入大檔案加密中轉 · 區域網 P2P 飛傳 · 原生 Android 與 MCP 服務',
      'DropRelay — Retransmisión cifrada sin registro, P2P WebRTC en LAN, Android nativo y servidor MCP',
      'DropRelay — Relais chiffré sans compte, P2P WebRTC LAN, Android natif et serveur MCP IA',
      'DropRelay — Verschlüsselter Datei-Relay ohne Login, LAN WebRTC P2P, natives Android & KI-MCP'
    ],
    meta_desc: [
      '单二进制零 CGO 自建文件中转与局域网 WebRTC 直传中心：支持单文件 2GB 分片续传、AES-256-GCM 端到端零知识加密、6 合 1 多云存储（Local/S3/B2/R2/OSS/COS/SFTP）、原生 Android 客户端与 AI MCP 协议。',
      'Single-binary zero-CGO temporary file/image/text relay & LAN WebRTC P2P transfer hub with AES-256-GCM E2EE, 6-in-1 multi-cloud storage, native Jetpack Compose Android app, and AI MCP server.',
      '単一バイナリ（CGO不要）のファイル・画像・テキスト一時中継＆LAN WebRTC P2P転送ハブ。2GB分割レジューム、AES-256-GCMゼロ知識暗号化、6種クラウドストレージ、ネイティブAndroidアプリ対応。',
      '단일 바이너리(Zero-CGO) 임시 파일/이미지/텍스트 릴레이 및 LAN WebRTC P2P 전송 허브. 2GB 청크 이어받기, AES-256-GCM 종단간 암호화, 6종 멀티 클라우드 스토리지, 네이티브 Android 앱 지원.',
      '單二進位零 CGO 自建檔案中轉與區域網 WebRTC 直傳中心：支援單檔 2GB 分片續傳、AES-256-GCM 端到端零知識加密、6 合 1 多雲儲存、原生 Android 用戶端與 AI MCP 協定。',
      'Centro de transferencia temporal y P2P WebRTC en un solo binario sin CGO: subida reanudable de 2 GB, cifrado E2EE AES-256-GCM, almacenamiento multicloud 6 en 1, app Android nativa y MCP.',
      'Relais temporaire de fichiers/textes et hub P2P WebRTC LAN en un seul binaire sans CGO : reprise par blocs 2 Go, chiffrement E2EE AES-256-GCM, stockage multi-cloud 6-en-1, app Android native et MCP.',
      'Einzel-Binary (Zero-CGO) Datei-/Text-Relay & LAN-WebRTC-P2P-Hub: 2 GB Chunk-Resume, AES-256-GCM Zero-Knowledge-E2EE, 6-in-1 Multi-Cloud-Speicher, native Android-App und KI-MCP-Server.'
    ],

    skip_to_content: [
      '跳至主要内容',
      'Skip to main content',
      'メインコンテンツへスキップ',
      '본문으로 바로가기',
      '跳至主要內容',
      'Ir al contenido principal',
      'Aller au contenu principal',
      'Zum Hauptinhalt springen'
    ],
    aria_home: [
      'DropRelay 首页',
      'DropRelay Home',
      'DropRelay ホーム',
      'DropRelay 홈',
      'DropRelay 首頁',
      'Inicio de DropRelay',
      'Accueil DropRelay',
      'DropRelay Startseite'
    ],
    aria_primary_nav: [
      '主导航',
      'Primary navigation',
      'メインナビゲーション',
      '주요 탐색',
      '主導覽',
      'Navegación principal',
      'Navigation principale',
      'Hauptnavigation'
    ],
    aria_lang_switcher: [
      '切换语言',
      'Switch language',
      '言語を切り替え',
      '언어 변경',
      '切換語言',
      'Cambiar idioma',
      'Changer de langue',
      'Sprache wechseln'
    ],
    aria_lang_menu: [
      '选择界面语言',
      'Select interface language',
      '表示言語を選択',
      '인터페이스 언어 선택',
      '選擇介面語言',
      'Seleccionar idioma',
      'Choisir la langue',
      'Sprache auswählen'
    ],
    aria_theme_to_dark: [
      '切换至深色主题',
      'Switch to dark theme',
      'ダークテーマに切り替え',
      '다크 테마로 전환',
      '切換至深色主題',
      'Cambiar a tema oscuro',
      'Passer au thème sombre',
      'Zum dunklen Design wechseln'
    ],
    aria_theme_to_light: [
      '切换至浅色主题',
      'Switch to light theme',
      'ライトテーマに切り替え',
      '라이트 테마로 전환',
      '切換至淺色主題',
      'Cambiar a tema claro',
      'Passer au thème clair',
      'Zum hellen Design wechseln'
    ],
    aria_github_repo: [
      'GitHub 开源仓库',
      'GitHub Repository',
      'GitHub リポジトリ',
      'GitHub 저장소',
      'GitHub 開源倉庫',
      'Repositorio en GitHub',
      'Dépôt GitHub',
      'GitHub-Repository'
    ],
    aria_menu_open: [
      '打开导航菜单',
      'Open navigation menu',
      'ナビゲーションメニューを開く',
      '탐색 메뉴 열기',
      '開啟導覽選單',
      'Abrir menú de navegación',
      'Ouvrir le menu de navigation',
      'Navigationsmenü öffnen'
    ],
    aria_menu_close: [
      '关闭导航菜单',
      'Close navigation menu',
      'ナビゲーションメニューを閉じる',
      '탐색 메뉴 닫기',
      '關閉導覽選單',
      'Cerrar menú de navegación',
      'Fermer le menu de navigation',
      'Navigationsmenü schließen'
    ],
    aria_stage_tabs: [
      '核心能力演示',
      'Product capabilities',
      '製品機能プレビュー',
      '핵심 기능 미리보기',
      '核心能力展示',
      'Capacidades del producto',
      'Fonctionnalités clés',
      'Produktfunktionen'
    ],
    aria_deploy_tabs: [
      '部署方式切换',
      'Deployment modes',
      'デプロイ方式の切り替え',
      '배포 방식 선택',
      '部署方式切換',
      'Modos de despliegue',
      'Modes de déploiement',
      'Deployment-Modi'
    ],
    aria_apk_qr: [
      'Android APK 下载二维码',
      'Android APK download QR code',
      'Android APK ダウンロード用 QR コード',
      'Android APK 다운로드 QR 코드',
      'Android APK 下載 QR Code',
      'Código QR para descargar APK de Android',
      'Code QR de téléchargement APK Android',
      'QR-Code zum Android-APK-Download'
    ],
    drawer_release_label: [
      '当前版本',
      'Latest release',
      '最新リリース',
      '최신 버전',
      '目前版本',
      'Versión actual',
      'Version actuelle',
      'Aktuelle Version'
    ],

    nav_features: ['核心架构', 'Architecture', 'コア機能', '핵심 아키텍처', '核心架構', 'Arquitectura', 'Architecture', 'Architektur'],
    nav_downloads: ['多端下载', 'Downloads', 'ダウンロード', '다운로드', '多端下載', 'Descargas', 'Téléchargements', 'Downloads'],
    nav_deploy: ['极速部署', 'Self-Host', 'セルフホスト', '빠른 배포', '極速部署', 'Despliegue', 'Déploiement', 'Deployment'],
    nav_compare: ['方案对比', 'Comparison', '機能比較', '비교', '方案對比', 'Comparativa', 'Comparatif', 'Vergleich'],
    nav_live_btn: ['打开在线正式站', 'Open Live App', '公式デモを開く', '라이브 앱 열기', '開啟線上正式站', 'Abrir App Online', 'Ouvrir l’App Live', 'Live-App öffnen'],

    hero_eyebrow: [
      'MIT 开源 · 纯 Go 零 CGO 单二进制 + 纯原生 Kotlin Android 客户端',
      'MIT Open Source · Pure-Go Zero-CGO Single Binary + Native Kotlin Android',
      'MIT オープンソース · 純 Go 単一バイナリ + ネイティブ Kotlin Android',
      'MIT 오픈소스 · 순수 Go 단일 바이너리 + 네이티브 Kotlin Android',
      'MIT 開源 · 純 Go 零 CGO 單二進位 + 純原生 Kotlin Android 用戶端',
      'Código abierto MIT · Binario único en Go puro + Android nativo en Kotlin',
      'Open Source MIT · Binaire unique Go pur + Android natif Kotlin',
      'MIT Open Source · Reine Go-Einzeldatei + Native Kotlin-Android-App'
    ],
    hero_title_1: [
      '免登录跨端文件加密中转与',
      'Zero-login encrypted file relay & ',
      'ログイン不要の暗号化中継と ',
      '무로그인 암호화 파일 릴레이 및 ',
      '免登入跨端檔案加密中轉與',
      'Retransmisión cifrada sin cuenta y ',
      'Relais de fichiers chiffré sans compte & ',
      'Verschlüsselter Datei-Relay ohne Login & '
    ],
    hero_title_accent: [
      '局域网 P2P 飞传中心',
      'LAN P2P direct hub',
      'LAN P2P 高速直伝ハブ',
      'LAN P2P 다이렉트 허브',
      '區域網 P2P 飛傳中心',
      'hub P2P directo en LAN',
      'hub P2P direct en LAN',
      'LAN-P2P-Direkt-Hub'
    ],
    hero_sub: [
      '集大文件分片断点续传、剪贴板原图画廊、阅后即焚文本、零落盘 WebRTC 跨屏直传、6 合 1 多云对象存储与 AI MCP 协议于一体。密钥与二维码全程本地生成，到期物理零覆写销毁。',
      'Unifies multi-GB chunked resumable relay, clipboard image galleries, burn-after-read notes, zero-disk WebRTC P2P transfer, 6-in-1 cloud storage, and native AI MCP tools. Keys and QR codes stay 100% client-side.',
      '大容量分割レジューム転送、クリップボード画像ギャラリー、読後焼却メモ、ディスク書き込みゼロのWebRTC P2P直接転送、6種クラウドストレージ熱切替、AI MCPサーバーを1つに統合。暗号鍵とQRは端末内で完結。',
      '대용량 청크 이어받기, 클립보드 이미지 갤러리, 읽은 후 즉시 파기 메모, 무디스크 WebRTC P2P 직전송, 6종 클라우드 스토리지 핫스왑, AI MCP 서버를 하나로 통합했습니다. 암호화 키와 QR은 100% 로컬에서 생성됩니다.',
      '集大檔案分片斷點續傳、剪貼簿原圖畫廊、閱後即焚文字、零落盤 WebRTC 跨屏直傳、6 合 1 多雲物件儲存與 AI MCP 協定於一體。金鑰與 QR Code 全程本機產生，到期自動物理銷毀。',
      'Unifica subida reanudable por fragmentos, galería de capturas, notas autodestructibles, P2P WebRTC sin disco, almacenamiento 6 en 1 y servidor MCP para IA. Claves y códigos QR 100% locales.',
      'Réunit transfert repris par blocs, galerie presse-papiers, notes autodestructibles, P2P WebRTC sans disque, stockage multi-cloud 6-en-1 et serveur MCP IA. Clés et QR générés 100 % en local.',
      'Vereint mehrstufigen Chunk-Upload, Zwischenablage-Galerie, Burn-after-Read-Notizen, festplattenfreies WebRTC-P2P, 6-in-1-Cloud-Speicher und KI-MCP-Server. Schlüssel & QR bleiben zu 100 % lokal.'
    ],
    cta_live: ['立即在线体验 (denlu.top)', 'Launch Live Station (denlu.top)', 'オンライン版を試す (denlu.top)', '온라인 스테이션 열기 (denlu.top)', '立即線上體驗 (denlu.top)', 'Probar estación online (denlu.top)', 'Essayer en ligne (denlu.top)', 'Live-Station öffnen (denlu.top)'],
    cta_apk: ['下载 Android 客户端 (.apk)', 'Download Android APK', 'Android アプリ (.apk)', 'Android 앱 다운로드 (.apk)', '下載 Android 用戶端 (.apk)', 'Descargar APK Android', 'Télécharger l’APK Android', 'Android-APK herunterladen'],
    cta_github: ['GitHub 源码仓库', 'View on GitHub', 'GitHub リポジトリ', 'GitHub 저장소', 'GitHub 原始碼倉庫', 'Repositorio GitHub', 'Dépôt GitHub', 'GitHub-Repository'],

    meta_1: ['0 外部 CDN 依赖', '0 External CDNs', '外部CDN依存ゼロ', '외부 CDN 의존성 0', '0 外部 CDN 依賴', '0 CDN externos', '0 CDN externe', '0 externe CDNs'],
    meta_2: ['AES-256-GCM 零知识加密', 'AES-256-GCM Zero-Knowledge', 'AES-256-GCM ゼロ知識暗号', 'AES-256-GCM 영지식 암호화', 'AES-256-GCM 零知識加密', 'AES-256-GCM conocimiento cero', 'AES-256-GCM zéro connaissance', 'AES-256-GCM Zero-Knowledge'],
    meta_3: ['8 种界面语言静默跟随', '8 Native Locales', '8言語自動追従UI', '8개 국어 자동 감지', '8 種介面語言靜默跟隨', '8 idiomas integrados', '8 langues intégrées', '8 Sprachen integriert'],
    meta_4: ['SQLite WAL / MySQL 双引擎', 'SQLite WAL & MySQL', 'SQLite WAL / MySQL 対応', 'SQLite WAL / MySQL 지원', 'SQLite WAL / MySQL 雙引擎', 'SQLite WAL y MySQL', 'SQLite WAL & MySQL', 'SQLite WAL & MySQL'],

    tab_relay: ['01 加密文件中转', '01 Encrypted Relay', '01 暗号化ファイル中継', '01 암호화 파일 릴레이', '01 加密檔案中轉', '01 Relé cifrado', '01 Relais chiffré', '01 Verschlüsselter Relay'],
    tab_p2p: ['02 局域网 WebRTC 飞传', '02 LAN WebRTC P2P', '02 LAN WebRTC P2P', '02 LAN WebRTC P2P', '02 區域網 WebRTC 飛傳', '02 P2P WebRTC LAN', '02 P2P WebRTC LAN', '02 LAN WebRTC P2P'],
    tab_android: ['03 原生 Android 端', '03 Native Android', '03 ネイティブ Android', '03 네이티브 Android', '03 原生 Android 端', '03 Android nativo', '03 Android natif', '03 Natives Android'],
    tab_mcp: ['04 AI Agent MCP', '04 AI Agent MCP', '04 AI Agent MCP', '04 AI Agent MCP', '04 AI Agent MCP', '04 Agentes IA MCP', '04 Agents IA MCP', '04 KI-Agent MCP'],

    st1_badge: ['DRE2EE01 端到端加密已就绪', 'DRE2EE01 E2EE Active', 'DRE2EE01 E2EE 有効', 'DRE2EE01 E2EE 활성화', 'DRE2EE01 端到端加密已就绪', 'DRE2EE01 E2EE activo', 'DRE2EE01 E2EE actif', 'DRE2EE01 E2EE aktiv'],
    st1_pin_label: ['6 位提取码（#key 仅保留在本地锚点）', '6-Digit PIN (#key stays in URL hash)', '6桁暗証番号（#keyはURLハッシュのみ）', '6자리 추출 코드 (#key는 로컬 해시에만 유지)', '6 位提取碼（#key 僅保留在本機錨點）', 'PIN de 6 dígitos (#key solo en hash local)', 'PIN à 6 chiffres (#key reste dans le hash)', '6-stellige PIN (#key bleibt im URL-Hash)'],
    st1_title: ['2GB+ 分片续传与浏览器/移动端互通零知识加密', 'Multi-GB Chunked Resume & Cross-Platform Zero-Knowledge E2EE', '2GB超の分割レジュームと端末間ゼロ知識暗号化', '2GB+ 청크 이어받기 및 크로스 플랫폼 영지식 암호화', '2GB+ 分片續傳與瀏覽器/行動端互通零知識加密', 'Subida reanudable multi-GB y cifrado E2EE multiplataforma', 'Reprise multi-Go par blocs et chiffrement E2EE inter-plateforme', 'Multi-GB-Chunk-Resume & plattformübergreifendes Zero-Knowledge-E2EE'],
    st1_desc: ['支持 8→32 MiB 自适应双缓冲分片与逐片 SHA-256 校验，天然穿透 Cloudflare 100MB 单请求限制；加密模式下文件名、文本与文件流均在客户端完成 AES-256-GCM 封装，服务端与对象存储仅落盘密文。', 'Adaptive 8→32 MiB double-buffered chunks with per-chunk SHA-256 cleanly bypass Cloudflare 100 MB request limits. In E2EE mode, filenames, notes, and file streams are encrypted locally with AES-256-GCM before upload.', '8〜32MiB適応型チャンクとSHA-256検証によりCloudflareの100MB制限を自然に突破。E2EE時はファイル名・本文・データ本体を端末内でAES-256-GCM暗号化し、サーバーには暗号文のみ保存します。', '8→32MiB 적응형 청크와 SHA-256 검증으로 Cloudflare 100MB 제한을 우회합니다. E2EE 모드에서는 파일명, 텍스트, 파일 스트림 모두 클라이언트에서 AES-256-GCM으로 암호화됩니다.', '支援 8→32 MiB 自適應雙緩衝分片與逐片 SHA-256 校驗，天然穿透 Cloudflare 100MB 單請求限制；加密模式下檔名、文字與檔案流均在用戶端完成 AES-256-GCM 封裝，伺服器與雲端僅存密文。', 'Fragmentos adaptativos de 8→32 MiB con SHA-256 superan el límite de 100 MB de Cloudflare. En modo E2EE, nombres, notas y archivos se cifran localmente con AES-256-GCM antes de subir.', 'Les blocs adaptatifs de 8→32 Mio avec SHA-256 franchissent la limite de 100 Mo de Cloudflare. En mode E2EE, noms, textes et flux sont chiffrés localement en AES-256-GCM.', 'Adaptive 8→32-MiB-Chunks mit SHA-256 umgehen das 100-MB-Limit von Cloudflare mühelos. Im E2EE-Modus werden Dateinamen, Notizen und Streams lokal per AES-256-GCM verschlüsselt.'],

    st2_title: ['同 Wi-Fi 自动发现，60KiB 原生二进制帧点对点直传', 'Zero-QR Same-Wi-Fi Discovery & 60 KiB Binary WebRTC Frames', '同一Wi-Fi自動検出＆60KiBバイナリフレームP2P直伝', '동일 Wi-Fi 자동 검색 및 60KiB 바이너리 WebRTC 직전송', '同 Wi-Fi 自動發現，60KiB 原生二進位幀點對點直傳', 'Descubrimiento en la misma Wi-Fi y tramas WebRTC de 60 KiB', 'Découverte Wi-Fi locale & trames binaires WebRTC 60 Kio', 'Gleiches-WLAN-Erkennung & 60-KiB-Binär-WebRTC-Frames'],
    st2_desc: ['基于 W3C Perfect Negotiation 建立有序 DataChannel，支持先确认后接收握手、180 秒手机息屏重连缓冲，并在跨对称 NAT 阻断时自动无缝降级至零落盘内存流中继。', 'W3C Perfect Negotiation ordered DataChannels with confirm-to-receive handshake, 180s mobile screen-off resume grace, and automatic fallback to zero-disk WebSocket memory relay across strict NATs.', 'W3C Perfect NegotiationによるDataChannelで受信確認ハンドシェイクと180秒の画面オフ復帰に対応。厳格なNAT環境ではディスク保存なしのメモリ中継へ自動フォールバック。', 'W3C Perfect Negotiation 기반 DataChannel로 수신 확인 핸드셰이크와 180초 화면 꺼짐 복구를 지원하며, 엄격한 NAT 환경에서는 무디스크 메모리 릴레이로 자동 전환됩니다.', '基於 W3C Perfect Negotiation 建立有序 DataChannel，支援先確認後接收握手、180 秒手機休眠重連緩衝，並在對稱 NAT 阻斷時自動降級至零落盤記憶體中繼。', 'DataChannels ordenados con confirmación previa, ventana de gracia de 180 s con pantalla apagada y respaldo automático en memoria sin tocar disco en NAT estricto.', 'DataChannels ordonnés avec confirmation avant réception, grâce de 180 s écran éteint et repli automatique en relais mémoire zéro-disque sous NAT strict.', 'W3C Perfect Negotiation DataChannels mit Empfangsbestätigung, 180 s Standby-Puffer auf Mobilgeräten und automatischem Zero-Disk-Speicher-Fallback bei striktem NAT.'],

    st3_title: ['100% 纯原生 Kotlin + Jetpack Compose 打造，拒绝套壳 WebView', '100% Native Kotlin 2.2 + Jetpack Compose — Zero WebView Wrapper', '100% ネイティブ Kotlin + Jetpack Compose（WebView不使用）', '100% 순수 네이티브 Kotlin 2.2 + Jetpack Compose (WebView 미사용)', '100% 純原生 Kotlin + Jetpack Compose 打造，拒絕套殼 WebView', '100% Kotlin 2.2 + Jetpack Compose nativo, sin WebView', '100 % Kotlin 2.2 + Jetpack Compose natif, sans WebView', '100 % natives Kotlin 2.2 + Jetpack Compose — kein WebView'],
    st3_desc: ['完整复刻 Kettu 浅/深双主题设计语言，内置快传、取件、WebRTC 飞传、反馈墙与多节点测速切换五大工作区，支持系统分享菜单直投、CameraX 离线二维码扫描与 Android Keystore 硬件级凭据保护。', 'Mirrors Kettu Light/Dark tokens across 5 native workspaces (Relay, Extract, WebRTC P2P, Feedback, Multi-Server Settings) with system Share Sheet target, offline CameraX QR scanner, and Android Keystore AES-256-GCM storage.', 'Kettuのライト/ダークテーマを完全再現。中継・受取・WebRTC P2P・フィードバック・複数サーバー切替の5画面を備え、OS共有メニュー連携、オフラインQRスキャン、Android Keystore保護に対応。', 'Kettu 라이트/다크 테마를 완벽 재현하며 릴레이, 추출, WebRTC P2P, 피드백, 멀티 서버 설정의 5개 네이티브 화면과 시스템 공유 시트, CameraX 오프라인 QR 스캔을 제공합니다.', '完整復刻 Kettu 淺/深雙主題設計語言，內建快傳、取件、WebRTC 飛傳、回饋牆與多節點測速切換五大工作區，支援系統分享選單直投與 CameraX 離線掃碼。', 'Replica el diseño claro/oscuro de Kettu en 5 áreas nativas con integración en el menú Compartir de Android, escáner QR CameraX offline y Android Keystore.', 'Reproduit le design clair/sombre Kettu sur 5 espaces natifs avec menu Partager Android, scanner QR CameraX hors-ligne et stockage matériel Android Keystore.', 'Spiegelt das Kettu-Hell/Dunkel-Design in 5 nativen Bereichen mit Android-Share-Sheet, Offline-CameraX-QR-Scanner und Android-Keystore-Schutz wider.'],

    st4_title: ['原生内置三模式 MCP 协议，让 AI 助手直接收发文件与密文', 'Built-In Tri-Mode MCP Server for Cursor, Claude & AI Agents', '3モードMCPサーバー内蔵 — AIエージェントから直接送受信', '3모드 MCP 서버 내장 — Cursor·Claude 에이전트 직접 연동', '原生內建三模式 MCP 協定，讓 AI 助手直接收發檔案與密文', 'Servidor MCP nativo de 3 modos para Cursor, Claude y agentes IA', 'Serveur MCP tri-mode intégré pour Cursor, Claude et agents IA', 'Integrierter Tri-Mode-MCP-Server für Cursor, Claude & KI-Agenten'],
    st4_desc: ['单端口同时原生支持 Streamable HTTP (/mcp)、HTTP+SSE (/mcp/sse) 与本地命令行 Stdio 代理 (-mcp-stdio)，支持在管理后台启用 Bearer Token 强制鉴权与调用频次审计。', 'Supports Streamable HTTP (/mcp), Legacy HTTP+SSE (/mcp/sse), and CLI Stdio proxy (-mcp-stdio) out of the box, with optional Bearer Token authentication and full audit logging in the Admin Console.', 'Streamable HTTP (/mcp)、HTTP+SSE (/mcp/sse)、CLI Stdioプロキシ (-mcp-stdio) に単一バイナリで対応。管理画面からBearerトークン認証と監査ログを即時有効化できます。', 'Streamable HTTP(/mcp), HTTP+SSE(/mcp/sse), CLI Stdio 프록시(-mcp-stdio)를 단일 바이너리로 지원하며 관리자 콘솔에서 Bearer 토큰 인증 및 감사 로그를 제어할 수 있습니다.', '單連接埠同時原生支援 Streamable HTTP (/mcp)、HTTP+SSE (/mcp/sse) 與本機 Stdio 代理 (-mcp-stdio)，支援於管理後台啟用 Bearer Token 強制鑑權與稽核。', 'Compatible con Streamable HTTP (/mcp), HTTP+SSE (/mcp/sse) y proxy CLI Stdio (-mcp-stdio), con autenticación Bearer Token y auditoría completa.', 'Supporte Streamable HTTP (/mcp), HTTP+SSE (/mcp/sse) et proxy CLI Stdio (-mcp-stdio), avec authentification Bearer Token et journal d’audit.', 'Unterstützt Streamable HTTP (/mcp), HTTP+SSE (/mcp/sse) und CLI-Stdio-Proxy (-mcp-stdio) inklusive Bearer-Token-Authentifizierung und Audit-Log.'],

    sec_arch_kicker: ['ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY', 'ARCHITECTURE & SECURITY'],
    sec_arch_title: ['为隐私、高吞吐与极简自建而生的工程架构', 'Engineered for Zero-Knowledge Privacy & Multi-Gigabit Throughput', 'プライバシー・高スループット・単一バイナリ運用のための設計', '프라이버시, 고성능 처리량, 초간단 셀프호스팅을 위한 아키텍처', '為隱私、高吞吐與極簡自建而生的工程架構', 'Arquitectura diseñada para privacidad cero-conocimiento y alto rendimiento', 'Conçu pour la confidentialité zéro-connaissance et le très haut débit', 'Entwickelt für Zero-Knowledge-Privatsphäre & Multi-Gigabit-Durchsatz'],
    sec_arch_desc: ['每一处存储、网络与加密细节均经过生产级打磨，既能跑在 512MB 内存的轻量云主机上，也能挂载对象存储承载 TB 级公网中转。', 'Every storage, network, and cryptographic path is hardened for real-world public deployments—from a 512 MB VPS to TB-scale S3/B2 cloud object storage.', '512MBの軽量VPSからS3/B2オブジェクトストレージを活用した大規模公開運用まで、すべての暗号・通信経路を本番環境向けに最適化。', '512MB 경량 VPS부터 TB급 S3/B2 오브젝트 스토리지 연동까지 모든 암호화 및 네트워크 경로가 프로덕션 수준으로 최적화되어 있습니다.', '每一處儲存、網路與加密細節均經過生產級打磨，既能跑在 512MB 記憶體的輕量主機上，也能掛載物件儲存承載 TB 級公網中轉。', 'Cada ruta de red, almacenamiento y criptografía está blindada para producción: desde un VPS de 512 MB hasta almacenamiento S3/B2 a escala de TB.', 'Chaque brique réseau, stockage et cryptographie est durcie pour la production, du VPS 512 Mo au stockage objet S3/B2 multi-To.', 'Jeder Speicher-, Netzwerk- und Kryptopfad ist produktionsgehärtet — vom 512-MB-VPS bis zum TB-großen S3/B2-Objektspeicher.'],

    b1_title: ['客户端零知识加密与纯本地离线二维码', 'Client-Side Zero-Knowledge E2EE & Local Offline QR', '端末内ゼロ知識暗号化と完全ローカルQR生成', '클라이언트 영지식 암호화 및 100% 로컬 오프라인 QR', '用戶端零知識加密與純本機離線 QR Code', 'Cifrado E2EE en cliente y QR 100% local sin red', 'E2EE zéro-connaissance côté client & QR 100 % local', 'Clientseitiges Zero-Knowledge-E2EE & lokaler Offline-QR'],
    b1_desc: ['采用 NIST SP 800-38D AES-256-GCM 4MiB 分段认证加密（DRE2EE01），解密密钥通过 URL #key= 片段传递且永不发往服务端；分享二维码由浏览器 Canvas/SVG 或 Android ZXing 在本地直接渲染，彻底杜绝二维码接口泄密。', 'NIST SP 800-38D AES-256-GCM 4 MiB segmented streaming encryption (DRE2EE01). Keys travel exclusively in the #key= URL fragment and never touch the server; share QR codes render locally in browser SVG/Canvas or Android ZXing.', 'AES-256-GCM 4MiBセグメント暗号化（DRE2EE01）を採用。復号鍵はURLの#key=フラグメントのみで伝達されサーバーへ送信されません。共有QRコードもブラウザ・アプリ内でローカル生成。', 'AES-256-GCM 4MiB 세그먼트 스트리밍 암호화(DRE2EE01)를 적용해 복호화 키(#key=)가 서버로 절대 전송되지 않으며, 공유 QR 코드 또한 브라우저와 앱 내부에서 로컬로 생성됩니다.', '採用 AES-256-GCM 4MiB 分段認證加密（DRE2EE01），解密金鑰透過 URL #key= 片段傳遞且永不發往伺服器；分享 QR Code 全程於本機直接渲染，杜絕金鑰外洩。', 'Cifrado por segmentos de 4 MiB AES-256-GCM (DRE2EE01). La clave viaja solo en el fragmento #key= y los códigos QR se generan localmente sin peticiones al servidor.', 'Chiffrement segmenté 4 Mio AES-256-GCM (DRE2EE01). La clé reste dans le fragment #key= et les QR codes sont générés localement sans appel serveur.', 'AES-256-GCM 4-MiB-Segmentverschlüsselung (DRE2EE01). Schlüssel verbleiben im #key=-Fragment; QR-Codes werden rein lokal im Browser oder per ZXing erzeugt.'],

    b2_title: ['Linux sendfile 零拷贝与双缓冲极速传输', 'Zero-Copy sendfile(2) & Double-Buffered Pipeline', 'Linux sendfile ゼロコピー＆ダブルバッファ高速転送', 'Linux sendfile 제로카피 및 더블 버퍼 고속 전송', 'Linux sendfile 零拷貝與雙緩衝極速傳輸', 'Zero-Copy sendfile(2) y tubería de doble búfer', 'Zero-Copy sendfile(2) et pipeline double-buffer', 'Zero-Copy sendfile(2) & Double-Buffered-Pipeline'],
    b2_desc: ['服务端内置 512KiB 缓冲池、Linux 内核态 sendfile(2) 零拷贝直出与 flate.BestSpeed 流式 ZIP 打包；前端与 Android 端预读下一分片并自适应扩窗至 32MiB，跑满千兆带宽。', '512 KiB pooled I/O buffers, kernel-space Linux sendfile(2) downloads, and streaming ZIP archiving paired with double-buffered client read-ahead scaling from 8 MiB to 32 MiB chunks.', '512KiBバッファプール、Linuxカーネルsendfile(2)ゼロコピー配信、高速ストリーミングZIP生成を搭載。クライアント側は次チャンク先読みと最大32MiBへの自動拡大で回線帯域を最大限活用。', '512KiB 버퍼 풀, Linux 커널 sendfile(2) 제로카피 다운로드, 스트리밍 ZIP 패키징과 클라이언트 더블 버퍼 프리페치(8→32MiB)로 기가비트 대역폭을 극대화합니다.', '伺服器內建 512KiB 緩衝池、Linux 核心態 sendfile(2) 零拷貝直出與流式 ZIP 打包；前端與 Android 端預讀下一分片並自適應擴窗至 32MiB，跑滿頻寬。', 'Búferes de 512 KiB, descargas sendfile(2) sin copia en Linux y empaquetado ZIP en streaming junto con lectura anticipada de 8 a 32 MiB.', 'Tampons 512 Kio, téléchargements Linux sendfile(2) zéro-copie et ZIP en flux continu couplés à un préchargement client 8→32 Mio.', '512-KiB-Pufferpool, Linux-sendfile(2)-Zero-Copy-Downloads und Streaming-ZIP kombiniert mit Client-Read-Ahead von 8 bis 32 MiB.'],

    b3_title: ['6 合 1 多云存储后台热切换', '6-in-1 Multi-Cloud Storage Hot-Swap', '6種マルチクラウドストレージ無停止切替', '6종 멀티 클라우드 스토리지 무중단 핫스왑', '6 合 1 多雲儲存後台熱切換', 'Almacenamiento multicloud 6 en 1 en caliente', 'Stockage multi-cloud 6-en-1 à chaud', '6-in-1-Multi-Cloud-Speicher per Hot-Swap'],
    b3_desc: ['原生集成 Local 本地磁盘、AWS S3 / Backblaze B2、Cloudflare R2、阿里云 OSS、腾讯云 COS 与 SSH/SFTP，在管理控制台一键读写探针测试并无损热切换。', 'Native drivers for Local Disk, AWS S3 / Backblaze B2, Cloudflare R2, Aliyun OSS, Tencent COS, and SSH/SFTP with 1-click read/write probe testing and zero-downtime switching.', 'ローカルディスク、AWS S3 / Backblaze B2、Cloudflare R2、Alibaba OSS、Tencent COS、SSH/SFTPを標準搭載。管理画面から読み書きプローブ検証と無停止切替が可能。', '로컬 디스크, AWS S3 / Backblaze B2, Cloudflare R2, Aliyun OSS, Tencent COS, SSH/SFTP를 기본 내장하여 관리자 콘솔에서 원클릭 테스트 및 무중단 전환이 가능합니다.', '原生整合 Local 本機磁碟、AWS S3 / Backblaze B2、Cloudflare R2、阿里雲 OSS、騰訊雲 COS 與 SSH/SFTP，於管理後台一鍵探針測試並無損熱切換。', 'Controladores nativos para disco local, AWS S3 / Backblaze B2, Cloudflare R2, Aliyun OSS, Tencent COS y SFTP con prueba de lectura/escritura en vivo.', 'Pilotes natifs Disque local, AWS S3 / Backblaze B2, Cloudflare R2, Aliyun OSS, Tencent COS et SFTP avec sonde lecture/écriture et bascule sans coupure.', 'Native Treiber für lokale Festplatte, AWS S3 / Backblaze B2, Cloudflare R2, Aliyun OSS, Tencent COS und SFTP mit Live-Probe und Hot-Swap.'],

    b4_title: ['隐身管理入口与 Cloudflare 真实 IP 防护', 'Stealth Admin Console & Cloudflare Real-IP', 'ステルス管理画面＆Cloudflare実IP認識', '스텔스 관리자 콘솔 및 Cloudflare 실제 IP 보호', '隱身管理入口與 Cloudflare 真實 IP 防護', 'Consola furtiva e IP real tras Cloudflare', 'Console furtive & IP réelle Cloudflare', 'Stealth-Admin-Konsole & Cloudflare-Real-IP'],
    b4_desc: ['彻底禁用 /admin（固定返回 404 防扫描器探测），内置 Cloudflare 官方 22 组 IPv4/IPv6 边缘网段白名单提取真实访客 IP，精准执行单 IP 四维配额与指数退避防爆破。', '/admin permanently returns 404 while a high-entropy secret path guards the console. Official Cloudflare IPv4/IPv6 CIDR verification extracts spoof-proof visitor IPs for 4D quotas and anti-brute-force lockouts.', '/admin は常に404を返しスキャナーを無効化。Cloudflare公式IPv4/IPv6帯域ホワイトリストにより偽装不可能な実IPを抽出し、IP別4次元クォータとブルートフォース防御を正確に適用。', '/admin 경로는 영구적으로 404를 반환하며 랜덤 비밀 경로로 콘솔을 보호합니다. Cloudflare 공식 CIDR 검증으로 위조 불가능한 실제 방문자 IP를 추출해 4차원 쿼터를 적용합니다.', '徹底停用 /admin（固定回傳 404 防掃描），內建 Cloudflare 官方 22 組 IPv4/IPv6 網段白名單提取真實訪客 IP，精準執行單 IP 四維配額與防爆破。', '/admin devuelve siempre 404 mientras una ruta secreta protege la consola. Verifica rangos oficiales de Cloudflare para cuotas 4D por IP real sin suplantación.', '/admin renvoie 404 en permanence au profit d’un chemin secret à haute entropie, avec validation officielle des CIDR Cloudflare pour les quotas 4D par IP.', '/admin liefert dauerhaft 404; ein geheimer Zufallspfad schützt die Konsole. Offizielle Cloudflare-CIDR-Prüfung sichert echte Besucher-IPs für 4D-Quoten.'],

    b5_title: ['到期物理零覆写擦除与阅后即焚租约', 'Zero-Overwrite Shredding & Burn-After-Read Leases', 'ゼロ上書き物理消去と読後焼却リース保護', '제로 덮어쓰기 물리 파기 및 읽은 후 즉시 삭제', '到期物理零覆寫擦除與閱後即焚租約', 'Borrado físico con sobrescritura cero y autodestrucción', 'Effacement physique par zéros & bail autodestructible', 'Physisches Null-Überschreiben & Burn-after-Read'],
    b5_desc: ['支持 Peek→Extract 二段式防聊天软件链接预抓取误焚毁机制；一旦达到下载上限或有效期，本地文件先执行零字节物理覆写再删除，云端 B2/S3 对象同步彻底销毁。', 'Two-step Peek→Extract protects 1-time burn notes from chat link-preview bots. Expired or burned local files undergo zero-byte overwrite before unlink, and remote S3/B2 objects are purged every 15s.', '二段階のPeek→Extract設計によりチャットアプリのURLプレビューによる誤焼却を防止。期限切れや焼却時はローカルファイルをゼロ上書き消去し、S3/B2オブジェクトも即座に削除。', '2단계 Peek→Extract 설계로 메신저 링크 미리보기 봇의 오작동을 방지하며, 만료 또는 파기 시 로컬 파일 제로 덮어쓰기 및 S3/B2 원격 객체 즉시 삭제를 수행합니다.', '支援 Peek→Extract 二段式防通訊軟體預抓連結誤焚毀；一旦達下載上限或到期，本機檔案先執行零位元組覆寫再刪除，雲端 B2/S3 物件同步徹底銷毀。', 'El flujo Peek→Extract evita que los bots de vista previa consuman notas de un solo uso. Al expirar, sobrescribe con ceros en disco y elimina objetos S3/B2.', 'Le flux Peek→Extract protège les notes uniques des robots d’aperçu. À expiration, écrasement par zéros sur disque et suppression immédiate sur S3/B2.', 'Zweistufiges Peek→Extract schützt Einmal-Notizen vor Link-Preview-Bots. Abgelaufene Dateien werden lokal mit Nullen überschrieben und in S3/B2 gelöscht.'],

    sec_dl_kicker: ['MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES', 'MULTI-PLATFORM RELEASES'],
    sec_dl_title: ['全平台客户端与单二进制服务端下载', 'Native Android Client & 6-Platform Server Binaries', 'ネイティブAndroidアプリ＆6環境対応サーバーバイナリ', '네이티브 Android 앱 및 6대 플랫폼 서버 바이너리', '全平台用戶端與單二進位伺服器端下載', 'Cliente Android nativo y binarios para 6 plataformas', 'Client Android natif & binaires serveur 6 plateformes', 'Native Android-App & Server-Binaries für 6 Plattformen'],
    sec_dl_desc: ['所有发布产物均由 GitHub Actions 自动编译、RSA-4096 v2/v3 签名并附带 SHA-256 校验清单。', 'Built reproducibly on GitHub Actions with RSA-4096 APK Signature Scheme v2/v3 and SHA-256 checksums.', 'すべてのビルド成果物はGitHub Actionsで自動生成され、RSA-4096 v2/v3署名とSHA-256チェックサムが付与されます。', '모든 릴리스 패키지는 GitHub Actions에서 자동 빌드되며 RSA-4096 v2/v3 서명과 SHA-256 체크섬이 함께 제공됩니다.', '所有發布產物均由 GitHub Actions 自動編譯、RSA-4096 v2/v3 簽章並附帶 SHA-256 校驗清單。', 'Compilado automáticamente en GitHub Actions con firma APK RSA-4096 v2/v3 y sumas SHA-256.', 'Compilé automatiquement via GitHub Actions avec signature APK RSA-4096 v2/v3 et sommes SHA-256.', 'Automatisch per GitHub Actions gebaut, mit RSA-4096-APK-Signatur (v2/v3) und SHA-256-Prüfsummen.'],

    apk_badge: ['Android 8.0+ · 纯原生 Compose', 'Android 8.0+ · Pure Jetpack Compose', 'Android 8.0+ · 純ネイティブ Compose', 'Android 8.0+ · 순수 Compose', 'Android 8.0+ · 純原生 Compose', 'Android 8.0+ · Compose nativo', 'Android 8.0+ · Compose natif', 'Android 8.0+ · Natives Compose'],
    apk_title: ['DropRelay Android 客户端', 'DropRelay for Android', 'DropRelay Android クライアント', 'DropRelay Android 클라이언트', 'DropRelay Android 用戶端', 'DropRelay para Android', 'DropRelay pour Android', 'DropRelay für Android'],
    apk_desc: ['开箱预置正式服 https://www.denlu.top，同时支持自由添加、测速切换任意自建 DropRelay 服务器节点。支持 arm64-v8a / armeabi-v7a / x86_64。', 'Pre-configured with https://www.denlu.top out of the box, plus multi-server latency probing and custom self-hosted node switching (arm64-v8a / armeabi-v7a / x86_64).', '公式サーバー https://www.denlu.top を標準設定済み。任意のセルフホストノードの追加・遅延測定・切替にも対応（arm64-v8a / armeabi-v7a / x86_64）。', '공식 서버 https://www.denlu.top 가 기본 설정되어 있으며 자체 호스팅 서버 추가 및 지연 시간 측정 전환을 지원합니다 (arm64-v8a / armeabi-v7a / x86_64).', '開箱預置正式服 https://www.denlu.top，同時支援自由新增、測速切換任意自建伺服器節點（arm64-v8a / armeabi-v7a / x86_64）。', 'Preconfigurado con https://www.denlu.top y soporte para añadir y medir latencia de tus propios nodos autoalojados.', 'Préconfiguré sur https://www.denlu.top avec ajout et test de latence de vos propres serveurs auto-hébergés.', 'Vorkonfiguriert für https://www.denlu.top inklusive Multi-Server-Latenzmessung für eigene Self-Hosted-Instanzen.'],
    apk_dl_btn: ['直接下载签名 APK', 'Download Signed APK', '署名済み APK をダウンロード', '서명된 APK 직접 다운로드', '直接下載簽章 APK', 'Descargar APK firmado', 'Télécharger l’APK signé', 'Signierte APK laden'],
    apk_qr_label: ['手机相机扫码直装 APK', 'Scan to install APK', 'スマホでQR読取・直接導入', '스마트폰 스캔 후 즉시 설치', '手機相機掃碼直裝 APK', 'Escanea para instalar APK', 'Scannez pour installer l’APK', 'Scannen zum APK-Download'],
    server_bin_title: ['服务端单二进制静态包 (Zero-CGO)', 'Single-Binary Server Packages (Zero-CGO)', 'サーバー単一静的バイナリ (Zero-CGO)', '서버 단일 정적 바이너리 (Zero-CGO)', '伺服器端單二進位靜態包 (Zero-CGO)', 'Binarios estáticos de servidor (Zero-CGO)', 'Binaires serveur statiques (Zero-CGO)', 'Statische Server-Binaries (Zero-CGO)'],
    server_bin_sub: ['解压即运行，内嵌完整 8 语种前端、管理后台与纯 Go SQLite 引擎：', 'Unpack and run—embeds full 8-language Web UI, Admin Console, and pure-Go SQLite:', '解凍して即実行可能。8言語Web UI・管理画面・純Go SQLiteを単一ファイルに内蔵：', '압축 해제 후 즉시 실행 — 8개 국어 웹 UI, 관리자 콘솔, 순수 Go SQLite 내장:', '解壓即執行，內嵌完整 8 語種前端、管理後台與純 Go SQLite 引擎：', 'Descomprimir y ejecutar: incluye interfaz web en 8 idiomas, panel admin y SQLite en Go puro:', 'Décompressez et lancez : interface 8 langues, console admin et SQLite Go pur intégrés :', 'Entpacken & starten — enthält 8-sprachige Web-UI, Admin-Konsole und reines Go-SQLite:'],
    all_releases_link: ['查看全部发行版与 SHA-256 校验文件 (checksums.txt) →', 'View all release notes & SHA-256 checksums.txt →', '全リリースノートと SHA-256 (checksums.txt) を見る →', '전체 릴리스 노트 및 SHA-256 checksums.txt 보기 →', '查看全部發行版與 SHA-256 校驗檔 (checksums.txt) →', 'Ver todas las versiones y sumas SHA-256 (checksums.txt) →', 'Voir toutes les versions et sommes SHA-256 (checksums.txt) →', 'Alle Releases & SHA-256-Prüfsummen (checksums.txt) ansehen →'],

    sec_dep_kicker: ['30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING', '30-SECOND SELF-HOSTING'],
    sec_dep_title: ['30 秒私有化部署与 AI 客户端接入', 'Deploy Your Own Relay in 30 Seconds', '30秒でセルフホスト＆AIエージェント連携', '30초 만에 끝내는 셀프호스팅 및 AI 에이전트 연동', '30 秒私有化部署與 AI 用戶端接入', 'Despliega tu propio nodo en 30 segundos', 'Déployez votre propre instance en 30 secondes', 'In 30 Sekunden selbst hosten & mit KI verbinden'],
    sec_dep_desc: ['官方多架构镜像同步发布于 GHCR（linux/amd64 与 linux/arm64），首次启动自动生成随机高熵隐身后台路径与 16 位强密码。', 'Multi-arch OCI images (linux/amd64 & linux/arm64) ship on GHCR. First boot auto-generates a stealth admin path and 16-character strong password.', 'マルチアーキテクチャ対応イメージ（amd64/arm64）をGHCRで配信。初回起動時にランダムなステルス管理パスと16文字の強力パスワードを自動生成します。', 'GHCR을 통해 멀티 아키텍처(amd64/arm64) 이미지를 제공하며 첫 실행 시 랜덤 스텔스 관리자 경로와 16자리 강력한 초기 비밀번호를 자동 생성합니다.', '官方多架構映像檔同步發布於 GHCR（linux/amd64 與 linux/arm64），首次啟動自動產生隨機隱身後台路徑與 16 位強密碼。', 'Imágenes multiarquitectura (amd64 y arm64) en GHCR. El primer arranque genera automáticamente una ruta admin secreta y contraseña fuerte.', 'Images multi-architectures (amd64 & arm64) sur GHCR. Le premier démarrage génère automatiquement un chemin admin furtif et un mot de passe fort.', 'Multi-Arch-Container (amd64 & arm64) auf GHCR. Beim Erststart werden automatisch ein geheimer Admin-Pfad und ein 16-stelliges Passwort erzeugt.'],
    copy_btn: ['复制代码', 'Copy', 'コピー', '복사', '複製程式碼', 'Copiar', 'Copier', 'Kopieren'],
    copied_btn: ['✓ 已复制', '✓ Copied', '✓ コピー完了', '✓ 복사됨', '✓ 已複製', '✓ Copiado', '✓ Copié', '✓ Kopiert'],
    copy_fail_btn: ['请手动复制', 'Press Ctrl+C', '手動でコピー', '수동 복사 필요', '請手動複製', 'Copia manual', 'Copie manuelle', 'Manuell kopieren'],

    sec_cmp_kicker: ['WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY', 'WHY DROPRELAY'],
    sec_cmp_title: ['为什么选择 DropRelay？', 'How DropRelay Compares', '従来ツールとの比較', '왜 DropRelay인가요?', '為什麼選擇 DropRelay？', '¿Por qué elegir DropRelay?', 'Pourquoi choisir DropRelay ?', 'Warum DropRelay?'],
    cmp_col_dim: ['能力维度', 'Capability', '比較項目', '비교 항목', '能力維度', 'Capacidad', 'Capacité', 'Fähigkeit'],
    cmp_col_dr: ['DropRelay (本项目)', 'DropRelay', 'DropRelay', 'DropRelay', 'DropRelay (本專案)', 'DropRelay', 'DropRelay', 'DropRelay'],
    cmp_col_cloud: ['传统登录网盘', 'Traditional Cloud Drives', '一般的なクラウドドライブ', '기존 클라우드 웹하드', '傳統登入網盤', 'Nubes tradicionales', 'Clouds traditionnels', 'Klassische Cloud-Drives'],
    cmp_col_p2p: ['纯网页 P2P 工具', 'Pure WebRTC-Only Tools', 'WebRTC専用P2Pツール', '순수 웹 P2P 전용 도구', '純網頁 P2P 工具', 'Herramientas solo P2P', 'Outils P2P WebRTC seuls', 'Reine WebRTC-P2P-Tools'],

    cmp_r1_k: ['异步离线暂存 + 实时局域网直传', 'Async Relay + Live LAN P2P', '非同期一時保管 + リアルタイムP2P', '비동기 임시 보관 + 실시간 LAN P2P', '非同步離線暫存 + 即時區域網直傳', 'Relé asíncrono + P2P LAN en vivo', 'Relais asynchrone + P2P LAN direct', 'Asynchroner Relay + Live-LAN-P2P'],
    cmp_r1_dr: ['双模式合一（对方不在线也能凭 6 位码提取）', 'Both built-in (6-digit PIN + live WebRTC)', '両方対応（オフライン受取もP2P直伝も可）', '양쪽 모두 내장 (오프라인 PIN + 실시간 P2P)', '雙模式合一（對方不在線也能憑提取碼取件）', 'Ambos integrados (PIN + WebRTC directo)', 'Les deux intégrés (PIN + WebRTC direct)', 'Beides integriert (PIN-Abruf + Live-WebRTC)'],
    cmp_r1_c: ['仅中心化存储（强制注册登录）', 'Cloud only (account required)', 'クラウド保管のみ（要ログイン）', '클라우드 전용 (회원가입 필수)', '僅中心化儲存（強制註冊登入）', 'Solo nube (requiere cuenta)', 'Cloud seul (compte requis)', 'Nur Cloud (Konto erforderlich)'],
    cmp_r1_p: ['必须双方同时在线保持页面打开', 'Both peers must stay online simultaneously', '双方が同時にページを開く必要あり', '양쪽 기기가 동시에 접속해 있어야 함', '必須雙方同時在線保持頁面開啟', 'Ambos deben estar conectados a la vez', 'Les deux appareils doivent rester ouverts', 'Beide Geräte müssen gleichzeitig online sein'],

    cmp_r2_k: ['端到端零知识加密与离线二维码', 'Zero-Knowledge E2EE & Local QR', '端末内ゼロ知識暗号＆ローカルQR', '영지식 E2EE 및 로컬 오프라인 QR', '端到端零知識加密與離線 QR Code', 'E2EE cero-conocimiento y QR local', 'E2EE zéro-connaissance & QR local', 'Zero-Knowledge-E2EE & lokaler QR'],
    cmp_r2_dr: ['AES-256-GCM 客户端加密，#key 与二维码永不触网', 'Client AES-256-GCM; #key & QR never hit server', '端末内AES-256-GCM、#keyもQRも通信ゼロ', '클라이언트 AES-256-GCM, 키·QR 서버 미전송', 'AES-256-GCM 用戶端加密，#key 與 QR 永不觸網', 'AES-256-GCM local; #key y QR nunca van al servidor', 'AES-256-GCM client ; #key et QR jamais envoyés', 'Client-AES-256-GCM; #key & QR bleiben lokal'],
    cmp_r2_c: ['服务端持有明文并扫描内容', 'Server holds plaintext keys', 'サーバー側で平文アクセス可能', '서버가 평문 키 보유', '伺服器端持有明文', 'El servidor posee las claves', 'Le serveur détient le clair', 'Server besitzt Klartext-Schlüssel'],
    cmp_r2_p: ['仅传输层 DTLS，无离线加密托管', 'Transport DTLS only; no encrypted relay', '通信経路DTLSのみ（非同期暗号保管なし）', '전송 계층 DTLS만 지원 (오프라인 암호 보관 불가)', '僅傳輸層 DTLS，無離線加密託管', 'Solo DTLS en tránsito, sin buzón cifrado', 'DTLS transport seul, sans dépôt chiffré', 'Nur Transport-DTLS, kein verschlüsselter Relay'],

    cmp_r3_k: ['多云存储后端与私有部署成本', 'Multi-Cloud Backends & Footprint', 'マルチクラウド対応＆運用負荷', '멀티 클라우드 백엔드 및 배포 비용', '多雲儲存後端與私有部署成本', 'Multicloud y consumo de recursos', 'Multi-cloud & empreinte serveur', 'Multi-Cloud & Ressourcenbedarf'],
    cmp_r3_dr: ['单二进制 ~20MB 内存，支持 Local/S3/B2/R2/OSS/COS/SFTP', 'Single binary (~20 MB RAM), 6 storage drivers', '単一バイナリ（約20MB RAM）、6種ストレージ対応', '단일 바이너리(~20MB RAM), 6종 스토리지 핫스왑', '單二進位 ~20MB 記憶體，支援 6 合 1 儲存熱切換', '1 binario (~20 MB RAM), 6 motores cloud', '1 binaire (~20 Mo RAM), 6 moteurs cloud', '1 Binary (~20 MB RAM), 6 Speicher-Backends'],
    cmp_r3_c: ['重型微服务依赖（Redis/PostgreSQL/Java 等）', 'Heavy stack (Redis/Postgres/microservices)', '大規模構成（複数DB・ミドルウェア必須）', '무거운 의존성 (Redis/DB/마이크로서비스)', '重型微服務依賴', 'Pila pesada con múltiples servicios', 'Stack lourde multi-conteneurs', 'Schwerer Stack mit vielen Diensten'],
    cmp_r3_p: ['通常无持久化存储或需额外部署信令组件', 'No persistent storage engine', 'ストレージ機能なし', '영구 스토리지 엔진 없음', '無持久化多雲儲存引擎', 'Sin motor de almacenamiento', 'Aucun moteur de stockage', 'Keine Speicher-Backends'],

    cmp_r4_k: ['原生移动 App 与 AI MCP 生态', 'Native Mobile App & AI MCP', 'ネイティブアプリ＆AI MCP連携', '네이티브 모바일 앱 및 AI MCP', '原生行動 App 與 AI MCP 生態', 'App móvil nativa y protocolo MCP IA', 'App mobile native & protocole MCP IA', 'Native Mobile-App & KI-MCP'],
    cmp_r4_dr: ['纯原生 Jetpack Compose APK + 内置三模式 /mcp 服务', 'Native Compose Android APK + built-in /mcp', '純ネイティブAndroid APK + /mcp 標準内蔵', '순수 Compose Android APK + /mcp 기본 내장', '純原生 Jetpack Compose APK + 內建三模式 /mcp', 'APK Compose nativo + servidor /mcp integrado', 'APK Compose natif + serveur /mcp intégré', 'Native Compose-APK + integrierter /mcp-Server'],
    cmp_r4_c: ['体积臃肿客户端，无自建 MCP 接口', 'Bloated clients; no self-hosted MCP', '肥大化したアプリ、MCP非対応', '무거운 클라이언트, 자체 MCP 미지원', '體積臃腫，無自建 MCP 介面', 'Clientes pesados, sin MCP propio', 'Clients lourds, sans MCP auto-hébergé', 'Aufgeblähte Clients, kein eigener MCP'],
    cmp_r4_p: ['仅网页端，不支持系统级分享菜单与 AI 调用', 'Browser only; no OS share target or MCP', 'ブラウザのみ（OS共有メニュー・MCP非対応）', '브라우저 전용 (OS 공유 시트·MCP 미지원)', '僅網頁端，不支援系統分享選單與 AI 呼叫', 'Solo navegador, sin MCP ni menú compartir', 'Navigateur seul, sans MCP ni menu partage', 'Nur Browser, kein Share-Sheet oder MCP'],

    bottom_title: ['即刻在线体验，或在你的服务器上 30 秒完成自建', 'Try the Live Station Now or Self-Host in 30 Seconds', '今すぐオンライン版を試すか、30秒で自分のサーバーへ導入', '지금 바로 온라인에서 체험하거나 30초 만에 자체 서버에 구축하세요', '即刻線上體驗，或在你的伺服器上 30 秒完成自建', 'Pruébalo ahora online o autoalójalo en 30 segundos', 'Essayez-le en ligne maintenant ou auto-hébergez-le en 30 secondes', 'Jetzt live ausprobieren oder in 30 Sekunden selbst hosten'],
    bottom_desc: ['完全开源免费（MIT 协议），无追踪脚本、无广告、无账号绑定。', '100% Free & Open Source under the MIT License. Zero telemetry, zero ads, zero vendor lock-in.', 'MITライセンスの完全オープンソース。トラッキングなし・広告なし・アカウント縛りなし。', 'MIT 라이선스 100% 무료 오픈소스 — 추적 스크립트 없음, 광고 없음, 계정 종속 없음.', '完全開源免費（MIT 授權），無追蹤腳本、無廣告、無帳號綁定。', '100% libre bajo licencia MIT. Sin telemetría, sin anuncios y sin bloqueo de proveedor.', '100 % libre et open source (licence MIT). Zéro télémétrie, zéro publicité, zéro enfermement.', '100 % kostenlos & Open Source (MIT-Lizenz). Keine Telemetrie, keine Werbung, kein Lock-in.'],
    footer_docs: ['在线使用文档', 'User Guide', '使い方ガイド', '사용 가이드', '線上使用文件', 'Guía de uso', 'Documentation', 'Dokumentation'],
    footer_releases: ['历史版本与下载', 'Releases', 'リリース一覧', '릴리스 목록', '歷史版本與下載', 'Versiones', 'Versions', 'Releases'],
    footer_issues: ['问题反馈', 'Issues', 'Issue 報告', '이슈 제보', '問題回報', 'Issues', 'Issues', 'Issues'],
    footer_copy: ['MIT License · DropRelay 开源跨端加密中转与飞传中心', 'MIT License · DropRelay Open-Source Encrypted Relay & P2P Hub', 'MIT License · DropRelay オープンソース暗号化中継＆P2Pハブ', 'MIT License · DropRelay 오픈소스 암호화 릴레이 & P2P 허브', 'MIT License · DropRelay 開源跨端加密中轉與飛傳中心', 'Licencia MIT · DropRelay Encrypted Relay & P2P Hub', 'Licence MIT · DropRelay Encrypted Relay & P2P Hub', 'MIT-Lizenz · DropRelay Open-Source Encrypted Relay & P2P Hub']
  };

  function getCodeSnippets(ver) {
    var cleanVer = ver || DEFAULT_VERSION;
    return {
      compose: [
        '# docker-compose.yml — SQLite WAL persistence + auto stealth admin console',
        'services:',
        '  drop-relay:',
        '    image: ghcr.io/sakurajimmai/drop-relay:' + cleanVer,
        '    container_name: drop-relay',
        '    restart: unless-stopped',
        '    ports:',
        '      - "8090:8090"',
        '    environment:',
        '      TZ: Asia/Shanghai',
        '      PUBLIC_BASE_URL: https://drop.yourdomain.com',
        '      PIN_MODE: 6d',
        '    volumes:',
        '      - ./data:/data'
      ].join('\n'),
      docker: [
        '# One-line container launch (prints auto-generated stealth ADMIN_PATH & password in logs)',
        'docker run -d --name drop-relay \\',
        '  --restart unless-stopped \\',
        '  -p 8090:8090 \\',
        '  -v "$(pwd)/data:/data" \\',
        '  ghcr.io/sakurajimmai/drop-relay:' + cleanVer,
        '',
        'docker logs drop-relay'
      ].join('\n'),
      binary: [
        '# Download zero-CGO static binary on Linux x86_64 & launch directly',
        'VERSION="' + cleanVer + '"',
        'curl -fLO "https://github.com/' + REPO_SLUG + '/releases/download/${VERSION}/drop-relay_${VERSION}_linux_amd64.tar.gz"',
        'tar -xzf "drop-relay_${VERSION}_linux_amd64.tar.gz"',
        './drop-relay -addr :8090 -data ./data -pin-mode 6d'
      ].join('\n'),
      mcp: [
        '// Cursor / Windsurf / Claude Desktop Streamable HTTP MCP Config',
        '{',
        '  "mcpServers": {',
        '    "drop-relay": {',
        '      "url": "https://www.denlu.top/mcp",',
        '      "headers": {',
        '        "Authorization": "Bearer <YOUR_MCP_TOKEN>"',
        '      }',
        '    }',
        '  }',
        '}'
      ].join('\n')
    };
  }

  var state = {
    lang: 'zh-CN',
    theme: 'light',
    version: DEFAULT_VERSION,
    activeCodeTab: 'compose',
    langMenuOpen: false,
    mobileMenuOpen: false
  };

  var copyResetTimer = null;

  function setClassFlag(el, cls, enabled) {
    if (!el) return;
    if (enabled) {
      el.classList.add(cls);
    } else {
      el.classList.remove(cls);
    }
  }

  function isViewportMax(maxWidth) {
    if (typeof window.matchMedia === 'function') {
      return window.matchMedia('(max-width: ' + maxWidth + 'px)').matches;
    }
    return (window.innerWidth || document.documentElement.clientWidth || 1280) <= maxWidth;
  }

  function isMobileNavViewport() {
    return isViewportMax(MOBILE_BREAKPOINT);
  }

  function normalizeLang(raw) {
    if (!raw) return '';
    var s = String(raw).trim().replace(/_/g, '-');
    var low = s.toLowerCase();
    if (low === 'zh-tw' || low === 'zh-hk' || low === 'zh-mo' || low.indexOf('hant') >= 0) return 'zh-TW';
    if (low.indexOf('zh') === 0) return 'zh-CN';
    if (low.indexOf('en') === 0) return 'en';
    if (low.indexOf('ja') === 0 || low === 'jp') return 'ja';
    if (low.indexOf('ko') === 0 || low === 'kr') return 'ko';
    if (low.indexOf('es') === 0) return 'es';
    if (low.indexOf('fr') === 0) return 'fr';
    if (low.indexOf('de') === 0) return 'de';
    return '';
  }

  function detectInitialLang() {
    try {
      var params = new URLSearchParams(window.location.search);
      var rawQuery = params.get('lang');
      if (rawQuery && String(rawQuery).trim().toLowerCase() === 'auto') {
        try { localStorage.removeItem(LANG_KEY); } catch (_) {}
      } else {
        var qLang = normalizeLang(rawQuery);
        if (qLang) return qLang;
      }
    } catch (_) {}
    try {
      var saved = normalizeLang(localStorage.getItem(LANG_KEY));
      if (saved) return saved;
    } catch (_) {}
    var navList = (navigator.languages && navigator.languages.length) ? navigator.languages : [navigator.language || ''];
    for (var i = 0; i < navList.length; i++) {
      var matched = normalizeLang(navList[i]);
      if (matched) return matched;
    }
    return 'zh-CN';
  }

  function t(key) {
    var tuple = DICT[key];
    if (!tuple) return key;
    var idx = SUPPORTED_LANGS.indexOf(state.lang);
    if (idx < 0 || idx >= tuple.length) idx = 0;
    return tuple[idx] || tuple[0];
  }

  function updateLangSwitcherUI() {
    var meta = LANG_LABELS[state.lang] || LANG_LABELS['zh-CN'];
    var fullEl = document.getElementById('langLabelFull');
    var shortEl = document.getElementById('langLabelShort');
    if (fullEl) fullEl.textContent = meta.full;
    if (shortEl) shortEl.textContent = meta.short;

    var opts = document.querySelectorAll('#langMenu [role="option"]');
    for (var i = 0; i < opts.length; i++) {
      var optLang = opts[i].getAttribute('data-lang');
      var selected = optLang === state.lang;
      opts[i].setAttribute('aria-selected', selected ? 'true' : 'false');
    }
  }

  function updateMobileMenuAria() {
    var menuBtn = document.getElementById('mobileMenuBtn');
    if (!menuBtn) return;
    menuBtn.setAttribute('aria-expanded', state.mobileMenuOpen ? 'true' : 'false');
    menuBtn.setAttribute('aria-label', state.mobileMenuOpen ? t('aria_menu_close') : t('aria_menu_open'));
  }

  function applyI18n(lang, persistManual) {
    var norm = normalizeLang(lang) || 'zh-CN';
    state.lang = norm;
    if (persistManual) {
      try { localStorage.setItem(LANG_KEY, norm); } catch (_) {}
    }
    document.documentElement.setAttribute('lang', norm);
    document.title = t('meta_title');
    var descMeta = document.querySelector('meta[name="description"]');
    if (descMeta) descMeta.setAttribute('content', t('meta_desc'));

    updateLangSwitcherUI();

    var nodes = document.querySelectorAll('[data-i18n]');
    for (var i = 0; i < nodes.length; i++) {
      var k = nodes[i].getAttribute('data-i18n');
      if (DICT[k]) nodes[i].textContent = t(k);
    }

    var ariaNodes = document.querySelectorAll('[data-i18n-aria]');
    for (var j = 0; j < ariaNodes.length; j++) {
      var ak = ariaNodes[j].getAttribute('data-i18n-aria');
      if (DICT[ak]) ariaNodes[j].setAttribute('aria-label', t(ak));
    }

    // Sync responsive comparison card labels with active language column headers
    var colCells = document.querySelectorAll('[data-col-i18n]');
    for (var c = 0; c < colCells.length; c++) {
      var ck = colCells[c].getAttribute('data-col-i18n');
      if (DICT[ck]) colCells[c].setAttribute('data-label', t(ck));
    }

    var qrSvg = document.querySelector('#apkQrMount svg');
    if (qrSvg) {
      qrSvg.setAttribute('aria-label', t('aria_apk_qr'));
    }

    renderThemeIcon();
    updateMobileMenuAria();

    var copyBtnLabel = document.getElementById('copyCodeLabel');
    if (copyBtnLabel && !copyBtnLabel.hasAttribute('data-copied-lock')) {
      copyBtnLabel.textContent = t('copy_btn');
    }
  }

  function syncThemeColorMeta() {
    var meta = document.getElementById('themeColorMeta') || document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute('content', state.theme === 'dark' ? THEME_COLOR_DARK : THEME_COLOR_LIGHT);
    }
  }

  function renderThemeIcon() {
    var btn = document.getElementById('themeToggleBtn');
    if (!btn) return;
    if (state.theme === 'dark') {
      btn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2m-7.07-17.07 1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>';
      btn.setAttribute('aria-label', t('aria_theme_to_light'));
    } else {
      btn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>';
      btn.setAttribute('aria-label', t('aria_theme_to_dark'));
    }
  }

  function applyTheme(theme, persist) {
    state.theme = theme === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', state.theme);
    syncThemeColorMeta();
    if (persist) {
      try { localStorage.setItem(THEME_KEY, state.theme); } catch (_) {}
    }
    renderThemeIcon();
  }

  function renderApkQr(apkUrl) {
    var mount = document.getElementById('apkQrMount');
    if (!mount || typeof window.qrcode !== 'function') return;
    try {
      var qr = window.qrcode(0, 'M');
      qr.addData(apkUrl);
      qr.make();
      mount.innerHTML = qr.createSvgTag(3, 2);
      var svg = mount.querySelector('svg');
      if (svg) {
        svg.setAttribute('role', 'img');
        svg.setAttribute('aria-label', t('aria_apk_qr'));
        svg.removeAttribute('width');
        svg.removeAttribute('height');
      }
    } catch (_) {}
  }

  function updateVersionLinks(ver) {
    var v = (ver && /^v\d+\.\d+\.\d+/.test(ver)) ? ver : DEFAULT_VERSION;
    state.version = v;
    var baseDl = 'https://github.com/' + REPO_SLUG + '/releases/download/' + v;
    var apkUrl = baseDl + '/drop-relay_' + v + '_android.apk';

    var verBadges = document.querySelectorAll('[data-version-text]');
    for (var i = 0; i < verBadges.length; i++) {
      verBadges[i].textContent = v;
    }

    var apkLinks = document.querySelectorAll('[data-apk-link]');
    for (var j = 0; j < apkLinks.length; j++) {
      apkLinks[j].setAttribute('href', apkUrl);
    }

    var binMap = {
      'linux_amd64': baseDl + '/drop-relay_' + v + '_linux_amd64.tar.gz',
      'linux_arm64': baseDl + '/drop-relay_' + v + '_linux_arm64.tar.gz',
      'darwin_arm64': baseDl + '/drop-relay_' + v + '_darwin_arm64.tar.gz',
      'darwin_amd64': baseDl + '/drop-relay_' + v + '_darwin_amd64.tar.gz',
      'windows_amd64': baseDl + '/drop-relay_' + v + '_windows_amd64.zip',
      'windows_arm64': baseDl + '/drop-relay_' + v + '_windows_arm64.zip'
    };
    Object.keys(binMap).forEach(function (plat) {
      var el = document.querySelector('[data-bin="' + plat + '"]');
      if (el) el.setAttribute('href', binMap[plat]);
    });

    var jsonLdEl = document.getElementById('appJsonLd');
    if (jsonLdEl && jsonLdEl.textContent) {
      try {
        var ld = JSON.parse(jsonLdEl.textContent);
        ld.softwareVersion = v.replace(/^v/, '');
        ld.downloadUrl = 'https://github.com/' + REPO_SLUG + '/releases/tag/' + v;
        jsonLdEl.textContent = JSON.stringify(ld, null, 2);
      } catch (_) {}
    }

    renderApkQr(apkUrl);
    renderCodeSnippet();
  }

  function renderCodeSnippet() {
    var pre = document.getElementById('codePre');
    if (!pre) return;
    var snippets = getCodeSnippets(state.version);
    pre.textContent = snippets[state.activeCodeTab] || snippets.compose;
  }

  function positionLangMenu() {
    var menu = document.getElementById('langMenu');
    var trigger = document.getElementById('langTrigger');
    if (!menu || menu.hidden) return;
    menu.style.left = '';
    menu.style.right = '0';
    menu.style.transform = '';
    menu.style.maxHeight = '';

    var vh = window.innerHeight || document.documentElement.clientHeight || 320;
    if (trigger) {
      var triggerRect = trigger.getBoundingClientRect();
      menu.style.maxHeight = Math.max(160, Math.floor(vh - triggerRect.bottom - 12)) + 'px';
    }

    var rect = menu.getBoundingClientRect();
    var vw = document.documentElement.clientWidth || window.innerWidth || 320;
    var pad = 8;
    var dx = 0;

    if (rect.left < pad) {
      dx = pad - rect.left;
    }
    if (rect.right + dx > vw - pad) {
      dx = (vw - pad) - rect.right;
    }
    if (rect.left + dx < pad) {
      dx = pad - rect.left;
    }

    if (dx !== 0) {
      menu.style.transform = 'translateX(' + Math.round(dx) + 'px)';
    }
  }

  function setLangMenuOpen(open, focusMode) {
    var trigger = document.getElementById('langTrigger');
    var menu = document.getElementById('langMenu');
    if (!trigger || !menu) return;

    state.langMenuOpen = Boolean(open);
    trigger.setAttribute('aria-expanded', state.langMenuOpen ? 'true' : 'false');
    menu.hidden = !state.langMenuOpen;

    if (state.langMenuOpen) {
      positionLangMenu();
      var options = Array.prototype.slice.call(menu.querySelectorAll('[role="option"]'));
      if (options.length) {
        var target = null;
        if (focusMode === 'first') {
          target = options[0];
        } else if (focusMode === 'last') {
          target = options[options.length - 1];
        } else {
          target = menu.querySelector('[role="option"][aria-selected="true"]') || options[0];
        }
        if (target && focusMode !== 'none') {
          target.focus();
        }
      }
    } else {
      menu.style.transform = '';
      menu.style.maxHeight = '';
      if (focusMode === 'restore') {
        trigger.focus();
      }
    }
  }

  function syncMobileNavVisibility() {
    var mainNav = document.getElementById('mainNav');
    if (!mainNav) return;
    if (isMobileNavViewport()) {
      mainNav.hidden = !state.mobileMenuOpen;
      setClassFlag(mainNav, 'open', state.mobileMenuOpen);
      if (!state.mobileMenuOpen) {
        mainNav.style.maxHeight = '';
      }
    } else {
      state.mobileMenuOpen = false;
      mainNav.hidden = false;
      mainNav.classList.remove('open');
      mainNav.style.maxHeight = '';
    }
    updateMobileMenuAria();
  }

  function setMobileMenuOpen(open, restoreFocus) {
    var mainNav = document.getElementById('mainNav');
    var menuBtn = document.getElementById('mobileMenuBtn');
    var siteHeader = document.querySelector('.site-header');
    if (!mainNav || !menuBtn) return;

    if (!isMobileNavViewport()) {
      state.mobileMenuOpen = false;
      mainNav.hidden = false;
      mainNav.classList.remove('open');
      mainNav.style.maxHeight = '';
      updateMobileMenuAria();
      return;
    }

    state.mobileMenuOpen = Boolean(open);
    mainNav.hidden = !state.mobileMenuOpen;
    setClassFlag(mainNav, 'open', state.mobileMenuOpen);
    updateMobileMenuAria();

    if (state.mobileMenuOpen) {
      if (siteHeader) {
        var vh = window.innerHeight || document.documentElement.clientHeight || 320;
        var headerRect = siteHeader.getBoundingClientRect();
        mainNav.style.maxHeight = Math.max(160, Math.floor(vh - headerRect.bottom - 8)) + 'px';
      }
      var firstLink = mainNav.querySelector('a, button');
      if (firstLink) {
        firstLink.focus();
      }
    } else {
      mainNav.style.maxHeight = '';
      if (restoreFocus) {
        menuBtn.focus();
      }
    }
  }

  function bindLangSwitcher() {
    var switcher = document.getElementById('langSwitcher');
    var trigger = document.getElementById('langTrigger');
    var menu = document.getElementById('langMenu');
    if (!switcher || !trigger || !menu) return;

    var options = Array.prototype.slice.call(menu.querySelectorAll('[role="option"]'));

    trigger.addEventListener('click', function () {
      setLangMenuOpen(!state.langMenuOpen, state.langMenuOpen ? 'none' : 'selected');
    });

    trigger.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setLangMenuOpen(true, 'first');
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setLangMenuOpen(true, 'last');
      } else if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        setLangMenuOpen(!state.langMenuOpen, state.langMenuOpen ? 'none' : 'selected');
      }
    });

    options.forEach(function (opt, idx) {
      opt.addEventListener('click', function () {
        var lang = opt.getAttribute('data-lang');
        applyI18n(lang, true);
        setLangMenuOpen(false, 'restore');
      });

      opt.addEventListener('keydown', function (e) {
        if (e.key === 'ArrowDown') {
          e.preventDefault();
          options[(idx + 1) % options.length].focus();
        } else if (e.key === 'ArrowUp') {
          e.preventDefault();
          options[(idx - 1 + options.length) % options.length].focus();
        } else if (e.key === 'Home') {
          e.preventDefault();
          options[0].focus();
        } else if (e.key === 'End') {
          e.preventDefault();
          options[options.length - 1].focus();
        } else if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          var lang = opt.getAttribute('data-lang');
          applyI18n(lang, true);
          setLangMenuOpen(false, 'restore');
        } else if (e.key === 'Tab') {
          setLangMenuOpen(false, 'none');
        }
      });
    });

    // Capture-phase Escape: top-most popover consumes Escape first
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && state.langMenuOpen) {
        e.preventDefault();
        e.stopImmediatePropagation();
        setLangMenuOpen(false, 'restore');
      }
    }, true);

    document.addEventListener('click', function (e) {
      if (state.langMenuOpen && !switcher.contains(e.target)) {
        setLangMenuOpen(false, 'none');
      }
    });
  }

  function bindTabs() {
    var stageTabs = Array.prototype.slice.call(document.querySelectorAll('.stage-tab'));
    var stagePanels = Array.prototype.slice.call(document.querySelectorAll('.stage-panel'));
    var addrEl = document.getElementById('chromeAddrText');
    var addrMap = {
      relay: LIVE_DEMO_URL + '/pan',
      p2p: LIVE_DEMO_URL + '/p2p',
      android: 'com.droprelay.app · ' + LIVE_DEMO_URL,
      mcp: LIVE_DEMO_URL + '/mcp'
    };

    function selectStage(targetId) {
      stageTabs.forEach(function (tab) {
        var active = tab.getAttribute('data-stage-target') === targetId;
        tab.setAttribute('aria-selected', active ? 'true' : 'false');
        tab.setAttribute('tabindex', active ? '0' : '-1');
      });
      stagePanels.forEach(function (panel) {
        var active = panel.id === 'stage-' + targetId;
        setClassFlag(panel, 'active', active);
        panel.hidden = !active;
      });
      if (addrEl && addrMap[targetId]) {
        addrEl.textContent = addrMap[targetId];
      }
    }

    stageTabs.forEach(function (tab, idx) {
      tab.addEventListener('click', function () {
        selectStage(tab.getAttribute('data-stage-target'));
      });
      tab.addEventListener('keydown', function (e) {
        var nextIdx = -1;
        var isGrid = isViewportMax(680);
        if (e.key === 'ArrowRight') {
          nextIdx = (idx + 1) % stageTabs.length;
        } else if (e.key === 'ArrowLeft') {
          nextIdx = (idx - 1 + stageTabs.length) % stageTabs.length;
        } else if (e.key === 'ArrowDown' && isGrid) {
          nextIdx = (idx + 2) % stageTabs.length;
        } else if (e.key === 'ArrowUp' && isGrid) {
          nextIdx = (idx - 2 + stageTabs.length) % stageTabs.length;
        } else if (e.key === 'Home') {
          nextIdx = 0;
        } else if (e.key === 'End') {
          nextIdx = stageTabs.length - 1;
        }
        if (nextIdx >= 0) {
          e.preventDefault();
          stageTabs[nextIdx].focus();
          selectStage(stageTabs[nextIdx].getAttribute('data-stage-target'));
        }
      });
    });

    var codeTabs = Array.prototype.slice.call(document.querySelectorAll('.code-tab'));
    var codePanel = document.getElementById('codePanel');

    function selectCodeTab(targetTab) {
      if (!targetTab) return;
      var key = targetTab.getAttribute('data-code-tab');
      state.activeCodeTab = key;
      codeTabs.forEach(function (tEl) {
        var active = tEl === targetTab;
        tEl.setAttribute('aria-selected', active ? 'true' : 'false');
        tEl.setAttribute('tabindex', active ? '0' : '-1');
      });
      if (codePanel && targetTab.id) {
        codePanel.setAttribute('aria-labelledby', targetTab.id);
      }
      renderCodeSnippet();
    }

    codeTabs.forEach(function (tab, idx) {
      tab.addEventListener('click', function () {
        selectCodeTab(tab);
      });
      tab.addEventListener('keydown', function (e) {
        var nextIdx = -1;
        var isGrid = isViewportMax(560);
        if (e.key === 'ArrowRight') {
          nextIdx = (idx + 1) % codeTabs.length;
        } else if (e.key === 'ArrowLeft') {
          nextIdx = (idx - 1 + codeTabs.length) % codeTabs.length;
        } else if (e.key === 'ArrowDown' && isGrid) {
          nextIdx = (idx + 2) % codeTabs.length;
        } else if (e.key === 'ArrowUp' && isGrid) {
          nextIdx = (idx - 2 + codeTabs.length) % codeTabs.length;
        } else if (e.key === 'Home') {
          nextIdx = 0;
        } else if (e.key === 'End') {
          nextIdx = codeTabs.length - 1;
        }
        if (nextIdx >= 0) {
          e.preventDefault();
          codeTabs[nextIdx].focus();
          selectCodeTab(codeTabs[nextIdx]);
        }
      });
    });
  }

  function fallbackCopyText(text) {
    var prevFocus = document.activeElement;
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-9999px';
    ta.style.left = '-9999px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    var ok = false;
    try {
      ta.focus();
      ta.select();
      if (typeof ta.setSelectionRange === 'function') {
        ta.setSelectionRange(0, text.length);
      }
      ok = document.execCommand('copy');
    } catch (_) {
      ok = false;
    } finally {
      if (ta.parentNode) {
        ta.parentNode.removeChild(ta);
      }
    }
    if (prevFocus && typeof prevFocus.focus === 'function') {
      try { prevFocus.focus(); } catch (_) {}
    }
    return ok;
  }

  function copyTextRobust(text, onSuccess, onFailure) {
    var tryFallback = function () {
      if (fallbackCopyText(text)) {
        onSuccess();
      } else if (typeof onFailure === 'function') {
        onFailure();
      }
    };
    try {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
        var res = navigator.clipboard.writeText(text);
        if (res && typeof res.then === 'function') {
          res.then(
            function () { onSuccess(); },
            function () { tryFallback(); }
          );
          return;
        }
      }
    } catch (_) {
      // Fall through to execCommand fallback
    }
    tryFallback();
  }

  function bindActions() {
    var themeBtn = document.getElementById('themeToggleBtn');
    if (themeBtn) {
      themeBtn.addEventListener('click', function () {
        applyTheme(state.theme === 'dark' ? 'light' : 'dark', true);
      });
    }

    var menuBtn = document.getElementById('mobileMenuBtn');
    var mainNav = document.getElementById('mainNav');
    var siteHeader = document.querySelector('.site-header');
    if (menuBtn && mainNav) {
      menuBtn.addEventListener('click', function () {
        setMobileMenuOpen(!state.mobileMenuOpen, false);
      });

      var navLinks = mainNav.querySelectorAll('a');
      for (var i = 0; i < navLinks.length; i++) {
        navLinks[i].addEventListener('click', function () {
          setMobileMenuOpen(false, false);
        });
      }

      // Bubble-phase Escape closes mobile nav drawer only if language menu did not consume it
      window.addEventListener('keydown', function (e) {
        if (e.key === 'Escape' && !e.defaultPrevented && state.mobileMenuOpen) {
          e.preventDefault();
          setMobileMenuOpen(false, true);
        }
      });

      document.addEventListener('click', function (e) {
        if (!state.mobileMenuOpen) return;
        if (siteHeader && siteHeader.contains(e.target)) return;
        setMobileMenuOpen(false, false);
      });

      if (siteHeader) {
        siteHeader.addEventListener('focusout', function (e) {
          if (!state.mobileMenuOpen) return;
          if (e.relatedTarget && !siteHeader.contains(e.relatedTarget)) {
            setMobileMenuOpen(false, false);
          }
        });
      }
    }

    window.addEventListener('resize', function () {
      if (state.langMenuOpen) {
        setLangMenuOpen(false, 'none');
      }
      syncMobileNavVisibility();
    });

    var copyBtn = document.getElementById('copyCodeBtn');
    var copyLabel = document.getElementById('copyCodeLabel');
    var copyStatusLive = document.getElementById('copyStatusLive');
    if (copyBtn && copyLabel) {
      var showCopyFeedback = function (dictKey) {
        if (copyResetTimer) clearTimeout(copyResetTimer);
        var msg = t(dictKey);
        copyLabel.setAttribute('data-copied-lock', '1');
        copyLabel.textContent = msg;
        if (copyStatusLive) {
          copyStatusLive.textContent = msg;
        }
        copyResetTimer = setTimeout(function () {
          copyLabel.removeAttribute('data-copied-lock');
          copyLabel.textContent = t('copy_btn');
          if (copyStatusLive) {
            copyStatusLive.textContent = '';
          }
          copyResetTimer = null;
        }, 1800);
      };

      copyBtn.addEventListener('click', function () {
        var snippets = getCodeSnippets(state.version);
        var text = snippets[state.activeCodeTab] || snippets.compose;
        copyTextRobust(
          text,
          function () { showCopyFeedback('copied_btn'); },
          function () { showCopyFeedback('copy_fail_btn'); }
        );
      });
    }
  }

  function syncLatestGitHubRelease() {
    if (typeof window.fetch !== 'function') return;
    var settled = false;
    var controller = typeof AbortController === 'function' ? new AbortController() : null;
    var timeoutId = setTimeout(function () {
      settled = true;
      if (controller) {
        try { controller.abort(); } catch (_) {}
      }
    }, 4500);

    var clearTimer = function () {
      if (timeoutId) {
        clearTimeout(timeoutId);
        timeoutId = null;
      }
    };

    var fetchOpts = {
      headers: { 'Accept': 'application/vnd.github+json' }
    };
    if (controller) {
      fetchOpts.signal = controller.signal;
    }

    fetch('https://api.github.com/repos/' + REPO_SLUG + '/releases/latest', fetchOpts)
      .then(function (r) {
        if (settled || !r || !r.ok) return null;
        return r.json();
      })
      .then(function (data) {
        clearTimer();
        if (settled) return;
        settled = true;
        if (data && typeof data.tag_name === 'string' && /^v\d+\.\d+\.\d+$/.test(data.tag_name)) {
          updateVersionLinks(data.tag_name);
        }
      })
      .catch(function () {
        settled = true;
        clearTimer();
      });
  }

  function init() {
    var currentTheme = document.documentElement.getAttribute('data-theme') || 'light';
    state.theme = currentTheme === 'dark' ? 'dark' : 'light';
    syncThemeColorMeta();

    var initialLang = detectInitialLang();
    applyI18n(initialLang, false);

    syncMobileNavVisibility();
    bindLangSwitcher();
    bindTabs();
    bindActions();
    updateVersionLinks(DEFAULT_VERSION);
    syncLatestGitHubRelease();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
