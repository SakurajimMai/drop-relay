package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"vitoolbox/internal/config"
	"vitoolbox/internal/p2p"
	"vitoolbox/internal/store"
)

func TestQRRejectsPrivateFragments(t *testing.T) {
	const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, tc := range []struct {
		fragment string
		status   int
	}{
		{"", http.StatusOK},
		{"#section", http.StatusOK},
		{"#key=" + key, http.StatusBadRequest},
		{"#?k=" + key, http.StatusBadRequest},
		{"#id=1234&key=" + key, http.StatusBadRequest},
		{"#" + key, http.StatusBadRequest},
	} {
		link := "https://example.org/pan?code=1234" + tc.fragment
		req := httptest.NewRequest(http.MethodGet, "/api/qr?text="+url.QueryEscape(link), nil)
		rec := httptest.NewRecorder()
		new(Server).handleQR(rec, req)
		if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), key) {
			t.Errorf("QR %q: status %d, expected %d, no caching or key reflection", tc.fragment, rec.Code, tc.status)
		}
	}
}

func newCustomTestServer(t *testing.T, mutateCfg func(*config.Config)) (*httptest.Server, *store.Store) {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.SecretKey = "test-security-pack-secret"
	cfg.AdminPassword = "StrongTestAdminPwd99"
	cfg.AdminPath = "/panel-secpack8899"
	if mutateCfg != nil {
		mutateCfg(&cfg)
	}
	st, err := store.New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	srv, err := New(cfg, st, p2p.NewHub())
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { ts.Close() })
	return ts, st
}

func TestSecurityPack_PinEnumerationLockoutAcrossRESTAndMCP(t *testing.T) {
	ts, st := newCustomTestServer(t, func(cfg *config.Config) {
		cfg.IPExtractFailLimit = 4
		cfg.IPExtractWindowSec = 120
	})

	// Create 1 valid text item so we can prove self-owned valid PIN hits do NOT reset the attacker's miss counter.
	view, _, err := st.CreateTextItem(store.CreateOptions{
		Kind:       store.KindTxt,
		TTLSeconds: 600,
	}, []byte("legitimate secret payload"))
	if err != nil {
		t.Fatalf("CreateTextItem: %v", err)
	}

	attackerIP := "203.0.113.66"
	legitUserIP := "198.51.100.77"
	client := &http.Client{}

	doPeek := func(ip, code string) (int, apiError) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/relay/"+code, nil)
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET peek: %v", err)
		}
		defer resp.Body.Close()
		var parsed apiError
		_ = json.NewDecoder(resp.Body).Decode(&parsed)
		return resp.StatusCode, parsed
	}

	// Attacker misses 3 times, then hits their own valid PIN (must NOT reset the 3 misses!), then misses a 4th time -> locked out!
	for i := 0; i < 3; i++ {
		missCode := fmt.Sprintf("000%d", (i+1)%9+1)
		if missCode == view.Code {
			missCode = "0998"
		}
		status, _ := doPeek(attackerIP, missCode)
		if status != http.StatusNotFound {
			t.Fatalf("expected 404 on miss #%d, got %d", i+1, status)
		}
	}

	// Valid peek on view.Code succeeds right before hitting threshold, and MUST NOT clear failure history.
	if status, _ := doPeek(attackerIP, view.Code); status != http.StatusOK {
		t.Fatalf("expected valid peek before threshold to return 200, got %d", status)
	}

	// 4th miss reaches IPExtractFailLimit=4
	miss4 := "0999"
	if miss4 == view.Code {
		miss4 = "0997"
	}
	if status, _ := doPeek(attackerIP, miss4); status != http.StatusNotFound {
		t.Fatalf("expected 404 on 4th miss, got %d", status)
	}

	// Next probe from attackerIP (even on the REAL view.Code!) MUST be blocked with 429 EXTRACT_RATE_LIMITED!
	statusBlocked, blockedBody := doPeek(attackerIP, view.Code)
	if statusBlocked != http.StatusTooManyRequests || blockedBody.ErrorCode != ErrCodeExtractRateLimited || blockedBody.RetryAfterSec <= 0 {
		t.Fatalf("expected 429 EXTRACT_RATE_LIMITED for scanner IP, got status=%d body=%+v", statusBlocked, blockedBody)
	}

	// Attacker tries to bypass REST lockout via passwordless MCP relay_inspect -> MUST ALSO be blocked!
	mcpInitBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"scanner","version":"1.0"}}}`
	initReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(mcpInitBody))
	initReq.Header.Set("Content-Type", "application/json")
	initReq.Header.Set("X-Forwarded-For", attackerIP)
	initResp, err := client.Do(initReq)
	if err != nil {
		t.Fatalf("MCP initialize: %v", err)
	}
	mcpSID := initResp.Header.Get("Mcp-Session-Id")
	_ = initResp.Body.Close()

	mcpCallBody := fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"relay_inspect","arguments":{"code":%q}}}`, view.Code)
	mcpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(mcpCallBody))
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpReq.Header.Set("Mcp-Session-Id", mcpSID)
	mcpReq.Header.Set("X-Forwarded-For", attackerIP)
	mcpResp, err := client.Do(mcpReq)
	if err != nil {
		t.Fatalf("MCP tools/call: %v", err)
	}
	mcpRaw, _ := io.ReadAll(mcpResp.Body)
	_ = mcpResp.Body.Close()
	if !strings.Contains(string(mcpRaw), "EXTRACT_RATE_LIMITED") {
		t.Fatalf("expected MCP relay_inspect from locked IP to return EXTRACT_RATE_LIMITED, got: %s", string(mcpRaw))
	}

	// Meanwhile, legitimate recipient on a different IP extracts view.Code cleanly!
	statusLegit, _ := doPeek(legitUserIP, view.Code)
	if statusLegit != http.StatusOK {
		t.Fatalf("expected legitimate user IP to remain unaffected (200 OK), got %d", statusLegit)
	}
}

func TestSecurityPack_DistributedPasswordCooldownAndCreatorTokenImmunity(t *testing.T) {
	ts, st := newCustomTestServer(t, func(cfg *config.Config) {
		cfg.IPExtractFailLimit = 50
	})

	view, manageTok, err := st.CreateTextItem(store.CreateOptions{
		Kind:       store.KindTxt,
		TTLSeconds: 600,
		Password:   "CorrectHorse99",
	}, []byte("protected payload"))
	if err != nil {
		t.Fatalf("CreateTextItem: %v", err)
	}

	client := &http.Client{}
	tryPasswordFromIP := func(ip, pwd, tok string) (int, map[string]any) {
		payload, _ := json.Marshal(map[string]string{"password": pwd, "token": tok})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/relay/"+view.Code+"/extract", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST extract: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// Simulate 8 rotating proxy IPs hammering wrong passwords on the same PIN.
	for i := 1; i <= 7; i++ {
		status, out := tryPasswordFromIP(fmt.Sprintf("198.51.100.%d", i), fmt.Sprintf("wrong-%d", i), "")
		if status != http.StatusForbidden || out["error_code"] != ErrCodeInvalidPassword {
			t.Fatalf("attempt #%d expected 403 INVALID_PASSWORD, got status=%d body=%+v", i, status, out)
		}
	}

	// 8th consecutive wrong password triggers per-item PASSWORD_ATTEMPTS_LOCKED (HTTP 429)!
	status8, out8 := tryPasswordFromIP("198.51.100.8", "wrong-8", "")
	if status8 != http.StatusTooManyRequests || out8["error_code"] != ErrCodePasswordAttemptsLocked {
		t.Fatalf("attempt #8 expected 429 PASSWORD_ATTEMPTS_LOCKED, got status=%d body=%+v", status8, out8)
	}

	// Even a 9th fresh IP supplying the RIGHT password during cooldown sees PASSWORD_ATTEMPTS_LOCKED...
	status9, out9 := tryPasswordFromIP("198.51.100.9", "CorrectHorse99", "")
	if status9 != http.StatusTooManyRequests || out9["error_code"] != ErrCodePasswordAttemptsLocked {
		t.Fatalf("attempt #9 during cooldown expected 429 PASSWORD_ATTEMPTS_LOCKED, got status=%d body=%+v", status9, out9)
	}

	// ...WHILE the legitimate creator holding manage_token bypasses password guessing lock cleanly!
	statusCreator, outCreator := tryPasswordFromIP("198.51.100.10", "", manageTok)
	if statusCreator != http.StatusOK || outCreator["content"] != "protected payload" {
		t.Fatalf("expected creator manage_token to remain immune to password brute-force lock, got status=%d body=%+v", statusCreator, outCreator)
	}
}

func TestSecurityPack_MultiModePinHotSwitchAndZeroKnowledgeE2EE(t *testing.T) {
	ts, st := newCustomTestServer(t, nil)
	client := &http.Client{}

	// 1. Default 4d PIN mode
	v4d, _, err := st.CreateTextItem(store.CreateOptions{Kind: store.KindTxt, TTLSeconds: 600}, []byte("note-4d"))
	if err != nil || len(v4d.Code) != 4 {
		t.Fatalf("expected 4-digit PIN in 4d mode, got code=%q err=%v", v4d.Code, err)
	}

	// 2. Hot-switch policy to 6d (6-digit numeric)
	pol := st.Policy()
	pol.PinCodeMode = "6d"
	if _, err := st.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("SavePolicy 6d: %v", err)
	}
	v6d, _, err := st.CreateTextItem(store.CreateOptions{Kind: store.KindTxt, TTLSeconds: 600}, []byte("note-6d"))
	if err != nil || len(v6d.Code) != 6 {
		t.Fatalf("expected 6-digit PIN in 6d mode, got code=%q err=%v", v6d.Code, err)
	}

	// 3. Hot-switch policy to 6a (6-char unambiguous alphanumeric) + create Zero-Knowledge E2EE burn-after-read note!
	pol.PinCodeMode = "6a"
	if _, err := st.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("SavePolicy 6a: %v", err)
	}
	txtReqBody := `{"content":"DRT1.mockCiphertextPayload","ttl":600,"burn":true,"e2ee":true,"e2ee_meta":"DRM1.mockMetaPayload"}`
	respTxt, err := client.Post(ts.URL+"/api/relay/text", "application/json", strings.NewReader(txtReqBody))
	if err != nil {
		t.Fatalf("POST /api/relay/text E2EE: %v", err)
	}
	var createOut struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(respTxt.Body).Decode(&createOut)
	_ = respTxt.Body.Close()
	if !createOut.OK || len(createOut.Item.Code) != 6 || !createOut.Item.E2EE || createOut.Item.E2EEMeta != "DRM1.mockMetaPayload" {
		t.Fatalf("expected 6-char E2EE item, got %+v", createOut)
	}
	hasAlpha := false
	for _, ch := range createOut.Item.Code {
		if ch >= 'A' && ch <= 'Z' {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha {
		t.Fatalf("expected 6a PIN %q to contain at least one uppercase letter", createOut.Item.Code)
	}

	// 4. Verify historical 4d and 6d PINs remain extractable alongside 6a!
	for _, tc := range []struct {
		code string
		want string
	}{
		{v4d.Code, "note-4d"},
		{v6d.Code, "note-6d"},
	} {
		extResp, err := client.Post(ts.URL+"/api/relay/"+tc.code+"/extract", "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("extract %s: %v", tc.code, err)
		}
		var extOut struct {
			OK      bool   `json:"ok"`
			Content string `json:"content"`
		}
		_ = json.NewDecoder(extResp.Body).Decode(&extOut)
		_ = extResp.Body.Close()
		if !extOut.OK || extOut.Content != tc.want {
			t.Fatalf("cross-mode extract %s failed: got %+v", tc.code, extOut)
		}
	}

	// 5. MCP relay_extract_text MUST NOT accidentally burn the 1-time E2EE note!
	mcpInitBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"agent","version":"1.0"}}}`
	initResp, err := client.Post(ts.URL+"/mcp", "application/json", strings.NewReader(mcpInitBody))
	if err != nil {
		t.Fatalf("MCP init: %v", err)
	}
	mcpSID := initResp.Header.Get("Mcp-Session-Id")
	_ = initResp.Body.Close()

	mcpExtReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp",
		strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"relay_extract_text","arguments":{"code":%q}}}`, strings.ToLower(createOut.Item.Code))))
	mcpExtReq.Header.Set("Content-Type", "application/json")
	mcpExtReq.Header.Set("Mcp-Session-Id", mcpSID)
	mcpExtResp, err := client.Do(mcpExtReq)
	if err != nil {
		t.Fatalf("MCP extract E2EE: %v", err)
	}
	mcpExtRaw, _ := io.ReadAll(mcpExtResp.Body)
	_ = mcpExtResp.Body.Close()
	if !strings.Contains(string(mcpExtRaw), ErrCodeE2EEClientDecrypt) {
		t.Fatalf("expected MCP to protect E2EE burn-after-read note with E2EE_CLIENT_DECRYPT_REQUIRED, got: %s", string(mcpExtRaw))
	}

	// Browser recipient can still extract the unburned E2EE note (even using lowercase 6a code)!
	browserExtResp, err := client.Post(ts.URL+"/api/relay/"+strings.ToLower(createOut.Item.Code)+"/extract", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("browser extract E2EE: %v", err)
	}
	var browserExtOut struct {
		OK      bool           `json:"ok"`
		Content string         `json:"content"`
		Item    store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(browserExtResp.Body).Decode(&browserExtOut)
	_ = browserExtResp.Body.Close()
	if !browserExtOut.OK || !browserExtOut.Item.E2EE || !browserExtOut.Item.BurnedNow || browserExtOut.Content != "DRT1.mockCiphertextPayload" {
		t.Fatalf("expected browser extract of E2EE note to succeed & burn once, got %+v", browserExtOut)
	}

	// 6. E2EE Image Gallery (/img) upload accepts encrypted binary ciphertext (non-image magic bytes) without 400 UNSUPPORTED_MEDIA_TYPE!
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("kind", "img")
	_ = mw.WriteField("e2ee", "1")
	_ = mw.WriteField("e2ee_meta", "DRM1.encryptedImgMeta")
	part, _ := mw.CreateFormFile("files", "encrypted_1.drvault")
	_, _ = part.Write([]byte("DRE2EE01_NON_IMAGE_AES_256_GCM_CIPHERTEXT_BYTES_PAYLOAD"))
	_ = mw.Close()

	imgResp, err := client.Post(ts.URL+"/api/relay/upload?kind=img&e2ee=1", mw.FormDataContentType(), &mpBuf)
	if err != nil {
		t.Fatalf("POST /api/relay/upload E2EE img: %v", err)
	}
	var imgOut struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(imgResp.Body).Decode(&imgOut)
	_ = imgResp.Body.Close()
	if imgResp.StatusCode != http.StatusCreated || !imgOut.OK || !imgOut.Item.E2EE || imgOut.Item.E2EEMeta != "DRM1.encryptedImgMeta" {
		t.Fatalf("expected 201 Created for E2EE /img upload, status=%d out=%+v", imgResp.StatusCode, imgOut)
	}
}
