package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"vitoolbox/internal/db"
	"vitoolbox/internal/mcp"
)

func TestMCPIntegration_AdminTokensAuthAuditHotSwitchAndCLISubprocess(t *testing.T) {
	ts, st := newTestHTTPServer(t)

	// 1. /mcp-hub SPA route & /js/mcp.js embedded asset return 200 OK
	for _, route := range []string{"/mcp-hub", "/js/mcp.js"} {
		res, err := http.Get(ts.URL + route)
		if err != nil {
			t.Fatalf("GET %s: %v", route, err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || len(raw) == 0 {
			t.Fatalf("GET %s expected 200 non-empty, got %d", route, res.StatusCode)
		}
	}

	// 2. /api/stats exposes mcp_enabled=true and mcp_require_token=false by default
	_, pubStats := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/stats", "", nil)
	if pubStats["mcp_enabled"] != true || pubStats["mcp_require_token"] != false {
		t.Fatalf("expected default mcp_enabled=true, mcp_require_token=false in /api/stats, got %+v", pubStats)
	}

	adminPath := st.Admin().AdminPath()
	initPwd := st.Admin().GeneratedInitialPassword()

	// 3. Unauthenticated access to <adminPath>/api/mcp/* returns 401 (while /api/admin/mcp/* returns 404)
	if status, _ := doAdminJSON(t, ts, "", http.MethodGet, "/api/admin/mcp/tokens", nil); status != http.StatusNotFound {
		t.Fatalf("legacy /api/admin/mcp/tokens expected 404, got %d", status)
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, adminPath + "/api/mcp/tokens"},
		{http.MethodPost, adminPath + "/api/mcp/tokens"},
		{http.MethodDelete, adminPath + "/api/mcp/tokens/mtk_none"},
		{http.MethodPut, adminPath + "/api/mcp/settings"},
	} {
		if status, _ := doAdminJSON(t, ts, "", tc.method, tc.path, nil); status != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s %s expected 401, got %d", tc.method, tc.path, status)
		}
	}

	adminTok := loginAdminToken(t, ts, st, initPwd)

	// 4. Create an MCP token -> returns plaintext "vtk_..." once; list endpoint masks it; DB stores only SHA-256 hash
	status, rawCreate := doAdminJSON(t, ts, adminTok, http.MethodPost, adminPath+"/api/mcp/tokens", map[string]string{
		"name": "Kettu开发机",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/admin/mcp/tokens expected 201, got %d: %s", status, string(rawCreate))
	}
	var created struct {
		OK    bool        `json:"ok"`
		Token string      `json:"token"`
		Item  db.MCPToken `json:"item"`
	}
	if err := json.Unmarshal(rawCreate, &created); err != nil || !created.OK || !strings.HasPrefix(created.Token, "vtk_") {
		t.Fatalf("unexpected create token response: %s (err=%v)", string(rawCreate), err)
	}
	plainMCPToken := created.Token

	// List tokens MUST NOT contain plainMCPToken or token_hash
	status, rawList := doAdminJSON(t, ts, adminTok, http.MethodGet, adminPath+"/api/mcp/tokens", nil)
	if status != http.StatusOK {
		t.Fatalf("GET %s/api/mcp/tokens expected 200, got %d", adminPath, status)
	}
	if strings.Contains(string(rawList), plainMCPToken) {
		t.Fatalf("GET %s/api/mcp/tokens leaked plaintext token: %s", adminPath, string(rawList))
	}

	// Verify SQLite table does NOT store plaintext token
	var storedHash string
	if err := st.Database().Current().SQL().QueryRow("SELECT token_hash FROM mcp_tokens WHERE id = ?", created.Item.ID).Scan(&storedHash); err != nil {
		t.Fatalf("query mcp_tokens: %v", err)
	}
	if storedHash == "" || storedHash == plainMCPToken {
		t.Fatalf("expected SHA-256 hash stored in DB, got %q", storedHash)
	}

	// 5. Turn ON mcp_require_token via PUT <adminPath>/api/mcp/settings
	status, _ = doAdminJSON(t, ts, adminTok, http.MethodPut, adminPath+"/api/mcp/settings", map[string]any{
		"mcp_enabled":       true,
		"mcp_require_token": true,
	})
	if status != http.StatusOK {
		t.Fatalf("PUT %s/api/mcp/settings expected 200, got %d", adminPath, status)
	}
	_, pubStats = doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/stats", "", nil)
	if pubStats["mcp_require_token"] != true {
		t.Fatalf("expected /api/stats mcp_require_token=true, got %+v", pubStats)
	}

	// Unauthenticated POST /mcp and bad token POST /mcp must both fail with 401 and record mcp.auth_failed
	resNoAuth, _ := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if resNoAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resNoAuth.StatusCode)
	}
	resBadTok, _ := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", "vtk_invalid_token_1234567890", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if resBadTok.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with invalid token, got %d", resBadTok.StatusCode)
	}

	// Authenticated POST /mcp via Bearer header AND via ?token= query param both succeed!
	resBearer, rpcBearer := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", plainMCPToken, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "relay_create_text",
			"arguments": map[string]any{"content": "hello-from-authenticated-mcp", "title": "MCP测试便签"},
		},
	})
	if resBearer.StatusCode != http.StatusOK || rpcBearer["error"] != nil {
		t.Fatalf("authenticated /mcp call failed: status=%d body=%+v", resBearer.StatusCode, rpcBearer)
	}
	resQuery, rpcQuery := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp?token="+plainMCPToken, "", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "ping",
	})
	if resQuery.StatusCode != http.StatusOK || rpcQuery["error"] != nil {
		t.Fatalf("query token /mcp call failed: status=%d body=%+v", resQuery.StatusCode, rpcQuery)
	}

	// Check token use_count incremented to 2 and last_used_at is populated
	_, rawListAfter := doAdminJSON(t, ts, adminTok, http.MethodGet, adminPath+"/api/mcp/tokens", nil)
	var listData struct {
		Tokens []db.MCPToken `json:"tokens"`
	}
	_ = json.Unmarshal(rawListAfter, &listData)
	if len(listData.Tokens) != 1 || listData.Tokens[0].UseCount != 2 || listData.Tokens[0].LastUsedAt == nil {
		t.Fatalf("expected use_count=2 and non-nil last_used_at, got %+v", listData.Tokens)
	}

	// 6. Test real CLI subprocess `-mcp-stdio` against running HTTP server with `-mcp-token`!
	binPath := filepath.Join(t.TempDir(), "vitoolbox-test-bin")
	buildCmd := exec.Command("go", "build", "-o", binPath, "../..")
	buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build vitoolbox binary for stdio test: %v\n%s", err, string(out))
	}

	localUploadFile := filepath.Join(t.TempDir(), "local-note.txt")
	_ = os.WriteFile(localUploadFile, []byte("stdio-subprocess-upload-ok"), 0o600)

	initLine, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": mcp.ProtocolVersion20250326},
	})
	uploadLine, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name": "relay_upload_file",
			"arguments": map[string]any{
				"kind":  "pan",
				"files": []map[string]any{{"local_path": localUploadFile}},
			},
		},
	})
	var subStdin, subStdout, subStderr bytes.Buffer
	subStdin.Write(initLine)
	subStdin.WriteByte('\n')
	subStdin.Write(uploadLine)
	subStdin.WriteByte('\n')

	subCmd := exec.Command(binPath, "-mcp-stdio", "-mcp-url", ts.URL, "-mcp-token", plainMCPToken)
	subCmd.Stdin = &subStdin
	subCmd.Stdout = &subStdout
	subCmd.Stderr = &subStderr
	if err := subCmd.Run(); err != nil {
		t.Fatalf("vitoolbox -mcp-stdio subprocess failed: %v\nstderr=%s\nstdout=%s", err, subStderr.String(), subStdout.String())
	}
	outLines := strings.Split(strings.TrimSpace(subStdout.String()), "\n")
	if len(outLines) != 2 {
		t.Fatalf("unexpected -mcp-stdio subprocess stdout (%d lines):\n%s", len(outLines), subStdout.String())
	}
	var subUploadRPC struct {
		Result mcp.CallToolResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(outLines[1]), &subUploadRPC); err != nil || subUploadRPC.Result.IsError ||
		len(subUploadRPC.Result.Content) == 0 || !strings.Contains(subUploadRPC.Result.Content[0].Text, `"share_url"`) {
		t.Fatalf("unexpected -mcp-stdio upload result: err=%v line=%s", err, outLines[1])
	}

	// 7. Verify runtime DB hot-switch preserves MCP tokens!
	switchedSQLite := filepath.Join(t.TempDir(), "switched.db")
	status, rawSw := doAdminJSON(t, ts, adminTok, http.MethodPut, adminPath+"/api/db", map[string]any{
		"driver":      "sqlite",
		"sqlite_path": switchedSQLite,
		"hot_switch":  true,
	})
	if status != http.StatusOK {
		t.Fatalf("DB hot switch failed: %d %s", status, string(rawSw))
	}
	resAfterSw, _ := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", plainMCPToken, map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "ping",
	})
	if resAfterSw.StatusCode != http.StatusOK {
		t.Fatalf("expected MCP token preserved across DB hot switch, got %d", resAfterSw.StatusCode)
	}

	// 8. Verify audit trail contains mcp.token.create, mcp.settings.update, mcp.auth_failed, and actor="mcp:Kettu开发机"
	auditAll := fetchAuditList(t, ts, st, adminTok, "page=1&page_size=100")
	sawTokCreate, sawSettings, sawAuthFail, sawNamedActor := false, false, false, false
	for _, entry := range auditAll.Items {
		if strings.Contains(entry.Detail, plainMCPToken) {
			t.Fatalf("audit log leaked plaintext MCP token: %+v", entry)
		}
		switch entry.Action {
		case "mcp.token.create":
			sawTokCreate = true
		case "mcp.settings.update":
			sawSettings = true
		case "mcp.auth_failed":
			sawAuthFail = true
		}
		if entry.Actor == "mcp:Kettu开发机" && entry.Action == "relay.create" {
			sawNamedActor = true
		}
	}
	if !sawTokCreate || !sawSettings || !sawAuthFail || !sawNamedActor {
		t.Fatalf("missing expected MCP audit events: create=%t settings=%t authFail=%t namedActor=%t",
			sawTokCreate, sawSettings, sawAuthFail, sawNamedActor)
	}

	// 9. Revoke token -> immediate 401; disable mcp_enabled -> immediate 503
	status, _ = doAdminJSON(t, ts, adminTok, http.MethodDelete, adminPath+"/api/mcp/tokens/"+created.Item.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("DELETE %s/api/mcp/tokens/%s expected 200, got %d", adminPath, created.Item.ID, status)
	}
	resRevoked, _ := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", plainMCPToken, map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "ping",
	})
	if resRevoked.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after token delete, got %d", resRevoked.StatusCode)
	}

	status, _ = doAdminJSON(t, ts, adminTok, http.MethodPut, adminPath+"/api/mcp/settings", map[string]any{
		"mcp_enabled":       false,
		"mcp_require_token": false,
	})
	if status != http.StatusOK {
		t.Fatalf("disable MCP expected 200, got %d", status)
	}
	resDisabled, _ := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/mcp", "", map[string]any{
		"jsonrpc": "2.0", "id": 12, "method": "ping",
	})
	if resDisabled.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when MCP disabled, got %d", resDisabled.StatusCode)
	}
	sseDisabled, _ := http.Get(ts.URL + "/mcp/sse")
	_ = sseDisabled.Body.Close()
	if sseDisabled.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /mcp/sse when MCP disabled, got %d", sseDisabled.StatusCode)
	}
}
