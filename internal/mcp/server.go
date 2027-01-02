package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/netutil"
	"vitoolbox/internal/store"
)

const (
	sessionIdleTTL      = 2 * time.Hour
	sseKeepAliveSeconds = 25 * time.Second
)

type streamSession struct {
	id         string
	tokenID    string
	actor      string
	createdAt  time.Time
	lastActive time.Time
	notifyCh   chan []byte
	closed     chan struct{}
	closeOnce  sync.Once
}

func (ss *streamSession) close() {
	ss.closeOnce.Do(func() {
		close(ss.closed)
	})
}

type sseSession struct {
	id         string
	tokenID    string
	actor      string
	createdAt  time.Time
	lastActive time.Time
	msgCh      chan []byte
	closed     chan struct{}
	closeOnce  sync.Once
}

func (ss *sseSession) close() {
	ss.closeOnce.Do(func() {
		close(ss.closed)
	})
}

// Server implements both MCP Streamable HTTP (/mcp) and Legacy HTTP+SSE (/mcp/sse + /mcp/messages).
type Server struct {
	store        *store.Store
	fallbackAddr string
	p2pOnlineFn  func() int

	mu             sync.RWMutex
	streamSessions map[string]*streamSession
	sseSessions    map[string]*sseSession
}

// NewServer creates a pure-Go dual-transport MCP server backed by st.
func NewServer(st *store.Store, fallbackAddr string, p2pOnlineFn func() int) *Server {
	return &Server{
		store:          st,
		fallbackAddr:   fallbackAddr,
		p2pOnlineFn:    p2pOnlineFn,
		streamSessions: make(map[string]*streamSession),
		sseSessions:    make(map[string]*sseSession),
	}
}

func setCORSHeaders(w http.ResponseWriter, r *http.Request) {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		origin = "*"
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, X-MCP-Token, Mcp-Session-Id, Last-Event-ID")
	w.Header().Set("Access-Control-Expose-Headers", HeaderSessionID)
}

func writeHTTPJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func extractMCPToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if tok := strings.TrimSpace(auth[7:]); tok != "" {
			return tok
		}
	}
	if tok := strings.TrimSpace(r.Header.Get("X-MCP-Token")); tok != "" {
		return tok
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func formatMCPActor(tokenName string) string {
	clean := strings.TrimSpace(tokenName)
	if clean == "" {
		return audit.ActorMCP
	}
	return clipRunes("mcp:"+clean, 32)
}

type authInfo struct {
	actor   string
	tokenID string
}

// checkEnabledAndAuth verifies mcp_enabled and (when mcp_require_token is true) Bearer/query token auth.
func (s *Server) checkEnabledAndAuth(w http.ResponseWriter, r *http.Request, existingSession *sseSession) (authInfo, bool) {
	pol := s.store.Policy()
	if !pol.MCPEnabled {
		writeHTTPJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":         false,
			"error":      "MCP 服务当前已在管理后台关闭",
			"error_code": "MCP_DISABLED",
		})
		return authInfo{}, false
	}

	rawTok := extractMCPToken(r)
	ip := admin.ClientIP(r)

	if pol.MCPRequireToken {
		if rawTok != "" {
			tok, valid, err := s.store.Admin().VerifyAndTouchMCPToken(r.Context(), rawTok)
			if err != nil || !valid {
				s.logAudit(CallContext{ClientIP: ip, Actor: audit.ActorMCP},
					audit.CategorySecurity, audit.ActionMCPAuthFailed, r.URL.Path, audit.StatusFailed, "reason=invalid_token")
				w.Header().Set("WWW-Authenticate", `Bearer realm="DropRelay MCP"`)
				writeHTTPJSON(w, http.StatusUnauthorized, map[string]any{
					"ok":         false,
					"error":      "MCP 访问令牌无效或已被吊销",
					"error_code": "INVALID_MCP_TOKEN",
				})
				return authInfo{}, false
			}
			return authInfo{actor: formatMCPActor(tok.Name), tokenID: tok.ID}, true
		}

		// Legacy SSE POST /mcp/messages fallback: if the SSE connection itself authenticated with a valid token,
		// verify that token has not been revoked in the database and attribute this call to it.
		if existingSession != nil && existingSession.tokenID != "" {
			tok, valid, err := s.store.Admin().TouchMCPTokenByID(r.Context(), existingSession.tokenID)
			if err == nil && valid {
				return authInfo{actor: formatMCPActor(tok.Name), tokenID: tok.ID}, true
			}
		}

		s.logAudit(CallContext{ClientIP: ip, Actor: audit.ActorMCP},
			audit.CategorySecurity, audit.ActionMCPAuthFailed, r.URL.Path, audit.StatusFailed, "reason=missing_token")
		w.Header().Set("WWW-Authenticate", `Bearer realm="DropRelay MCP"`)
		writeHTTPJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":         false,
			"error":      "当前站点已开启 MCP 访问令牌鉴权，请携带 Authorization: Bearer <token> 或 ?token=<token>",
			"error_code": "MCP_TOKEN_REQUIRED",
		})
		return authInfo{}, false
	}

	// Token auth is not required, but if the client sent a valid token anyway, attribute & count usage.
	if rawTok != "" {
		if tok, valid, err := s.store.Admin().VerifyAndTouchMCPToken(r.Context(), rawTok); err == nil && valid {
			return authInfo{actor: formatMCPActor(tok.Name), tokenID: tok.ID}, true
		}
	}
	if existingSession != nil && existingSession.tokenID != "" {
		if tok, valid, err := s.store.Admin().TouchMCPTokenByID(r.Context(), existingSession.tokenID); err == nil && valid {
			return authInfo{actor: formatMCPActor(tok.Name), tokenID: tok.ID}, true
		}
	}
	return authInfo{actor: audit.ActorMCP}, true
}

func (s *Server) resolveBaseURL(r *http.Request) string {
	if r != nil {
		scheme := "http"
		if r.TLS != nil || netutil.ForwardedProto(r) == "https" {
			scheme = "https"
		}
		host := ""
		if netutil.IsTrustedProxyPeer(r.RemoteAddr) {
			host = strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
			if host != "" {
				host = strings.TrimSpace(strings.Split(host, ",")[0])
			}
		}
		if host == "" {
			host = strings.TrimSpace(r.Host)
		}
		if host != "" {
			return scheme + "://" + host
		}
	}
	addr := strings.TrimSpace(s.fallbackAddr)
	if addr == "" {
		return "http://127.0.0.1:8090"
	}
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	if h, p, err := net.SplitHostPort(addr); err == nil && (h == "" || h == "0.0.0.0" || h == "::") {
		return "http://" + net.JoinHostPort("127.0.0.1", p)
	}
	return "http://" + addr
}

func (s *Server) maxRPCBodyBytes() int64 {
	pol := s.store.Policy()
	// Base64 encoding expands binary bytes by ~34%; allow generous headroom above MaxBatchMB.
	maxBytes := (pol.MaxBatchMB*1024*1024)*3/2 + 8*1024*1024
	if maxBytes < 16*1024*1024 {
		maxBytes = 16 * 1024 * 1024
	}
	return maxBytes
}

func (s *Server) gcIdleSessionsLocked(now time.Time) {
	for id, sess := range s.streamSessions {
		if now.Sub(sess.lastActive) > sessionIdleTTL {
			sess.close()
			delete(s.streamSessions, id)
		}
	}
	for id, sess := range s.sseSessions {
		if now.Sub(sess.lastActive) > sessionIdleTTL {
			sess.close()
			delete(s.sseSessions, id)
		}
	}
}

func (s *Server) createStreamSession(auth authInfo) *streamSession {
	id, err := admin.RandomHex(16)
	if err != nil {
		id = fmt.Sprintf("mcp_%d", time.Now().UnixNano())
	}
	now := time.Now()
	sess := &streamSession{
		id:         id,
		tokenID:    auth.tokenID,
		actor:      auth.actor,
		createdAt:  now,
		lastActive: now,
		notifyCh:   make(chan []byte, 32),
		closed:     make(chan struct{}),
	}
	s.mu.Lock()
	s.gcIdleSessionsLocked(now)
	s.streamSessions[id] = sess
	s.mu.Unlock()
	return sess
}

func (s *Server) lookupStreamSession(id string) (*streamSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.streamSessions[id]
	if ok {
		sess.lastActive = time.Now()
	}
	return sess, ok
}

func (s *Server) deleteStreamSession(id string) bool {
	s.mu.Lock()
	sess, ok := s.streamSessions[id]
	if ok {
		delete(s.streamSessions, id)
	}
	s.mu.Unlock()
	if ok {
		sess.close()
	}
	return ok
}

// ---------------- Streamable HTTP Transport (/mcp) ----------------

// HandleStreamableHTTP handles POST /mcp, GET /mcp, DELETE /mcp, and OPTIONS /mcp.
func (s *Server) HandleStreamableHTTP(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	auth, ok := s.checkEnabledAndAuth(w, r, nil)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodPost:
		s.handleStreamablePOST(w, r, auth)
	case http.MethodGet:
		s.handleStreamableGET(w, r)
	case http.MethodDelete:
		s.handleStreamableDELETE(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
		writeHTTPJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"ok":    false,
			"error": "Method Not Allowed",
		})
	}
}

func (s *Server) handleStreamablePOST(w http.ResponseWriter, r *http.Request, auth authInfo) {
	r.Body = http.MaxBytesReader(w, r.Body, s.maxRPCBodyBytes())
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeHTTPJSON(w, http.StatusRequestEntityTooLarge, newErrorResponse(nil, ErrCodeInvalidRequest, "请求体超过当前批次体积上限"))
			return
		}
		writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "读取 JSON-RPC 请求失败"))
		return
	}

	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 {
		writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "JSON-RPC 请求体不能为空"))
		return
	}

	isBatch := trimmed[0] == '['
	var reqs []Request
	if isBatch {
		if err := json.Unmarshal(trimmed, &reqs); err != nil || len(reqs) == 0 {
			writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "解析 JSON-RPC 批量请求失败"))
			return
		}
	} else {
		var single Request
		if err := json.Unmarshal(trimmed, &single); err != nil {
			writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "解析 JSON-RPC 请求失败"))
			return
		}
		reqs = []Request{single}
	}

	hasInit := false
	for _, req := range reqs {
		if req.Method == "initialize" {
			hasInit = true
			break
		}
	}

	sessionID := strings.TrimSpace(r.Header.Get(HeaderSessionID))
	if hasInit {
		sess := s.createStreamSession(auth)
		sessionID = sess.id
		w.Header().Set(HeaderSessionID, sessionID)
	} else if sessionID != "" {
		if _, exists := s.lookupStreamSession(sessionID); !exists {
			writeHTTPJSON(w, http.StatusNotFound, newErrorResponse(nil, ErrCodeInvalidRequest, "MCP 会话不存在或已结束，请重新调用 initialize"))
			return
		}
		w.Header().Set(HeaderSessionID, sessionID)
	}

	callCtx := CallContext{
		BaseURL:  s.resolveBaseURL(r),
		ClientIP: admin.ClientIP(r),
		Actor:    auth.actor,
	}

	responses := make([]Response, 0, len(reqs))
	for _, req := range reqs {
		resp, hasResp := s.dispatchRequest(r.Context(), callCtx, req)
		if hasResp {
			responses = append(responses, resp)
		}
	}

	// Per MCP Streamable HTTP spec: pure notification payloads return 202 Accepted with no body.
	if len(responses) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var outPayload any
	if isBatch {
		outPayload = responses
	} else {
		outPayload = responses[0]
	}

	// If client explicitly accepts ONLY text/event-stream (without application/json or */*), stream as SSE event.
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, "text/event-stream") &&
		!strings.Contains(accept, "application/json") &&
		!strings.Contains(accept, "*/*") {
		rawOut, _ := json.Marshal(outPayload)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(rawOut))
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		return
	}

	writeHTTPJSON(w, http.StatusOK, outPayload)
}

func (s *Server) handleStreamableGET(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeHTTPJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "streaming unsupported"})
		return
	}

	var notifyCh <-chan []byte
	var closedCh <-chan struct{}
	sessionID := strings.TrimSpace(r.Header.Get(HeaderSessionID))
	if sessionID != "" {
		sess, exists := s.lookupStreamSession(sessionID)
		if !exists {
			writeHTTPJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "MCP 会话不存在或已关闭"})
			return
		}
		w.Header().Set(HeaderSessionID, sessionID)
		notifyCh = sess.notifyCh
		closedCh = sess.closed
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": mcp stream ready\n\n")
	flusher.Flush()

	ticker := time.NewTicker(sseKeepAliveSeconds)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-closedCh:
			return
		case msg := <-notifyCh:
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(msg))
			flusher.Flush()
		case <-ticker.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleStreamableDELETE(w http.ResponseWriter, r *http.Request) {
	sessionID := strings.TrimSpace(r.Header.Get(HeaderSessionID))
	if sessionID == "" {
		writeHTTPJSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "缺少 Mcp-Session-Id 请求头",
		})
		return
	}
	if !s.deleteStreamSession(sessionID) {
		writeHTTPJSON(w, http.StatusNotFound, map[string]any{
			"ok":    false,
			"error": "MCP 会话不存在或已关闭",
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------- Legacy HTTP + SSE Transport (/mcp/sse & /mcp/messages) ----------------

// HandleSSE opens a legacy MCP SSE stream (GET /mcp/sse) and emits the "endpoint" event.
func (s *Server) HandleSSE(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, OPTIONS")
		writeHTTPJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method Not Allowed"})
		return
	}

	auth, ok := s.checkEnabledAndAuth(w, r, nil)
	if !ok {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeHTTPJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "streaming unsupported"})
		return
	}

	id, err := admin.RandomHex(16)
	if err != nil {
		id = fmt.Sprintf("sse_%d", time.Now().UnixNano())
	}
	now := time.Now()
	sess := &sseSession{
		id:         id,
		tokenID:    auth.tokenID,
		actor:      auth.actor,
		createdAt:  now,
		lastActive: now,
		msgCh:      make(chan []byte, 64),
		closed:     make(chan struct{}),
	}

	s.mu.Lock()
	s.gcIdleSessionsLocked(now)
	s.sseSessions[id] = sess
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.sseSessions, id)
		s.mu.Unlock()
		sess.close()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	endpointURI := "/mcp/messages?sessionId=" + id
	_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s\n\n", endpointURI)
	flusher.Flush()

	ticker := time.NewTicker(sseKeepAliveSeconds)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sess.closed:
			return
		case msg := <-sess.msgCh:
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(msg))
			flusher.Flush()
		case <-ticker.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

// HandleSSEMessages receives client JSON-RPC messages (POST /mcp/messages?sessionId=...)
// and delivers JSON-RPC responses over the active SSE stream.
func (s *Server) HandleSSEMessages(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST, OPTIONS")
		writeHTTPJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method Not Allowed"})
		return
	}

	sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	if sessionID == "" {
		writeHTTPJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "缺少 sessionId 查询参数"})
		return
	}

	s.mu.Lock()
	sess, exists := s.sseSessions[sessionID]
	if exists {
		sess.lastActive = time.Now()
	}
	s.mu.Unlock()
	if !exists {
		writeHTTPJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "SSE 会话不存在或已断开"})
		return
	}

	auth, ok := s.checkEnabledAndAuth(w, r, sess)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.maxRPCBodyBytes())
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "读取请求失败"))
		return
	}

	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 {
		writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "请求体不能为空"))
		return
	}

	isBatch := trimmed[0] == '['
	var reqs []Request
	if isBatch {
		if err := json.Unmarshal(trimmed, &reqs); err != nil || len(reqs) == 0 {
			writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "解析 JSON-RPC 批量消息失败"))
			return
		}
	} else {
		var single Request
		if err := json.Unmarshal(trimmed, &single); err != nil {
			writeHTTPJSON(w, http.StatusBadRequest, newErrorResponse(nil, ErrCodeParseError, "解析 JSON-RPC 消息失败"))
			return
		}
		reqs = []Request{single}
	}

	callCtx := CallContext{
		BaseURL:  s.resolveBaseURL(r),
		ClientIP: admin.ClientIP(r),
		Actor:    auth.actor,
	}

	responses := make([]Response, 0, len(reqs))
	for _, req := range reqs {
		resp, hasResp := s.dispatchRequest(r.Context(), callCtx, req)
		if hasResp {
			responses = append(responses, resp)
		}
	}

	if len(responses) > 0 {
		var outPayload any
		if isBatch {
			outPayload = responses
		} else {
			outPayload = responses[0]
		}
		encoded, err := json.Marshal(outPayload)
		if err == nil {
			select {
			case sess.msgCh <- encoded:
			case <-sess.closed:
				writeHTTPJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "SSE 会话已关闭"})
				return
			case <-time.After(5 * time.Second):
				writeHTTPJSON(w, http.StatusGatewayTimeout, map[string]any{"ok": false, "error": "SSE 推送队列繁忙"})
				return
			}
		}
	}

	w.WriteHeader(http.StatusAccepted)
}

// ---------------- Core JSON-RPC 2.0 Method Dispatcher ----------------

func negotiateProtocolVersion(requested string) string {
	switch strings.TrimSpace(requested) {
	case ProtocolVersion20241105:
		return ProtocolVersion20241105
	case ProtocolVersion20250326:
		return ProtocolVersion20250326
	default:
		return ProtocolVersion20250326
	}
}

func (s *Server) dispatchRequest(ctx context.Context, callCtx CallContext, req Request) (Response, bool) {
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		if req.IsNotification() {
			return Response{}, false
		}
		return newErrorResponse(req.ID, ErrCodeInvalidRequest, "仅支持 JSON-RPC 2.0"), true
	}

	method := strings.TrimSpace(req.Method)
	if method == "" {
		if req.IsNotification() {
			return Response{}, false
		}
		return newErrorResponse(req.ID, ErrCodeInvalidRequest, "缺少 method 字段"), true
	}

	// JSON-RPC notifications (such as notifications/initialized, notifications/cancelled) emit no response.
	if req.IsNotification() || strings.HasPrefix(method, "notifications/") {
		return Response{}, false
	}

	switch method {
	case "initialize":
		var params InitializeParams
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		res := InitializeResult{
			ProtocolVersion: negotiateProtocolVersion(params.ProtocolVersion),
			Capabilities: ServerCapabilities{
				Tools:     &ToolsCapability{ListChanged: false},
				Resources: &ResourcesCapability{Subscribe: false, ListChanged: false},
				Prompts:   &PromptsCapability{ListChanged: false},
			},
			ServerInfo: ServerInfo{
				Name:    ServerName,
				Version: ServerVersion,
			},
			Instructions: "DropRelay 临时中转站 MCP 服务：支持创建临时文本/代码便签、上传多文件与图片生成 4 位数字提取码与二维码分享链接、检视/提取/下载中转内容及提前物理销毁。",
		}
		return newResultResponse(req.ID, res), true

	case "ping":
		return newResultResponse(req.ID, map[string]any{}), true

	case "tools/list":
		return newResultResponse(req.ID, map[string]any{
			"tools": ToolsCatalog(false),
		}), true

	case "tools/call":
		var params CallToolParams
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return newErrorResponse(req.ID, ErrCodeInvalidParams, "tools/call 参数无效，需指定工具 name"), true
		}
		result, rpcErr := s.executeTool(ctx, callCtx, strings.TrimSpace(params.Name), params.Arguments)
		if rpcErr != nil {
			return newErrorResponse(req.ID, rpcErr.Code, rpcErr.Message), true
		}
		return newResultResponse(req.ID, result), true

	case "resources/list":
		return newResultResponse(req.ID, map[string]any{
			"resources": s.listResources(),
		}), true

	case "resources/templates/list":
		return newResultResponse(req.ID, map[string]any{
			"resourceTemplates": s.listResourceTemplates(),
		}), true

	case "resources/read":
		var params ReadResourceParams
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.URI) == "" {
			return newErrorResponse(req.ID, ErrCodeInvalidParams, "resources/read 需提供有效的 uri"), true
		}
		result, rpcErr := s.readResource(callCtx, params.URI)
		if rpcErr != nil {
			return newErrorResponse(req.ID, rpcErr.Code, rpcErr.Message), true
		}
		return newResultResponse(req.ID, result), true

	case "prompts/list":
		return newResultResponse(req.ID, map[string]any{
			"prompts": s.listPrompts(),
		}), true

	case "prompts/get":
		var params GetPromptParams
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return newErrorResponse(req.ID, ErrCodeInvalidParams, "prompts/get 需提供有效的 name"), true
		}
		result, rpcErr := s.getPrompt(strings.TrimSpace(params.Name), params.Arguments)
		if rpcErr != nil {
			return newErrorResponse(req.ID, rpcErr.Code, rpcErr.Message), true
		}
		return newResultResponse(req.ID, result), true

	default:
		return newErrorResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("不支持的 JSON-RPC 方法: %s", method)), true
	}
}
