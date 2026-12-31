package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vitoolbox/internal/db"
	"vitoolbox/internal/mcp"
)

func TestErrorCodesCatalogAndGranularSizeErrorResponses(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	initPwd := st.Admin().GeneratedInitialPassword()
	adminTok := loginAdminToken(t, ts, st, initPwd)
	adminAPI := st.Admin().AdminPath() + "/api"

	// 1. GET /api/error-codes returns authoritative error code specs
	resCodes, bodyCodes := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/error-codes", "", nil)
	if resCodes.StatusCode != http.StatusOK || bodyCodes["ok"] != true {
		t.Fatalf("GET /api/error-codes failed: %d %+v", resCodes.StatusCode, bodyCodes)
	}
	codesArr, _ := bodyCodes["codes"].([]any)
	if len(codesArr) < 20 {
		t.Fatalf("expected >= 20 error code specs, got %d", len(codesArr))
	}

	// 2. Configure tight size limits to exercise granular error codes
	pol := st.Policy()
	pol.MaxTextKB = 1 // 1 KB text limit
	pol.MaxFileMB = 1
	pol.MaxBatchMB = 1
	pol.MaxFilesPerBatch = 2
	pol.IPMaxActiveMB = 1
	pol.IPUploadMaxMB = 2
	if status, raw := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/settings/policy", pol); status != http.StatusOK {
		t.Fatalf("PUT policy failed: %d %s", status, string(raw))
	}

	// 2a. Empty text -> EMPTY_CONTENT
	rEmpty, bEmpty := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/api/relay/text", "", map[string]any{"content": ""})
	if rEmpty.StatusCode != http.StatusBadRequest || bEmpty["error_code"] != ErrCodeEmptyContent {
		t.Fatalf("expected 400 EMPTY_CONTENT, got %d %+v", rEmpty.StatusCode, bEmpty)
	}

	// 2b. Oversized text (2 KB > 1 KB) -> 413 TEXT_TOO_LARGE + hint + details
	rBigTxt, bBigTxt := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/api/relay/text", "", map[string]any{
		"content": strings.Repeat("x", 2048),
	})
	if rBigTxt.StatusCode != http.StatusRequestEntityTooLarge || bBigTxt["error_code"] != ErrCodeTextTooLarge || bBigTxt["hint"] == nil {
		t.Fatalf("expected 413 TEXT_TOO_LARGE with hint, got %d %+v", rBigTxt.StatusCode, bBigTxt)
	}

	// 2c. Invalid PIN code -> 400 INVALID_PIN_CODE
	rPin, bPin := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/relay/99a", "", nil)
	if rPin.StatusCode != http.StatusBadRequest || bPin["error_code"] != ErrCodeInvalidPinCode {
		t.Fatalf("expected 400 INVALID_PIN_CODE, got %d %+v", rPin.StatusCode, bPin)
	}

	// 2d. Empty 0-byte file -> 400 EMPTY_FILE
	uploadFiles := func(ip, kind string, files map[string][]byte) (*http.Response, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("kind", kind)
		for name, data := range files {
			fw, _ := mw.CreateFormFile("files", name)
			_, _ = fw.Write(data)
		}
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/relay/upload", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if ip != "" {
			req.Header.Set("X-Forwarded-For", ip)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("upload req: %v", err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return res, out
	}

	rZero, bZero := uploadFiles("198.51.100.11", "pan", map[string][]byte{"empty.txt": nil})
	if rZero.StatusCode != http.StatusBadRequest || bZero["error_code"] != ErrCodeEmptyFile {
		t.Fatalf("expected 400 EMPTY_FILE, got %d %+v", rZero.StatusCode, bZero)
	}

	// 2e. Non-image uploaded to img module -> 400 UNSUPPORTED_MEDIA_TYPE
	rMime, bMime := uploadFiles("198.51.100.11", "img", map[string][]byte{"readme.txt": []byte("hello plain text")})
	if rMime.StatusCode != http.StatusBadRequest || bMime["error_code"] != ErrCodeUnsupportedMediaType {
		t.Fatalf("expected 400 UNSUPPORTED_MEDIA_TYPE, got %d %+v", rMime.StatusCode, bMime)
	}

	// 2f. Per-IP active storage limit (IPMaxActiveMB = 1 MB): upload 700 KB succeeds, second 700 KB from same IP -> 429 IP_ACTIVE_STORAGE_EXCEEDED
	ipSizeTest := "198.51.100.22"
	payload700KB := bytes.Repeat([]byte("A"), 700*1024)
	rUp1, bUp1 := uploadFiles(ipSizeTest, "pan", map[string][]byte{"part1.bin": payload700KB})
	if rUp1.StatusCode != http.StatusCreated || bUp1["ok"] != true {
		t.Fatalf("expected 1st 700KB upload 201, got %d %+v", rUp1.StatusCode, bUp1)
	}
	rUp2, bUp2 := uploadFiles(ipSizeTest, "pan", map[string][]byte{"part2.bin": payload700KB})
	if rUp2.StatusCode != http.StatusTooManyRequests || bUp2["error_code"] != ErrCodeIPActiveStorageExceeded || rUp2.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 IP_ACTIVE_STORAGE_EXCEEDED with Retry-After, got %d retry=%q body=%+v",
			rUp2.StatusCode, rUp2.Header.Get("Retry-After"), bUp2)
	}

	// 2g. MCP tool structured error_code verification (TEXT_TOO_LARGE)
	rpcPayload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "relay_create_text",
			"arguments": map[string]any{"content": strings.Repeat("z", 2048)},
		},
	})
	mcpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(rpcPayload))
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpRes, err := http.DefaultClient.Do(mcpReq)
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	mcpRaw, _ := io.ReadAll(mcpRes.Body)
	_ = mcpRes.Body.Close()
	var mcpEnv struct {
		Result mcp.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(mcpRaw, &mcpEnv)
	if !mcpEnv.Result.IsError || len(mcpEnv.Result.Content) == 0 || !strings.Contains(mcpEnv.Result.Content[0].Text, `"error_code": "TEXT_TOO_LARGE"`) {
		t.Fatalf("expected MCP tool error to carry error_code TEXT_TOO_LARGE, got %s", string(mcpRaw))
	}
}

func TestGuestFeedbackBoard_PublicPrivacyPreModerationAdminReplyAdoptAndDBHotSwitch(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	initPwd := st.Admin().GeneratedInitialPassword()
	adminTok := loginAdminToken(t, ts, st, initPwd)
	adminAPI := st.Admin().AdminPath() + "/api"

	guestIP := "203.0.113.55"

	postFeedback := func(ip string, payload map[string]any) (*http.Response, map[string]any) {
		raw, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/feedback", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /api/feedback: %v", err)
		}
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return res, out
	}

	// 1. Guest submits feedback with private contact in default auto-public mode
	res1, body1 := postFeedback(guestIP, map[string]any{
		"category": "feature",
		"nickname": "热心网友A",
		"contact":  "secret-user@example.com",
		"title":    "希望增加按单 IP 容量限制与游客建议墙",
		"content":  "公益站点很容易被大文件刷满，希望加上单 IP 容量上限和建议采纳榜！",
	})
	if res1.StatusCode != http.StatusCreated || body1["ok"] != true {
		t.Fatalf("POST /api/feedback expected 201, got %d %+v", res1.StatusCode, body1)
	}
	item1 := body1["item"].(map[string]any)
	fbID1 := item1["id"].(string)
	receipt1 := body1["receipt_token"].(string)
	if fbID1 == "" || receipt1 == "" {
		t.Fatalf("expected feedback id & receipt_token, got %+v", body1)
	}
	// Verify private contact & client_ip are NEVER leaked in public response!
	if _, hasContact := item1["contact"]; hasContact {
		t.Fatalf("SECURITY LEAK: public feedback response exposed contact field: %+v", item1)
	}
	if _, hasIP := item1["client_ip"]; hasIP {
		t.Fatalf("SECURITY LEAK: public feedback response exposed client_ip field: %+v", item1)
	}

	// 2. Public GET /api/feedback lists item1 without contact/IP
	resPub, bodyPub := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/feedback", "", nil)
	if resPub.StatusCode != http.StatusOK || int(bodyPub["total"].(float64)) != 1 {
		t.Fatalf("GET /api/feedback expected 1 public item, got %d %+v", resPub.StatusCode, bodyPub)
	}
	rawPubJSON, _ := json.Marshal(bodyPub)
	if strings.Contains(string(rawPubJSON), "secret-user@example.com") || strings.Contains(string(rawPubJSON), guestIP) {
		t.Fatalf("SECURITY LEAK: public GET /api/feedback leaked private contact or IP: %s", string(rawPubJSON))
	}

	// 3. Switch to Pre-Moderation mode (feedback_auto_public = false) & tight per-IP limit (2 per 600s)
	if status, raw := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/feedback-settings", map[string]any{
		"feedback_enabled":        true,
		"feedback_auto_public":    false,
		"feedback_max_chars":      200,
		"feedback_ip_limit_count": 2,
	}); status != http.StatusOK {
		t.Fatalf("PUT feedback-settings failed: %d %s", status, string(raw))
	}

	// 3a. Oversized feedback (> 200 chars) -> 413 FEEDBACK_TOO_LONG
	resLong, bodyLong := postFeedback("198.51.100.90", map[string]any{
		"content": strings.Repeat("建", 205),
	})
	if resLong.StatusCode != http.StatusRequestEntityTooLarge || bodyLong["error_code"] != ErrCodeFeedbackTooLong {
		t.Fatalf("expected 413 FEEDBACK_TOO_LONG, got %d %+v", resLong.StatusCode, bodyLong)
	}

	// 3b. Submit 2nd feedback from guestIP in pre-moderation mode -> hidden from public wall, visible via receipt & in Admin!
	res2, body2 := postFeedback(guestIP, map[string]any{
		"category": "ux",
		"title":    "暗黑主题细节建议",
		"content":  "移动端侧边栏切换非常丝滑，希望能继续保持离线零依赖！",
	})
	if res2.StatusCode != http.StatusCreated {
		t.Fatalf("2nd feedback expected 201, got %d %+v", res2.StatusCode, body2)
	}
	fbID2 := body2["item"].(map[string]any)["id"].(string)
	receipt2 := body2["receipt_token"].(string)

	// 3c. 3rd feedback from guestIP hits per-IP feedback limit (2 per 600s) -> 429 FEEDBACK_RATE_LIMITED
	res3, body3 := postFeedback(guestIP, map[string]any{
		"content": "第 3 条刷屏测试",
	})
	if res3.StatusCode != http.StatusTooManyRequests || body3["error_code"] != ErrCodeFeedbackRateLimited || res3.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 FEEDBACK_RATE_LIMITED, got %d %+v", res3.StatusCode, body3)
	}

	// Verify public wall STILL only shows 1 item (fbID2 is pre-moderated hidden), while X-Feedback-Receipts returns both in `mine`!
	reqMine, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/feedback", nil)
	reqMine.Header.Set("X-Feedback-Receipts", fbID1+":"+receipt1+","+fbID2+":"+receipt2)
	resMine, err := http.DefaultClient.Do(reqMine)
	if err != nil {
		t.Fatalf("GET /api/feedback with receipts: %v", err)
	}
	rawMine, _ := io.ReadAll(resMine.Body)
	_ = resMine.Body.Close()
	var bodyMine map[string]any
	_ = json.Unmarshal(rawMine, &bodyMine)
	if int(bodyMine["total"].(float64)) != 1 || len(bodyMine["mine"].([]any)) != 2 {
		t.Fatalf("expected public total=1 and mine=2 with valid receipts, got %+v", bodyMine)
	}

	// 4. Admin lists feedback -> sees BOTH items AND private contact + client_ip!
	stAdmList, rawAdmList := doAdminJSON(t, ts, adminTok, http.MethodGet, adminAPI+"/feedback", nil)
	if stAdmList != http.StatusOK || !strings.Contains(string(rawAdmList), "secret-user@example.com") || !strings.Contains(string(rawAdmList), guestIP) {
		t.Fatalf("expected admin feedback list to include private contact & IP, got %d %s", stAdmList, string(rawAdmList))
	}

	// 5. Admin replies AND adopts fbID2 -> automatically publishes fbID2 to public wall with status="adopted" & admin_reply!
	replyText := "非常棒的建议，我们已采纳并在最新版本中实现！"
	stAdopt, rawAdopt := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/feedback/"+fbID2, map[string]any{
		"adopt":       true,
		"admin_reply": replyText,
	})
	if stAdopt != http.StatusOK {
		t.Fatalf("admin adopt & reply failed: %d %s", stAdopt, string(rawAdopt))
	}

	// Public wall now has 2 public items, with fbID2 prioritized as adopted and showing admin_reply!
	_, bodyPubAfter := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/feedback?status=adopted", "", nil)
	adoptedItems := bodyPubAfter["items"].([]any)
	if len(adoptedItems) != 1 {
		t.Fatalf("expected 1 adopted item on public wall, got %+v", bodyPubAfter)
	}
	adoptedCard := adoptedItems[0].(map[string]any)
	if adoptedCard["id"] != fbID2 || adoptedCard["status"] != "adopted" || adoptedCard["admin_reply"] != replyText {
		t.Fatalf("unexpected adopted item payload: %+v", adoptedCard)
	}

	// 6. Runtime Database Hot-Switch preserves feedback_items via CopyFeedbackTo!
	switchedSQLite := filepath.Join(t.TempDir(), "switched-feedback.db")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.SwitchDatabase(ctx, db.Config{Driver: db.DriverSQLite, SQLitePath: switchedSQLite}, st.Admin()); err != nil {
		t.Fatalf("SwitchDatabase failed: %v", err)
	}
	_, bodyAfterSwitch := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/feedback", "", nil)
	if int(bodyAfterSwitch["total"].(float64)) != 2 {
		t.Fatalf("expected 2 public feedback items preserved across DB hot-switch, got %+v", bodyAfterSwitch)
	}

	// 7. Admin batch feedback action (POST <adminPath>/api/feedback/batch)
	stBatchFb, rawBatchFb := doAdminJSON(t, ts, adminTok, http.MethodPost, adminAPI+"/feedback/batch", map[string]any{
		"ids":    []string{fbID1, fbID2},
		"action": "adopt",
	})
	if stBatchFb != http.StatusOK {
		t.Fatalf("POST /api/feedback/batch adopt failed: %d %s", stBatchFb, string(rawBatchFb))
	}
	_, bodyAllAdopted := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/feedback?status=adopted", "", nil)
	if int(bodyAllAdopted["total"].(float64)) != 2 {
		t.Fatalf("expected 2 adopted items after batch adopt, got %+v", bodyAllAdopted)
	}
}

func TestDefault2GBUnrestrictedFileTypesSelectiveBatchZIPAndAdminBatchDestroy(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	initPwd := st.Admin().GeneratedInitialPassword()
	adminTok := loginAdminToken(t, ts, st, initPwd)
	adminAPI := st.Admin().AdminPath() + "/api"

	// 1. Default policy out of the box is 2 GB (2048 MB) single-file limit & 6 GB (6144 MB) batch limit
	defPol := st.Policy()
	if defPol.MaxFileMB != 2048 || defPol.MaxBatchMB != 6144 {
		t.Fatalf("expected default MaxFileMB=2048 (2GB) & MaxBatchMB=6144 (6GB), got %+v", defPol)
	}

	// 2. Upload a batch of unrestricted file types (.exe, .iso, extensionless binary) in one batch
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("kind", "pan")
	orderedFiles := []struct {
		name string
		data []byte
	}{
		{"installer.exe", []byte("MZ\x90\x00binary-exe-payload")},
		{"system-image.iso", []byte("CD001-iso-image-payload")},
		{"RAW_FIRMWARE_BLOB", []byte("\x00\x01\x02\x03raw-extensionless-blob")},
	}
	for _, f := range orderedFiles {
		fw, _ := mw.CreateFormFile("files", f.name)
		_, _ = fw.Write(f.data)
	}
	_ = mw.Close()

	resUp, err := http.Post(ts.URL+"/api/relay/upload", mw.FormDataContentType(), &mpBuf)
	if err != nil {
		t.Fatalf("POST /api/relay/upload: %v", err)
	}
	rawUp, _ := io.ReadAll(resUp.Body)
	_ = resUp.Body.Close()
	if resUp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for unrestricted file types batch, got %d %s", resUp.StatusCode, string(rawUp))
	}
	var upOut struct {
		OK   bool `json:"ok"`
		Item struct {
			Code      string `json:"code"`
			FileCount int    `json:"file_count"`
		} `json:"item"`
	}
	_ = json.Unmarshal(rawUp, &upOut)
	if upOut.Item.FileCount != 3 {
		t.Fatalf("expected 3 files in batch, got %+v", upOut)
	}

	// 3. Selective batch ZIP download: ?files=0,2 returns strictly installer.exe & RAW_FIRMWARE_BLOB!
	zipRes, err := http.Get(ts.URL + "/api/relay/" + upOut.Item.Code + "/zip?files=0,2")
	if err != nil {
		t.Fatalf("GET selective zip: %v", err)
	}
	zipBytes, _ := io.ReadAll(zipRes.Body)
	_ = zipRes.Body.Close()
	if zipRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on selective zip, got %d %s", zipRes.StatusCode, string(zipBytes))
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	if len(zr.File) != 2 || zr.File[0].Name != "installer.exe" || zr.File[1].Name != "RAW_FIRMWARE_BLOB" {
		t.Fatalf("unexpected selective zip entries: %+v", zr.File)
	}

	// 4. Admin customizes MaxFileMB online (e.g. 5120 MB = 5 GB) -> immediately reflected in /api/stats
	defPol.MaxFileMB = 5120
	defPol.MaxBatchMB = 15360
	if status, raw := doAdminJSON(t, ts, adminTok, http.MethodPut, adminAPI+"/settings/policy", defPol); status != http.StatusOK {
		t.Fatalf("PUT custom 5GB policy failed: %d %s", status, string(raw))
	}
	_, statsBody := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/stats", "", nil)
	statsObj := statsBody["stats"].(map[string]any)
	if int64(statsObj["max_file_size"].(float64)) != 5120*1024*1024 {
		t.Fatalf("expected /api/stats max_file_size == 5GB after admin update, got %+v", statsObj)
	}

	// 5. Admin batch force-destroy active items (POST <adminPath>/api/items/batch-destroy)
	_, txtBody := doJSONReq(t, http.DefaultClient, http.MethodPost, ts.URL+"/api/relay/text", "", map[string]any{"content": "batch-del-2"})
	code2 := txtBody["item"].(map[string]any)["code"].(string)

	stBatchDel, rawBatchDel := doAdminJSON(t, ts, adminTok, http.MethodPost, adminAPI+"/items/batch-destroy", map[string]any{
		"codes": []string{upOut.Item.Code, code2},
	})
	if stBatchDel != http.StatusOK {
		t.Fatalf("POST /api/items/batch-destroy failed: %d %s", stBatchDel, string(rawBatchDel))
	}
	rGone1, _ := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/relay/"+upOut.Item.Code, "", nil)
	rGone2, _ := doJSONReq(t, http.DefaultClient, http.MethodGet, ts.URL+"/api/relay/"+code2, "", nil)
	if rGone1.StatusCode != http.StatusNotFound || rGone2.StatusCode != http.StatusNotFound {
		t.Fatalf("expected both batch-destroyed items to return 404, got %d and %d", rGone1.StatusCode, rGone2.StatusCode)
	}
}
