package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/db"
	"vitoolbox/internal/store"
)

// minimal 1x1 PNG image bytes for image upload & MCP image block tests.
var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54,
	0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05,
	0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00,
	0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42,
	0x60, 0x82,
}

func newTestMCPServer(t *testing.T) (*httptest.Server, *store.Store, *Server) {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.CleanupInterval = time.Hour
	cfg.SecretKey = "mcp-unit-test-secret"

	st, err := store.New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)

	mcpSrv := NewServer(st, ":18095", func() int { return 3 })
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", mcpSrv.HandleStreamableHTTP)
	mux.HandleFunc("/mcp/sse", mcpSrv.HandleSSE)
	mux.HandleFunc("/mcp/messages", mcpSrv.HandleSSEMessages)

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, st, mcpSrv
}

func postRPC(t *testing.T, url, sessionID, token string, payload any) (*http.Response, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal rpc: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sessionID != "" {
		req.Header.Set(HeaderSessionID, sessionID)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return res, body
}

func callToolJSON(t *testing.T, mcpURL, sessionID, token, toolName string, args map[string]any) (CallToolResult, map[string]any) {
	t.Helper()
	res, body := postRPC(t, mcpURL, sessionID, token, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("tools/call %s expected HTTP 200, got %d: %s", toolName, res.StatusCode, string(body))
	}
	var rpcResp struct {
		Result CallToolResult `json:"result"`
		Error  *RPCError      `json:"error"`
	}
	if err := json.Unmarshal(body, &rpcResp); err != nil {
		t.Fatalf("unmarshal tools/call %s response: %v (%s)", toolName, err, string(body))
	}
	if rpcResp.Error != nil {
		t.Fatalf("tools/call %s unexpected RPC error: %+v", toolName, rpcResp.Error)
	}
	var parsed map[string]any
	if len(rpcResp.Result.Content) > 0 && rpcResp.Result.Content[0].Type == "text" {
		_ = json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &parsed)
	}
	return rpcResp.Result, parsed
}

func TestStreamableHTTP_LifecycleResourcesPromptsAndAllTools(t *testing.T) {
	ts, st, _ := newTestMCPServer(t)
	mcpURL := ts.URL + "/mcp"

	// 1. CORS OPTIONS preflight
	optReq, _ := http.NewRequest(http.MethodOptions, mcpURL, nil)
	optReq.Header.Set("Origin", "https://kettu.app")
	optRes, err := http.DefaultClient.Do(optReq)
	if err != nil {
		t.Fatalf("OPTIONS /mcp: %v", err)
	}
	_ = optRes.Body.Close()
	if optRes.StatusCode != http.StatusNoContent || optRes.Header.Get("Access-Control-Expose-Headers") != HeaderSessionID {
		t.Fatalf("unexpected OPTIONS response: status=%d headers=%v", optRes.StatusCode, optRes.Header)
	}

	// 2. initialize (2025-03-26 & 2024-11-05 negotiation) + Mcp-Session-Id
	initRes, initBody := postRPC(t, mcpURL, "", "", map[string]any{
		"jsonrpc": "2.0",
		"id":      "init-1",
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": ProtocolVersion20241105,
			"clientInfo":      map[string]any{"name": "test-client", "version": "1.0"},
		},
	})
	if initRes.StatusCode != http.StatusOK {
		t.Fatalf("initialize expected 200, got %d: %s", initRes.StatusCode, string(initBody))
	}
	sid := initRes.Header.Get(HeaderSessionID)
	if sid == "" {
		t.Fatalf("expected Mcp-Session-Id header on initialize")
	}
	var initRPC struct {
		Result InitializeResult `json:"result"`
	}
	_ = json.Unmarshal(initBody, &initRPC)
	if initRPC.Result.ProtocolVersion != ProtocolVersion20241105 || initRPC.Result.ServerInfo.Name != ServerName {
		t.Fatalf("unexpected initialize result: %+v", initRPC.Result)
	}

	// notifications/initialized returns 202 Accepted with empty body
	notifRes, notifBody := postRPC(t, mcpURL, sid, "", map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if notifRes.StatusCode != http.StatusAccepted || len(notifBody) != 0 {
		t.Fatalf("expected 202 empty body for notification, got %d %q", notifRes.StatusCode, string(notifBody))
	}

	// ping & batch request
	batchRes, batchBody := postRPC(t, mcpURL, sid, "", []map[string]any{
		{"jsonrpc": "2.0", "id": 10, "method": "ping"},
		{"jsonrpc": "2.0", "id": 11, "method": "tools/list"},
	})
	if batchRes.StatusCode != http.StatusOK {
		t.Fatalf("batch expected 200, got %d", batchRes.StatusCode)
	}
	var batchOut []Response
	if err := json.Unmarshal(batchBody, &batchOut); err != nil || len(batchOut) != 2 {
		t.Fatalf("unexpected batch output: err=%v body=%s", err, string(batchBody))
	}

	// Verify tools/list does NOT expose local_path on remote HTTP /mcp
	if strings.Contains(string(batchBody), `"local_path"`) {
		t.Fatalf("remote HTTP tools/list must not advertise local_path: %s", string(batchBody))
	}

	// 3. Tool 7: relay_server_status
	stRes, stMap := callToolJSON(t, mcpURL, sid, "", "relay_server_status", nil)
	if stRes.IsError || stMap["ok"] != true || stMap["allow_upload"] != true || int(stMap["p2p_online"].(float64)) != 3 {
		t.Fatalf("unexpected relay_server_status: %+v", stMap)
	}

	// 4. Tool 1 & 2: relay_create_text + relay_extract_text (with password & burn_after_read)
	txtRes, txtMap := callToolJSON(t, mcpURL, sid, "", "relay_create_text", map[string]any{
		"content":         "SECRET_TOKEN=vitoolbox-2026\nLINE2=ok",
		"title":           "线上配置密钥",
		"ttl_seconds":     600,
		"burn_after_read": true,
		"password":        "pass1234",
	})
	if txtRes.IsError || txtMap["ok"] != true {
		t.Fatalf("relay_create_text failed: %+v", txtMap)
	}
	txtCode, _ := txtMap["code"].(string)
	if len(txtCode) != 4 || !strings.Contains(txtMap["share_url"].(string), "/txt?code="+txtCode) {
		t.Fatalf("unexpected relay_create_text payload: %+v", txtMap)
	}

	// relay_inspect WITHOUT password does not burn and hides nothing sensitive
	inspLockedRes, inspLocked := callToolJSON(t, mcpURL, sid, "", "relay_inspect", map[string]any{"code": txtCode})
	if inspLockedRes.IsError || inspLocked["unlocked"] != false || inspLocked["has_password"] != true {
		t.Fatalf("expected locked inspect view, got %+v", inspLocked)
	}

	// Wrong password on relay_extract_text returns tool isError=true
	badExtRes, _ := callToolJSON(t, mcpURL, sid, "", "relay_extract_text", map[string]any{
		"code":     txtCode,
		"password": "wrong",
	})
	if !badExtRes.IsError {
		t.Fatalf("expected isError=true for wrong password")
	}

	// Right password extracts exact text and triggers burn_after_read
	okExtRes, okExtMap := callToolJSON(t, mcpURL, sid, "", "relay_extract_text", map[string]any{
		"code":     txtCode,
		"password": "pass1234",
	})
	if okExtRes.IsError || okExtMap["content"] != "SECRET_TOKEN=vitoolbox-2026\nLINE2=ok" || okExtMap["burned_now"] != true {
		t.Fatalf("unexpected relay_extract_text result: %+v", okExtMap)
	}

	// Second extraction after burn fails
	burnedExtRes, _ := callToolJSON(t, mcpURL, sid, "", "relay_extract_text", map[string]any{
		"code":     txtCode,
		"password": "pass1234",
	})
	if !burnedExtRes.IsError {
		t.Fatalf("expected burned text item to reject second extract")
	}

	// 5. Security boundary: remote HTTP /mcp MUST reject local_path to prevent arbitrary server file read!
	secSecretFile := filepath.Join(t.TempDir(), "server-secret.txt")
	_ = os.WriteFile(secSecretFile, []byte("TOP-SECRET-SERVER-FILE"), 0o600)
	secRes, secMap := callToolJSON(t, mcpURL, sid, "", "relay_upload_file", map[string]any{
		"kind": "pan",
		"files": []map[string]any{
			{"filename": "leak.txt", "local_path": secSecretFile},
		},
	})
	if !secRes.IsError || !strings.Contains(secMap["error"].(string), "严禁") {
		t.Fatalf("expected remote local_path upload rejected, got isError=%v map=%+v", secRes.IsError, secMap)
	}

	// 6. Tool 3, 4, 5, 6: relay_upload_file (text + binary + image), relay_inspect, relay_download_file, relay_destroy
	binaryPayload := []byte{0x00, 0x01, 0x02, 0xff, 0xfe, 0x80, 0x00, 0x42}
	upRes, upMap := callToolJSON(t, mcpURL, sid, "", "relay_upload_file", map[string]any{
		"kind":            "pan",
		"title":           "多格式工程包",
		"burn_after_read": false,
		"max_downloads":   5,
		"password":        "pkgpwd",
		"files": []map[string]any{
			{
				"filename":     "hello.go",
				"text_content": "package main\nfunc main() {}\n",
			},
			{
				"filename":       "blob.bin",
				"content_base64": base64.StdEncoding.EncodeToString(binaryPayload),
			},
		},
	})
	if upRes.IsError || upMap["ok"] != true {
		t.Fatalf("relay_upload_file pan failed: %+v", upMap)
	}
	panCode := upMap["code"].(string)
	manageTok := upMap["manage_token"].(string)

	// Upload image to kind=img
	imgUpRes, imgUpMap := callToolJSON(t, mcpURL, sid, "", "relay_upload_file", map[string]any{
		"kind": "img",
		"files": []map[string]any{
			{
				"filename":       "pixel.png",
				"content_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG),
			},
		},
	})
	if imgUpRes.IsError || imgUpMap["ok"] != true {
		t.Fatalf("relay_upload_file img failed: %+v", imgUpMap)
	}
	imgCode := imgUpMap["code"].(string)

	// relay_inspect unlocked with password lists both files + download URLs
	inspRes, inspMap := callToolJSON(t, mcpURL, sid, "", "relay_inspect", map[string]any{
		"code":     panCode,
		"password": "pkgpwd",
	})
	if inspRes.IsError || inspMap["unlocked"] != true || len(inspMap["files"].([]any)) != 2 {
		t.Fatalf("unexpected unlocked relay_inspect: %+v", inspMap)
	}

	// relay_download_file on text file ("hello.go") returns UTF-8 text block
	dlTextRes, dlTextMeta := callToolJSON(t, mcpURL, sid, "", "relay_download_file", map[string]any{
		"code":     panCode,
		"file_id":  "hello.go",
		"password": "pkgpwd",
	})
	if dlTextRes.IsError || dlTextMeta["delivery_mode"] != "text" || len(dlTextRes.Content) != 2 || dlTextRes.Content[1].Text != "package main\nfunc main() {}\n" {
		t.Fatalf("unexpected text relay_download_file: meta=%+v content=%+v", dlTextMeta, dlTextRes.Content)
	}

	// relay_download_file on binary file ("blob.bin") returns url_only without burning
	dlBinRes, dlBinMeta := callToolJSON(t, mcpURL, sid, "", "relay_download_file", map[string]any{
		"code":     panCode,
		"file_id":  "1",
		"password": "pkgpwd",
	})
	if dlBinRes.IsError || dlBinMeta["delivery_mode"] != "url_only" || dlBinMeta["download_url"] == "" {
		t.Fatalf("unexpected binary relay_download_file: %+v", dlBinMeta)
	}

	// relay_download_file on image returns MCP image block (base64 + image/png)
	dlImgRes, dlImgMeta := callToolJSON(t, mcpURL, sid, "", "relay_download_file", map[string]any{
		"code": imgCode,
	})
	if dlImgRes.IsError || dlImgMeta["delivery_mode"] != "image" || len(dlImgRes.Content) != 2 ||
		dlImgRes.Content[1].Type != "image" || dlImgRes.Content[1].MimeType != "image/png" {
		t.Fatalf("unexpected image relay_download_file: meta=%+v content=%+v", dlImgMeta, dlImgRes.Content)
	}

	// Resources & ResourceTemplates: drop-relay://status and drop-relay://relay/{code} (plus legacy vitoolbox:// fallback)
	_, resListBody := postRPC(t, mcpURL, sid, "", map[string]any{"jsonrpc": "2.0", "id": 20, "method": "resources/list"})
	if !strings.Contains(string(resListBody), "drop-relay://status") {
		t.Fatalf("missing drop-relay://status in resources/list: %s", string(resListBody))
	}
	_, tplListBody := postRPC(t, mcpURL, sid, "", map[string]any{"jsonrpc": "2.0", "id": 21, "method": "resources/templates/list"})
	if !strings.Contains(string(tplListBody), "drop-relay://relay/{code}") {
		t.Fatalf("missing drop-relay://relay/{code} in templates/list: %s", string(tplListBody))
	}
	_, readStatusBody := postRPC(t, mcpURL, sid, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      22,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "drop-relay://status"},
	})
	var readStatusRPC struct {
		Result ReadResourceResult `json:"result"`
	}
	if err := json.Unmarshal(readStatusBody, &readStatusRPC); err != nil || len(readStatusRPC.Result.Contents) != 1 ||
		!strings.Contains(readStatusRPC.Result.Contents[0].Text, `"allow_upload": true`) {
		t.Fatalf("unexpected drop-relay://status read: %s", string(readStatusBody))
	}
	_, readRelayBody := postRPC(t, mcpURL, sid, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      23,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "drop-relay://relay/" + imgCode},
	})
	if !strings.Contains(string(readRelayBody), "pixel.png") {
		t.Fatalf("unexpected drop-relay://relay/%s read: %s", imgCode, string(readRelayBody))
	}
	// Verify legacy vitoolbox:// URI backward compatibility
	_, legacyStatusBody := postRPC(t, mcpURL, sid, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      24,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "vitoolbox://status"},
	})
	var legacyStatusRPC struct {
		Result ReadResourceResult `json:"result"`
	}
	if err := json.Unmarshal(legacyStatusBody, &legacyStatusRPC); err != nil || len(legacyStatusRPC.Result.Contents) != 1 ||
		!strings.Contains(legacyStatusRPC.Result.Contents[0].Text, `"allow_upload": true`) {
		t.Fatalf("unexpected legacy vitoolbox://status read: %s", string(legacyStatusBody))
	}

	// Prompts: prompts/list & prompts/get
	_, prListBody := postRPC(t, mcpURL, sid, "", map[string]any{"jsonrpc": "2.0", "id": 30, "method": "prompts/list"})
	if !strings.Contains(string(prListBody), "share-code-or-text") || !strings.Contains(string(prListBody), "extract-by-code") {
		t.Fatalf("missing built-in prompts: %s", string(prListBody))
	}
	_, prGetBody := postRPC(t, mcpURL, sid, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      31,
		"method":  "prompts/get",
		"params": map[string]any{
			"name":      "extract-by-code",
			"arguments": map[string]string{"code": imgCode},
		},
	})
	if !strings.Contains(string(prGetBody), imgCode) {
		t.Fatalf("unexpected prompts/get response: %s", string(prGetBody))
	}

	// Maintenance mode (allow_upload=false) blocks creation/upload via MCP
	pol := st.Policy()
	pol.AllowUpload = false
	if _, err := st.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	maintRes, maintMap := callToolJSON(t, mcpURL, sid, "", "relay_create_text", map[string]any{"content": "blocked"})
	if !maintRes.IsError || !strings.Contains(maintMap["error"].(string), "维护模式") {
		t.Fatalf("expected maintenance mode error, got %+v", maintMap)
	}
	pol.AllowUpload = true
	_, _ = st.Admin().UpdatePolicy(pol)

	// relay_destroy using manage_token wipes panCode
	delRes, delMap := callToolJSON(t, mcpURL, sid, "", "relay_destroy", map[string]any{
		"code":  panCode,
		"token": manageTok,
	})
	if delRes.IsError || delMap["destroyed"] != true {
		t.Fatalf("relay_destroy failed: %+v", delMap)
	}
	afterDelRes, _ := callToolJSON(t, mcpURL, sid, "", "relay_inspect", map[string]any{"code": panCode})
	if !afterDelRes.IsError {
		t.Fatalf("expected destroyed item inspect to fail")
	}

	// Verify audit logs recorded actor="mcp"
	logs, total, err := st.Audit().Query(context.Background(), db.AuditFilter{Actor: "mcp", Page: 1, PageSize: 50})
	if err != nil || total < 6 || len(logs) < 6 {
		t.Fatalf("expected >=6 audit logs for actor=mcp, got total=%d err=%v", total, err)
	}

	// DELETE /mcp terminates session -> subsequent POST with terminated Mcp-Session-Id returns 404
	delSessReq, _ := http.NewRequest(http.MethodDelete, mcpURL, nil)
	delSessReq.Header.Set(HeaderSessionID, sid)
	delSessRes, err := http.DefaultClient.Do(delSessReq)
	if err != nil {
		t.Fatalf("DELETE /mcp: %v", err)
	}
	_ = delSessRes.Body.Close()
	if delSessRes.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /mcp expected 204, got %d", delSessRes.StatusCode)
	}
	deadRes, _ := postRPC(t, mcpURL, sid, "", map[string]any{"jsonrpc": "2.0", "id": 99, "method": "ping"})
	if deadRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for terminated session ID, got %d", deadRes.StatusCode)
	}
}

func TestLegacySSETransport_AndTokenSessionRevocation(t *testing.T) {
	ts, st, _ := newTestMCPServer(t)

	// Enable mcp_require_token and issue a token
	pol := st.Policy()
	pol.MCPRequireToken = true
	if _, err := st.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	tokMeta, rawToken, err := st.Admin().CreateMCPToken(context.Background(), "SSE桌面客户端")
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	// Unauthenticated GET /mcp/sse must return 401
	unauthRes, err := http.Get(ts.URL + "/mcp/sse")
	if err != nil {
		t.Fatalf("GET /mcp/sse: %v", err)
	}
	_ = unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth SSE, got %d", unauthRes.StatusCode)
	}

	// Authenticated GET /mcp/sse via Bearer header
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sseReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/mcp/sse", nil)
	sseReq.Header.Set("Authorization", "Bearer "+rawToken)
	sseRes, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("authenticated GET /mcp/sse: %v", err)
	}
	defer sseRes.Body.Close()
	if sseRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on SSE stream, got %d", sseRes.StatusCode)
	}

	reader := bufio.NewReader(sseRes.Body)
	readSSEEvent := func() (string, string) {
		var evType, evData string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("read SSE line: %v", err)
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if evType != "" || evData != "" {
					return evType, evData
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if strings.HasPrefix(line, "event:") {
				evType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				evData = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			}
		}
	}

	evType, endpointPath := readSSEEvent()
	if evType != "endpoint" || !strings.HasPrefix(endpointPath, "/mcp/messages?sessionId=") {
		t.Fatalf("expected endpoint SSE event, got type=%q data=%q", evType, endpointPath)
	}

	// POST initialize to endpointPath WITHOUT repeating Authorization header -> works via authenticated SSE session!
	msgURL := ts.URL + endpointPath
	postRes, _ := postRPC(t, msgURL, "", "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": ProtocolVersion20241105},
	})
	if postRes.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /mcp/messages expected 202, got %d", postRes.StatusCode)
	}

	msgEv, msgData := readSSEEvent()
	if msgEv != "message" || !strings.Contains(msgData, `"drop-relay-mcp"`) {
		t.Fatalf("unexpected SSE initialize response: event=%q data=%s", msgEv, msgData)
	}

	// Revoking the token immediately blocks further POSTs on the existing SSE session!
	if _, err := st.Admin().DeleteMCPToken(context.Background(), tokMeta.ID); err != nil {
		t.Fatalf("DeleteMCPToken: %v", err)
	}
	revokedRes, _ := postRPC(t, msgURL, "", "", map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "ping",
	})
	if revokedRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after token revocation on SSE session, got %d", revokedRes.StatusCode)
	}
}

func TestStdioProxy_LocalFileUploadAndZeroStdoutPollution(t *testing.T) {
	ts, st, _ := newTestMCPServer(t)

	pol := st.Policy()
	pol.MCPRequireToken = true
	_, _ = st.Admin().UpdatePolicy(pol)
	_, rawToken, err := st.Admin().CreateMCPToken(context.Background(), "Stdio本地代理")
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	// Create a local file on the "client" filesystem
	clientFile := filepath.Join(t.TempDir(), "client-report.md")
	clientContent := "# ViToolbox Stdio Upload\nLocal file uploaded cleanly!\n"
	if err := os.WriteFile(clientFile, []byte(clientContent), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	var stdinBuf bytes.Buffer
	writeReq := func(v any) {
		b, _ := json.Marshal(v)
		stdinBuf.Write(b)
		stdinBuf.WriteByte('\n')
	}
	writeReq(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": ProtocolVersion20250326},
	})
	writeReq(map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	writeReq(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	})
	writeReq(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "relay_upload_file",
			"arguments": map[string]any{
				"kind":  "pan",
				"title": "客户端本地上传",
				"files": []map[string]any{
					{"local_path": clientFile},
				},
			},
		},
	})

	var stdoutBuf, stderrBuf bytes.Buffer
	if err := RunStdioProxy(context.Background(), StdioOptions{
		ServerURL: ts.URL,
		Token:     rawToken,
	}, &stdinBuf, &stdoutBuf, &stderrBuf); err != nil {
		t.Fatalf("RunStdioProxy: %v (stderr=%s)", err, stderrBuf.String())
	}

	lines := strings.Split(strings.TrimSpace(stdoutBuf.String()), "\n")
	// Expect exactly 3 JSON-RPC response lines (id 1, id 2, id 3; notification emits nothing)
	if len(lines) != 3 {
		t.Fatalf("expected 3 pure JSON-RPC lines on stdout, got %d:\n%s", len(lines), stdoutBuf.String())
	}
	for i, line := range lines {
		var check map[string]any
		if err := json.Unmarshal([]byte(line), &check); err != nil {
			t.Fatalf("stdout line %d is not valid JSON-RPC: %v (%s)", i+1, err, line)
		}
	}

	// Line 2 (tools/list in stdio mode) MUST advertise local_path
	if !strings.Contains(lines[1], `"local_path"`) {
		t.Fatalf("expected stdio tools/list to advertise local_path: %s", lines[1])
	}

	// Line 3 (relay_upload_file with local_path) MUST return a valid 4-digit code persisted in store
	var uploadRPC struct {
		Result CallToolResult `json:"result"`
	}
	_ = json.Unmarshal([]byte(lines[2]), &uploadRPC)
	if uploadRPC.Result.IsError || len(uploadRPC.Result.Content) == 0 {
		t.Fatalf("stdio local file upload failed: %s", lines[2])
	}
	var upMeta map[string]any
	_ = json.Unmarshal([]byte(uploadRPC.Result.Content[0].Text), &upMeta)
	code, _ := upMeta["code"].(string)
	if len(code) != 4 {
		t.Fatalf("expected 4-digit code from stdio upload, got %+v", upMeta)
	}

	// Verify the uploaded local file is actually stored in the server with exact content!
	_, entry, rc, release, err := st.OpenFileStream(context.Background(), code, "0", "", "", false)
	if err != nil {
		t.Fatalf("OpenFileStream on stdio-uploaded item: %v", err)
	}
	gotBytes, _ := io.ReadAll(rc)
	_ = rc.Close()
	release()
	if entry.Name != "client-report.md" || string(gotBytes) != clientContent {
		t.Fatalf("uploaded content mismatch: name=%q got=%q", entry.Name, string(gotBytes))
	}
}
