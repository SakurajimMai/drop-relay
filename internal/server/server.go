package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/mcp"
	"vitoolbox/internal/netutil"
	"vitoolbox/internal/p2p"
	"vitoolbox/internal/store"
	"vitoolbox/web"
)

// Server wires together the HTTP routes, temporary relay store, MCP server, P2P signaling hub, and embedded web UI.
type Server struct {
	cfg       config.Config
	store     *store.Store
	mcpServer *mcp.Server
	p2pHub    *p2p.Hub
	staticFS  fs.FS
	mux       *http.ServeMux
	adminMux  *http.ServeMux
	startedAt time.Time
}

// New constructs a configured HTTP Server.
func New(cfg config.Config, st *store.Store, hub *p2p.Hub) (*Server, error) {
	staticFS, err := web.StaticFS()
	if err != nil {
		return nil, err
	}
	if cfg.TrustedProxies != "" {
		_ = netutil.ConfigureTrustedProxies(cfg.TrustedProxies)
	}
	if hub == nil {
		hub = p2p.NewHub()
	}
	if cfg.PublicBaseURL != "" {
		hub.SetPublicBaseURL(cfg.PublicBaseURL)
	}

	s := &Server{
		cfg:   cfg,
		store: st,
		mcpServer: mcp.NewServer(st, cfg.Addr, func() int {
			if hub != nil {
				return hub.OnlineCount()
			}
			return 0
		}),
		p2pHub:    hub,
		staticFS:  staticFS,
		mux:       http.NewServeMux(),
		adminMux:  http.NewServeMux(),
		startedAt: time.Now(),
	}
	s.registerRoutes()
	s.registerAdminRoutes()
	return s, nil
}

func splitFirstPathSegment(urlPath string) (firstSeg string, subPath string) {
	if !strings.HasPrefix(urlPath, "/") || urlPath == "/" {
		return urlPath, ""
	}
	rest := urlPath[1:]
	idx := strings.IndexByte(rest, '/')
	if idx < 0 {
		return "/" + rest, ""
	}
	return "/" + rest[:idx], rest[idx:]
}

func constantTimePathEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func isHiddenAdminAsset(urlPath string) bool {
	switch urlPath {
	case "/css/admin.css", "/css/admin-extra.css", "/js/admin.js", "/js/i18n-dict-admin.js", "/admin.html":
		return true
	default:
		return false
	}
}

var allowedAdminAssetFiles = map[string]string{
	"css/admin.css":         "text/css; charset=utf-8",
	"css/admin-extra.css":   "text/css; charset=utf-8",
	"js/admin.js":           "text/javascript; charset=utf-8",
	"js/i18n-dict-admin.js": "text/javascript; charset=utf-8",
}

// Handler returns the root http.Handler with security headers and stealth dynamic admin routing applied.
// Requests to /admin, /api/admin/*, or unprefixed admin assets return standard 404 Not Found.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")

		adminPath := s.store.Admin().AdminPath()
		firstSeg, subPath := splitFirstPathSegment(r.URL.Path)
		if constantTimePathEqual(firstSeg, adminPath) {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
			switch {
			case subPath == "" || subPath == "/":
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					http.NotFound(w, r)
					return
				}
				s.serveAdminHTML(w, r, adminPath)
				return
			case strings.HasPrefix(subPath, "/assets/"):
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					http.NotFound(w, r)
					return
				}
				s.serveAdminAsset(w, r, strings.TrimPrefix(subPath, "/assets/"))
				return
			case strings.HasPrefix(subPath, "/api/"):
				r2 := r.Clone(r.Context())
				r2.URL.Path = subPath
				r2.URL.RawPath = ""
				s.adminMux.ServeHTTP(w, r2)
				return
			default:
				http.NotFound(w, r)
				return
			}
		}

		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// System, Error Catalog & QR
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
	s.mux.HandleFunc("GET /api/error-codes", s.handleErrorCodes)
	s.mux.HandleFunc("GET /api/qr", s.handleQR)

	// Public Guest Feedback & Suggestions Board
	s.mux.HandleFunc("GET /api/feedback", s.handleListPublicFeedback)
	s.mux.HandleFunc("POST /api/feedback", s.handleCreatePublicFeedback)

	// Relay APIs (Pan, Img, Txt)
	s.mux.HandleFunc("POST /api/relay/upload", s.handleUpload)
	s.mux.HandleFunc("POST /api/relay/text", s.handleCreateText)

	// Chunked Resumable Upload APIs (for 2 GB+ large files & weak networks)
	s.mux.HandleFunc("POST /api/upload/init", s.handleChunkedUploadInit)
	s.mux.HandleFunc("GET /api/upload/{uploadID}", s.handleChunkedUploadStatus)
	s.mux.HandleFunc("POST /api/upload/{uploadID}/chunk", s.handleChunkedUploadChunk)
	s.mux.HandleFunc("PATCH /api/upload/{uploadID}/chunk", s.handleChunkedUploadChunk)
	s.mux.HandleFunc("POST /api/upload/{uploadID}/complete", s.handleChunkedUploadComplete)
	s.mux.HandleFunc("DELETE /api/upload/{uploadID}", s.handleChunkedUploadAbort)
	s.mux.HandleFunc("GET /api/relay/{code}", s.handlePeek)
	s.mux.HandleFunc("POST /api/relay/{code}/extract", s.handleExtract)
	s.mux.HandleFunc("GET /api/relay/{code}/file/{fileID}", s.handleDownloadSingle)
	s.mux.HandleFunc("GET /api/relay/{code}/zip", s.handleDownloadZIP)
	s.mux.HandleFunc("DELETE /api/relay/{code}", s.handleDestroy)
	s.mux.HandleFunc("POST /api/relay/{code}/destroy", s.handleDestroy)

	// MCP Protocol Endpoints (Streamable HTTP + Legacy HTTP/SSE)
	s.mux.HandleFunc("POST /mcp", s.mcpServer.HandleStreamableHTTP)
	s.mux.HandleFunc("GET /mcp", s.mcpServer.HandleStreamableHTTP)
	s.mux.HandleFunc("DELETE /mcp", s.mcpServer.HandleStreamableHTTP)
	s.mux.HandleFunc("OPTIONS /mcp", s.mcpServer.HandleStreamableHTTP)
	s.mux.HandleFunc("GET /mcp/sse", s.mcpServer.HandleSSE)
	s.mux.HandleFunc("OPTIONS /mcp/sse", s.mcpServer.HandleSSE)
	s.mux.HandleFunc("POST /mcp/messages", s.mcpServer.HandleSSEMessages)
	s.mux.HandleFunc("OPTIONS /mcp/messages", s.mcpServer.HandleSSEMessages)

	// LAN P2P WebSocket Signaling
	s.mux.HandleFunc("GET /api/p2p/ws", s.p2pHub.HandleWS)

	// Technical SEO, Multilingual XML Sitemap, AI Search / GEO (llms.txt), Social Preview Images & PWA Manifest
	s.mux.HandleFunc("GET /robots.txt", s.handleRobotsTxt)
	s.mux.HandleFunc("HEAD /robots.txt", s.handleRobotsTxt)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemapXML)
	s.mux.HandleFunc("HEAD /sitemap.xml", s.handleSitemapXML)
	s.mux.HandleFunc("GET /llms.txt", s.handleLLMsTxt(false))
	s.mux.HandleFunc("HEAD /llms.txt", s.handleLLMsTxt(false))
	s.mux.HandleFunc("GET /llms-full.txt", s.handleLLMsTxt(true))
	s.mux.HandleFunc("HEAD /llms-full.txt", s.handleLLMsTxt(true))
	s.mux.HandleFunc("GET /manifest.webmanifest", s.handleWebManifest)
	s.mux.HandleFunc("HEAD /manifest.webmanifest", s.handleWebManifest)
	s.mux.HandleFunc("GET /og-image.png", s.handleOGImagePNG)
	s.mux.HandleFunc("HEAD /og-image.png", s.handleOGImagePNG)
	s.mux.HandleFunc("GET /apple-touch-icon.png", s.handleAppleTouchIconPNG)
	s.mux.HandleFunc("HEAD /apple-touch-icon.png", s.handleAppleTouchIconPNG)
	s.mux.HandleFunc("GET /icon-512.png", s.handleIcon512PNG)
	s.mux.HandleFunc("HEAD /icon-512.png", s.handleIcon512PNG)

	// Public static assets and SPA routes
	// Note: /admin, /api/admin/*, and admin-only JS/CSS assets deliberately return 404 Not Found across all HTTP methods.
	fileServer := http.FileServer(http.FS(s.staticFS))
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		p := r.URL.Path
		if p == "/" || p == "/pan" || p == "/img" || p == "/txt" || p == "/qq" || p == "/p2p" || p == "/mcp-hub" || p == "/feedback" || p == "/docs" {
			s.serveIndexHTML(w, r)
			return
		}
		if strings.HasPrefix(p, "/css/") || strings.HasPrefix(p, "/js/") || p == "/favicon.svg" {
			if isHiddenAdminAsset(p) {
				http.NotFound(w, r)
				return
			}
			if r.URL.Query().Get("v") != "" {
				w.Header().Set("Cache-Control", "public, max-age=86400")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

func (s *Server) registerAdminRoutes() {
	// Admin Auth & Console APIs (reachable strictly under <secretAdminPath>/api/*)
	s.adminMux.HandleFunc("GET /api/session", s.handleAdminSession)
	s.adminMux.HandleFunc("POST /api/login", s.handleAdminLogin)
	s.adminMux.HandleFunc("POST /api/logout", s.handleAdminLogout)
	s.adminMux.HandleFunc("POST /api/password", s.requireAdmin(s.handleAdminChangePassword))
	s.adminMux.HandleFunc("PUT /api/entry-path", s.requireAdmin(s.handleAdminChangeEntryPath))
	s.adminMux.HandleFunc("GET /api/overview", s.requireAdmin(s.handleAdminOverview))
	s.adminMux.HandleFunc("GET /api/items", s.requireAdmin(s.handleAdminListItems))
	s.adminMux.HandleFunc("POST /api/items/batch-destroy", s.requireAdmin(s.handleAdminBatchDestroyItems))
	s.adminMux.HandleFunc("DELETE /api/items/{code}", s.requireAdmin(s.handleAdminDestroyItem))
	s.adminMux.HandleFunc("POST /api/maintenance/cleanup", s.requireAdmin(s.handleAdminCleanup))
	s.adminMux.HandleFunc("POST /api/maintenance/purge-all", s.requireAdmin(s.handleAdminPurgeAll))
	s.adminMux.HandleFunc("GET /api/settings", s.requireAdmin(s.handleAdminGetSettings))
	s.adminMux.HandleFunc("PUT /api/settings/policy", s.requireAdmin(s.handleAdminUpdatePolicy))
	s.adminMux.HandleFunc("PUT /api/settings/storage", s.requireAdmin(s.handleAdminUpdateStorage))
	s.adminMux.HandleFunc("POST /api/settings/storage/test", s.requireAdmin(s.handleAdminTestStorage))

	// Admin Audit Logs API
	s.adminMux.HandleFunc("GET /api/audit-logs", s.requireAdmin(s.handleAdminAuditLogs))
	s.adminMux.HandleFunc("GET /api/audit-logs/export", s.requireAdmin(s.handleAdminExportAuditLogs))
	s.adminMux.HandleFunc("DELETE /api/audit-logs", s.requireAdmin(s.handleAdminCleanupAuditLogs))

	// Admin Database Engine API
	s.adminMux.HandleFunc("GET /api/db", s.requireAdmin(s.handleAdminGetDB))
	s.adminMux.HandleFunc("POST /api/db/test", s.requireAdmin(s.handleAdminTestDB))
	s.adminMux.HandleFunc("PUT /api/db", s.requireAdmin(s.handleAdminUpdateDB))

	// Admin MCP Service & Access Tokens API
	s.adminMux.HandleFunc("GET /api/mcp/tokens", s.requireAdmin(s.handleAdminListMCPTokens))
	s.adminMux.HandleFunc("POST /api/mcp/tokens", s.requireAdmin(s.handleAdminCreateMCPToken))
	s.adminMux.HandleFunc("DELETE /api/mcp/tokens/{id}", s.requireAdmin(s.handleAdminDeleteMCPToken))
	s.adminMux.HandleFunc("PUT /api/mcp/settings", s.requireAdmin(s.handleAdminUpdateMCPSettings))

	// Admin Guest Feedback Reply, Adoption & Moderation API
	s.adminMux.HandleFunc("GET /api/feedback", s.requireAdmin(s.handleAdminListFeedback))
	s.adminMux.HandleFunc("POST /api/feedback/batch", s.requireAdmin(s.handleAdminBatchFeedback))
	s.adminMux.HandleFunc("PUT /api/feedback/{id}", s.requireAdmin(s.handleAdminUpdateFeedback))
	s.adminMux.HandleFunc("DELETE /api/feedback/{id}", s.requireAdmin(s.handleAdminDeleteFeedback))
	s.adminMux.HandleFunc("PUT /api/feedback-settings", s.requireAdmin(s.handleAdminUpdateFeedbackSettings))
}

func (s *Server) serveIndexHTML(w http.ResponseWriter, r *http.Request) {
	raw, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.Error(w, "UI bundle missing", http.StatusInternalServerError)
		return
	}

	lang, explicitLang := resolveSEOLang(r)
	canonicalPath := canonicalRouteForPath(r.URL.Path)
	brand := s.siteBrandName()
	copyData := buildSEORouteCopy(canonicalPath, lang, brand)
	seoHead, robotsDirective := s.buildSEOHeadTags(r, lang, explicitLang, brand, copyData)
	ssrArticle := buildSEOSSRMainArticle(canonicalPath, lang, copyData)

	rendered := string(raw)
	rendered = strings.Replace(rendered, `<html lang="zh-CN" data-theme="light">`, `<html lang="`+lang+`" data-theme="light">`, 1)
	if start := strings.Index(rendered, "<!--SEO_HEAD_START-->"); start >= 0 {
		if end := strings.Index(rendered, "<!--SEO_HEAD_END-->"); end > start {
			rendered = rendered[:start] + seoHead + rendered[end+len("<!--SEO_HEAD_END-->"):]
		}
	}
	rendered = strings.Replace(
		rendered,
		`<main class="main-stage" id="mainStage"></main>`,
		`<main class="main-stage" id="mainStage">`+ssrArticle+`</main>`,
		1,
	)

	if strings.HasPrefix(robotsDirective, "noindex") {
		w.Header().Set("X-Robots-Tag", robotsDirective)
	}
	w.Header().Set("Vary", "Accept-Language")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(rendered))
	}
}

func (s *Server) serveAdminHTML(w http.ResponseWriter, r *http.Request, adminPath string) {
	raw, err := fs.ReadFile(s.staticFS, "admin.html")
	if err != nil {
		http.Error(w, "Console UI bundle missing", http.StatusInternalServerError)
		return
	}
	assetBase := adminPath + "/assets"
	replacer := strings.NewReplacer(
		`href="/css/admin.css"`, `href="`+assetBase+`/css/admin.css"`,
		`href="/css/admin-extra.css"`, `href="`+assetBase+`/css/admin-extra.css"`,
		`src="/js/i18n-dict-admin.js"`, `src="`+assetBase+`/js/i18n-dict-admin.js"`,
		`src="/js/admin.js"`, `src="`+assetBase+`/js/admin.js"`,
		`<body class="admin-body">`, `<body class="admin-body" data-admin-path="`+adminPath+`">`,
	)
	rendered := replacer.Replace(string(raw))

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(rendered))
	}
}

func (s *Server) serveAdminAsset(w http.ResponseWriter, r *http.Request, rel string) {
	clean := strings.TrimPrefix(path.Clean("/"+rel), "/")
	contentType, ok := allowedAdminAssetFiles[clean]
	if !ok {
		http.NotFound(w, r)
		return
	}
	raw, err := fs.ReadFile(s.staticFS, clean)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(path.Ext(clean)); ct != "" && contentType == "" {
		contentType = ct
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}
