package server

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var seoSupportedLangs = []string{"zh-CN", "en", "ja", "ko", "zh-TW", "es", "fr", "de"}

var seoOGLocaleMap = map[string]string{
	"zh-CN": "zh_CN",
	"en":    "en_US",
	"ja":    "ja_JP",
	"ko":    "ko_KR",
	"zh-TW": "zh_TW",
	"es":    "es_ES",
	"fr":    "fr_FR",
	"de":    "de_DE",
}

type seoRouteCopy struct {
	Title       string
	Description string
	Keywords    string
	H1          string
	Summary     string
	SectionH2   string
	Bullets     []string
	Breadcrumb  string
}

var seoCanonicalRoutes = []string{"/", "/pan", "/img", "/txt", "/p2p", "/mcp-hub", "/feedback", "/docs"}

func normalizeSEOLang(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "_", "-"))
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch {
	case low == "zh-tw" || low == "zh-hk" || low == "zh-mo" || strings.Contains(low, "hant"):
		return "zh-TW"
	case strings.HasPrefix(low, "zh"):
		return "zh-CN"
	case strings.HasPrefix(low, "en"):
		return "en"
	case strings.HasPrefix(low, "ja") || low == "jp":
		return "ja"
	case strings.HasPrefix(low, "ko") || low == "kr":
		return "ko"
	case strings.HasPrefix(low, "es"):
		return "es"
	case strings.HasPrefix(low, "fr"):
		return "fr"
	case strings.HasPrefix(low, "de"):
		return "de"
	default:
		return ""
	}
}

// resolveSEOLang determines the active page locale from ?lang=<code> or Accept-Language,
// returning both the resolved locale and any explicit ?lang= query value for canonical URLs.
func resolveSEOLang(r *http.Request) (lang string, explicitLang string) {
	if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" && !strings.EqualFold(q, "auto") {
		if norm := normalizeSEOLang(q); norm != "" {
			return norm, norm
		}
	}
	if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
		parts := strings.Split(al, ",")
		for _, part := range parts {
			tag := strings.TrimSpace(strings.Split(part, ";")[0])
			if norm := normalizeSEOLang(tag); norm != "" {
				return norm, ""
			}
		}
	}
	return "zh-CN", ""
}

func isSafeHostHeader(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '-' || c == ':' || c == '[' || c == ']'
		if !ok {
			return false
		}
	}
	return true
}

func isTrustedProxyPeer(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip == nil || ip.IsLoopback() || ip.IsPrivate()
}

// resolvePublicOrigin builds a safe, injection-proof scheme://host origin for canonical, hreflang, OpenGraph, and sitemap URLs.
func (s *Server) resolvePublicOrigin(r *http.Request) string {
	if cfgURL := strings.TrimSpace(s.cfg.PublicBaseURL); cfgURL != "" {
		if u, err := url.Parse(cfgURL); err == nil && (u.Scheme == "http" || u.Scheme == "https") && isSafeHostHeader(u.Host) {
			return u.Scheme + "://" + u.Host
		}
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)

	if isTrustedProxyPeer(r.RemoteAddr) {
		if xfp := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); xfp == "https" || xfp == "http" {
			scheme = xfp
		}
		if xfh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); isSafeHostHeader(xfh) {
			host = xfh
		}
	}

	if !isSafeHostHeader(host) {
		host = "localhost:8090"
	}
	return scheme + "://" + host
}

func hasEphemeralShareParams(q url.Values) bool {
	for _, k := range []string{"code", "connect", "pair", "token"} {
		if strings.TrimSpace(q.Get(k)) != "" {
			return true
		}
	}
	return false
}

func canonicalRouteForPath(urlPath string) string {
	switch urlPath {
	case "/":
		return "/"
	case "/pan":
		return "/pan"
	case "/img":
		return "/img"
	case "/txt":
		return "/txt"
	case "/p2p", "/qq":
		return "/p2p"
	case "/mcp-hub":
		return "/mcp-hub"
	case "/feedback":
		return "/feedback"
	case "/docs":
		return "/docs"
	default:
		return "/"
	}
}

func (s *Server) siteBrandName() string {
	if s.store != nil {
		if t := strings.TrimSpace(s.store.Policy().SiteTitle); t != "" {
			return t
		}
	}
	return "DropRelay"
}

func seoNavLabel(route, lang string) string {
	labels := map[string]map[string]string{
		"/": {
			"zh-CN": "首页总览", "en": "Home", "ja": "ホーム", "ko": "홈",
			"zh-TW": "首頁總覽", "es": "Inicio", "fr": "Accueil", "de": "Startseite",
		},
		"/pan": {
			"zh-CN": "2GB 文件中转站", "en": "2GB File Relay", "ja": "2GB ファイル中継", "ko": "2GB 파일 릴레이",
			"zh-TW": "2GB 檔案中轉站", "es": "Relé de Archivos 2GB", "fr": "Relais Fichiers 2 Go", "de": "2-GB-Datei-Relay",
		},
		"/img": {
			"zh-CN": "贴图画廊与阅后自毁", "en": "Burn-After-View Gallery", "ja": "画像ギャラリー＆閲覧後消去", "ko": "이미지 갤러리 · 열람 후 파기",
			"zh-TW": "貼圖畫廊與閱後自毀", "es": "Galería Autodestructible", "fr": "Galerie Auto-Destructible", "de": "Bildergalerie & Einmalansicht",
		},
		"/txt": {
			"zh-CN": "阅后即焚文本便签", "en": "Burn-After-Read Notes", "ja": "閲覧後消去テキストメモ", "ko": "읽은 후 파기 텍스트 메모",
			"zh-TW": "閱後即焚文字便籤", "es": "Notas Autodestructibles", "fr": "Notes Auto-Destructibles", "de": "Einmal-Textnotizen",
		},
		"/p2p": {
			"zh-CN": "局域网 WebRTC P2P 飞传", "en": "LAN WebRTC P2P Drop", "ja": "LAN WebRTC P2P 直送", "ko": "LAN WebRTC P2P 직송",
			"zh-TW": "區域網 WebRTC P2P 飛傳", "es": "Transferencia P2P LAN", "fr": "Transfert P2P LAN", "de": "LAN-WebRTC-P2P-Transfer",
		},
		"/mcp-hub": {
			"zh-CN": "AI 智能体 MCP 接入中心", "en": "AI Agent MCP Hub", "ja": "AI MCP 連携ハブ", "ko": "AI 에이전트 MCP 허브",
			"zh-TW": "AI 智慧體 MCP 接入中心", "es": "Centro MCP para IA", "fr": "Hub MCP Agents IA", "de": "KI-Agenten MCP-Hub",
		},
		"/docs": {
			"zh-CN": "使用文档", "en": "User guide", "ja": "使い方", "ko": "사용 가이드",
			"zh-TW": "使用文件", "es": "Guía de uso", "fr": "Guide d’utilisation", "de": "Anleitung",
		},
		"/feedback": {
			"zh-CN": "游客反馈与功能建议", "en": "Community Feedback", "ja": "フィードバック＆提案", "ko": "커뮤니티 피드백",
			"zh-TW": "遊客回饋與功能建議", "es": "Sugerencias y Feedback", "fr": "Retours & Suggestions", "de": "Community-Feedback",
		},
	}
	if m, ok := labels[route]; ok {
		if v, ok2 := m[lang]; ok2 {
			return v
		}
		return m["en"]
	}
	return "DropRelay"
}

func buildSEORouteCopy(route, lang, brand string) seoRouteCopy {
	if brand == "" {
		brand = "DropRelay"
	}
	isCustomBrand := !strings.Contains(strings.ToLower(brand), "droprelay")
	brandSuffix := "DropRelay"
	if isCustomBrand {
		brandSuffix = brand + " · DropRelay"
	}

	switch route {
	case "/docs":
		label := seoNavLabel(route, lang)
		summary := map[string]string{
			"zh-CN": "文件、图片与文本中转、加密提取、设备互传和 MCP 接入指南。",
			"en":    "Learn how to share files, images and text, open encrypted links, pair devices and set up MCP.",
			"ja":    "ファイル・画像・テキストの共有、暗号化したデータの受け取り、端末のペアリングと MCP 接続の手順。",
			"ko":    "파일, 이미지, 텍스트 공유와 암호화된 데이터 받기, 기기 연결 및 MCP 설정 방법을 안내합니다.",
			"zh-TW": "檔案、圖片與文字中轉、加密提取、裝置互傳和 MCP 接入指南。",
			"es":    "Cómo compartir archivos, imágenes y texto, abrir enlaces cifrados, conectar dispositivos y configurar MCP.",
			"fr":    "Partage de fichiers, d’images et de texte, ouverture de liens chiffrés, association d’appareils et configuration de MCP.",
			"de":    "Dateien, Bilder und Texte teilen, verschlüsselte Links öffnen, Geräte koppeln und MCP einrichten.",
		}
		if summary[lang] == "" {
			lang = "en"
		}
		return seoRouteCopy{
			Title:       label + " | " + brandSuffix,
			H1:          label,
			Breadcrumb:  label,
			Description: summary[lang],
			Summary:     summary[lang],
			Keywords:    label + ", DropRelay, MCP, P2P, ZIP",
		}
	case "/pan":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("2GB大文件临时中转站 - 免登录分片断点续传与4位提取码快传 | %s", brandSuffix),
				Description: "免注册免登录在线大文件临时中转站，不限任何文件格式，默认支持单文件2GB分片断点续传、文件夹批量拖拽上传与在线ZIP打包，签发4位提取码与二维码，支持阅后即焚与最长7天到期物理零覆写销毁。",
				Keywords:    "文件中转站,临时网盘,大文件快传,免登录传文件,4位提取码,分片断点续传,阅后即焚文件,跨设备传文件,DropRelay",
				H1:          "免登录 2GB 大文件临时中转站 · 分片断点续传",
				Summary:     "无需注册账号即可跨电脑与手机极速中转任意格式大文件。内置 8 MB 分片断点续传与 SHA-256 完整性校验，生成 4 位数字提取码与二维码，到期自动物理擦除。",
				SectionH2:   "文件中转核心特性",
				Bullets: []string{
					"不限文件格式类型：安装包、系统镜像、压缩包、音视频与工程文件均可直传，默认单文件上限 2 GB、批次 6 GB。",
					"8 MB 分片断点续传：弱网断线自动从已落盘字节偏移重连，零流量浪费，支持暂停与跨刷新续传。",
					"文件夹递归拖拽与选择性 ZIP 打包：支持整个文件夹拖入上传，提取端可勾选所需文件流式打包下载。",
					"防爬虫误焚与物理销毁：两阶段 Peek → Extract 防止聊天软件链接预览误消耗次数，支持 1 小时至 7 天自动销毁。",
				},
				Breadcrumb: "文件中转站",
			},
			"en": {
				Title:       fmt.Sprintf("2GB Temporary File Relay — No-Login Resumable File Transfer & 4-Digit PIN | %s", brandSuffix),
				Description: "Free zero-login 2GB temporary file transfer station. Upload any file type or entire folders with 8MB chunked resumable uploads, SHA-256 verification, 4-digit extraction PINs, QR sharing, burn-after-read, and up to 7-day auto-wipe.",
				Keywords:    "temporary file transfer, anonymous file sharing, 2GB file upload, resumable upload, 4-digit PIN file share, burn after download, self-hosted file relay, DropRelay",
				H1:          "Zero-Login 2GB Temporary File Relay & Resumable Transfer",
				Summary:     "Send large files and folders across PCs and mobile devices without creating an account. Powered by 8 MB chunked resumable streaming, SHA-256 integrity checks, 4-digit PIN extraction, and physical zero-overwrite erasure.",
				SectionH2:   "Key File Relay Capabilities",
				Bullets: []string{
					"Unrestricted file formats up to 2 GB per file and 6 GB per batch, with recursive whole-folder drag-and-drop.",
					"8 MB chunked resumable upload engine with automatic weak-network recovery and pause/resume controls.",
					"Instant 4-digit PIN and QR code sharing with optional access password and burn-after-read protection.",
					"Two-phase anti-crawler Peek → Extract shield preventing chat link-preview bots from burning single-use drops.",
				},
				Breadcrumb: "File Relay",
			},
			"ja": {
				Title:       fmt.Sprintf("2GB大容量一時ファイル転送 - ログイン不要・分割レジューム＆4桁受取コード | %s", brandSuffix),
				Description: "登録・ログイン不要の無料一時ファイル中継サービス。ファイル形式無制限、最大2GBの8MB分割レジューム転送、フォルダごと一括アップロード、4桁受取コード＆QR共有、1回限りの閲覧後消去や最大7日間自動物理消去に対応。",
				Keywords:    "ファイル転送 無料,一時ファイル共有,ログイン不要 ファイル送信,大容量ファイル転送,4桁コード,閲覧後消去,DropRelay",
				H1:          "ログイン不要 2GB 一時ファイル中継＆分割レジューム転送",
				Summary:     "アカウント登録なしでPC・スマホ間の大容量ファイルを安全に受け渡し。8MBチャンク分割レジュームとSHA-256検証、4桁コード受取、期限切れ物理ゼロ上書き消去を備えています。",
				SectionH2:   "ファイル中継の主な特徴",
				Bullets: []string{
					"形式制限なし・1ファイル最大2GB（バッチ最大6GB）、フォルダ丸ごとドラッグ＆ドロップ対応。",
					"回線切断時も保存済み位置から自動再開する8MB分割レジュームエンジン搭載。",
					"4桁の数字コードとQRコードで即座に共有、パスワード保護・受取後即消去・最大7日間保管を選択可能。",
					"チャットアプリのURLプレビューによる誤消去を防ぐ2段階 Peek → Extract 保護。",
				},
				Breadcrumb: "ファイル中継",
			},
			"ko": {
				Title:       fmt.Sprintf("2GB 대용량 임시 파일 전송 - 비로그인 이어올리기 & 4자리 추출 코드 | %s", brandSuffix),
				Description: "회원가입 없이 모든 형식의 대용량 파일을 최대 2GB까지 분할 이어올리기로 빠르게 공유하세요. 폴더 전체 업로드, 선택적 ZIP 다운로드, 4자리 추출 코드·QR 공유, 열람 후 즉시 파기 및 최대 7일 자동 물리 삭제를 지원합니다.",
				Keywords:    "임시 파일 전송,무료 대용량 파일 공유,비로그인 파일 전송,4자리 코드 공유,읽은 후 삭제,DropRelay",
				H1:          "비로그인 2GB 대용량 임시 파일 릴레이 · 청크 이어올리기",
				Summary:     "계정 없이 PC와 모바일 간 대용량 파일을 즉시 전송합니다. 8MB 청크 이어올리기, SHA-256 무결성 검증, 4자리 추출 코드와 만료 시 물리적 제로 덮어쓰기 파기를 제공합니다.",
				SectionH2:   "파일 릴레이 핵심 기능",
				Bullets: []string{
					"파일 형식 무제한, 단일 파일 기본 2GB·묶음 6GB 및 폴더 전체 드래그 업로드 지원.",
					"불안정한 네트워크에서도 중단 지점부터 자동 재개되는 8MB 청크 이어올리기.",
					"4자리 숫자 코드와 QR 코드로 간편 추출, 비밀번호 보호 및 최대 7일 보관 설정.",
					"메신저 링크 미리보기 봇의 오작동 소모를 차단하는 2단계 Peek → Extract 보호.",
				},
				Breadcrumb: "파일 릴레이",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("2GB大檔案臨時中轉站 - 免登入分片斷點續傳與4位提取碼快傳 | %s", brandSuffix),
				Description: "免註冊免登入線上大檔案臨時中轉站，不限檔案格式，預設支援單檔2GB分片斷點續傳、資料夾批次拖曳上傳與線上ZIP打包，簽發4位提取碼與二維碼，支援閱後即焚與最長7天到期物理銷毀。",
				Keywords:    "檔案中轉站,臨時網盤,大檔案快傳,免登入傳檔,4位提取碼,分片斷點續傳,閱後即焚,DropRelay",
				H1:          "免登入 2GB 大檔案臨時中轉站 · 分片斷點續傳",
				Summary:     "無需註冊帳號即可跨電腦與手機極速中轉任意格式大檔案。內建 8 MB 分片斷點續傳與 SHA-256 校驗，簽發 4 位提取碼與 QR 二維碼，到期自動物理抹除。",
				SectionH2:   "檔案中轉核心特性",
				Bullets: []string{
					"不限任何檔案格式，預設單檔上限 2 GB、單批 6 GB，支援整個資料夾遞迴拖曳上傳。",
					"8 MB 分片斷點續傳引擎，弱網斷線自動從已落盤位元組續傳，支援暫停與恢復。",
					"4 位數字提取碼與二維碼直達，支援選擇性勾選 ZIP 打包下載、密碼保護與最長 7 天有效期。",
					"兩階段 Peek → Extract 防爬蟲預檢，杜絕通訊軟體預覽機器人誤消耗閱後即焚次數。",
				},
				Breadcrumb: "檔案中轉站",
			},
			"es": {
				Title:       fmt.Sprintf("Transferencia Temporal de Archivos 2GB — Sin Registro y Código PIN de 4 Dígitos | %s", brandSuffix),
				Description: "Envía archivos grandes de hasta 2GB sin registro con subida fragmentada reanudable, carpetas completas, descarga ZIP, código PIN de 4 dígitos, QR, autodestrucción tras descarga y borrado físico automático hasta 7 días.",
				Keywords:    "transferencia temporal de archivos,enviar archivos grandes gratis,compartir archivos sin registro,PIN 4 dígitos,autodestrucción,DropRelay",
				H1:          "Relé Temporal de Archivos de 2 GB Sin Registro",
				Summary:     "Comparte archivos de cualquier formato entre ordenador y móvil sin cuenta. Incluye subida reanudable por fragmentos de 8 MB, verificación SHA-256, PIN de 4 dígitos y borrado seguro.",
				SectionH2:   "Funciones Principales",
				Bullets: []string{
					"Sin límite de formato hasta 2 GB por archivo y 6 GB por lote, con subida de carpetas completas.",
					"Motor reanudable de 8 MB que recupera cortes de red desde el último byte guardado.",
					"Extracción mediante código PIN de 4 dígitos o QR con contraseña opcional y caducidad de hasta 7 días.",
				},
				Breadcrumb: "Relé de Archivos",
			},
			"fr": {
				Title:       fmt.Sprintf("Transfert Temporaire de Fichiers 2 Go — Sans Compte, Reprise & PIN à 4 Chiffres | %s", brandSuffix),
				Description: "Partagez gratuitement des fichiers jusqu’à 2 Go sans inscription : envoi fragmenté avec reprise sur coupure, dossiers complets, archive ZIP, code PIN à 4 chiffres, QR code, lecture unique et effacement automatique jusqu’à 7 jours.",
				Keywords:    "transfert fichier temporaire,envoyer gros fichier gratuit,partage sans inscription,code PIN 4 chiffres,autodestruction,DropRelay",
				H1:          "Relais Temporaire de Fichiers 2 Go Sans Inscription",
				Summary:     "Transférez tous types de fichiers entre PC et mobile sans créer de compte grâce à l’envoi fragmenté de 8 Mo avec reprise, contrôle SHA-256, PIN à 4 chiffres et effacement physique.",
				SectionH2:   "Points Clés du Relais de Fichiers",
				Bullets: []string{
					"Tous formats acceptés jusqu’à 2 Go par fichier (6 Go par lot) et glisser-déposer de dossiers.",
					"Reprise automatique sur coupure réseau par blocs de 8 Mo sans perte d’octets déjà transmis.",
					"Partage instantané par PIN à 4 chiffres ou code QR avec mot de passe et expiration jusqu’à 7 jours.",
				},
				Breadcrumb: "Relais de Fichiers",
			},
			"de": {
				Title:       fmt.Sprintf("2-GB-Temporärer Dateitransfer — Ohne Login, Wiederaufnahme & 4-stellige PIN | %s", brandSuffix),
				Description: "Große Dateien bis 2 GB kostenlos und ohne Registrierung teilen: 8-MB-Chunk-Upload mit Verbindungs-Wiederaufnahme, Ordner-Upload, ZIP-Download, 4-stellige Abruf-PIN, Einmal-Download und physische Löschung nach bis zu 7 Tagen.",
				Keywords:    "temporärer Dateitransfer,große Dateien kostenlos senden,Dateien teilen ohne Anmeldung,4-stellige PIN,Einmal-Download,DropRelay",
				H1:          "Temporärer 2-GB-Datei-Relay Ohne Registrierung",
				Summary:     "Übertragen Sie beliebige Dateiformate zwischen PC und Smartphone ohne Konto – mit 8-MB-Wiederaufnahme-Upload, SHA-256-Prüfung, 4-stelliger Abruf-PIN und sicherer Null-Überschreibung.",
				SectionH2:   "Kernfunktionen",
				Bullets: []string{
					"Alle Dateitypen bis 2 GB pro Datei (6 GB pro Stapel) inklusive komplettem Ordner-Upload.",
					"Unterbrechungsfreie 8-MB-Chunk-Wiederaufnahme bei instabilen Mobilfunk- oder WLAN-Netzen.",
					"4-stellige PIN & QR-Teilen mit optionalem Passwort, Einmal-Abruf und bis zu 7 Tagen Laufzeit.",
				},
				Breadcrumb: "Datei-Relay",
			},
		})

	case "/img":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("临时贴图画廊 - Ctrl+V剪贴板截图分享与阅后自毁图床 | %s", brandSuffix),
				Description: "免登录在线临时图片中转与剪贴板贴图工具。支持Ctrl+V一键粘贴截图、多图拖拽上传、高清全屏灯箱预览与原图ZIP打包下载，内置一次性浏览租约阅后自毁与4位提取码私密分享。",
				Keywords:    "临时图床,剪贴板贴图,在线传图,阅后即焚图片,免登录发图,截图分享,4位提取码看图,DropRelay",
				H1:          "免登录临时图片中转 · Ctrl+V 剪贴板贴图与阅后自毁画廊",
				Summary:     "截图后按 Ctrl+V 即可生成 4 位看图提取码与高清在线画廊。独创一次性画廊浏览租约机制，既保证接收方完整浏览全部原图与灯箱，又严防二次提取泄露。",
				SectionH2:   "图片中转核心特性",
				Bullets: []string{
					"Ctrl + V 极速贴图：支持微信/系统截图直接粘贴与多张高清原图批量拖拽上传。",
					"高清画廊与全屏灯箱：响应式网格缩略图、左右方向键切换预览与一键原图 ZIP 打包。",
					"一次性浏览租约防误焚：开启阅后自毁后签发短时专属租约令牌，确保多图完整加载且阻断他人二次提取。",
				},
				Breadcrumb: "图片临时中转",
			},
			"en": {
				Title:       fmt.Sprintf("Temporary Image Hosting & Burn-After-View Screenshot Gallery | %s", brandSuffix),
				Description: "Paste screenshots directly with Ctrl+V or drag-and-drop multi-image galleries without login. Share via a 4-digit PIN with HD lightbox preview, original ZIP download, and one-time burn-after-viewing lease protection.",
				Keywords:    "temporary image hosting, paste screenshot online, burn after view image, anonymous image share, Ctrl+V image upload, 4-digit PIN gallery, DropRelay",
				H1:          "Temporary Screenshot & Burn-After-View Image Gallery",
				Summary:     "Press Ctrl+V to paste clipboard screenshots or drop up to 20 high-resolution images into an instant 4-digit PIN gallery with full-screen lightbox and burn-after-viewing lease security.",
				SectionH2:   "Image Relay Highlights",
				Bullets: []string{
					"Instant Ctrl + V clipboard paste and multi-image drag-and-drop with lossless original downloads.",
					"One-time viewing lease token lets the legitimate viewer inspect every image in the gallery while blocking any second extraction.",
					"Responsive HD lightbox with keyboard navigation and 1-click full gallery ZIP download.",
				},
				Breadcrumb: "Image Gallery",
			},
			"ja": {
				Title:       fmt.Sprintf("一時画像共有＆スクショ貼付ギャラリー - Ctrl+V送信・閲覧後自動消去 | %s", brandSuffix),
				Description: "ログイン不要の一時画像共有サービス。Ctrl+Vでクリップボードのスクリーンショットを即貼付、複数画像のHDライトボックス閲覧・元画像ZIP保存・4桁コード共有・1回限りの閲覧後自動消去に対応。",
				Keywords:    "画像共有 ログイン不要,スクショ 共有,一時画像アップローダー,閲覧後消去 画像,Ctrl+V 画像送信,DropRelay",
				H1:          "Ctrl+V スクショ貼付＆閲覧後消去に対応する一時画像ギャラリー",
				Summary:     "スクリーンショットを Ctrl+V で貼り付けるだけで4桁コード付きのHDオンラインギャラリーを即発行。ワンタイム閲覧リースにより複数枚すべて閲覧でき、第三者の再取得を遮断します。",
				SectionH2:   "画像中継の特徴",
				Bullets: []string{
					"Ctrl+V クリップボード貼付と複数枚ドラッグ＆ドロップ、元画質のまま一括ZIP保存。",
					"閲覧後自動消去モードでも全サムネイルと拡大表示を途切れさせないワンタイム閲覧トークン。",
				},
				Breadcrumb: "画像ギャラリー",
			},
			"ko": {
				Title:       fmt.Sprintf("임시 이미지 공유 & 클립보드 스크린샷 갤러리 - 열람 후 자동 파기 | %s", brandSuffix),
				Description: "로그인 없이 Ctrl+V로 클립보드 캡처를 바로 붙여넣고 4자리 코드로 공유하세요. 고화질 라이트박스 미리보기, 원본 ZIP 일괄 다운로드 및 1회용 열람 임대 토큰 기반의 열람 후 자동 파기를 지원합니다.",
				Keywords:    "임시 이미지 공유,스크린샷 붙여넣기 공유,열람 후 삭제 이미지,비로그인 사진 전송,DropRelay",
				H1:          "Ctrl+V 스크린샷 붙여넣기 & 열람 후 자동 파기 이미지 갤러리",
				Summary:     "클립보드 이미지를 붙여넣거나 여러 장의 원본 사진을 드롭하여 4자리 추출 코드로 즉시 공유하고 만료 시 물리적으로 파기합니다.",
				SectionH2:   "이미지 릴레이 특징",
				Bullets: []string{
					"Ctrl+V 즉시 붙여넣기, 고해상도 라이트박스 확대 보기 및 원본 ZIP 다운로드.",
					"다중 이미지 갤러리 전체 열람을 보장하면서 2차 추출을 차단하는 일회용 열람 토큰.",
				},
				Breadcrumb: "이미지 릴레이",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("臨時貼圖畫廊 - Ctrl+V剪貼簿截圖分享與閱後自毀圖床 | %s", brandSuffix),
				Description: "免登入線上臨時圖片中轉與剪貼簿貼圖工具。支援Ctrl+V一鍵貼上截圖、多圖拖曳上傳、高畫質燈箱預覽與原圖ZIP打包下載，內建一次性瀏覽租約閱後自毀與4位提取碼分享。",
				Keywords:    "臨時圖床,剪貼簿貼圖,線上傳圖,閱後即焚圖片,免登入發圖,4位提取碼,DropRelay",
				H1:          "免登入臨時圖片中轉 · Ctrl+V 剪貼簿貼圖與閱後自毀畫廊",
				Summary:     "截圖後按 Ctrl+V 即可產生 4 位看圖提取碼與高畫質線上畫廊，支援一次性瀏覽租約保護與到期自動物理抹除。",
				SectionH2:   "圖片中轉核心特性",
				Bullets: []string{
					"支援 Ctrl + V 剪貼簿直接貼上截圖與多圖批次拖曳上傳。",
					"內建高畫質全螢幕燈箱、原圖 ZIP 一鍵打包與一次性閱後自毀租約保護。",
				},
				Breadcrumb: "圖片臨時中轉",
			},
			"es": {
				Title:       fmt.Sprintf("Galería Temporal de Imágenes — Pegar Capturas Ctrl+V y Autodestrucción | %s", brandSuffix),
				Description: "Comparte capturas de pantalla con Ctrl+V y galerías de imágenes sin cuenta. Visor HD, descarga ZIP original, PIN de 4 dígitos y autodestrucción tras la primera visualización.",
				Keywords:    "compartir imágenes temporal,pegar captura online,imagen autodestructible,subir fotos sin registro,DropRelay",
				H1:          "Galería Temporal de Imágenes y Capturas Ctrl+V",
				Summary:     "Pega capturas del portapapeles con Ctrl+V o sube lotes de imágenes para compartirlas mediante un PIN de 4 dígitos con visor HD y autodestrucción segura.",
				SectionH2:   "Características de Galería",
				Bullets: []string{
					"Pegado instantáneo Ctrl+V, vista previa en cuadrícula, visor lightbox y descarga ZIP original.",
					"Token de sesión única para ver toda la galería antes del borrado físico automático.",
				},
				Breadcrumb: "Galería Temporal",
			},
			"fr": {
				Title:       fmt.Sprintf("Galerie d’Images Temporaire — Coller Captures Ctrl+V & Lecture Unique | %s", brandSuffix),
				Description: "Collez vos captures d’écran avec Ctrl+V ou envoyez plusieurs images sans inscription. Partage par PIN à 4 chiffres, visionneuse HD, téléchargement ZIP original et autodestruction après consultation.",
				Keywords:    "partage image temporaire,coller capture écran en ligne,image autodestructible,hébergement image sans compte,DropRelay",
				H1:          "Galerie d’Images Temporaire & Collage de Captures Ctrl+V",
				Summary:     "Partagez instantanément des captures d’écran et galeries photo via un code PIN à 4 chiffres avec visionneuse plein écran et jeton de lecture unique.",
				SectionH2:   "Atouts Galerie",
				Bullets: []string{
					"Collage direct du presse-papiers (Ctrl+V), aperçu HD et téléchargement ZIP sans perte.",
					"Protection lecture unique par bail temporaire empêchant toute seconde extraction.",
				},
				Breadcrumb: "Galerie d’Images",
			},
			"de": {
				Title:       fmt.Sprintf("Temporäre Bildergalerie — Screenshots per Strg+V teilen & Einmalansicht | %s", brandSuffix),
				Description: "Screenshots direkt per Strg+V einfügen oder Bilderserien ohne Login teilen: 4-stellige PIN, HD-Lightbox, Original-ZIP-Download und automatische Löschung nach einmaligem Ansehen.",
				Keywords:    "temporärer Bilder-Upload,Screenshot online teilen,Bilder Einmalansicht,Fotos teilen ohne Anmeldung,DropRelay",
				H1:          "Temporäre Screenshot- & Einmalansicht-Bildergalerie",
				Summary:     "Fügen Sie Zwischenablage-Screenshots mit Strg+V ein und teilen Sie hochauflösende Bildergalerien über eine 4-stellige PIN inklusive Einmal-Ansichtsschutz.",
				SectionH2:   "Galerie-Funktionen",
				Bullets: []string{
					"Direktes Einfügen per Strg+V, Vollbild-Lightbox und verlustfreier Original-ZIP-Download.",
					"Einmal-Sitzungstoken schützt vor erneutem Abruf durch Dritte.",
				},
				Breadcrumb: "Bildergalerie",
			},
		})

	case "/txt":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("阅后即焚文本便签 - 免登录密码凭据代码片段字节级安全暂存 | %s", brandSuffix),
				Description: "免登录在线阅后即焚纯文本剪贴板与跨设备复制粘贴工具。按原始字节流100%无损保存代码片段、API密钥、配置文件与长密码，签发4位提取码，支持独立密码保护与读取后立即物理擦除。",
				Keywords:    "阅后即焚文本,在线剪贴板,跨设备复制粘贴,临时便签,密码安全分享,代码片段分享,免登录记事本,DropRelay",
				H1:          "阅后即焚纯文本便签 · 跨设备在线剪贴板与凭据安全传递",
				Summary:     "专为安全传递临时密码、API Token、SSH 配置与多语言代码片段打造。底层采用原始字节流零损存储，拒绝转义失真，读取一次即刻物理零覆写销毁。",
				SectionH2:   "文本中转核心特性",
				Bullets: []string{
					"100% 字节级保真：严格保留缩进、换行符（LF/CRLF）、Unicode 字符与特殊转义序列，绝不篡改原文。",
					"阅后即焚与密码双重保护：提取后瞬间从数据库与磁盘清零，杜绝聊天记录明文长期留存密钥。",
					"两阶段防预览误焚：微信、飞书、Telegram、Slack 等链接预览机器人不会误触发唯一一次销毁。",
				},
				Breadcrumb: "文本临时中转",
			},
			"en": {
				Title:       fmt.Sprintf("Burn-After-Read Text & Secret Note Sharing — Byte-Exact Online Clipboard | %s", brandSuffix),
				Description: "Share passwords, API keys, configs, and code snippets safely without login. Stored as raw byte-exact streams with 4-digit PIN access, optional password lock, anti-bot preview shield, and instant burn-after-read physical erasure.",
				Keywords:    "burn after read text, one-time secret link, online clipboard across devices, share password securely, temporary pastebin, self-destructing note, DropRelay",
				H1:          "Burn-After-Read Secret Notes & Cross-Device Online Clipboard",
				Summary:     "Transmit credentials, API tokens, SSH keys, and code snippets across devices without leaving plaintext secrets in chat history. Byte-exact storage with instant physical wipe upon reading.",
				SectionH2:   "Text Scratchpad Capabilities",
				Bullets: []string{
					"100% byte-exact fidelity preserving indentation, Unicode, escape characters, and exact line endings.",
					"True burn-after-read erasure with optional secondary password lock and anti-crawler Peek → Extract guard.",
					"4-digit PIN and QR code access across desktop, mobile browsers, and AI MCP agents.",
				},
				Breadcrumb: "Burn-After-Read Text",
			},
			"ja": {
				Title:       fmt.Sprintf("閲覧後消去テキスト共有＆オンラインクリップボード - パスワード・コード安全受け渡し | %s", brandSuffix),
				Description: "ログイン不要のワンタイム秘密メモ＆端末間テキスト共有ツール。パスワード・APIキー・設定ファイル・コードをバイト単位で完全無劣化保存し、4桁コード受取と1回読んだら即物理消去（閲覧後消去）に対応。",
				Keywords:    "閲覧後消去 テキスト,ワンタイムメモ,オンラインクリップボード,パスワード安全共有,一時テキスト共有,DropRelay",
				H1:          "閲覧後即消去テキストメモ＆端末間オンラインクリップボード",
				Summary:     "チャット履歴に平文のパスワードやAPIキーを残さず安全に受け渡し。改行やインデントを1バイトも損なわず保持し、開封後に完全消去します。",
				SectionH2:   "テキスト中継の特徴",
				Bullets: []string{
					"インデント・特殊文字・改行コードを100%そのまま復元する生バイトストリーム保管。",
					"1回閲覧で即物理消去するバーン・アフター・リードと個別パスワードロックに対応。",
				},
				Breadcrumb: "テキスト中継",
			},
			"ko": {
				Title:       fmt.Sprintf("읽은 후 파기 텍스트 메모 & 온라인 클립보드 - 비밀번호·코드 안전 전달 | %s", brandSuffix),
				Description: "로그인 없이 비밀번호, API 키, 설정 파일 및 코드 스니펫을 바이트 단위로 무손실 임시 보관하세요. 4자리 추출 코드, 개별 암호 잠금 및 1회 열람 즉시 물리적 파기(읽은 후 삭제)를 지원합니다.",
				Keywords:    "읽은 후 삭제 메모,일회용 비밀 메모,온라인 클립보드,비밀번호 안전 공유,임시 텍스트 공유,DropRelay",
				H1:          "읽은 후 즉시 파기되는 보안 텍스트 메모 & 온라인 클립보드",
				Summary:     "메신저 대화방에 민감한 비밀번호나 API 토큰을 남기지 않고 기기 간 안전하게 전달합니다.",
				SectionH2:   "텍스트 릴레이 특징",
				Bullets: []string{
					"줄바꿈·들여쓰기·특수문자를 100% 원본 바이트 그대로 보존.",
					"열람 즉시 물리 삭제(Burn-After-Read) 및 미리보기 봇 오작동 방지.",
				},
				Breadcrumb: "텍스트 릴레이",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("閱後即焚文字便籤 - 免登入密碼憑證程式碼片段位元組級安全暫存 | %s", brandSuffix),
				Description: "免登入線上閱後即焚純文字剪貼簿與跨裝置複製貼上工具。按原始位元組流100%無損保存程式碼、API金鑰與長密碼，簽發4位提取碼，支援密碼保護與讀取後立即物理抹除。",
				Keywords:    "閱後即焚文字,線上剪貼簿,跨裝置複製貼上,臨時便籤,密碼安全分享,DropRelay",
				H1:          "閱後即焚純文字便籤 · 跨裝置線上剪貼簿與憑證安全傳遞",
				Summary:     "專為安全傳遞臨時密碼、API Token 與程式碼片段打造，原始位元組流零損儲存，讀取後即刻物理抹除。",
				SectionH2:   "文字中轉核心特性",
				Bullets: []string{
					"100% 位元組級保真，完整保留縮排、換行與特殊字元。",
					"支援閱後即焚、獨立提取密碼與防預覽機器人誤焚保護。",
				},
				Breadcrumb: "文字臨時中轉",
			},
			"es": {
				Title:       fmt.Sprintf("Notas Autodestructibles y Portapapeles Online — Comparte Contraseñas Seguro | %s", brandSuffix),
				Description: "Comparte contraseñas, claves API y fragmentos de código sin registro con fidelidad exacta de bytes, PIN de 4 dígitos, contraseña opcional y borrado inmediato tras la primera lectura.",
				Keywords:    "nota autodestructible,portapapeles online,compartir contraseña seguro,texto temporal,burn after read,DropRelay",
				H1:          "Notas de Texto Autodestructibles y Portapapeles Entre Dispositivos",
				Summary:     "Envía credenciales, tokens API y código sin dejar secretos en chats. Conservación exacta byte a byte y destrucción física al leer.",
				SectionH2:   "Funciones de Notas",
				Bullets: []string{
					"Fidelidad 100% exacta de saltos de línea, sangría y caracteres Unicode.",
					"Autodestrucción inmediata tras lectura con protección contra bots de vista previa.",
				},
				Breadcrumb: "Notas Temporales",
			},
			"fr": {
				Title:       fmt.Sprintf("Notes Autodestructibles & Presse-Papiers en Ligne — Partage de Secrets | %s", brandSuffix),
				Description: "Partagez mots de passe, clés API et extraits de code sans compte : conservation exacte à l’octet près, code PIN à 4 chiffres, verrouillage par mot de passe et destruction immédiate après lecture.",
				Keywords:    "note autodestructible,presse-papiers en ligne,partager mot de passe sécurisé,texte lecture unique,DropRelay",
				H1:          "Notes Secrètes à Lecture Unique & Presse-Papiers Multi-Appareils",
				Summary:     "Transmettez identifiants, jetons API et configurations sans traces dans vos messageries grâce à l’effacement physique dès la première lecture.",
				SectionH2:   "Points Forts",
				Bullets: []string{
					"Conservation fidèle à l’octet près (indentation, encodage UTF-8, fins de ligne).",
					"Effacement immédiat après lecture et bouclier anti-aperçu des messageries.",
				},
				Breadcrumb: "Notes Temporaires",
			},
			"de": {
				Title:       fmt.Sprintf("Einmal-Textnotizen & Online-Zwischenablage — Passwörter sicher teilen | %s", brandSuffix),
				Description: "Passwörter, API-Keys und Code-Snippets ohne Login bytegenau teilen: 4-stellige Abruf-PIN, optionaler Passwortschutz, Vorschau-Bot-Schutz und sofortige Löschung nach dem ersten Lesen.",
				Keywords:    "Einmal-Notiz,Passwort sicher teilen,Online-Zwischenablage,selbstlöschende Nachricht,Burn After Read,DropRelay",
				H1:          "Selbstlöschende Einmal-Textnotizen & Geräteübergreifende Zwischenablage",
				Summary:     "Übertragen Sie Zugangsdaten, API-Token und Code-Fragmente bytegenau ohne Klartext-Spuren in Chatverläufen.",
				SectionH2:   "Funktionen",
				Bullets: []string{
					"100 % bytegenaue Speicherung von Einrückungen, Sonderzeichen und Zeilenumbrüchen.",
					"Sofortige physische Löschung nach einmaligem Abruf.",
				},
				Breadcrumb: "Einmal-Textnotizen",
			},
		})

	case "/p2p":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("局域网飞传 WebRTC P2P - 免登录跨屏大文件直连互传 (网页版AirDrop) | %s", brandSuffix),
				Description: "免安装免登录网页版局域网飞传与跨平台AirDrop替代工具。支持同网按需勾选免扫码自动发现直连、6位配对码与扫码互连，采用原生二进制ArrayBuffer满速WebRTC点对点引擎与手机熄屏断点续传，文件全程零落盘服务器且不限大小。",
				Keywords:    "局域网传文件,网页版AirDrop,跨屏互传,WebRTC P2P传文件,手机电脑互传,免安装局域网快传,Snapdrop替代,零落盘直传,DropRelay",
				H1:          "局域网飞传 · WebRTC P2P 免登录跨屏极速直传",
				Summary:     "打开网页即可在 Windows、macOS、Linux、iPhone 与 Android 之间点对点满速互传超大文件、文字与剪贴板截图。同网勾选即可免扫码自动互连，文件流全程不落盘服务器。",
				SectionH2:   "局域网 P2P 飞传核心优势",
				Bullets: []string{
					"同网按需勾选免扫码自动直连：同一 Wi-Fi 下勾选设备的浏览器自动发现并建立 P2P 直连，未勾选设备双向隐身防打扰。",
					"原生二进制 ArrayBuffer 满速引擎：零 Base64 膨胀开销，跑满千兆局域网带宽，不限文件体积大小。",
					"手机熄屏保护与亮屏精确分片续传：内置 Screen Wake Lock 与 3 分钟休眠断点保持，亮屏毫秒级自动接着传。",
					"跨网 6 位码与扫码配对 + 零落盘极速兜底：支持群发广播与 1 对 1 单独发送，受限网络自动无缝切换内存流转发。",
				},
				Breadcrumb: "局域网飞传 P2P",
			},
			"en": {
				Title:       fmt.Sprintf("LAN WebRTC P2P File Transfer — Browser AirDrop & Zero-Disk Direct Drop | %s", brandSuffix),
				Description: "Free browser-based AirDrop & Snapdrop alternative for instant cross-device file transfer across Windows, Mac, Linux, iOS, and Android. Opt-in zero-QR LAN auto-discovery, native binary ArrayBuffer WebRTC wire-speed streaming, mobile screen-off chunk resume, unlimited file size, zero server disk storage.",
				Keywords:    "WebRTC P2P file transfer, browser AirDrop alternative, LAN file sharing, Snapdrop alternative, PairDrop alternative, send files PC to phone WiFi, zero disk file transfer, DropRelay",
				H1:          "LAN WebRTC P2P Direct File Transfer — Cross-Platform Browser AirDrop",
				Summary:     "Beam unlimited-size files, text, and clipboard screenshots directly between phones and computers at full local Wi-Fi speed. Zero installs, zero accounts, and zero bytes ever written to server disk.",
				SectionH2:   "Why DropRelay P2P Is Faster & More Reliable",
				Bullets: []string{
					"Opt-in Zero-QR LAN Auto-Connect: Devices on the same network with auto-discovery checked connect via P2P automatically while unchecked peers remain invisible.",
					"Native Binary ArrayBuffer WebRTC Engine: Eliminates 33% Base64 overhead with 4 MiB SCTP flow control and W3C Perfect Negotiation.",
					"Mobile Screen-Off Auto-Resume: Requests Screen Wake Lock during active transfers and resumes from the exact contiguous chunk if the phone sleeps.",
					"Cross-Network 6-Digit ID & QR Pairing: Supports 1-on-1 private send, group broadcast, confirm-before-receive, and zero-disk memory relay fallback.",
				},
				Breadcrumb: "LAN WebRTC P2P",
			},
			"ja": {
				Title:       fmt.Sprintf("LAN WebRTC P2P ファイル直送 - ブラウザ版AirDrop・容量無制限＆サーバー保存ゼロ | %s", brandSuffix),
				Description: "インストール・ログイン不要でPC・iPhone・Android間を直接つなぐWebRTC P2P高速ファイル転送。同一Wi-Fi自動検出＆QR不要の自動直結、ネイティブバイナリ高速転送、スマホ画面消灯からの自動レジューム再送に対応し、サーバーには一切保存されません。",
				Keywords:    "WebRTC ファイル転送,ブラウザ AirDrop,LAN ファイル共有,スマホ PC ファイル転送 Wi-Fi,P2P ファイル送信,Snapdrop 代替,DropRelay",
				H1:          "LAN WebRTC P2P 高速ファイル直送 · ブラウザ版クロスプラットフォーム AirDrop",
				Summary:     "Windows・Mac・iPhone・Android のブラウザを開くだけで容量無制限のファイルやスクショを直接P2P転送。データはサーバーのディスクに一切残りません。",
				SectionH2:   "P2P 直送の特長",
				Bullets: []string{
					"同一LANオン端末の自動P2P直結（オフの端末は互いに非表示で安心）。",
					"Base64変換ゼロのネイティブ ArrayBuffer バイナリWebRTCエンジンによるギガビット高速転送。",
					"スマホ画面消灯時の自動一時停止＆復帰時の正確なチャンク再開に対応。",
				},
				Breadcrumb: "LAN P2P 直送",
			},
			"ko": {
				Title:       fmt.Sprintf("LAN WebRTC P2P 초고속 파일 직송 - 웹 브라우저용 AirDrop · 무제한 용량 | %s", brandSuffix),
				Description: "설치·로그인 없이 Windows, Mac, 아이폰, 안드로이드 간 용량 제한 없는 P2P 직접 파일 전송. 동일 Wi-Fi 선택형 무QR 자동 연결, 네이티브 바이너리 ArrayBuffer WebRTC 풀스피드 엔진, 모바일 화면 꺼짐 자동 이어전송 및 서버 무저장 보안을 제공합니다.",
				Keywords:    "WebRTC P2P 파일 전송,웹 에어드랍,와이파이 파일 전송,PC 휴대폰 파일 전송,로컬 네트워크 파일 공유,DropRelay",
				H1:          "LAN WebRTC P2P 기기 간 초고속 직송 · 설치 없는 웹 AirDrop",
				Summary:     "브라우저만 열면 서버 디스크를 거치지 않고 기기 간 직접 대용량 파일과 텍스트·스크린샷을 초고속으로 주고받습니다.",
				SectionH2:   "P2P 직송 핵심 강점",
				Bullets: []string{
					"같은 네트워크에서 체크한 기기끼리만 QR·ID 없이 자동 발견 및 P2P 직결 (미체크 기기는 완전 숨김).",
					"네이티브 바이너리 ArrayBuffer WebRTC 스트리밍 및 모바일 화면 꺼짐 후 정확한 청크 이어전송.",
				},
				Breadcrumb: "LAN P2P 직송",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("區域網飛傳 WebRTC P2P - 免登入跨螢幕大檔案直連互傳 (網頁版AirDrop) | %s", brandSuffix),
				Description: "免安裝免登入網頁版區域網飛傳與跨平台AirDrop替代工具。支援同網勾選免掃碼自動發現直連、6位配對碼與掃碼互連，原生二進位ArrayBuffer滿速WebRTC引擎與手機熄屏斷點續傳，檔案全程零落盤伺服器且不限大小。",
				Keywords:    "區域網傳檔,網頁版AirDrop,跨螢幕互傳,WebRTC P2P傳檔,手機電腦互傳,零落盤直傳,DropRelay",
				H1:          "區域網飛傳 · WebRTC P2P 免登入跨螢幕極速直傳",
				Summary:     "開啟瀏覽器即可在電腦與手機間點對點滿速互傳超大檔案與截圖，同網勾選免掃碼自動互連，全程零落盤伺服器。",
				SectionH2:   "區域網 P2P 核心優勢",
				Bullets: []string{
					"同網按需勾選免掃碼自動直連，未勾選裝置雙向隱身。",
					"原生 ArrayBuffer 二進位 WebRTC 滿速傳輸，支援手機熄屏暫停與亮屏精確分片續傳。",
				},
				Breadcrumb: "區域網飛傳 P2P",
			},
			"es": {
				Title:       fmt.Sprintf("Transferencia P2P WebRTC en Red Local — Alternativa AirDrop en Navegador | %s", brandSuffix),
				Description: "Transfiere archivos sin límite de tamaño directamente entre PC, Mac, iPhone y Android por Wi-Fi con WebRTC binario nativo, autodescubrimiento LAN opcional sin QR, reanudación tras bloqueo de pantalla móvil y cero almacenamiento en servidor.",
				Keywords:    "transferencia P2P WebRTC,alternativa AirDrop navegador,enviar archivos WiFi PC móvil,Snapdrop alternativa,sin límite tamaño,DropRelay",
				H1:          "Transferencia Directa P2P WebRTC Entre Dispositivos",
				Summary:     "Envía archivos gigantes, texto y capturas directamente de dispositivo a dispositivo sin instalar apps ni guardar un solo byte en el servidor.",
				SectionH2:   "Ventajas P2P",
				Bullets: []string{
					"Autoconexión LAN opcional sin QR ni ID (los dispositivos no marcados permanecen invisibles).",
					"Motor binario ArrayBuffer de máxima velocidad con reanudación automática si se apaga la pantalla del móvil.",
				},
				Breadcrumb: "P2P LAN Directo",
			},
			"fr": {
				Title:       fmt.Sprintf("Transfert P2P WebRTC sur Réseau Local — Alternative AirDrop Web Sans Limite | %s", brandSuffix),
				Description: "Transférez des fichiers de taille illimitée en direct entre PC, Mac, iOS et Android via WebRTC binaire natif : découverte LAN automatique sur option sans QR, reprise après mise en veille mobile et zéro stockage disque sur le serveur.",
				Keywords:    "transfert fichier P2P WebRTC,alternative AirDrop navigateur,partage fichier WiFi PC mobile,Snapdrop alternative,DropRelay",
				H1:          "Transfert Direct P2P WebRTC Multi-Plateforme Sans Stockage Serveur",
				Summary:     "Échangez fichiers volumineux, messages et captures d’écran directement d’appareil à appareil à pleine vitesse Wi-Fi locale.",
				SectionH2:   "Points Clés P2P",
				Bullets: []string{
					"Découverte et connexion P2P automatiques sur option dans le même réseau (appareils décochés invisibles).",
					"Flux binaire ArrayBuffer ultra-rapide et reprise exacte après extinction de l’écran mobile.",
				},
				Breadcrumb: "P2P LAN Direct",
			},
			"de": {
				Title:       fmt.Sprintf("LAN WebRTC P2P Dateitransfer — Browser-AirDrop ohne Größenlimit | %s", brandSuffix),
				Description: "Unbegrenzt große Dateien direkt zwischen Windows, Mac, Linux, iPhone und Android im Browser übertragen: optionale LAN-Auto-Kopplung ohne QR, binäre ArrayBuffer-WebRTC-Engine, Fortsetzung nach Display-Ruhezustand und null Server-Speicherung.",
				Keywords:    "WebRTC P2P Dateitransfer,Browser AirDrop Alternative,Dateien über WLAN senden PC Handy,Snapdrop Alternative,DropRelay",
				H1:          "Direkter LAN-WebRTC-P2P-Dateitransfer Ohne Server-Speicherung",
				Summary:     "Senden Sie beliebig große Dateien, Texte und Screenshots direkt von Gerät zu Gerät in voller lokaler Netzwerkgeschwindigkeit.",
				SectionH2:   "P2P-Highlights",
				Bullets: []string{
					"Optionale automatische LAN-Direktkopplung ohne QR/ID (nicht aktivierte Geräte bleiben unsichtbar).",
					"Binäre ArrayBuffer-WebRTC-Übertragung inklusive automatischer Fortsetzung nach Smartphone-Standby.",
				},
				Breadcrumb: "LAN-P2P-Transfer",
			},
		})

	case "/mcp-hub":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("MCP 智能体接入中心 - Claude/Cursor/Kettu 免密接入文件中转服务 | %s", brandSuffix),
				Description: "原生内置 Streamable HTTP (/mcp)、HTTP+SSE (/mcp/sse) 与本地 CLI Stdio 三模式 Model Context Protocol (MCP) 服务器。一键生成 Claude Desktop、Cursor、Kettu、Cherry Studio 与 Cline 配置 JSON，让 AI 智能体与人类共享 4 位提取码收发文件与阅后即焚文本。",
				Keywords:    "MCP服务器,Model Context Protocol,Streamable HTTP MCP,Claude Desktop MCP配置,Cursor MCP文件传输,Kettu MCP,AI智能体传文件,DropRelay MCP",
				H1:          "AI 智能体三模式原生 MCP 接入中心 (Streamable HTTP · SSE · Stdio)",
				Summary:     "让 Claude、Cursor、Kettu、Cline 与 Cherry Studio 等 AI 客户端直接创建和提取 4 位提取码文件、图片与即焚便签，打通 AI 智能体与跨屏设备的数据交付闭环。",
				SectionH2:   "原生 MCP 协议能力",
				Bullets: []string{
					"三协议端点并存：原生支持 MCP 2025-03-26 / 2024-11-05 Streamable HTTP (/mcp)、传统 SSE (/mcp/sse) 及本地子进程 -mcp-stdio。",
					"公益免密开箱即用与可选 vtk_ 令牌鉴权：一键生成主流 AI IDE / 客户端标准 JSON 配置片段。",
					"内置 7 大标准工具、2 项实时节点资源与 2 套工作流 Prompt，严格隔离远程 local_path 保障主机安全。",
				},
				Breadcrumb: "MCP 智能接入",
			},
			"en": {
				Title:       fmt.Sprintf("Model Context Protocol (MCP) Server Hub — Streamable HTTP, SSE & Stdio for AI Agents | %s", brandSuffix),
				Description: "Connect Claude Desktop, Cursor, Kettu, Cline, and Cherry Studio directly to DropRelay via native Streamable HTTP (/mcp), SSE (/mcp/sse), or CLI Stdio MCP endpoints. Let AI agents upload, peek, extract, and burn 4-digit PIN files and notes.",
				Keywords:    "Model Context Protocol server, Streamable HTTP MCP, file sharing MCP server, Claude Desktop MCP, Cursor MCP server, Kettu MCP, AI agent file relay, DropRelay",
				H1:          "Native Tri-Mode MCP Server Hub for AI Agents",
				Summary:     "Bridge AI coding assistants and human devices through the same 4-digit PIN workflow. Supports MCP 2025-03-26 Streamable HTTP, legacy SSE, and local CLI Stdio with 1-click client JSON config generation.",
				SectionH2:   "MCP Integration Features",
				Bullets: []string{
					"Simultaneous Streamable HTTP (POST/GET/DELETE /mcp), HTTP+SSE (/mcp/sse), and local CLI Stdio (-mcp-stdio) transports.",
					"1-click ready-to-paste JSON configurations for Kettu, Cursor, Claude Desktop, Cherry Studio, and Cline.",
					"7 built-in MCP tools, 2 live node resources, and 2 workflow prompts with strict remote local_path sandboxing.",
				},
				Breadcrumb: "MCP Hub",
			},
			"ja": {
				Title:       fmt.Sprintf("AIエージェント MCP 連携ハブ - Streamable HTTP / SSE / Stdio ネイティブ対応 | %s", brandSuffix),
				Description: "Claude Desktop・Cursor・Kettu・Cline・Cherry Studio から直接4桁コードのファイルや閲覧後消去メモを送受信できるネイティブ Model Context Protocol (MCP) サーバー設定ハブ。",
				Keywords:    "MCPサーバー,Model Context Protocol,Claude Desktop MCP,Cursor MCP,Streamable HTTP,AI ファイル共有,DropRelay",
				H1:          "AI エージェント向け 3 モード MCP 連携ハブ",
				Summary:     "Streamable HTTP (/mcp)・SSE (/mcp/sse)・CLI Stdio の3方式に対応し、ワンクリックで主要AIクライアント用JSON設定を生成します。",
				SectionH2:   "MCP 主な機能",
				Bullets: []string{
					"MCP 2025-03-26 / 2024-11-05 自動ネゴシエーション対応の Streamable HTTP・SSE・Stdio 搭載。",
					"7つの標準ツールとワンクリック設定JSON生成でAIと人間の4桁コード受け渡しを統合。",
				},
				Breadcrumb: "MCP 連携ハブ",
			},
			"ko": {
				Title:       fmt.Sprintf("AI 에이전트 MCP 연동 허브 - Streamable HTTP · SSE · Stdio 지원 | %s", brandSuffix),
				Description: "Claude Desktop, Cursor, Kettu, Cline, Cherry Studio용 표준 Model Context Protocol(MCP) 설정 JSON을 원클릭 생성하세요. AI 에이전트가 4자리 추출 코드로 파일과 보안 메모를 직접 주고받을 수 있습니다.",
				Keywords:    "MCP 서버,Model Context Protocol,Claude MCP,Cursor MCP,AI 파일 전송,Streamable HTTP MCP,DropRelay",
				H1:          "AI 에이전트용 3모드 네이티브 MCP 연동 허브",
				Summary:     "Streamable HTTP(/mcp), SSE(/mcp/sse), 로컬 CLI Stdio를 모두 내장하여 AI 클라이언트와 브라우저 간 4자리 코드 워크플로를 연결합니다.",
				SectionH2:   "MCP 핵심 기능",
				Bullets: []string{
					"Kettu, Cursor, Claude Desktop, Cherry Studio, Cline 설정 JSON 원클릭 생성.",
					"7개 내장 도구와 원격 local_path 차단 보안 샌드박스 제공.",
				},
				Breadcrumb: "MCP 허브",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("MCP 智慧體接入中心 - Claude/Cursor/Kettu 免密接入檔案中轉服務 | %s", brandSuffix),
				Description: "原生內建 Streamable HTTP (/mcp)、HTTP+SSE 與 CLI Stdio 三模式 Model Context Protocol (MCP) 伺服器，一鍵產生 Claude、Cursor、Kettu、Cherry Studio 與 Cline 設定 JSON。",
				Keywords:    "MCP伺服器,Model Context Protocol,Streamable HTTP,Claude MCP,Cursor MCP,DropRelay",
				H1:          "AI 智慧體三模式原生 MCP 接入中心",
				Summary:     "讓 AI 客戶端直接透過 4 位提取碼收發檔案與閱後即焚便籤，一鍵複製主流 AI 工具標準 JSON 設定。",
				SectionH2:   "原生 MCP 能力",
				Bullets: []string{
					"同時支援 Streamable HTTP、SSE 與本機 CLI Stdio 三種傳輸協定。",
					"內建 7 大工具並支援免密公益開放或 vtk_ 權杖驗證。",
				},
				Breadcrumb: "MCP 智慧接入",
			},
			"es": {
				Title:       fmt.Sprintf("Centro MCP para Agentes IA — Servidor Model Context Protocol (HTTP, SSE y Stdio) | %s", brandSuffix),
				Description: "Conecta Claude Desktop, Cursor, Kettu, Cline y Cherry Studio mediante endpoints nativos MCP Streamable HTTP (/mcp), SSE y CLI Stdio para enviar y extraer archivos con PIN de 4 dígitos.",
				Keywords:    "servidor MCP,Model Context Protocol,Streamable HTTP MCP,Claude Desktop MCP,Cursor MCP,DropRelay",
				H1:          "Centro Nativo MCP de Triple Modo para Agentes de IA",
				Summary:     "Genera en un clic la configuración JSON para conectar asistentes de IA al flujo de transferencia por PIN de 4 dígitos.",
				SectionH2:   "Capacidades MCP",
				Bullets: []string{
					"Soporte nativo Streamable HTTP (/mcp), SSE (/mcp/sse) y CLI Stdio con 7 herramientas integradas.",
				},
				Breadcrumb: "Centro MCP",
			},
			"fr": {
				Title:       fmt.Sprintf("Hub Serveur MCP pour Agents IA — Streamable HTTP, SSE & Stdio Natifs | %s", brandSuffix),
				Description: "Connectez Claude Desktop, Cursor, Kettu, Cline et Cherry Studio via Model Context Protocol (Streamable HTTP /mcp, SSE et CLI Stdio) pour partager fichiers et notes par code PIN à 4 chiffres.",
				Keywords:    "serveur MCP,Model Context Protocol,Streamable HTTP MCP,Claude MCP,Cursor MCP,DropRelay",
				H1:          "Hub d’Intégration MCP Tri-Mode pour Agents IA",
				Summary:     "Générez en un clic la configuration JSON standard permettant à vos agents IA d’envoyer et d’extraire des éléments via PIN à 4 chiffres.",
				SectionH2:   "Fonctionnalités MCP",
				Bullets: []string{
					"Endpoints Streamable HTTP, SSE et CLI Stdio intégrés avec 7 outils MCP prêts à l’emploi.",
				},
				Breadcrumb: "Hub MCP",
			},
			"de": {
				Title:       fmt.Sprintf("KI-Agenten MCP-Server-Hub — Natives Streamable HTTP, SSE & CLI Stdio | %s", brandSuffix),
				Description: "Verbinden Sie Claude Desktop, Cursor, Kettu, Cline und Cherry Studio per Model Context Protocol (/mcp Streamable HTTP, SSE & Stdio) direkt mit dem 4-stelligen PIN-Datei- und Text-Relay.",
				Keywords:    "MCP Server,Model Context Protocol,Streamable HTTP MCP,Claude Desktop MCP,Cursor MCP,DropRelay",
				H1:          "Nativer Tri-Mode-MCP-Hub für KI-Agenten",
				Summary:     "1-Klick-JSON-Konfigurationen für führende KI-Clients mit 7 integrierten MCP-Tools für Datei- und Einmal-Text-Transfers.",
				SectionH2:   "MCP-Funktionen",
				Bullets: []string{
					"Gleichzeitige Unterstützung von Streamable HTTP (/mcp), SSE (/mcp/sse) und lokalem CLI Stdio.",
				},
				Breadcrumb: "MCP-Hub",
			},
		})

	case "/feedback":
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("游客反馈与功能建议墙 - 社区共建与官方采纳回复 | %s", brandSuffix),
				Description: "免登录提交 DropRelay 功能许愿、Bug 问题反馈与体验优化建议。自动隐私脱敏隔离游客 IP 与联系方式，支持本机回执进度追踪、筛选「已采纳」方案与查看管理员官方回复。",
				Keywords:    "DropRelay反馈,功能建议,问题反馈,开源文件中转社区,游客留言板",
				H1:          "游客反馈与功能建议墙 · 隐私脱敏社区共建",
				Summary:     "无需注册即可提出功能需求或体验反馈，所有公开展示自动剥离访客 IP 与私密联系方式，可实时追踪管理员官方回复与采纳状态。",
				SectionH2:   "反馈共建机制",
				Bullets: []string{
					"免登录极速提交功能许愿、Bug 报告与体验打磨建议，本机自动保存回执编号。",
					"公开列表严格脱敏隐藏联系方式与来源 IP，支持按「已采纳 / 已回复」筛选。",
				},
				Breadcrumb: "游客反馈建议",
			},
			"en": {
				Title:       fmt.Sprintf("Community Feedback & Feature Requests — Adopted Roadmap & Official Replies | %s", brandSuffix),
				Description: "Submit feature requests, bug reports, and UX suggestions for DropRelay without creating an account. Privacy-first public board stripping visitor IPs and private contact info, with official replies and adopted badges.",
				Keywords:    "DropRelay feedback, feature requests, bug report, community roadmap, open source file relay",
				H1:          "Community Feedback & Feature Suggestions Board",
				Summary:     "Share ideas and report issues with zero login required. Private contact handles are visible strictly to administrators while official replies and adopted features are tracked transparently.",
				SectionH2:   "How Community Feedback Works",
				Bullets: []string{
					"Zero-login submission across Feature Requests, Bug Reports, and UX Polish with local receipt tracking.",
					"Strict privacy redaction of client IPs and optional contact details on the public wall.",
				},
				Breadcrumb: "Community Feedback",
			},
			"ja": {
				Title:       fmt.Sprintf("フィードバック＆機能リクエスト掲示板 - 公式回答・採用ステータス | %s", brandSuffix),
				Description: "ログイン不要で機能要望や不具合報告を投稿できるコミュニティボード。IPや連絡先は非公開で保護され、公式返信や採用状況をリアルタイムに確認できます。",
				Keywords:    "フィードバック,機能要望,不具合報告,コミュニティ掲示板,DropRelay",
				H1:          "ゲストフィードバック＆機能提案ボード",
				Summary:     "登録不要で機能リクエストや改善提案を送信でき、管理者の公式回答と採用状況を確認できます。",
				SectionH2:   "フィードバック機能",
				Bullets: []string{"連絡先とIPを完全非公開保護したまま機能提案・バグ報告・採用追跡が可能。"},
				Breadcrumb: "フィードバック",
			},
			"ko": {
				Title:       fmt.Sprintf("커뮤니티 피드백 및 기능 제안 보드 - 공식 답변 & 채택 현황 | %s", brandSuffix),
				Description: "로그인 없이 기능 제안, 버그 제보 및 개선 의견을 남기세요. 방문자 IP와 비공개 연락처는 철저히 마스킹되며 관리자 공식 답변과 채택 여부를 확인할 수 있습니다.",
				Keywords:    "피드백 보드,기능 제안,버그 제보,커뮤니티 로드맵,DropRelay",
				H1:          "방문자 피드백 및 기능 제안 커뮤니티 보드",
				Summary:     "계정 없이 자유롭게 의견을 제안하고 공식 답변 및 채택 현황을 투명하게 확인하세요.",
				SectionH2:   "피드백 안내",
				Bullets: []string{"개인 연락처 및 IP 비공개 보호, 로컬 접수 내역 및 채택 상태 필터 지원."},
				Breadcrumb: "피드백 보드",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("遊客回饋與功能建議牆 - 社群共建與官方採納回覆 | %s", brandSuffix),
				Description: "免登入提交功能許願、問題回報與體驗優化建議。自動隱私脫敏隔離訪客 IP 與聯絡方式，支援本機回執追蹤與查看官方採納回覆。",
				Keywords:    "功能建議,問題回饋,社群共建,DropRelay",
				H1:          "遊客回饋與功能建議牆 · 隱私脫敏社群共建",
				Summary:     "無需註冊即可提交建議或錯誤回報，嚴格保護私密聯絡資訊並公開透明展示官方採納進度。",
				SectionH2:   "回饋機制",
				Bullets: []string{"免登入提交建議、公開列表嚴格脫敏、支援篩選已採納與官方回覆。"},
				Breadcrumb: "遊客回饋建議",
			},
			"es": {
				Title:       fmt.Sprintf("Sugerencias y Comentarios de la Comunidad — Respuestas Oficiales | %s", brandSuffix),
				Description: "Envía ideas de funciones y reportes de errores sin registro. Protección total de IP y contacto privado con seguimiento de propuestas adoptadas.",
				Keywords:    "sugerencias,comentarios,reportar error,comunidad DropRelay",
				H1:          "Muro Comunitario de Sugerencias y Comentarios",
				Summary:     "Propón mejoras y consulta las funciones adoptadas sin necesidad de cuenta y con privacidad garantizada.",
				SectionH2:   "Participación",
				Bullets: []string{"Envío sin cuenta, ocultación estricta de contacto privado y filtro de ideas adoptadas."},
				Breadcrumb: "Sugerencias",
			},
			"fr": {
				Title:       fmt.Sprintf("Retours & Suggestions de la Communauté — Fonctionnalités Adoptées | %s", brandSuffix),
				Description: "Proposez des fonctionnalités et signalez des bugs sans inscription. Anonymisation stricte des IP et coordonnées privées avec suivi des réponses officielles.",
				Keywords:    "suggestions,retours utilisateurs,signaler un bug,communauté DropRelay",
				H1:          "Mur Communautaire de Retours et Suggestions",
				Summary:     "Partagez vos idées d’amélioration sans compte avec protection de la vie privée et suivi des propositions adoptées.",
				SectionH2:   "Fonctionnement",
				Bullets: []string{"Soumission sans inscription, coordonnées privées masquées et suivi des réponses officielles."},
				Breadcrumb: "Suggestions",
			},
			"de": {
				Title:       fmt.Sprintf("Community-Feedback & Funktionsvorschläge — Offizielle Antworten | %s", brandSuffix),
				Description: "Funktionswünsche und Fehlerberichte ohne Login einreichen – mit strengem Datenschutz für IP/Kontaktdaten sowie Status-Tracking angenommener Vorschläge.",
				Keywords:    "Feedback,Funktionsvorschläge,Bug melden,DropRelay Community",
				H1:          "Gäste-Feedback & Funktionsvorschläge",
				Summary:     "Reichen Sie Ideen und Fehlermeldungen ohne Registrierung ein und verfolgen Sie angenommene Community-Vorschläge.",
				SectionH2:   "Überblick",
				Bullets: []string{"Anonyme Einreichung ohne Konto, geschützte Kontaktdaten und Filter für angenommene Ideen."},
				Breadcrumb: "Feedback",
			},
		})

	default: // "/" canonical homepage covering the full DropRelay suite
		return localizeRouteCopy(lang, map[string]seoRouteCopy{
			"zh-CN": {
				Title:       fmt.Sprintf("%s - 免登录2GB文件中转站 · 阅后即焚文本贴图 · 局域网P2P飞传与MCP服务", brand),
				Description: "DropRelay 是免注册免登录的在线大文件临时中转站与跨屏互传中心：支持单文件2GB分片断点续传、文件夹ZIP打包、Ctrl+V剪贴板贴图画廊、字节保真阅后即焚文本、网页版AirDrop局域网WebRTC P2P零落盘直传，以及AI智能体原生MCP接入，4位提取码直达，到期物理零覆写销毁。",
				Keywords:    "DropRelay,文件中转站,临时网盘,免登录传文件,局域网飞传,网页版AirDrop,WebRTC P2P,阅后即焚,剪贴板贴图,4位提取码,分片断点续传,MCP服务器",
				H1:          fmt.Sprintf("%s · 免登录临时文件 / 图片 / 文本即焚中转与局域网 P2P 飞传中心", brand),
				Summary:     "集 2GB 分片断点续传临时网盘、Ctrl+V 截图阅后自毁画廊、原始字节流阅后即焚便签、局域网 WebRTC P2P 跨屏零落盘直传与三模式 AI MCP 服务于一体，浏览器、手机与 AI 智能体共享 4 位提取码极简工作流。",
				SectionH2:   "六大免登录核心工作台",
				Bullets: []string{
					"文件中转站 (/pan)：不限文件格式，默认单文件 2 GB / 批次 6 GB，内置 8 MB 分片断点续传、文件夹拖拽、选择性 ZIP 打包与最长 7 天自动物理销毁。",
					"局域网飞传 (/p2p)：同网按需勾选免扫码自动发现直连，原生二进制 ArrayBuffer 满速 WebRTC 引擎 + 手机熄屏精确分片续传，全程零落盘服务器。",
					"贴图画廊 (/img) 与即焚文本 (/txt)：支持 Ctrl+V 粘贴截图一次性浏览租约保护、密码凭据 100% 字节保真暂存与两阶段防爬虫误焚预检。",
					"AI 智能体三模式 MCP (/mcp-hub)：原生提供 Streamable HTTP (/mcp)、SSE 与 CLI Stdio 接入，一键生成 Kettu、Cursor、Claude Desktop 配置。",
				},
				Breadcrumb: "首页",
			},
			"en": {
				Title:       fmt.Sprintf("%s — Free 2GB Temporary File Relay, Burn-After-Read Notes, LAN WebRTC P2P & MCP Server", brand),
				Description: "Zero-login temporary file, image & burn-after-read text relay plus browser-based LAN WebRTC P2P transfer hub and tri-mode AI MCP server. Supports 2GB chunked resumable uploads, 4-digit extraction PINs, QR sharing, up to 7-day TTL, and physical zero-overwrite erasure.",
				Keywords:    "DropRelay, temporary file sharing, anonymous file upload 2GB, burn after read, LAN WebRTC P2P file transfer, browser AirDrop, paste screenshot gallery, Model Context Protocol MCP server, self-hosted file relay",
				H1:          fmt.Sprintf("%s — Zero-Login Temporary File, Image & Text Relay + LAN WebRTC P2P Hub", brand),
				Summary:     "An all-in-one privacy-first relay workspace combining 2 GB resumable file drops, Ctrl+V burn-after-view image galleries, byte-exact self-destructing secret notes, zero-disk LAN WebRTC P2P transfers, and native Streamable HTTP / SSE / Stdio MCP endpoints around a 4-digit PIN workflow.",
				SectionH2:   "Six Zero-Login Modules in One Workspace",
				Bullets: []string{
					"2GB File Relay (/pan): Any file format, whole-folder uploads, 8 MB weak-network resumable chunks, SHA-256 verification, selective ZIP download, and up to 7-day physical zero-overwrite expiry.",
					"LAN WebRTC P2P Drop (/p2p): Opt-in zero-QR LAN auto-discovery & pairing, native binary ArrayBuffer wire-speed streaming, mobile screen-off chunk resume, and zero server disk footprint.",
					"Screenshot Gallery (/img) & Secret Notes (/txt): Ctrl+V clipboard paste with one-time viewing leases, byte-exact credential scratchpad, and two-phase anti-crawler Peek → Extract protection.",
					"Tri-Mode AI MCP Server (/mcp-hub): Native Streamable HTTP (/mcp), SSE, and CLI Stdio endpoints with 1-click JSON configs for Claude Desktop, Cursor, Kettu, Cline, and Cherry Studio.",
				},
				Breadcrumb: "Home",
			},
			"ja": {
				Title:       fmt.Sprintf("%s - ログイン不要 2GB一時ファイル中継・閲覧後消去メモ・LAN WebRTC P2P直送＆MCPサーバー", brand),
				Description: "登録不要で使える一時ファイル・画像・閲覧後消去テキスト共有＆LAN内WebRTC P2P高速転送プラットフォーム。最大2GB分割レジューム転送、4桁受取コード、Ctrl+Vスクショ共有、スマホ画面消灯レジューム、AIエージェント向けMCP連携に完全対応。",
				Keywords:    "DropRelay,一時ファイル転送,ログイン不要 ファイル共有,閲覧後消去,WebRTC P2P 転送,ブラウザ AirDrop,スクショ共有,MCPサーバー",
				H1:          fmt.Sprintf("%s · ログイン不要の一時ファイル / 画像 / テキスト中継＆LAN P2P直送ハブ", brand),
				Summary:     "2GB分割レジューム対応の一時ファイル中継、Ctrl+V画像ギャラリー、閲覧後即消去テキストメモ、サーバー保存ゼロのLAN WebRTC P2P直送、AI向け3モードMCPを1つに統合。",
				SectionH2:   "主要モジュール一覧",
				Bullets: []string{
					"ファイル中継 (/pan)：形式無制限・最大2GB分割レジューム・フォルダ一括送信・4桁受取コード・最大7日間自動物理消去。",
					"LAN P2P直送 (/p2p)：同一LANオン端末のQR不要自動直結、バイナリArrayBuffer高速WebRTC転送、スマホ画面消灯からの自動再開。",
					"画像ギャラリー (/img)・テキスト中継 (/txt)・AI MCP連携 (/mcp-hub) をワンストップで提供。",
				},
				Breadcrumb: "ホーム",
			},
			"ko": {
				Title:       fmt.Sprintf("%s - 비로그인 2GB 임시 파일 릴레이 · 읽은 후 파기 메모 · LAN WebRTC P2P 직송 & MCP 서버", brand),
				Description: "회원가입 없이 이용하는 2GB 분할 이어올리기 임시 파일 공유, Ctrl+V 스크린샷 갤러리, 읽은 후 즉시 파기 텍스트 메모, 서버 무저장 LAN WebRTC P2P 초고속 직송 및 AI 에이전트용 MCP 통합 플랫폼.",
				Keywords:    "DropRelay,임시 파일 공유,비로그인 대용량 파일 전송,읽은 후 삭제,WebRTC P2P 파일 전송,웹 에어드랍,MCP 서버",
				H1:          fmt.Sprintf("%s · 비로그인 임시 파일 / 이미지 / 텍스트 릴레이 & LAN P2P 허브", brand),
				Summary:     "4자리 추출 코드 하나로 PC, 스마트폰, AI 에이전트 간 대용량 파일과 보안 메모를 안전하게 중계하고 만료 시 물리적으로 완전 파기합니다.",
				SectionH2:   "통합 워크스페이스 주요 기능",
				Bullets: []string{
					"2GB 파일 릴레이 (/pan): 모든 파일 형식, 8MB 청크 이어올리기, 폴더 업로드 및 선택적 ZIP 다운로드.",
					"LAN P2P 직송 (/p2p): 동일 네트워크 선택형 무QR 자동 직결, 바이너리 WebRTC 풀스피드 전송 및 모바일 화면 꺼짐 자동 이어전송.",
					"스크린샷 갤러리 (/img), 일회용 보안 메모 (/txt), AI 에이전트 MCP 허브 (/mcp-hub) 기본 내장.",
				},
				Breadcrumb: "홈",
			},
			"zh-TW": {
				Title:       fmt.Sprintf("%s - 免登入2GB檔案中轉站 · 閱後即焚文字貼圖 · 區域網P2P飛傳與MCP服務", brand),
				Description: "免註冊免登入線上大檔案臨時中轉站與跨螢幕互傳中心：支援單檔2GB分片斷點續傳、資料夾ZIP打包、Ctrl+V貼圖畫廊、閱後即焚文字、網頁版AirDrop區域網WebRTC P2P零落盤直傳與AI智慧體MCP接入。",
				Keywords:    "DropRelay,檔案中轉站,免登入傳檔,區域網飛傳,網頁版AirDrop,WebRTC P2P,閱後即焚,4位提取碼,MCP伺服器",
				H1:          fmt.Sprintf("%s · 免登入臨時檔案 / 圖片 / 文字即焚中轉與區域網 P2P 飛傳中心", brand),
				Summary:     "結合 2GB 分片斷點續傳、剪貼簿貼圖閱後自毀畫廊、位元組級閱後即焚便籤、區域網 WebRTC P2P 零落盤直傳與三模式 AI MCP 服務。",
				SectionH2:   "核心功能模組",
				Bullets: []string{
					"檔案中轉站 (/pan)：不限格式單檔 2 GB 斷點續傳、4 位提取碼分享與最長 7 天自動物理抹除。",
					"區域網飛傳 (/p2p)：同網勾選免掃碼自動直連、原生 ArrayBuffer 二進位 WebRTC 引擎與手機熄屏自動續傳。",
					"貼圖畫廊 (/img)、即焚文字 (/txt) 與 AI 智慧體 MCP 接入 (/mcp-hub) 全方位跨端協同。",
				},
				Breadcrumb: "首頁",
			},
			"es": {
				Title:       fmt.Sprintf("%s — Relé Temporal de Archivos 2GB, Notas Autodestructibles, P2P WebRTC LAN y Servidor MCP", brand),
				Description: "Plataforma gratuita sin registro para enviar archivos de hasta 2GB con subida reanudable, galerías de capturas Ctrl+V, notas autodestructibles, transferencia directa P2P WebRTC en red local sin disco y servidor MCP para agentes de IA.",
				Keywords:    "DropRelay,transferencia temporal de archivos,compartir archivos 2GB gratis,notas autodestructibles,P2P WebRTC LAN,AirDrop navegador,servidor MCP",
				H1:          fmt.Sprintf("%s — Transferencia Temporal 2GB, Notas Autodestructibles y P2P WebRTC LAN", brand),
				Summary:     "Comparte archivos grandes, imágenes y credenciales mediante un código PIN de 4 dígitos o transfiere directamente por Wi-Fi vía WebRTC P2P sin guardar datos en el servidor.",
				SectionH2:   "Módulos Principales",
				Bullets: []string{
					"Relé de Archivos 2 GB (/pan) con subida fragmentada reanudable de 8 MB, carpetas completas y borrado físico hasta 7 días.",
					"P2P LAN WebRTC (/p2p) con autoconexión opcional sin QR, motor binario ArrayBuffer y reanudación tras bloqueo móvil.",
					"Galería Ctrl+V (/img), Notas Autodestructibles (/txt) y Hub MCP (/mcp-hub) para agentes de IA.",
				},
				Breadcrumb: "Inicio",
			},
			"fr": {
				Title:       fmt.Sprintf("%s — Relais Temporaire de Fichiers 2 Go, Notes Lecture Unique, P2P WebRTC LAN & Serveur MCP", brand),
				Description: "Station gratuite sans inscription combinant transfert temporaire de fichiers 2 Go avec reprise, galerie de captures Ctrl+V, notes autodestructibles, transfert direct P2P WebRTC sur réseau local sans stockage serveur et serveur MCP pour agents IA.",
				Keywords:    "DropRelay,transfert fichier temporaire 2 Go,partage sans compte,note autodestructible,P2P WebRTC LAN,alternative AirDrop web,serveur MCP",
				H1:          fmt.Sprintf("%s — Relais Temporaire 2 Go, Notes Secrètes & Transfert Direct P2P WebRTC", brand),
				Summary:     "Échangez fichiers lourds, captures et secrets via un code PIN à 4 chiffres ou en P2P WebRTC direct entre PC, mobile et agents IA.",
				SectionH2:   "Espaces de Travail Intégrés",
				Bullets: []string{
					"Relais Fichiers 2 Go (/pan) avec reprise sur coupure 8 Mo, dossiers ZIP et effacement physique jusqu’à 7 jours.",
					"Transfert P2P LAN (/p2p) sans QR sur option, flux binaire ArrayBuffer et reprise après veille mobile.",
					"Galerie Ctrl+V (/img), Notes à Lecture Unique (/txt) et Hub MCP (/mcp-hub) pour Claude, Cursor et Kettu.",
				},
				Breadcrumb: "Accueil",
			},
			"de": {
				Title:       fmt.Sprintf("%s — Kostenloser 2-GB-Datei-Relay, Einmal-Notizen, LAN-WebRTC-P2P & KI-MCP-Server", brand),
				Description: "Temporärer Datei-, Bild- und Einmal-Text-Transfer ohne Registrierung plus direkter LAN-WebRTC-P2P-Dateiaustausch und nativer Model Context Protocol (MCP) Server: 2-GB-Wiederaufnahme-Upload, 4-stellige PIN und physische Löschung nach bis zu 7 Tagen.",
				Keywords:    "DropRelay,temporärer Dateitransfer 2GB,Dateien teilen ohne Login,Einmal-Notiz,WebRTC P2P Dateitransfer,Browser AirDrop,MCP Server",
				H1:          fmt.Sprintf("%s — Temporärer 2-GB-Datei-, Bild- & Text-Relay + LAN-WebRTC-P2P-Hub", brand),
				Summary:     "Teilen Sie große Dateien, Screenshots und Zugangsdaten ohne Konto per 4-stelliger PIN oder direkt von Gerät zu Gerät per WebRTC-P2P inklusive nativer KI-MCP-Anbindung.",
				SectionH2:   "Sechs Integrierte Module",
				Bullets: []string{
					"2-GB-Datei-Relay (/pan) mit 8-MB-Chunk-Wiederaufnahme, Ordner-Upload, ZIP-Download und sicherer Null-Überschreibung.",
					"LAN-WebRTC-P2P (/p2p) mit optionaler Auto-Kopplung ohne QR, binärer ArrayBuffer-Engine und Smartphone-Standby-Fortsetzung.",
					"Screenshot-Galerie (/img), Einmal-Textnotizen (/txt) und Tri-Mode-KI-MCP-Hub (/mcp-hub).",
				},
				Breadcrumb: "Startseite",
			},
		})
	}
}

func localizeRouteCopy(lang string, table map[string]seoRouteCopy) seoRouteCopy {
	if c, ok := table[lang]; ok {
		return c
	}
	if c, ok := table["en"]; ok {
		return c
	}
	return table["zh-CN"]
}

func buildRouteURLWithLang(origin, routePath, lang string) string {
	base := origin + routePath
	if lang == "" {
		return base
	}
	return base + "?lang=" + url.QueryEscape(lang)
}

// buildSEOJSONLD constructs valid Schema.org @graph JSON-LD (WebSite + WebApplication + BreadcrumbList).
// Follows current Google & Schema.org guidelines (no deprecated HowTo or restricted commercial FAQPage).
func buildSEOJSONLD(origin, canonicalPath, canonicalURL, lang, brand string, copyData seoRouteCopy) string {
	homeCopy := buildSEORouteCopy("/", lang, brand)
	breadcrumbs := []map[string]any{
		{
			"@type":    "ListItem",
			"position": 1,
			"name":     homeCopy.Breadcrumb,
			"item":     origin + "/",
		},
	}
	if canonicalPath != "/" {
		breadcrumbs = append(breadcrumbs, map[string]any{
			"@type":    "ListItem",
			"position": 2,
			"name":     copyData.Breadcrumb,
			"item":     origin + canonicalPath,
		})
	}

	graph := []map[string]any{
		{
			"@type":       "WebSite",
			"@id":         origin + "/#website",
			"url":         origin + "/",
			"name":        brand,
			"alternateName": "DropRelay",
			"description": homeCopy.Description,
			"inLanguage":  seoSupportedLangs,
		},
		{
			"@type":               "WebApplication",
			"@id":                 origin + canonicalPath + "#webapp",
			"name":                copyData.H1,
			"url":                 canonicalURL,
			"description":         copyData.Description,
			"inLanguage":          lang,
			"applicationCategory": "UtilitiesApplication",
			"applicationSubCategory": "File Transfer & Encrypted Ephemeral Relay",
			"operatingSystem":     "Web, Windows, macOS, Linux, iOS, Android",
			"isAccessibleForFree": true,
			"image":               origin + "/og-image.png",
			"screenshot":          origin + "/og-image.png",
			"featureList":         copyData.Bullets,
			"offers": map[string]any{
				"@type":         "Offer",
				"price":         "0",
				"priceCurrency": "USD",
				"availability":  "https://schema.org/InStock",
			},
			"isPartOf": map[string]any{
				"@id": origin + "/#website",
			},
		},
		{
			"@type":           "BreadcrumbList",
			"@id":             origin + canonicalPath + "#breadcrumb",
			"itemListElement": breadcrumbs,
		},
	}

	payload := map[string]any{
		"@context": "https://schema.org",
		"@graph":   graph,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	// Prevent "</script>" breakout inside JSON-LD
	return strings.ReplaceAll(string(raw), "</", `<\/`)
}

// buildSEOHeadTags renders canonical, robots, hreflang (8 locales + x-default), OpenGraph, Twitter Card, PWA manifest & JSON-LD tags.
func (s *Server) buildSEOHeadTags(r *http.Request, lang, explicitLang, brand string, copyData seoRouteCopy) (headHTML string, robotsDirective string) {
	origin := s.resolvePublicOrigin(r)
	canonicalPath := canonicalRouteForPath(r.URL.Path)

	isEphemeral := hasEphemeralShareParams(r.URL.Query())
	isLegacyAlias := r.URL.Path == "/qq"

	switch {
	case isEphemeral:
		robotsDirective = "noindex, nofollow, noarchive"
	case isLegacyAlias:
		robotsDirective = "noindex, follow"
	default:
		robotsDirective = "index, follow, max-image-preview:large, max-snippet:-1, max-video-preview:-1"
	}

	canonicalURL := origin + canonicalPath
	if explicitLang != "" && !isEphemeral && !isLegacyAlias {
		canonicalURL = buildRouteURLWithLang(origin, canonicalPath, explicitLang)
	}

	ogImageURL := origin + "/og-image.png"
	ogLocale := seoOGLocaleMap[lang]
	if ogLocale == "" {
		ogLocale = "zh_CN"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "  <title>%s</title>\n", html.EscapeString(copyData.Title))
	fmt.Fprintf(&b, "  <meta name=\"description\" content=\"%s\">\n", html.EscapeString(copyData.Description))
	fmt.Fprintf(&b, "  <meta name=\"keywords\" content=\"%s\">\n", html.EscapeString(copyData.Keywords))
	fmt.Fprintf(&b, "  <meta name=\"robots\" content=\"%s\">\n", html.EscapeString(robotsDirective))
	fmt.Fprintf(&b, "  <meta name=\"application-name\" content=\"%s\">\n", html.EscapeString(brand))
	fmt.Fprintf(&b, "  <meta name=\"apple-mobile-web-app-capable\" content=\"yes\">\n")
	fmt.Fprintf(&b, "  <meta name=\"apple-mobile-web-app-title\" content=\"%s\">\n", html.EscapeString(brand))
	fmt.Fprintf(&b, "  <meta name=\"theme-color\" media=\"(prefers-color-scheme: light)\" content=\"#f4f7fb\">\n")
	fmt.Fprintf(&b, "  <meta name=\"theme-color\" media=\"(prefers-color-scheme: dark)\" content=\"#0a0f1c\">\n")
	fmt.Fprintf(&b, "  <link rel=\"canonical\" href=\"%s\">\n", html.EscapeString(canonicalURL))

	// Bidirectional 8-language hreflang + x-default cluster
	fmt.Fprintf(&b, "  <link rel=\"alternate\" hreflang=\"x-default\" href=\"%s\">\n", html.EscapeString(origin+canonicalPath))
	for _, code := range seoSupportedLangs {
		altURL := buildRouteURLWithLang(origin, canonicalPath, code)
		fmt.Fprintf(&b, "  <link rel=\"alternate\" hreflang=\"%s\" href=\"%s\">\n", html.EscapeString(code), html.EscapeString(altURL))
	}

	// Open Graph metadata
	fmt.Fprintf(&b, "  <meta property=\"og:type\" content=\"website\">\n")
	fmt.Fprintf(&b, "  <meta property=\"og:site_name\" content=\"%s\">\n", html.EscapeString(brand))
	fmt.Fprintf(&b, "  <meta property=\"og:title\" content=\"%s\">\n", html.EscapeString(copyData.Title))
	fmt.Fprintf(&b, "  <meta property=\"og:description\" content=\"%s\">\n", html.EscapeString(copyData.Description))
	fmt.Fprintf(&b, "  <meta property=\"og:url\" content=\"%s\">\n", html.EscapeString(canonicalURL))
	fmt.Fprintf(&b, "  <meta property=\"og:locale\" content=\"%s\">\n", html.EscapeString(ogLocale))
	for _, code := range seoSupportedLangs {
		if code == lang {
			continue
		}
		if altLoc := seoOGLocaleMap[code]; altLoc != "" {
			fmt.Fprintf(&b, "  <meta property=\"og:locale:alternate\" content=\"%s\">\n", html.EscapeString(altLoc))
		}
	}
	fmt.Fprintf(&b, "  <meta property=\"og:image\" content=\"%s\">\n", html.EscapeString(ogImageURL))
	fmt.Fprintf(&b, "  <meta property=\"og:image:type\" content=\"image/png\">\n")
	fmt.Fprintf(&b, "  <meta property=\"og:image:width\" content=\"1200\">\n")
	fmt.Fprintf(&b, "  <meta property=\"og:image:height\" content=\"630\">\n")
	fmt.Fprintf(&b, "  <meta property=\"og:image:alt\" content=\"%s\">\n", html.EscapeString(copyData.H1))

	// Twitter / X Summary Large Image Card
	fmt.Fprintf(&b, "  <meta name=\"twitter:card\" content=\"summary_large_image\">\n")
	fmt.Fprintf(&b, "  <meta name=\"twitter:title\" content=\"%s\">\n", html.EscapeString(copyData.Title))
	fmt.Fprintf(&b, "  <meta name=\"twitter:description\" content=\"%s\">\n", html.EscapeString(copyData.Description))
	fmt.Fprintf(&b, "  <meta name=\"twitter:image\" content=\"%s\">\n", html.EscapeString(ogImageURL))
	fmt.Fprintf(&b, "  <meta name=\"twitter:image:alt\" content=\"%s\">\n", html.EscapeString(copyData.H1))

	// Icons, PWA Manifest & AI/GEO llms.txt discovery link
	fmt.Fprintf(&b, "  <link rel=\"icon\" type=\"image/svg+xml\" href=\"/favicon.svg\">\n")
	fmt.Fprintf(&b, "  <link rel=\"apple-touch-icon\" sizes=\"180x180\" href=\"/apple-touch-icon.png\">\n")
	fmt.Fprintf(&b, "  <link rel=\"manifest\" href=\"/manifest.webmanifest\">\n")
	fmt.Fprintf(&b, "  <link rel=\"alternate\" type=\"text/markdown\" title=\"LLMs Context\" href=\"/llms.txt\">")

	// Schema.org JSON-LD @graph
	jsonLD := buildSEOJSONLD(origin, canonicalPath, canonicalURL, lang, brand, copyData)
	fmt.Fprintf(&b, "\n  <script type=\"application/ld+json\" id=\"viSeoJsonLd\">%s</script>", jsonLD)

	return b.String(), robotsDirective
}

// Keep the route heading visible while the app loads. The extended overview is a fallback for non-JS visitors.
func buildSEOSSRMainArticle(canonicalPath, lang string, copyData seoRouteCopy) string {
	var b strings.Builder
	b.WriteString(`<article class="card seo-ssr-shell" id="seoSsrContent" data-no-i18n="1">`)
	fmt.Fprintf(&b, `<h1 class="seo-ssr-title">%s</h1>`, html.EscapeString(copyData.H1))
	b.WriteString(`<noscript>`)
	fmt.Fprintf(&b, `<p class="seo-ssr-summary">%s</p>`, html.EscapeString(copyData.Summary))
	if len(copyData.Bullets) > 0 {
		fmt.Fprintf(&b, `<h2 class="seo-ssr-h2">%s</h2><ul class="seo-ssr-list">`, html.EscapeString(copyData.SectionH2))
		for _, item := range copyData.Bullets {
			fmt.Fprintf(&b, `<li>%s</li>`, html.EscapeString(item))
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`<nav class="seo-ssr-nav" aria-label="DropRelay Modules">`)
	for _, rt := range seoCanonicalRoutes {
		href := rt
		if lang != "" && lang != "zh-CN" {
			href = rt + "?lang=" + url.QueryEscape(lang)
		}
		activeAttr := ""
		if rt == canonicalPath {
			activeAttr = ` aria-current="page"`
		}
		fmt.Fprintf(&b, `<a href="%s"%s>%s</a>`, html.EscapeString(href), activeAttr, html.EscapeString(seoNavLabel(rt, lang)))
	}
	b.WriteString(`</nav></noscript></article>`)
	return b.String()
}

// handleRobotsTxt serves /robots.txt welcoming search & AI crawlers to public modules while shielding APIs and ephemeral PINs.
// Deliberately never mentions /admin or the stealth admin console path.
func (s *Server) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	origin := s.resolvePublicOrigin(r)
	var b strings.Builder
	b.WriteString("# DropRelay Crawler & AI Search Policy\n")
	b.WriteString("User-agent: *\n")
	b.WriteString("Allow: /\n")
	b.WriteString("Allow: /pan\n")
	b.WriteString("Allow: /img\n")
	b.WriteString("Allow: /txt\n")
	b.WriteString("Allow: /p2p\n")
	b.WriteString("Allow: /mcp-hub\n")
	b.WriteString("Allow: /feedback\n")
	b.WriteString("Allow: /docs\n")
	b.WriteString("Allow: /llms.txt\n")
	b.WriteString("Allow: /llms-full.txt\n")
	b.WriteString("Allow: /og-image.png\n")
	b.WriteString("Disallow: /api/\n")
	b.WriteString("Disallow: /mcp/messages\n")
	b.WriteString("Disallow: /qq\n")
	b.WriteString("Disallow: /*?code=*\n")
	b.WriteString("Disallow: /*?*code=*\n")
	b.WriteString("Disallow: /*?connect=*\n")
	b.WriteString("Disallow: /*?*connect=*\n")
	b.WriteString("Disallow: /*?pair=*\n")
	b.WriteString("Disallow: /*?*pair=*\n\n")

	for _, aiBot := range []string{"GPTBot", "OAI-SearchBot", "ChatGPT-User", "ClaudeBot", "PerplexityBot", "Google-Extended", "Applebot-Extended"} {
		fmt.Fprintf(&b, "User-agent: %s\n", aiBot)
		b.WriteString("Allow: /\n")
		b.WriteString("Allow: /llms.txt\n")
		b.WriteString("Allow: /llms-full.txt\n")
		b.WriteString("Disallow: /api/\n")
		b.WriteString("Disallow: /*?code=*\n")
		b.WriteString("Disallow: /*?connect=*\n\n")
	}

	fmt.Fprintf(&b, "Sitemap: %s/sitemap.xml\n", origin)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(b.String()))
	}
}

type sitemapURLSet struct {
	XMLName    xml.Name          `xml:"urlset"`
	Xmlns      string            `xml:"xmlns,attr"`
	XmlnsXHTML string            `xml:"xmlns:xhtml,attr"`
	URLs       []sitemapURLEntry `xml:"url"`
}

type sitemapURLEntry struct {
	Loc        string             `xml:"loc"`
	LastMod    string             `xml:"lastmod"`
	Alternates []sitemapXHTMLLink `xml:"xhtml:link"`
}

type sitemapXHTMLLink struct {
	Rel      string `xml:"rel,attr"`
	Hreflang string `xml:"hreflang,attr"`
	Href     string `xml:"href,attr"`
}

// handleSitemapXML generates a dynamic XML Sitemap with full bidirectional 8-language + x-default hreflang annotations.
func (s *Server) handleSitemapXML(w http.ResponseWriter, r *http.Request) {
	origin := s.resolvePublicOrigin(r)
	lastMod := s.startedAt.UTC().Format("2006-01-02")
	if lastMod == "" {
		lastMod = time.Now().UTC().Format("2006-01-02")
	}

	entries := make([]sitemapURLEntry, 0, len(seoCanonicalRoutes)*(len(seoSupportedLangs)+1))
	for _, rt := range seoCanonicalRoutes {
		alts := make([]sitemapXHTMLLink, 0, len(seoSupportedLangs)+1)
		alts = append(alts, sitemapXHTMLLink{
			Rel:      "alternate",
			Hreflang: "x-default",
			Href:     origin + rt,
		})
		for _, lang := range seoSupportedLangs {
			alts = append(alts, sitemapXHTMLLink{
				Rel:      "alternate",
				Hreflang: lang,
				Href:     buildRouteURLWithLang(origin, rt, lang),
			})
		}

		// Canonical x-default URL entry
		entries = append(entries, sitemapURLEntry{
			Loc:        origin + rt,
			LastMod:    lastMod,
			Alternates: alts,
		})
		// Localized ?lang=<code> URL entries
		for _, lang := range seoSupportedLangs {
			entries = append(entries, sitemapURLEntry{
				Loc:        buildRouteURLWithLang(origin, rt, lang),
				LastMod:    lastMod,
				Alternates: alts,
			})
		}
	}

	doc := sitemapURLSet{
		Xmlns:      "http://www.sitemaps.org/schemas/sitemap/0.9",
		XmlnsXHTML: "http://www.w3.org/1999/xhtml",
		URLs:       entries,
	}

	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		http.Error(w, "sitemap encode error", http.StatusInternalServerError)
		return
	}
	buf.WriteByte('\n')

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(buf.Bytes())
	}
}

// handleLLMsTxt serves /llms.txt (and /llms-full.txt) following the llms.txt specification for AI Search / GEO & AI Agent discovery.
func (s *Server) handleLLMsTxt(full bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := s.resolvePublicOrigin(r)
		brand := s.siteBrandName()
		maxFileMB := s.cfg.MaxFileSize / (1024 * 1024)
		maxBatchMB := s.cfg.MaxBatchSize / (1024 * 1024)
		maxDays := s.cfg.MaxTTLSeconds / 86400
		if s.store != nil {
			pol := s.store.Policy()
			if pol.MaxFileMB > 0 {
				maxFileMB = pol.MaxFileMB
			}
			if pol.MaxBatchMB > 0 {
				maxBatchMB = pol.MaxBatchMB
			}
			if pol.MaxTTLSeconds >= 86400 {
				maxDays = pol.MaxTTLSeconds / 86400
			}
		}

		var b strings.Builder
		fmt.Fprintf(&b, "# %s (DropRelay)\n\n", brand)
		fmt.Fprintf(&b, "> %s is a zero-login temporary file, screenshot gallery, and burn-after-read text relay station combined with a zero-disk LAN WebRTC P2P transfer hub and a native tri-mode Model Context Protocol (MCP) server. Browsers, mobile devices, and AI agents exchange items via 4-digit numeric PINs with automatic physical zero-overwrite expiration.\n\n", brand)

		b.WriteString("## Core Workspaces\n\n")
		fmt.Fprintf(&b, "- [2GB Temporary File Relay](%s/pan): Unrestricted file types up to %d MB per file (%d MB per batch), 8 MB chunked resumable upload, recursive folder drag-and-drop, selective ZIP download, SHA-256 verification, and TTL up to %d days.\n", origin, maxFileMB, maxBatchMB, maxDays)
		fmt.Fprintf(&b, "- [LAN WebRTC P2P Direct Transfer](%s/p2p): Browser-based cross-platform AirDrop alternative using native binary ArrayBuffer WebRTC DataChannels, opt-in zero-QR LAN auto-discovery, mobile screen-off chunk resume, 6-digit ID / QR pairing, and zero server disk writes.\n", origin)
		fmt.Fprintf(&b, "- [Screenshot & Burn-After-View Gallery](%s/img): Ctrl+V clipboard screenshot upload, HD lightbox gallery, original ZIP download, and one-time viewing lease protection.\n", origin)
		fmt.Fprintf(&b, "- [Burn-After-Read Secret Notes](%s/txt): 100%% byte-exact temporary text scratchpad for credentials, API keys, and code snippets with anti-crawler Peek -> Extract burn protection.\n", origin)
		fmt.Fprintf(&b, "- [AI Agent MCP Integration Hub](%s/mcp-hub): 1-click JSON configuration generator for Kettu, Cursor, Claude Desktop, Cherry Studio, and Cline.\n", origin)
		fmt.Fprintf(&b, "- [User guide](%s/docs): Sharing, access controls, device pairing and MCP tools.\n", origin)
		fmt.Fprintf(&b, "- [Community Feedback & Roadmap](%s/feedback): Public privacy-redacted feature request and bug report board with official replies and adopted badges.\n\n", origin)

		b.WriteString("## Native AI Agent MCP Endpoints\n\n")
		fmt.Fprintf(&b, "- Streamable HTTP MCP Endpoint (MCP 2025-03-26 / 2024-11-05): `%s/mcp`\n", origin)
		fmt.Fprintf(&b, "- Legacy HTTP + SSE MCP Endpoint: `%s/mcp/sse`\n", origin)
		fmt.Fprintf(&b, "- Structured Error Catalog API: `%s/api/error-codes`\n", origin)
		fmt.Fprintf(&b, "- Supported Languages (8 locales via `?lang=`): `zh-CN`, `en`, `ja`, `ko`, `zh-TW`, `es`, `fr`, `de`\n")

		if full {
			b.WriteString("\n## Technical Architecture & Security Guarantees\n\n")
			b.WriteString("1. **Two-Phase Anti-Crawler Peek -> Extract**: `GET /api/relay/{code}` returns read-only item metadata without decrementing burn-after-read counters, preventing link-preview bots (Telegram, Slack, WeChat, Discord, Lark) from prematurely destroying single-use drops. Actual consumption occurs strictly on `POST /api/relay/{code}/extract`.\n")
			b.WriteString("2. **8 MB Chunked Resumable Upload Engine**: Large files stream via `POST /api/upload/init` -> `PATCH /api/upload/{uploadID}/chunk` -> `POST /api/upload/{uploadID}/complete` with incremental SHA-256 verification and byte-offset crash recovery.\n")
			b.WriteString("3. **Native Binary ArrayBuffer WebRTC P2P**: Uses 60 KiB raw binary SCTP frames (`< 64 KiB` cross-browser WebRTC `maxMessageSize`), 1.92 MiB disk block reads, 4 MiB / 1 MiB `bufferedamountlow` backpressure, W3C Perfect Negotiation, and `file-resume-sync` chunk-level recovery after mobile screen sleep.\n")
			b.WriteString("4. **Physical Zero-Overwrite Erasure**: Expired or exhausted local items wait for active download stream reference counts (`RefCount == 0`), overwrite bytes with `0x00` + `fsync`, and unlink cleanly.\n")
			b.WriteString("5. **Built-in MCP Tools**: `upload_text`, `upload_file_base64`, `peek_item`, `extract_item`, `destroy_item`, `get_node_stats`, and `list_error_codes`.\n")
		} else {
			fmt.Fprintf(&b, "\n## Extended Reference\n\n- [Full Technical & MCP Specification](%s/llms-full.txt)\n", origin)
		}

		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(b.String()))
		}
	}
}

// handleWebManifest serves a localized /manifest.webmanifest for PWA installation & mobile search integration.
func (s *Server) handleWebManifest(w http.ResponseWriter, r *http.Request) {
	lang, _ := resolveSEOLang(r)
	brand := s.siteBrandName()
	homeCopy := buildSEORouteCopy("/", lang, brand)

	manifest := map[string]any{
		"name":             homeCopy.H1,
		"short_name":       brand,
		"description":      homeCopy.Description,
		"lang":             lang,
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#f4f7fb",
		"theme_color":      "#0369a1",
		"icons": []map[string]any{
			{
				"src":   "/favicon.svg",
				"sizes": "any",
				"type":  "image/svg+xml",
			},
			{
				"src":   "/apple-touch-icon.png",
				"sizes": "180x180",
				"type":  "image/png",
			},
			{
				"src":     "/icon-512.png",
				"sizes":   "512x512",
				"type":    "image/png",
				"purpose": "any maskable",
			},
		},
		"shortcuts": []map[string]any{
			{"name": seoNavLabel("/pan", lang), "url": "/pan"},
			{"name": seoNavLabel("/p2p", lang), "url": "/p2p"},
			{"name": seoNavLabel("/img", lang), "url": "/img"},
			{"name": seoNavLabel("/txt", lang), "url": "/txt"},
		},
	}

	raw, _ := json.MarshalIndent(manifest, "", "  ")
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}
