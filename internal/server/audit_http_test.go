package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vitoolbox/internal/db"
	"vitoolbox/internal/store"
)

func doAdminJSON(t *testing.T, ts *httptest.Server, token, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, raw
}

func loginAdminToken(t *testing.T, ts *httptest.Server, st *store.Store, password string) string {
	t.Helper()
	adminPath := st.Admin().AdminPath()
	status, raw := doAdminJSON(t, ts, "", http.MethodPost, adminPath+"/api/login", map[string]string{"password": password})
	if status != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", status, string(raw))
	}
	var data struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &data); err != nil || !data.OK || data.Token == "" {
		t.Fatalf("unexpected login response: %s (err=%v)", string(raw), err)
	}
	return data.Token
}

type auditListResponse struct {
	OK       bool         `json:"ok"`
	Items    []db.AuditLog `json:"items"`
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
}

func fetchAuditList(t *testing.T, ts *httptest.Server, st *store.Store, token, query string) auditListResponse {
	t.Helper()
	adminPath := st.Admin().AdminPath()
	status, raw := doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/audit-logs?"+query, nil)
	if status != http.StatusOK {
		t.Fatalf("GET audit-logs?%s expected 200, got %d: %s", query, status, string(raw))
	}
	var resp auditListResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode audit list: %v (%s)", err, string(raw))
	}
	if !resp.OK {
		t.Fatalf("audit list ok=false: %s", string(raw))
	}
	return resp
}

func TestAuditHTTP_LoginRateLimitAndRelayLifecycle(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	adminPath := st.Admin().AdminPath()
	initPwd := st.Admin().GeneratedInitialPassword()

	// Unauthenticated access to all <adminPath>/api/db* and <adminPath>/api/audit-logs* endpoints must return 401,
	// while legacy /api/admin/* endpoints must return 404.
	if status, _ := doAdminJSON(t, ts, "", http.MethodGet, "/api/admin/audit-logs", nil); status != http.StatusNotFound {
		t.Fatalf("legacy /api/admin/audit-logs expected 404, got %d", status)
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, adminPath + "/api/db"},
		{http.MethodPost, adminPath + "/api/db/test"},
		{http.MethodPut, adminPath + "/api/db"},
		{http.MethodGet, adminPath + "/api/audit-logs"},
		{http.MethodGet, adminPath + "/api/audit-logs/export?format=csv"},
		{http.MethodDelete, adminPath + "/api/audit-logs?mode=clear"},
	} {
		if status, _ := doAdminJSON(t, ts, "", tc.method, tc.path, nil); status != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s %s expected 401, got %d", tc.method, tc.path, status)
		}
	}

	// Failed login then successful login must both be audited.
	if status, _ := doAdminJSON(t, ts, "", http.MethodPost, adminPath+"/api/login", map[string]string{"password": "wrong-password-xyz"}); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong login, got %d", status)
	}
	token := loginAdminToken(t, ts, st, initPwd)

	resp := fetchAuditList(t, ts, st, token, "category=security&action=admin.login&page=1&page_size=20")
	if resp.Total < 2 {
		t.Fatalf("expected at least 2 login audit logs, got %+v", resp)
	}
	sawFailed, sawSuccess := false, false
	for _, it := range resp.Items {
		if it.Status == "failed" {
			sawFailed = true
		}
		if it.Status == "success" {
			sawSuccess = true
		}
		if strings.Contains(it.Detail, initPwd) || strings.Contains(it.Detail, "wrong-password-xyz") {
			t.Fatalf("login audit detail leaked password: %q", it.Detail)
		}
	}
	if !sawFailed || !sawSuccess {
		t.Fatalf("expected failed and success login logs, items=%+v", resp.Items)
	}

	// Text relay with password + burn-after-read: create, wrong password, extract, burn.
	status, raw := doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/text", map[string]any{
		"content":  "audit-secret-content",
		"password": "pw123456",
		"burn":     true,
		"ttl":      600,
	})
	if status != http.StatusCreated {
		t.Fatalf("create text expected 201, got %d: %s", status, string(raw))
	}
	var createResp struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	if err := json.Unmarshal(raw, &createResp); err != nil || !createResp.OK {
		t.Fatalf("decode create text: %v %s", err, string(raw))
	}
	code := createResp.Item.Code

	if status, _ := doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/"+code+"/extract", map[string]string{"password": "wrongpass"}); status != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong extract password, got %d", status)
	}
	if status, raw := doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/"+code+"/extract", map[string]string{"password": "pw123456"}); status != http.StatusOK {
		t.Fatalf("expected 200 for valid extract, got %d: %s", status, string(raw))
	}

	resp = fetchAuditList(t, ts, st, token, "category=relay&q="+code+"&page=1&page_size=50")
	actions := make(map[string]string)
	for _, it := range resp.Items {
		actions[it.Action] = it.Status
		if strings.Contains(it.Detail, "pw123456") || strings.Contains(it.Detail, "wrongpass") {
			t.Fatalf("relay audit detail leaked password: %q", it.Detail)
		}
	}
	if actions["relay.create"] != "success" || actions["relay.extract"] != "success" || actions["relay.burn"] != "success" {
		t.Fatalf("missing relay lifecycle actions: %+v", actions)
	}
	if actions["relay.password_failed"] != "failed" {
		t.Fatalf("expected relay.password_failed failed action, got %+v", actions)
	}

	// Manual frontend destroy.
	status, raw = doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/text", map[string]any{"content": "destroy-me", "ttl": 600})
	if status != http.StatusCreated {
		t.Fatalf("create second text: %d %s", status, string(raw))
	}
	_ = json.Unmarshal(raw, &createResp)
	code2 := createResp.Item.Code
	if status, raw := doAdminJSON(t, ts, "", http.MethodDelete, "/api/relay/"+code2, nil); status != http.StatusOK {
		t.Fatalf("destroy text expected 200, got %d: %s", status, string(raw))
	}
	resp = fetchAuditList(t, ts, st, token, "category=relay&action=relay.destroy&q="+code2)
	if resp.Total < 1 {
		t.Fatalf("expected relay.destroy audit log for %s", code2)
	}

	// Pan upload + download audit.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("kind", "pan")
	_ = mw.WriteField("ttl", "600")
	fw, err := mw.CreateFormFile("files", "audit.txt")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write([]byte("pan-audit-data"))
	_ = mw.Close()
	upRes, err := http.Post(ts.URL+"/api/relay/upload", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	upRaw, _ := io.ReadAll(upRes.Body)
	_ = upRes.Body.Close()
	if upRes.StatusCode != http.StatusCreated {
		t.Fatalf("upload expected 201, got %d: %s", upRes.StatusCode, string(upRaw))
	}
	var upResp struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	if err := json.Unmarshal(upRaw, &upResp); err != nil || !upResp.OK {
		t.Fatalf("decode upload: %v %s", err, string(upRaw))
	}
	dlRes, err := http.Get(ts.URL + "/api/relay/" + upResp.Item.Code + "/file/0")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	_, _ = io.ReadAll(dlRes.Body)
	_ = dlRes.Body.Close()
	if dlRes.StatusCode != http.StatusOK {
		t.Fatalf("download expected 200, got %d", dlRes.StatusCode)
	}
	resp = fetchAuditList(t, ts, st, token, "category=relay&action=relay.download&q="+upResp.Item.Code)
	if resp.Total < 1 {
		t.Fatalf("expected relay.download audit log for %s", upResp.Item.Code)
	}
	resp = fetchAuditList(t, ts, st, token, "category=relay&action=relay.create&q="+upResp.Item.Code)
	if resp.Total < 1 || !strings.Contains(resp.Items[0].Detail, "kind=pan") {
		t.Fatalf("expected pan relay.create audit log, got %+v", resp)
	}

	// Rate limit: 5 failed attempts trigger 429 on the next attempt and log reason=rate_limited.
	for i := 0; i < 5; i++ {
		if status, _ := doAdminJSON(t, ts, "", http.MethodPost, adminPath+"/api/login", map[string]string{"password": "bad"}); status != http.StatusUnauthorized {
			t.Fatalf("failed login #%d expected 401, got %d", i, status)
		}
	}
	if status, _ := doAdminJSON(t, ts, "", http.MethodPost, adminPath+"/api/login", map[string]string{"password": "bad"}); status != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limited login, got %d", status)
	}
	resp = fetchAuditList(t, ts, st, token, "category=security&action=admin.login&q=rate_limited")
	if resp.Total < 1 {
		t.Fatalf("expected rate_limited audit log, got %+v", resp)
	}

	// Logout audit.
	if status, _ := doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/logout", map[string]string{}); status != http.StatusOK {
		t.Fatalf("logout expected 200, got %d", status)
	}
	resp = fetchAuditList(t, ts, st, token, "category=security&action=admin.logout")
	if resp.Total < 1 {
		t.Fatalf("expected admin.logout audit log")
	}
}

func TestAuditHTTP_AdminOpsDBHotSwitchExportAndCleanup(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	adminPath := st.Admin().AdminPath()
	initPwd := st.Admin().GeneratedInitialPassword()
	token := loginAdminToken(t, ts, st, initPwd)

	// Create a text item then force destroy it through admin API.
	status, raw := doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/text", map[string]any{"content": "admin-op-item", "ttl": 600})
	if status != http.StatusCreated {
		t.Fatalf("create text: %d %s", status, string(raw))
	}
	var createResp struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	_ = json.Unmarshal(raw, &createResp)
	code := createResp.Item.Code

	if status, raw := doAdminJSON(t, ts, token, http.MethodDelete, adminPath+"/api/items/"+code, nil); status != http.StatusOK {
		t.Fatalf("force destroy expected 200, got %d: %s", status, string(raw))
	}
	if status, raw := doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/maintenance/cleanup", map[string]any{}); status != http.StatusOK {
		t.Fatalf("cleanup expected 200, got %d: %s", status, string(raw))
	}
	if status, raw := doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/maintenance/purge-all", map[string]string{"confirm": "PURGE"}); status != http.StatusOK {
		t.Fatalf("purge-all expected 200, got %d: %s", status, string(raw))
	}

	pol := st.Policy()
	pol.SiteTitle = "审计HTTP测试站点"
	if status, raw := doAdminJSON(t, ts, token, http.MethodPut, adminPath+"/api/settings/policy", pol); status != http.StatusOK {
		t.Fatalf("policy update expected 200, got %d: %s", status, string(raw))
	}
	if status, raw := doAdminJSON(t, ts, token, http.MethodPut, adminPath+"/api/settings/storage", map[string]any{
		"active_storage": "local",
		"set_active":     true,
		"profile":        map[string]any{"type": "local", "local_dir": ""},
	}); status != http.StatusOK {
		t.Fatalf("storage switch expected 200, got %d: %s", status, string(raw))
	}
	if status, raw := doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/settings/storage/test", map[string]any{
		"profile":     map[string]any{"type": "local"},
		"write_probe": true,
	}); status != http.StatusOK {
		t.Fatalf("storage test expected 200, got %d: %s", status, string(raw))
	}

	// DB status & connection test.
	status, raw = doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/db", nil)
	if status != http.StatusOK {
		t.Fatalf("GET %s/api/db expected 200, got %d: %s", adminPath, status, string(raw))
	}
	var dbResp struct {
		OK      bool      `json:"ok"`
		Current db.Config `json:"current"`
		Status  db.Status `json:"status"`
	}
	if err := json.Unmarshal(raw, &dbResp); err != nil || !dbResp.OK {
		t.Fatalf("decode db status: %v %s", err, string(raw))
	}
	if dbResp.Current.Driver != db.DriverSQLite || !dbResp.Status.Healthy || dbResp.Status.Tables["audit_logs"] < 0 {
		t.Fatalf("unexpected db status: %+v", dbResp)
	}
	if _, ok := dbResp.Status.Tables["audit_logs"]; !ok {
		t.Fatalf("expected audit_logs table count in status: %+v", dbResp.Status.Tables)
	}
	status, raw = doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/db/test", map[string]any{
		"driver":      "sqlite",
		"sqlite_path": st.Database().Config().SQLitePath,
	})
	if status != http.StatusOK {
		t.Fatalf("db test expected 200, got %d: %s", status, string(raw))
	}

	// Unreachable MySQL connection test must return a clean 400 JSON error without panicking or leaking password.
	status, raw = doAdminJSON(t, ts, token, http.MethodPost, adminPath+"/api/db/test", map[string]any{
		"driver":   "mysql",
		"host":     "127.0.0.1",
		"port":     1,
		"user":     "vitoolbox",
		"password": "MySQLTopSecretPassword99!",
		"database": "vitoolbox",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("unreachable mysql db test expected 400, got %d: %s", status, string(raw))
	}
	if strings.Contains(string(raw), "MySQLTopSecretPassword99!") {
		t.Fatalf("mysql test response leaked password: %s", string(raw))
	}

	// Create an item that must survive runtime hot switch.
	status, raw = doAdminJSON(t, ts, "", http.MethodPost, "/api/relay/text", map[string]any{"content": "survive-hot-switch", "ttl": 600})
	if status != http.StatusCreated {
		t.Fatalf("create text before switch: %d %s", status, string(raw))
	}
	_ = json.Unmarshal(raw, &createResp)
	surviveCode := createResp.Item.Code

	newPath := filepath.Join(t.TempDir(), "hot-switch.db")
	status, raw = doAdminJSON(t, ts, token, http.MethodPut, adminPath+"/api/db", map[string]any{
		"driver":      "sqlite",
		"sqlite_path": newPath,
		"hot_switch":  true,
	})
	if status != http.StatusOK {
		t.Fatalf("PUT %s/api/db expected 200, got %d: %s", adminPath, status, string(raw))
	}
	var switchResp struct {
		OK              bool   `json:"ok"`
		HotSwitched     bool   `json:"hot_switched"`
		RestartRequired bool   `json:"restart_required"`
		Warning         string `json:"warning"`
		Message         string `json:"message"`
	}
	// (JSON tags are required for snake_case keys such as hot_switched / restart_required.)
	if err := json.Unmarshal(raw, &switchResp); err != nil || !switchResp.OK {
		t.Fatalf("decode db switch: %v %s", err, string(raw))
	}
	if !switchResp.HotSwitched || switchResp.RestartRequired {
		t.Fatalf("expected hot switch success, got %+v warning=%s", switchResp, switchResp.Warning)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("expected hot switched sqlite file: %v", err)
	}
	// In-memory item must have been exported to the new DB and remain visible.
	status, raw = doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/items", nil)
	if status != http.StatusOK {
		t.Fatalf("items after switch expected 200, got %d: %s", status, string(raw))
	}
	var itemsResp struct {
		OK    bool                  `json:"ok"`
		Items []store.AdminItemView `json:"items"`
	}
	if err := json.Unmarshal(raw, &itemsResp); err != nil || !itemsResp.OK {
		t.Fatalf("decode items: %v %s", err, string(raw))
	}
	foundSurvivor := false
	for _, it := range itemsResp.Items {
		if it.Code == surviveCode {
			foundSurvivor = true
		}
	}
	if !foundSurvivor {
		t.Fatalf("expected item %s survived hot switch, items=%+v", surviveCode, itemsResp.Items)
	}

	// Audit list after switch must retain earlier logs (copied) and include new DB actions.
	resp := fetchAuditList(t, ts, st, token, "page=1&page_size=100")
	if resp.Total < 8 {
		t.Fatalf("expected rich audit trail after hot switch, got total=%d items=%+v", resp.Total, resp.Items)
	}
	actions := make(map[string]bool)
	for _, it := range resp.Items {
		actions[it.Action] = true
	}
	for _, want := range []string{
		"admin.login", "item.force_destroy", "maintenance.cleanup", "maintenance.purge_all",
		"policy.update", "storage.switch", "storage.test", "db.test", "db.update", "db.switch", "relay.create",
	} {
		if !actions[want] {
			t.Fatalf("missing audit action %q in %+v", want, actions)
		}
	}

	// Filter + pagination checks.
	filtered := fetchAuditList(t, ts, st, token, "category=admin&status=success&q=policy&page=1&page_size=20")
	if filtered.Total < 1 {
		t.Fatalf("expected policy.update filtered log, got %+v", filtered)
	}
	for _, it := range filtered.Items {
		if it.Category != "admin" || it.Status != "success" {
			t.Fatalf("unexpected filtered item: %+v", it)
		}
	}
	paged := fetchAuditList(t, ts, st, token, "page=2&page_size=2")
	if paged.Page != 2 || paged.PageSize != 2 || len(paged.Items) > 2 {
		t.Fatalf("unexpected pagination response: %+v", paged)
	}
	if status, _ := doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/audit-logs?category=bogus", nil); status != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid category, got %d", status)
	}

	// CSV export.
	status, raw = doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/audit-logs/export?format=csv&category=admin", nil)
	if status != http.StatusOK {
		t.Fatalf("CSV export expected 200, got %d: %s", status, string(raw))
	}
	csvRows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV export: %v", err)
	}
	if len(csvRows) < 2 || len(csvRows[0]) != 9 || csvRows[0][0] != "id" {
		t.Fatalf("unexpected CSV export rows: %+v", csvRows)
	}

	// JSON export.
	status, raw = doAdminJSON(t, ts, token, http.MethodGet, adminPath+"/api/audit-logs/export?format=json&status=success", nil)
	if status != http.StatusOK {
		t.Fatalf("JSON export expected 200, got %d: %s", status, string(raw))
	}
	var jsonExport struct {
		OK    bool          `json:"ok"`
		Total int           `json:"total"`
		Items []db.AuditLog `json:"items"`
	}
	if err := json.Unmarshal(raw, &jsonExport); err != nil || !jsonExport.OK || jsonExport.Total < 1 || len(jsonExport.Items) != jsonExport.Total {
		t.Fatalf("unexpected JSON export: err=%v raw=%s", err, string(raw))
	}

	// Keep-days cleanup then clear-all cleanup; clear action itself must write a new audit log.
	status, raw = doAdminJSON(t, ts, token, http.MethodDelete, adminPath+"/api/audit-logs?keep_days=7", nil)
	if status != http.StatusOK {
		t.Fatalf("keep_days cleanup expected 200, got %d: %s", status, string(raw))
	}
	status, raw = doAdminJSON(t, ts, token, http.MethodDelete, adminPath+"/api/audit-logs?mode=clear", nil)
	if status != http.StatusOK {
		t.Fatalf("clear cleanup expected 200, got %d: %s", status, string(raw))
	}
	var clearResp struct {
		OK      bool  `json:"ok"`
		Deleted int64 `json:"deleted"`
	}
	if err := json.Unmarshal(raw, &clearResp); err != nil || !clearResp.OK || clearResp.Deleted < 1 {
		t.Fatalf("unexpected clear response: %s (err=%v)", string(raw), err)
	}
	afterClear := fetchAuditList(t, ts, st, token, "page=1&page_size=10")
	if afterClear.Total != 1 || len(afterClear.Items) != 1 || afterClear.Items[0].Action != "audit.clear" {
		t.Fatalf("expected single audit.clear log after clear, got %+v", afterClear)
	}
}
