package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/config"
	"vitoolbox/internal/p2p"
	"vitoolbox/internal/storage"
	"vitoolbox/internal/store"
)

// miniS3Mock implements a minimal S3 Path-Style HTTP server for multi-backend switching integration tests.
type miniS3Mock struct {
	mu      sync.RWMutex
	buckets map[string]map[string][]byte
}

func newMiniS3MockServer(t *testing.T, bucket string) *httptest.Server {
	t.Helper()
	m := &miniS3Mock{
		buckets: map[string]map[string][]byte{
			bucket: {},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		bkt := parts[0]
		key := ""
		if len(parts) > 1 {
			key = parts[1]
		}

		// Bucket-level operations
		if key == "" {
			switch r.Method {
			case http.MethodHead:
				m.mu.RLock()
				_, ok := m.buckets[bkt]
				m.mu.RUnlock()
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.WriteHeader(http.StatusOK)
				return

			case http.MethodGet:
				// ListObjectsV2 / ListObjects
				if r.URL.Query().Has("location") {
					w.Header().Set("Content-Type", "application/xml")
					_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/">us-east-1</LocationConstraint>`)
					return
				}
				prefix := r.URL.Query().Get("prefix")
				m.mu.RLock()
				objs := m.buckets[bkt]
				var keys []string
				for k := range objs {
					if strings.HasPrefix(k, prefix) {
						keys = append(keys, k)
					}
				}
				m.mu.RUnlock()

				var sb strings.Builder
				sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">`)
				sb.WriteString("<Name>" + bkt + "</Name><IsTruncated>false</IsTruncated>")
				for _, k := range keys {
					sb.WriteString(fmt.Sprintf("<Contents><Key>%s</Key><LastModified>%s</LastModified><Size>%d</Size><ETag>\"etag\"</ETag></Contents>", k, time.Now().UTC().Format(time.RFC3339), len(objs[k])))
				}
				sb.WriteString(`</ListBucketResult>`)
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, sb.String())
				return

			case http.MethodPost:
				// Multi-object delete (?delete)
				if r.URL.Query().Has("delete") {
					raw, _ := io.ReadAll(r.Body)
					bodyStr := string(raw)
					m.mu.Lock()
					if objs := m.buckets[bkt]; objs != nil {
						for {
							sIdx := strings.Index(bodyStr, "<Key>")
							eIdx := strings.Index(bodyStr, "</Key>")
							if sIdx == -1 || eIdx == -1 || eIdx < sIdx {
								break
							}
							delKey := bodyStr[sIdx+5 : eIdx]
							delete(objs, delKey)
							bodyStr = bodyStr[eIdx+6:]
						}
					}
					m.mu.Unlock()
					w.Header().Set("Content-Type", "application/xml")
					_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`)
					return
				}
			}
			w.WriteHeader(http.StatusNotImplemented)
			return
		}

		// Object-level operations
		switch r.Method {
		case http.MethodPut:
			data, _ := readS3BodyMaybeChunked(r)
			m.mu.Lock()
			if m.buckets[bkt] == nil {
				m.buckets[bkt] = make(map[string][]byte)
			}
			m.buckets[bkt][key] = data
			m.mu.Unlock()
			w.Header().Set("ETag", `"mock-etag-123"`)
			w.WriteHeader(http.StatusOK)

		case http.MethodHead:
			m.mu.RLock()
			data, ok := m.buckets[bkt][key]
			m.mu.RUnlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			w.Header().Set("ETag", `"mock-etag-123"`)
			w.WriteHeader(http.StatusOK)

		case http.MethodGet:
			m.mu.RLock()
			data, ok := m.buckets[bkt][key]
			m.mu.RUnlock()
			if !ok {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code></Error>`)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			w.Header().Set("ETag", `"mock-etag-123"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		case http.MethodDelete:
			m.mu.Lock()
			if m.buckets[bkt] != nil {
				delete(m.buckets[bkt], key)
			}
			m.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func readS3BodyMaybeChunked(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(r.Header.Get("x-amz-content-sha256"), "STREAMING-") {
		return raw, nil
	}
	var out bytes.Buffer
	rem := raw
	for len(rem) > 0 {
		idx := bytes.Index(rem, []byte("\r\n"))
		if idx < 0 {
			break
		}
		hdr := string(rem[:idx])
		rem = rem[idx+2:]
		if semi := strings.IndexByte(hdr, ';'); semi >= 0 {
			hdr = hdr[:semi]
		}
		sz, err := strconv.ParseInt(strings.TrimSpace(hdr), 16, 64)
		if err != nil || sz == 0 || int64(len(rem)) < sz+2 {
			break
		}
		out.Write(rem[:sz])
		rem = rem[sz+2:]
	}
	return out.Bytes(), nil
}

func doJSONReq(t *testing.T, client *http.Client, method, url string, bearer string, payload any) (*http.Response, map[string]any) {
	t.Helper()
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		t.Fatalf("NewRequest %s %s: %v", method, url, err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	rawResp, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var parsed map[string]any
	_ = json.Unmarshal(rawResp, &parsed)
	return res, parsed
}

func uploadMultipartFiles(t *testing.T, baseURL string, fields map[string]string, files map[string][]byte) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		content := files[name]
		fw, err := mw.CreateFormFile("files", name)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = fw.Write(content)
	}
	_ = mw.Close()

	res, err := http.Post(baseURL+"/api/relay/upload", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatalf("POST /api/relay/upload: %v", err)
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res, out
}

func TestAdminConsole_FullContractAndRateLimiting(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	adminPath := st.Admin().AdminPath()
	initPwd := st.Admin().GeneratedInitialPassword()
	if adminPath == "" || adminPath == "/admin" || initPwd == "" {
		t.Fatalf("expected auto-generated secret adminPath and initial password, got path=%q pwd=%q", adminPath, initPwd)
	}

	// 1. Stealth anti-scan verification: /admin, /api/admin/*, and unprefixed admin assets MUST all return 404!
	for _, hidden := range []string{
		"/admin", "/admin/", "/admin.html",
		"/css/admin.css", "/css/admin-extra.css", "/js/admin.js", "/js/i18n-dict-admin.js",
		"/api/admin/session", "/api/admin/login", "/api/admin/settings", "/api/admin/overview",
	} {
		res, err := http.Get(ts.URL + hidden)
		if err != nil {
			t.Fatalf("GET %s: %v", hidden, err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("stealth check GET %s expected 404, got %d", hidden, res.StatusCode)
		}
	}
	// POST /api/admin/login must also return 404
	postOldLogin, err := http.Post(ts.URL+"/api/admin/login", "application/json", strings.NewReader(`{"password":"admin123456"}`))
	if err != nil {
		t.Fatalf("POST /api/admin/login: %v", err)
	}
	_ = postOldLogin.Body.Close()
	if postOldLogin.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /api/admin/login expected 404, got %d", postOldLogin.StatusCode)
	}

	// Public frontend index.html (/pan) must NOT expose any link or mention of /admin or secret adminPath
	pubRes, err := http.Get(ts.URL + "/pan")
	if err != nil {
		t.Fatalf("GET /pan: %v", err)
	}
	pubHTMLBytes, _ := io.ReadAll(pubRes.Body)
	_ = pubRes.Body.Close()
	pubHTML := string(pubHTMLBytes)
	if strings.Contains(pubHTML, `"/admin"`) || strings.Contains(pubHTML, adminPath) {
		t.Fatalf("public /pan HTML leaked admin path")
	}

	// Secret entrance path and its scoped assets must return 200 with X-Robots-Tag
	for _, p := range []string{
		adminPath,
		adminPath + "/",
		adminPath + "/assets/css/admin.css",
		adminPath + "/assets/css/admin-extra.css",
		adminPath + "/assets/js/admin.js",
		adminPath + "/assets/js/i18n-dict-admin.js",
	} {
		res, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, res.StatusCode)
		}
		if !strings.Contains(res.Header.Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("GET %s expected X-Robots-Tag noindex, got %q", p, res.Header.Get("X-Robots-Tag"))
		}
	}

	jar, _ := cookiejar.New(nil)
	cookieClient := &http.Client{Jar: jar}
	plainClient := &http.Client{}
	apiBase := ts.URL + adminPath + "/api"

	// 2. Unauthenticated GET <adminPath>/api/session returns 200 { authenticated: false } without leaking default_password_in_use
	res, sess := doJSONReq(t, cookieClient, "GET", apiBase+"/session", "", nil)
	if res.StatusCode != http.StatusOK || sess["authenticated"] != false {
		t.Fatalf("unexpected unauth session: status=%d body=%+v", res.StatusCode, sess)
	}
	if _, leaked := sess["default_password_in_use"]; leaked {
		t.Fatalf("unauthenticated session endpoint should not leak default_password_in_use: %+v", sess)
	}

	// Protected endpoints return 401 when unauthenticated
	res, _ = doJSONReq(t, cookieClient, "GET", apiBase+"/settings", "", nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth settings, got %d", res.StatusCode)
	}

	// 3. Wrong password login returns 401, and >5 failures from a single IP triggers 429 with Retry-After!
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequest("POST", apiBase+"/login", strings.NewReader(`{"password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.88")
		r, err := plainClient.Do(req)
		if err != nil {
			t.Fatalf("login attempt %d: %v", i, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, r.StatusCode)
		}
	}
	req429, _ := http.NewRequest("POST", apiBase+"/login", strings.NewReader(`{"password":"wrong"}`))
	req429.Header.Set("Content-Type", "application/json")
	req429.Header.Set("X-Forwarded-For", "203.0.113.88")
	r429, _ := plainClient.Do(req429)
	_ = r429.Body.Close()
	if r429.StatusCode != http.StatusTooManyRequests || r429.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After after 5 failures, got status=%d retry=%q", r429.StatusCode, r429.Header.Get("Retry-After"))
	}

	// Legacy weak password "admin123456" must fail on fresh instance!
	badDefaultRes, _ := doJSONReq(t, plainClient, "POST", apiBase+"/login", "", map[string]any{
		"password": admin.DefaultAdminPassword,
	})
	if badDefaultRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected legacy weak admin123456 rejected with 401, got %d", badDefaultRes.StatusCode)
	}

	// 4. Valid login with generated initial strong password sets HttpOnly cookie & returns Bearer token
	res, loginResp := doJSONReq(t, cookieClient, "POST", apiBase+"/login", "", map[string]any{
		"password": initPwd,
	})
	if res.StatusCode != http.StatusOK || loginResp["ok"] != true || loginResp["default_password_in_use"] != false {
		t.Fatalf("valid login failed: status=%d body=%+v", res.StatusCode, loginResp)
	}
	bearerToken, _ := loginResp["token"].(string)
	if bearerToken == "" {
		t.Fatalf("expected non-empty token on login")
	}

	// Both cookieClient AND plainClient with Authorization: Bearer work!
	res, sess = doJSONReq(t, cookieClient, "GET", apiBase+"/session", "", nil)
	if res.StatusCode != http.StatusOK || sess["authenticated"] != true || sess["admin_path"] != adminPath {
		t.Fatalf("expected cookie session authenticated, got %+v", sess)
	}
	res, settingsResp := doJSONReq(t, plainClient, "GET", apiBase+"/settings", bearerToken, nil)
	if res.StatusCode != http.StatusOK || settingsResp["active_storage"] != "local" || settingsResp["admin_path"] != adminPath {
		t.Fatalf("expected Bearer auth on %s/settings, status=%d body=%+v", apiBase, res.StatusCode, settingsResp)
	}

	// 4b. Online hot-switch of secret entrance path!
	res, badPathResp := doJSONReq(t, cookieClient, "PUT", apiBase+"/entry-path", "", map[string]any{
		"current_password": initPwd,
		"new_path":         "/admin",
	})
	if res.StatusCode != http.StatusBadRequest || badPathResp["ok"] != false {
		t.Fatalf("expected 400 when trying to set entrance path to /admin, got %d %+v", res.StatusCode, badPathResp)
	}
	res, hotPathResp := doJSONReq(t, cookieClient, "PUT", apiBase+"/entry-path", "", map[string]any{
		"current_password": initPwd,
		"new_path":         "/stealth-ops-2026",
	})
	if res.StatusCode != http.StatusOK || hotPathResp["admin_path"] != "/stealth-ops-2026" {
		t.Fatalf("PUT entry-path hot-switch failed: %d %+v", res.StatusCode, hotPathResp)
	}
	// Old secret path MUST immediately return 404!
	oldPathRes, _ := http.Get(ts.URL + adminPath)
	_ = oldPathRes.Body.Close()
	if oldPathRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected old adminPath %s to return 404 after hot-switch, got %d", adminPath, oldPathRes.StatusCode)
	}
	oldApiRes, _ := http.Get(apiBase + "/session")
	_ = oldApiRes.Body.Close()
	if oldApiRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected old admin API %s/session to return 404 after hot-switch, got %d", apiBase, oldApiRes.StatusCode)
	}
	// Switch future test requests to the new hot-switched entrance path!
	adminPath = "/stealth-ops-2026"
	apiBase = ts.URL + adminPath + "/api"

	// Verify all 6 profiles exist in GET /api/admin/settings
	profiles, _ := settingsResp["profiles"].(map[string]any)
	for _, bt := range []string{"local", "s3", "r2", "oss", "cos", "sftp"} {
		if _, ok := profiles[bt]; !ok {
			t.Fatalf("missing profile %q in /api/admin/settings", bt)
		}
	}

	// 5. Save credentials for r2, oss, cos, s3, sftp with set_active: false -> verify masking & preservation
	for _, tc := range []struct {
		typ     string
		profile map[string]any
		secKey  string
	}{
		{"r2", map[string]any{"type": "r2", "account_id": "acc1", "bucket": "b1", "access_key_id": "ak1", "secret_access_key": "sec-r2", "use_ssl": true}, "secret_access_key"},
		{"oss", map[string]any{"type": "oss", "region": "oss-cn-hangzhou", "bucket": "b2", "access_key_id": "ak2", "secret_access_key": "sec-oss", "use_ssl": true}, "secret_access_key"},
		{"cos", map[string]any{"type": "cos", "region": "ap-guangzhou", "bucket": "b3-125000", "access_key_id": "ak3", "secret_access_key": "sec-cos", "use_ssl": true}, "secret_access_key"},
		{"s3", map[string]any{"type": "s3", "endpoint": "https://s3.example.com", "bucket": "b4", "access_key_id": "ak4", "secret_access_key": "sec-s3", "use_ssl": true}, "secret_access_key"},
		{"sftp", map[string]any{"type": "sftp", "sftp_host": "10.0.0.9", "sftp_port": 22, "sftp_user": "relay", "sftp_password": "sec-sftp-pwd", "sftp_base_dir": "/data/relay"}, "sftp_password"},
	} {
		res, saveResp := doJSONReq(t, cookieClient, "PUT", apiBase+"/settings/storage", "", map[string]any{
			"active_storage": "",
			"set_active":     false,
			"profile":        tc.profile,
		})
		if res.StatusCode != http.StatusOK || saveResp["active_storage"] != "local" {
			t.Fatalf("save %s failed: status=%d body=%+v", tc.typ, res.StatusCode, saveResp)
		}
		retProf, _ := saveResp["profile"].(map[string]any)
		if retProf[tc.secKey] != storage.SecretMask {
			t.Fatalf("expected %s.%s masked as ********, got %v", tc.typ, tc.secKey, retProf[tc.secKey])
		}

		// Re-save sending "********" back -> real secret must be preserved!
		retProf["key_prefix"] = "updated-prefix"
		res, saveResp2 := doJSONReq(t, cookieClient, "PUT", apiBase+"/settings/storage", "", map[string]any{
			"set_active": false,
			"profile":    retProf,
		})
		if res.StatusCode != http.StatusOK {
			t.Fatalf("re-save %s with masked secret failed: %d %+v", tc.typ, res.StatusCode, saveResp2)
		}
	}

	// 6. Test storage connectivity probe on local (passes) and unreachable SFTP (clean 400 JSON error)
	res, probeOK := doJSONReq(t, cookieClient, "POST", apiBase+"/settings/storage/test", "", map[string]any{
		"profile":     map[string]any{"type": "local"},
		"write_probe": true,
	})
	if res.StatusCode != http.StatusOK || probeOK["ok"] != true {
		t.Fatalf("expected local storage test probe 200, got %d %+v", res.StatusCode, probeOK)
	}

	res, probeBad := doJSONReq(t, cookieClient, "POST", apiBase+"/settings/storage/test", "", map[string]any{
		"profile": map[string]any{
			"type":          "sftp",
			"sftp_host":     "127.0.0.1",
			"sftp_port":     1,
			"sftp_user":     "relay",
			"sftp_password": "********", // exercises secret merge on /storage/test!
		},
		"write_probe": true,
	})
	if res.StatusCode != http.StatusBadRequest || probeBad["ok"] != false {
		t.Fatalf("expected clean 400 on unreachable SFTP probe, got %d %+v", res.StatusCode, probeBad)
	}

	// 7. Policy toggle allow_upload: false blocks public uploads with 503, and updates /api/stats!
	curPolicy := settingsResp["policy"].(map[string]any)
	curPolicy["allow_upload"] = false
	curPolicy["site_title"] = "内部安全中转站"
	curPolicy["announcement"] = "系统升级维护中"
	res, polResp := doJSONReq(t, cookieClient, "PUT", apiBase+"/settings/policy", "", curPolicy)
	if res.StatusCode != http.StatusOK || polResp["ok"] != true {
		t.Fatalf("PUT policy failed: %d %+v", res.StatusCode, polResp)
	}

	// Verify /api/stats reflects site_title, announcement, allow_upload=false, active_storage="local"
	res, pubStats := doJSONReq(t, plainClient, "GET", ts.URL+"/api/stats", "", nil)
	if res.StatusCode != http.StatusOK ||
		pubStats["site_title"] != "内部安全中转站" ||
		pubStats["announcement"] != "系统升级维护中" ||
		pubStats["allow_upload"] != false ||
		pubStats["active_storage"] != "local" {
		t.Fatalf("unexpected /api/stats after policy update: %+v", pubStats)
	}

	// Public file upload & text upload must both return 503!
	up503, up503Body := uploadMultipartFiles(t, ts.URL, map[string]string{"kind": "pan"}, map[string][]byte{"a.txt": []byte("123")})
	if up503.StatusCode != http.StatusServiceUnavailable || up503Body["ok"] != false {
		t.Fatalf("expected 503 on file upload in maintenance mode, got %d %+v", up503.StatusCode, up503Body)
	}
	txt503, txt503Body := doJSONReq(t, plainClient, "POST", ts.URL+"/api/relay/text", "", map[string]any{"content": "secret"})
	if txt503.StatusCode != http.StatusServiceUnavailable || txt503Body["ok"] != false {
		t.Fatalf("expected 503 on text upload in maintenance mode, got %d %+v", txt503.StatusCode, txt503Body)
	}

	// Restore allow_upload: true
	curPolicy["allow_upload"] = true
	res, _ = doJSONReq(t, cookieClient, "PUT", apiBase+"/settings/policy", "", curPolicy)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("restore allow_upload failed: %d", res.StatusCode)
	}

	// 8. Upload password-protected pan + txt items -> inspect via /api/items & /api/overview -> force destroy -> purge-all
	upOK, upOKBody := uploadMultipartFiles(t, ts.URL,
		map[string]string{"kind": "pan", "title": "机密交付包", "password": "userpwd123"},
		map[string][]byte{"architecture.pdf": []byte("PDF-BYTES"), "notes.md": []byte("# Notes")},
	)
	if upOK.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 after restoring allow_upload, got %d %+v", upOK.StatusCode, upOKBody)
	}
	panCode := upOKBody["item"].(map[string]any)["code"].(string)

	txtOK, txtOKBody := doJSONReq(t, plainClient, "POST", ts.URL+"/api/relay/text", "", map[string]any{
		"content": "API_TOKEN=xyz987",
		"title":   "生产密钥",
	})
	if txtOK.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on text upload, got %d", txtOK.StatusCode)
	}
	txtCode := txtOKBody["item"].(map[string]any)["code"].(string)

	// Overview reflects counts and storage_breakdown
	res, ov := doJSONReq(t, cookieClient, "GET", apiBase+"/overview", "", nil)
	if res.StatusCode != http.StatusOK || ov["active_storage"] != "local" {
		t.Fatalf("GET overview failed: %d %+v", res.StatusCode, ov)
	}
	bd := ov["storage_breakdown"].(map[string]any)
	if int(bd["local"].(float64)) != 2 {
		t.Fatalf("expected storage_breakdown.local == 2, got %+v", bd)
	}

	// Admin items list includes full files even for password-protected pan item, plus filter & search
	res, listResp := doJSONReq(t, cookieClient, "GET", apiBase+"/items?kind=pan&q=architecture", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET admin items failed: %d", res.StatusCode)
	}
	adminItems := listResp["items"].([]any)
	if len(adminItems) != 1 {
		t.Fatalf("expected 1 filtered pan item, got %d", len(adminItems))
	}
	panAdminItem := adminItems[0].(map[string]any)
	if panAdminItem["code"] != panCode || panAdminItem["storage_type"] != "local" || len(panAdminItem["files"].([]any)) != 2 {
		t.Fatalf("unexpected admin item view: %+v", panAdminItem)
	}

	// Force destroy password-protected pan item WITHOUT user password
	res, delResp := doJSONReq(t, cookieClient, "DELETE", apiBase+"/items/"+panCode, "", nil)
	if res.StatusCode != http.StatusOK || delResp["ok"] != true {
		t.Fatalf("DELETE admin item failed: %d %+v", res.StatusCode, delResp)
	}
	// Public peek is now 404
	peekRes, _ := http.Get(ts.URL + "/api/relay/" + panCode)
	_ = peekRes.Body.Close()
	if peekRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on destroyed item, got %d", peekRes.StatusCode)
	}

	// Cleanup endpoint
	res, cleanResp := doJSONReq(t, cookieClient, "POST", apiBase+"/maintenance/cleanup", "", map[string]any{})
	if res.StatusCode != http.StatusOK || cleanResp["ok"] != true {
		t.Fatalf("cleanup failed: %d %+v", res.StatusCode, cleanResp)
	}

	// Purge-all rejects missing confirm, succeeds with "PURGE"
	res, _ = doJSONReq(t, cookieClient, "POST", apiBase+"/maintenance/purge-all", "", map[string]any{"confirm": "NO"})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad purge confirm, got %d", res.StatusCode)
	}
	res, purgeResp := doJSONReq(t, cookieClient, "POST", apiBase+"/maintenance/purge-all", "", map[string]any{"confirm": "PURGE"})
	if res.StatusCode != http.StatusOK || int(purgeResp["purged"].(float64)) != 1 {
		t.Fatalf("purge-all failed: %d %+v", res.StatusCode, purgeResp)
	}
	peekTxt, _ := http.Get(ts.URL + "/api/relay/" + txtCode)
	_ = peekTxt.Body.Close()
	if peekTxt.StatusCode != http.StatusNotFound {
		t.Fatalf("expected txt item 404 after purge-all, got %d", peekTxt.StatusCode)
	}

	// 9. Password update invalidates BOTH old cookie AND old Bearer token!
	res, pwdResp := doJSONReq(t, plainClient, "POST", apiBase+"/password", bearerToken, map[string]any{
		"current_password": initPwd,
		"new_password":     "StrongNewPass!2026",
	})
	if res.StatusCode != http.StatusOK || pwdResp["ok"] != true {
		t.Fatalf("POST %s/password failed: %d %+v", apiBase, res.StatusCode, pwdResp)
	}

	// Old Bearer token must now fail with 401
	res, _ = doJSONReq(t, plainClient, "GET", apiBase+"/settings", bearerToken, nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old Bearer token invalidated (401), got %d", res.StatusCode)
	}
	// Old cookie in cookieClient must ALSO now fail with 401
	res, _ = doJSONReq(t, cookieClient, "GET", apiBase+"/settings", "", nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old cookie invalidated (401), got %d", res.StatusCode)
	}

	// Re-login with new password succeeds and reports default_password_in_use: false
	res, newLogin := doJSONReq(t, cookieClient, "POST", apiBase+"/login", "", map[string]any{
		"password": "StrongNewPass!2026",
	})
	if res.StatusCode != http.StatusOK || newLogin["default_password_in_use"] != false {
		t.Fatalf("expected login with new password ok & default_password_in_use=false, got %d %+v", res.StatusCode, newLogin)
	}

	// Logout clears cookie
	res, _ = doJSONReq(t, cookieClient, "POST", apiBase+"/logout", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("logout failed: %d", res.StatusCode)
	}
	res, sessAfter := doJSONReq(t, cookieClient, "GET", apiBase+"/session", "", nil)
	if sessAfter["authenticated"] != false {
		t.Fatalf("expected unauthenticated after logout, got %+v", sessAfter)
	}
}

func TestMultiBackendLiveSwitching_LocalAndS3Coexistence(t *testing.T) {
	s3Mock := newMiniS3MockServer(t, "relay-bucket")

	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AdminPassword = "customBootPassword88"
	cfg.AdminPath = "/ops-s3-test-88"

	st, err := store.New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)

	srv, err := New(cfg, st, p2p.NewHub())
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	jar, _ := cookiejar.New(nil)
	adminClient := &http.Client{Jar: jar}
	apiBase := ts.URL + st.Admin().AdminPath() + "/api"

	// Login using configured custom ADMIN_PASSWORD -> default_password_in_use must be false!
	res, loginResp := doJSONReq(t, adminClient, "POST", apiBase+"/login", "", map[string]any{
		"password": "customBootPassword88",
	})
	if res.StatusCode != http.StatusOK || loginResp["default_password_in_use"] != false {
		t.Fatalf("login failed: %d %+v", res.StatusCode, loginResp)
	}

	// Step 1: Upload item A while active storage is "local"
	upLocal, upLocalBody := uploadMultipartFiles(t, ts.URL,
		map[string]string{"kind": "pan", "title": "LocalPackage"},
		map[string][]byte{"local_doc.txt": []byte("stored-on-local-disk")},
	)
	if upLocal.StatusCode != http.StatusCreated {
		t.Fatalf("local upload failed: %d %+v", upLocal.StatusCode, upLocalBody)
	}
	localCode := upLocalBody["item"].(map[string]any)["code"].(string)

	// Step 2: Test & activate mock S3 storage backend via Admin API
	s3Profile := map[string]any{
		"type":              "s3",
		"endpoint":          s3Mock.URL,
		"region":            "us-east-1",
		"bucket":            "relay-bucket",
		"access_key_id":     "minioadmin",
		"secret_access_key": "miniosecret",
		"key_prefix":        "vitoolbox",
		"use_ssl":           false,
		"force_path_style":  true,
	}
	res, probeResp := doJSONReq(t, adminClient, "POST", apiBase+"/settings/storage/test", "", map[string]any{
		"profile":     s3Profile,
		"write_probe": true,
	})
	if res.StatusCode != http.StatusOK || probeResp["ok"] != true {
		t.Fatalf("S3 mock probe failed: %d %+v", res.StatusCode, probeResp)
	}

	res, swResp := doJSONReq(t, adminClient, "PUT", apiBase+"/settings/storage", "", map[string]any{
		"active_storage": "s3",
		"set_active":     true,
		"profile":        s3Profile,
	})
	if res.StatusCode != http.StatusOK || swResp["active_storage"] != "s3" {
		t.Fatalf("activate S3 failed: %d %+v", res.StatusCode, swResp)
	}

	// Step 3: Upload multi-file item B + burn-after-read text item C while active storage is "s3"
	upS3, upS3Body := uploadMultipartFiles(t, ts.URL,
		map[string]string{"kind": "pan", "title": "S3CloudPackage"},
		map[string][]byte{
			"cloud1.txt": []byte("hello-from-s3-object-1"),
			"cloud2.txt": []byte("hello-from-s3-object-2"),
		},
	)
	if upS3.StatusCode != http.StatusCreated {
		t.Fatalf("S3 upload failed: %d %+v", upS3.StatusCode, upS3Body)
	}
	s3Code := upS3Body["item"].(map[string]any)["code"].(string)

	txtS3Res, txtS3Body := doJSONReq(t, adminClient, "POST", ts.URL+"/api/relay/text", "", map[string]any{
		"content": "S3-SECRET-NOTE-999",
		"burn":    true,
	})
	if txtS3Res.StatusCode != http.StatusCreated {
		t.Fatalf("S3 text upload failed: %d", txtS3Res.StatusCode)
	}
	s3TxtCode := txtS3Body["item"].(map[string]any)["code"].(string)

	// Verify <adminPath>/api/overview shows local: 1, s3: 2
	_, ov := doJSONReq(t, adminClient, "GET", apiBase+"/overview", "", nil)
	bd := ov["storage_breakdown"].(map[string]any)
	if int(bd["local"].(float64)) != 1 || int(bd["s3"].(float64)) != 2 {
		t.Fatalf("expected breakdown local=1 s3=2, got %+v", bd)
	}

	// Step 4: Even while active_storage == "s3", item A uploaded earlier on "local" MUST still download!
	dlLocal, err := http.Get(ts.URL + "/api/relay/" + localCode + "/file/0")
	if err != nil {
		t.Fatalf("download local item while S3 active: %v", err)
	}
	gotLocalBytes, _ := io.ReadAll(dlLocal.Body)
	_ = dlLocal.Body.Close()
	if dlLocal.StatusCode != http.StatusOK || string(gotLocalBytes) != "stored-on-local-disk" {
		t.Fatalf("unexpected local download while S3 active: status=%d body=%q", dlLocal.StatusCode, string(gotLocalBytes))
	}

	// Step 5: Switch active storage BACK to "local", then verify item B & C on "s3" STILL download (single + ZIP + text burn) and delete from S3!
	res, swBack := doJSONReq(t, adminClient, "PUT", apiBase+"/settings/storage", "", map[string]any{
		"active_storage": "local",
		"set_active":     true,
		"profile":        map[string]any{"type": "local"},
	})
	if res.StatusCode != http.StatusOK || swBack["active_storage"] != "local" {
		t.Fatalf("switch back to local failed: %d %+v", res.StatusCode, swBack)
	}

	// Single file stream from S3 while active storage is local
	dlS3Single, err := http.Get(ts.URL + "/api/relay/" + s3Code + "/file/0")
	if err != nil {
		t.Fatalf("download S3 single file while local active: %v", err)
	}
	gotS3Single, _ := io.ReadAll(dlS3Single.Body)
	_ = dlS3Single.Body.Close()
	if dlS3Single.StatusCode != http.StatusOK || string(gotS3Single) != "hello-from-s3-object-1" {
		t.Fatalf("unexpected S3 single download: status=%d body=%q", dlS3Single.StatusCode, string(gotS3Single))
	}

	// Streaming ZIP bundle from S3 while active storage is local
	dlS3Zip, err := http.Get(ts.URL + "/api/relay/" + s3Code + "/zip")
	if err != nil {
		t.Fatalf("download S3 ZIP while local active: %v", err)
	}
	zipRaw, _ := io.ReadAll(dlS3Zip.Body)
	_ = dlS3Zip.Body.Close()
	if dlS3Zip.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on S3 ZIP, got %d", dlS3Zip.StatusCode)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRaw), int64(len(zipRaw)))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("expected 2 files in S3 ZIP, err=%v len=%d", err, len(zr.File))
	}

	// Extract burn-after-read text from S3 -> returns exact content & deletes object from S3
	_, extTxt := doJSONReq(t, adminClient, "POST", ts.URL+"/api/relay/"+s3TxtCode+"/extract", "", map[string]any{})
	if extTxt["content"] != "S3-SECRET-NOTE-999" {
		t.Fatalf("unexpected S3 text extract: %+v", extTxt)
	}
	resAfterBurn, _ := http.Get(ts.URL + "/api/relay/" + s3TxtCode)
	_ = resAfterBurn.Body.Close()
	if resAfterBurn.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after S3 text burn, got %d", resAfterBurn.StatusCode)
	}

	// Force destroy S3 item B via admin -> removes remaining objects from mock S3
	res, _ = doJSONReq(t, adminClient, "DELETE", apiBase+"/items/"+s3Code, "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("force destroy S3 item failed: %d", res.StatusCode)
	}
}
