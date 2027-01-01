package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/p2p"
	"vitoolbox/internal/store"
)

func newTestHTTPServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.CleanupInterval = time.Hour
	cfg.SecretKey = "http-integration-secret"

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
	return ts, st
}

func TestEndToEnd_PanMultiFileUploadPasswordAndZIP(t *testing.T) {
	ts, _ := newTestHTTPServer(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", "pan")
	_ = mw.WriteField("ttl", "1800")
	_ = mw.WriteField("password", "pass8888")
	_ = mw.WriteField("title", "测试工程包")

	fw1, _ := mw.CreateFormFile("files", "说明文档.txt")
	_, _ = fw1.Write([]byte("Hello ViToolbox 文件中转!"))

	fw2, _ := mw.CreateFormFile("files", "config.json")
	_, _ = fw2.Write([]byte(`{"env":"prod","port":8080}`))
	_ = mw.Close()

	res, err := http.Post(ts.URL+"/api/relay/upload", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatalf("POST upload: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("expected 201, got %d: %s", res.StatusCode, string(raw))
	}

	var upResp struct {
		OK          bool           `json:"ok"`
		ManageToken string         `json:"manage_token"`
		Item        store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(res.Body).Decode(&upResp)
	code := upResp.Item.Code
	if !upResp.OK || len(code) != 4 || upResp.Item.FileCount != 2 {
		t.Fatalf("unexpected upload response: %+v", upResp)
	}

	// Peek without password hides file list
	peekRes, _ := http.Get(ts.URL + "/api/relay/" + code)
	var peekData struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(peekRes.Body).Decode(&peekData)
	_ = peekRes.Body.Close()
	if !peekData.Item.HasPassword || len(peekData.Item.Files) != 0 {
		t.Fatalf("expected locked peek without files, got %+v", peekData.Item)
	}

	// Extract with wrong password returns 403
	badRes, _ := http.Post(ts.URL+"/api/relay/"+code+"/extract", "application/json", strings.NewReader(`{"password":"wrong"}`))
	_ = badRes.Body.Close()
	if badRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong password, got %d", badRes.StatusCode)
	}

	// Extract with right password returns access token & files
	okRes, _ := http.Post(ts.URL+"/api/relay/"+code+"/extract", "application/json", strings.NewReader(`{"password":"pass8888"}`))
	var extData struct {
		OK    bool           `json:"ok"`
		Token string         `json:"token"`
		Item  store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(okRes.Body).Decode(&extData)
	_ = okRes.Body.Close()
	if okRes.StatusCode != http.StatusOK || extData.Token == "" || len(extData.Item.Files) != 2 {
		t.Fatalf("expected unlocked files + token, got status=%d %+v", okRes.StatusCode, extData)
	}

	// Download ZIP bundle using token
	zipRes, err := http.Get(ts.URL + "/api/relay/" + code + "/zip?token=" + extData.Token)
	if err != nil {
		t.Fatalf("GET zip: %v", err)
	}
	zipBytes, _ := io.ReadAll(zipRes.Body)
	_ = zipRes.Body.Close()
	if zipRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on zip, got %d: %s", zipRes.StatusCode, string(zipBytes))
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	if len(zr.File) != 2 || zr.File[0].Name != "说明文档.txt" {
		t.Fatalf("unexpected zip entries: %+v", zr.File)
	}

	// Destroy using uploader manage_token
	delRes, _ := http.Post(ts.URL+"/api/relay/"+code+"/destroy", "application/json",
		strings.NewReader(`{"token":"`+upResp.ManageToken+`"}`))
	_ = delRes.Body.Close()
	if delRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on destroy, got %d", delRes.StatusCode)
	}

	// Subsequent peek returns 404
	afterRes, _ := http.Get(ts.URL + "/api/relay/" + code)
	_ = afterRes.Body.Close()
	if afterRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after destroy, got %d", afterRes.StatusCode)
	}
}

func TestEndToEnd_ImageValidationTextBurnQRAndSPARoutes(t *testing.T) {
	ts, _ := newTestHTTPServer(t)

	// 1. Non-image uploaded to kind=img must be rejected with 400
	var badImg bytes.Buffer
	mw := multipart.NewWriter(&badImg)
	_ = mw.WriteField("kind", "img")
	fw, _ := mw.CreateFormFile("files", "script.sh")
	_, _ = fw.Write([]byte("#!/bin/sh\necho hello\n"))
	_ = mw.Close()

	badImgRes, _ := http.Post(ts.URL+"/api/relay/upload", mw.FormDataContentType(), &badImg)
	_ = badImgRes.Body.Close()
	if badImgRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-image in img module, got %d", badImgRes.StatusCode)
	}

	// 2. Valid PNG uploaded to kind=img with burn=1
	// Minimal 1x1 PNG header + data
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	var goodImg bytes.Buffer
	mw2 := multipart.NewWriter(&goodImg)
	_ = mw2.WriteField("kind", "img")
	_ = mw2.WriteField("burn", "1")
	fw2, _ := mw2.CreateFormFile("files", "pixel.png")
	_, _ = fw2.Write(pngBytes)
	_ = mw2.Close()

	imgRes, _ := http.Post(ts.URL+"/api/relay/upload", mw2.FormDataContentType(), &goodImg)
	var imgUp struct {
		OK   bool           `json:"ok"`
		Item store.ItemView `json:"item"`
	}
	_ = json.NewDecoder(imgRes.Body).Decode(&imgUp)
	_ = imgRes.Body.Close()
	if imgRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for valid PNG, got %d", imgRes.StatusCode)
	}

	// Extract image gallery -> gets viewer token; second extractor gets 410 Gone
	ext1, _ := http.Post(ts.URL+"/api/relay/"+imgUp.Item.Code+"/extract", "application/json", strings.NewReader(`{}`))
	var ext1Data struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(ext1.Body).Decode(&ext1Data)
	_ = ext1.Body.Close()
	if ext1.StatusCode != http.StatusOK || ext1Data.Token == "" {
		t.Fatalf("expected 200 + viewer token, got %d", ext1.StatusCode)
	}

	ext2, _ := http.Post(ts.URL+"/api/relay/"+imgUp.Item.Code+"/extract", "application/json", strings.NewReader(`{}`))
	_ = ext2.Body.Close()
	if ext2.StatusCode != http.StatusGone {
		t.Fatalf("expected 410 Gone for second extractor on burned image, got %d", ext2.StatusCode)
	}

	// 3. QR endpoint returns SVG
	qrRes, _ := http.Get(ts.URL + "/api/qr?text=https://example.com/pan?code=1234")
	qrBody, _ := io.ReadAll(qrRes.Body)
	_ = qrRes.Body.Close()
	if qrRes.StatusCode != http.StatusOK || !strings.Contains(string(qrBody), "<svg") {
		t.Fatalf("expected SVG QR code, got status=%d", qrRes.StatusCode)
	}

	// 4. All SPA routes & embedded assets return 200 OK
	for _, route := range []string{"/", "/pan", "/img", "/txt", "/p2p", "/qq", "/docs", "/js/docs.js", "/css/app.css", "/js/qrcode.js", "/js/app.js", "/js/relay.js", "/js/p2p.js"} {
		r, err := http.Get(ts.URL + route)
		if err != nil {
			t.Fatalf("GET %s: %v", route, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", route, r.StatusCode)
		}
	}
}
