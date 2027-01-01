package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"vitoolbox/internal/mcp"
)

func TestPublicAntiFlood_SharedWebAndPasswordlessMCPPerIPRateLimiting(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	initPwd := st.Admin().GeneratedInitialPassword()
	adminTok := loginAdminToken(t, ts, st, initPwd)
	adminAPI := st.Admin().AdminPath() + "/api"

	// Configure tight per-IP limits via Admin Policy API: max 2 creations per 60s window & max 2 active items per IP
	pol := st.Policy()
	pol.IPUploadLimitCount = 2
	pol.IPUploadWindowSeconds = 60
	pol.IPMaxActiveItems = 2
	if status, raw := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/settings/policy", pol); status != http.StatusOK {
		t.Fatalf("PUT policy failed: %d %s", status, string(raw))
	}

	// Verify /api/stats exposes the active per-IP fair-use limits
	_, pubStats := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/stats", "", nil)
	if int(pubStats["ip_upload_limit_count"].(float64)) != 2 || int(pubStats["ip_max_active_items"].(float64)) != 2 {
		t.Fatalf("expected /api/stats to expose per-IP limits, got %+v", pubStats)
	}

	floodIP := "198.51.100.44"
	normalUserIP := "203.0.113.77"

	postTextFromIP := func(ip, content string) (*http.Response, map[string]any) {
		rawBody, _ := json.Marshal(map[string]any{"content": content, "ttl": 300})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/relay/text", bytes.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /api/relay/text: %v", err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return res, out
	}

	callMCPCreateFromIP := func(ip, content string) mcp.CallToolResult {
		rpcPayload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "relay_create_text",
				"arguments": map[string]any{"content": content, "ttl_seconds": 300},
			},
		})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(rpcPayload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /mcp: %v", err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var env struct {
			Result mcp.CallToolResult `json:"result"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("decode MCP response: %v (%s)", err, string(raw))
		}
		return env.Result
	}

	// 1. Creation #1 from floodIP via Web REST -> 201 Created
	res1, body1 := postTextFromIP(floodIP, "web-item-1")
	if res1.StatusCode != http.StatusCreated || body1["ok"] != true {
		t.Fatalf("creation #1 expected 201, got %d %+v", res1.StatusCode, body1)
	}

	// 2. Creation #2 from the SAME floodIP via passwordless MCP -> succeeds (shared quota = 2/2)
	mcpRes2 := callMCPCreateFromIP(floodIP, "mcp-item-2")
	if mcpRes2.IsError {
		t.Fatalf("creation #2 via MCP expected success, got error: %+v", mcpRes2)
	}

	// 3. Creation #3..#12 from floodIP across Web Text, Web File Upload, and passwordless MCP MUST all be rejected!
	for i := 0; i < 8; i++ {
		resBlocked, bodyBlocked := postTextFromIP(floodIP, "flood-spam")
		if resBlocked.StatusCode != http.StatusTooManyRequests ||
			bodyBlocked["error_code"] != "RATE_LIMITED" ||
			resBlocked.Header.Get("Retry-After") == "" {
			t.Fatalf("flood attempt #%d expected 429 with Retry-After & RATE_LIMITED, got status=%d retry=%q body=%+v",
				i+1, resBlocked.StatusCode, resBlocked.Header.Get("Retry-After"), bodyBlocked)
		}
	}

	// Multipart file upload from floodIP is ALSO rejected with 429 pre-flight
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("kind", "pan")
	fw, _ := mw.CreateFormFile("files", "spam.bin")
	_, _ = fw.Write([]byte("spam-bytes"))
	_ = mw.Close()
	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/relay/upload", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("X-Forwarded-For", floodIP)
	upRes, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatalf("POST /api/relay/upload: %v", err)
	}
	_ = upRes.Body.Close()
	if upRes.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on multipart upload from rate-limited IP, got %d", upRes.StatusCode)
	}

	// Passwordless MCP creation from floodIP is ALSO rejected
	mcpBlocked := callMCPCreateFromIP(floodIP, "mcp-spam")
	if !mcpBlocked.IsError || len(mcpBlocked.Content) == 0 || !strings.Contains(mcpBlocked.Content[0].Text, "当前 IP") {
		t.Fatalf("expected MCP rate-limit error for floodIP, got %+v", mcpBlocked)
	}

	// 4. Meanwhile normalUserIP can still create items cleanly without interruption!
	resNormal, bodyNormal := postTextFromIP(normalUserIP, "legit-public-user")
	if resNormal.StatusCode != http.StatusCreated || bodyNormal["ok"] != true {
		t.Fatalf("expected normalUserIP unaffected (201), got %d %+v", resNormal.StatusCode, bodyNormal)
	}

	// 5. Public /api/stats isolates per-IP quota usage and never exposes node-wide operational counts,
	// whereas Admin /api/overview preserves full site-wide statistics.
	getStatsFromIP := func(ip string) map[string]any {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/stats", nil)
		req.Header.Set("X-Forwarded-For", ip)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET /api/stats: %v", err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("unmarshal /api/stats: %v (%s)", err, string(raw))
		}
		return out
	}

	floodStats := getStatsFromIP(floodIP)
	if _, leaked := floodStats["p2p_online"]; leaked {
		t.Fatalf("public /api/stats must not leak p2p_online: %+v", floodStats)
	}
	pubLimits, _ := floodStats["stats"].(map[string]any)
	for _, forbidden := range []string{"pan_used", "img_files_used", "txt_used", "total_bytes_used", "total_processed_count"} {
		if _, leaked := pubLimits[forbidden]; leaked {
			t.Fatalf("public /api/stats.stats must not leak %s: %+v", forbidden, pubLimits)
		}
	}
	floodQuota, _ := floodStats["ip_quota"].(map[string]any)
	if int(floodQuota["active_items_used"].(float64)) != 2 || int(floodQuota["window_count_used"].(float64)) != 2 {
		t.Fatalf("expected floodIP quota used=2/2, got %+v", floodQuota)
	}
	freshQuota, _ := getStatsFromIP("203.0.113.250")["ip_quota"].(map[string]any)
	if int(freshQuota["active_items_used"].(float64)) != 0 || int(freshQuota["window_count_used"].(float64)) != 0 || int(freshQuota["active_bytes_used"].(float64)) != 0 {
		t.Fatalf("expected fresh IP quota used=0, got %+v", freshQuota)
	}
	ovStatus, ovRaw := doAdminJSON(t, ts, adminTok, http.MethodGet, adminAPI+"/overview", nil)
	if ovStatus != http.StatusOK || !strings.Contains(string(ovRaw), `"total_processed_count"`) || !strings.Contains(string(ovRaw), `"p2p_online"`) {
		t.Fatalf("expected admin /overview to retain site-wide stats, got %d %s", ovStatus, string(ovRaw))
	}

	// 6. Audit log records relay.rate_limited for floodIP AND debounces all 10 blocked hits into 1 row!
	auditResp := fetchAuditList(t, ts, st, adminTok, "category=security&action=relay.rate_limited&page=1&page_size=50")
	if auditResp.Total != 1 {
		t.Fatalf("expected debounced relay.rate_limited audit count == 1 (anti-amplification), got total=%d items=%+v",
			auditResp.Total, auditResp.Items)
	}

	// 7. Setting ip_upload_limit_count=0 & ip_max_active_items=0 hot-disables per-IP limiting immediately
	pol.IPUploadLimitCount = 0
	pol.IPMaxActiveItems = 0
	if status, _ := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/settings/policy", pol); status != http.StatusOK {
		t.Fatalf("disable per-IP limit failed: %d", status)
	}
	resUnlim, _ := postTextFromIP(floodIP, "now-unlimited")
	if resUnlim.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 after setting per-IP limits to 0, got %d", resUnlim.StatusCode)
	}
}
