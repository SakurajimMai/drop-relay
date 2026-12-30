package server

import (
	"io/fs"
	"net/http"
	"strings"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/mcp"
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
	startedAt time.Time
}

// New constructs a configured HTTP Server.
func New(cfg config.Config, st *store.Store, hub *p2p.Hub) (*Server, error) {
	staticFS, err := web.StaticFS()
	if err != nil {
		return nil, err
	}
	if hub == nil {
		hub = p2p.NewHub()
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
		startedAt: time.Now(),
	}
	s.registerRoutes()
	return s, nil
}

// Handler returns the root http.Handler with security headers applied.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// System & QR
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
	s.mux.HandleFunc("GET /api/qr", s.handleQR)

	// Relay APIs (Pan, Img, Txt)
	s.mux.HandleFunc("POST /api/relay/upload", s.handleUpload)
	s.mux.HandleFunc("POST /api/relay/text", s.handleCreateText)
	s.mux.HandleFunc("GET /api/relay/{code}", s.handlePeek)
	s.mux.HandleFunc("POST /api/relay/{code}/extract", s.handleExtract)
	s.mux.HandleFunc("GET /api/relay/{code}/file/{fileID}", s.handleDownloadSingle)
	s.mux.HandleFunc("GET /api/relay/{code}/zip", s.handleDownloadZIP)
	s.mux.HandleFunc("DELETE /api/relay/{code}", s.handleDestroy)
	s.mux.HandleFunc("POST /api/relay/{code}/destroy", s.handleDestroy)

	// Admin Auth & Console APIs
	s.mux.HandleFunc("GET /api/admin/session", s.handleAdminSession)
	s.mux.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	s.mux.HandleFunc("POST /api/admin/logout", s.handleAdminLogout)
	s.mux.HandleFunc("POST /api/admin/password", s.requireAdmin(s.handleAdminChangePassword))
	s.mux.HandleFunc("GET /api/admin/overview", s.requireAdmin(s.handleAdminOverview))
	s.mux.HandleFunc("GET /api/admin/items", s.requireAdmin(s.handleAdminListItems))
	s.mux.HandleFunc("DELETE /api/admin/items/{code}", s.requireAdmin(s.handleAdminDestroyItem))
	s.mux.HandleFunc("POST /api/admin/maintenance/cleanup", s.requireAdmin(s.handleAdminCleanup))
	s.mux.HandleFunc("POST /api/admin/maintenance/purge-all", s.requireAdmin(s.handleAdminPurgeAll))
	s.mux.HandleFunc("GET /api/admin/settings", s.requireAdmin(s.handleAdminGetSettings))
	s.mux.HandleFunc("PUT /api/admin/settings/policy", s.requireAdmin(s.handleAdminUpdatePolicy))
	s.mux.HandleFunc("PUT /api/admin/settings/storage", s.requireAdmin(s.handleAdminUpdateStorage))
	s.mux.HandleFunc("POST /api/admin/settings/storage/test", s.requireAdmin(s.handleAdminTestStorage))

	// Admin Audit Logs API
	s.mux.HandleFunc("GET /api/admin/audit-logs", s.requireAdmin(s.handleAdminAuditLogs))
	s.mux.HandleFunc("GET /api/admin/audit-logs/export", s.requireAdmin(s.handleAdminExportAuditLogs))
	s.mux.HandleFunc("DELETE /api/admin/audit-logs", s.requireAdmin(s.handleAdminCleanupAuditLogs))

	// Admin Database Engine API
	s.mux.HandleFunc("GET /api/admin/db", s.requireAdmin(s.handleAdminGetDB))
	s.mux.HandleFunc("POST /api/admin/db/test", s.requireAdmin(s.handleAdminTestDB))
	s.mux.HandleFunc("PUT /api/admin/db", s.requireAdmin(s.handleAdminUpdateDB))

	// Admin MCP Service & Access Tokens API
	s.mux.HandleFunc("GET /api/admin/mcp/tokens", s.requireAdmin(s.handleAdminListMCPTokens))
	s.mux.HandleFunc("POST /api/admin/mcp/tokens", s.requireAdmin(s.handleAdminCreateMCPToken))
	s.mux.HandleFunc("DELETE /api/admin/mcp/tokens/{id}", s.requireAdmin(s.handleAdminDeleteMCPToken))
	s.mux.HandleFunc("PUT /api/admin/mcp/settings", s.requireAdmin(s.handleAdminUpdateMCPSettings))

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

	// Admin Console HTML (/admin and /admin/)
	s.mux.HandleFunc("GET /admin", s.serveAdminHTML)
	s.mux.HandleFunc("GET /admin/", s.serveAdminHTML)

	// Static Assets & SPA Module Routes (/, /pan, /img, /txt, /qq, /p2p, /mcp-hub)
	fileServer := http.FileServer(http.FS(s.staticFS))
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/" || p == "/pan" || p == "/img" || p == "/txt" || p == "/qq" || p == "/p2p" || p == "/mcp-hub" {
			s.serveIndexHTML(w, r)
			return
		}
		if strings.HasPrefix(p, "/css/") || strings.HasPrefix(p, "/js/") || p == "/favicon.svg" {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

func (s *Server) serveIndexHTML(w http.ResponseWriter, r *http.Request) {
	raw, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.Error(w, "UI bundle missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) serveAdminHTML(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/admin" && r.URL.Path != "/admin/" {
		http.NotFound(w, r)
		return
	}
	raw, err := fs.ReadFile(s.staticFS, "admin.html")
	if err != nil {
		http.Error(w, "Admin UI bundle missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
