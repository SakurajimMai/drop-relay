package server

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
)

func doChunkHTTP(
	t *testing.T,
	method string,
	url string,
	uploadToken string,
	contentType string,
	body []byte,
	extraHeaders map[string]string,
) (*http.Response, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("NewRequest %s %s: %v", method, url, err)
	}
	if uploadToken != "" {
		req.Header.Set("X-Upload-Token", uploadToken)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, url, err)
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res, out
}

func TestChunkedResumableUpload_EndToEndHTTPFlowAndErrorCodes(t *testing.T) {
	ts, _ := newTestHTTPServer(t)

	// Generate a 2.5 MiB random binary file split across irregular chunks (1 MiB + 1 MiB + 512 KiB)
	// plus a second companion file to test multi-file batch resume!
	fileA := make([]byte, 2560*1024)
	if _, err := rand.Read(fileA); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	fileB := []byte("DropRelay companion config\nMODE=production\n")
	sumA := sha256.Sum256(fileA)
	wantHashA := hex.EncodeToString(sumA[:])

	// 1. POST /api/upload/init
	initPayload, _ := json.Marshal(map[string]any{
		"kind":          "pan",
		"title":         "HTTP 分片续传集成测试",
		"ttl":           1800,
		"max_downloads": 3,
		"burn":          false,
		"files": []map[string]any{
			{"name": "ubuntu-mini.iso", "size": len(fileA), "mime_type": "application/octet-stream"},
			{"name": "env.conf", "size": len(fileB), "mime_type": "text/plain"},
		},
	})
	rInit, bInit := doChunkHTTP(t, http.MethodPost, ts.URL+"/api/upload/init", "", "application/json", initPayload, nil)
	if rInit.StatusCode != http.StatusCreated || bInit["ok"] != true {
		t.Fatalf("POST /api/upload/init failed: %d %+v", rInit.StatusCode, bInit)
	}
	uploadID, _ := bInit["upload_id"].(string)
	uploadTok, _ := bInit["upload_token"].(string)
	if uploadID == "" || uploadTok == "" {
		t.Fatalf("missing upload_id or upload_token: %+v", bInit)
	}

	// 2. Invalid token -> 403 UPLOAD_TOKEN_INVALID
	rBadTok, bBadTok := doChunkHTTP(t, http.MethodGet, ts.URL+"/api/upload/"+uploadID, "invalid-tok", "", nil, nil)
	if rBadTok.StatusCode != http.StatusForbidden || bBadTok["error_code"] != ErrCodeUploadTokenInvalid {
		t.Fatalf("expected 403 UPLOAD_TOKEN_INVALID, got %d %+v", rBadTok.StatusCode, bBadTok)
	}

	// 3. Upload chunk 0 (0 .. 1 MiB) via POST
	c1 := 1024 * 1024
	rC1, bC1 := doChunkHTTP(t, http.MethodPost,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=0&offset=0", ts.URL, uploadID),
		uploadTok, "application/octet-stream", fileA[:c1], nil)
	if rC1.StatusCode != http.StatusOK || bC1["ok"] != true {
		t.Fatalf("chunk 1 failed: %d %+v", rC1.StatusCode, bC1)
	}

	// 4. Simulate duplicate retry of offset=0 (as if response dropped on weak network) -> 409 UPLOAD_OFFSET_MISMATCH with expected_offset=1048576
	rDup, bDup := doChunkHTTP(t, http.MethodPost,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=0&offset=0", ts.URL, uploadID),
		uploadTok, "application/octet-stream", fileA[:c1], nil)
	if rDup.StatusCode != http.StatusConflict || bDup["error_code"] != ErrCodeUploadOffsetMismatch {
		t.Fatalf("expected 409 UPLOAD_OFFSET_MISMATCH, got %d %+v", rDup.StatusCode, bDup)
	}
	details, _ := bDup["details"].(map[string]any)
	if int(details["expected_offset"].(float64)) != c1 {
		t.Fatalf("expected details.expected_offset=%d, got %+v", c1, details)
	}

	// 5. Query GET /api/upload/{uploadID} (simulating browser tab refresh)
	rStat, bStat := doChunkHTTP(t, http.MethodGet, ts.URL+"/api/upload/"+uploadID, uploadTok, "", nil, nil)
	if rStat.StatusCode != http.StatusOK || int(bStat["received_bytes"].(float64)) != c1 {
		t.Fatalf("GET status mismatch: %d %+v", rStat.StatusCode, bStat)
	}

	// 6. Premature /complete -> 400 UPLOAD_INCOMPLETE
	rInc, bInc := doChunkHTTP(t, http.MethodPost, ts.URL+"/api/upload/"+uploadID+"/complete", uploadTok, "", nil, nil)
	if rInc.StatusCode != http.StatusBadRequest || bInc["error_code"] != ErrCodeUploadIncomplete {
		t.Fatalf("expected 400 UPLOAD_INCOMPLETE, got %d %+v", rInc.StatusCode, bInc)
	}

	// 7. Upload chunk 1 (1 MiB .. 2 MiB) via PATCH and chunk 2 (2 MiB .. 2.5 MiB) + file 1 via POST
	c2 := 2 * 1024 * 1024
	rC2, bC2 := doChunkHTTP(t, http.MethodPatch,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=0&offset=%d", ts.URL, uploadID, c1),
		uploadTok, "application/octet-stream", fileA[c1:c2], nil)
	if rC2.StatusCode != http.StatusOK || bC2["ok"] != true {
		t.Fatalf("PATCH chunk 2 failed: %d %+v", rC2.StatusCode, bC2)
	}

	rC3, _ := doChunkHTTP(t, http.MethodPost,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=0&offset=%d", ts.URL, uploadID, c2),
		uploadTok, "application/octet-stream", fileA[c2:], nil)
	if rC3.StatusCode != http.StatusOK {
		t.Fatalf("chunk 3 failed: %d", rC3.StatusCode)
	}

	rF1, _ := doChunkHTTP(t, http.MethodPost,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=1&offset=0", ts.URL, uploadID),
		uploadTok, "application/octet-stream", fileB, nil)
	if rF1.StatusCode != http.StatusOK {
		t.Fatalf("file 1 chunk failed: %d", rF1.StatusCode)
	}

	// 8. POST /api/upload/{uploadID}/complete (plus idempotent retry)
	rComp, bComp := doChunkHTTP(t, http.MethodPost, ts.URL+"/api/upload/"+uploadID+"/complete", uploadTok, "", nil, nil)
	if rComp.StatusCode != http.StatusCreated || bComp["ok"] != true {
		t.Fatalf("POST /complete failed: %d %+v", rComp.StatusCode, bComp)
	}
	itemObj, _ := bComp["item"].(map[string]any)
	code, _ := itemObj["code"].(string)
	if len(code) != 4 {
		t.Fatalf("expected 4-digit PIN code, got %q", code)
	}

	rComp2, bComp2 := doChunkHTTP(t, http.MethodPost, ts.URL+"/api/upload/"+uploadID+"/complete", uploadTok, "", nil, nil)
	if rComp2.StatusCode != http.StatusCreated || bComp2["item"].(map[string]any)["code"] != code {
		t.Fatalf("idempotent /complete retry failed: %d %+v", rComp2.StatusCode, bComp2)
	}

	// 9. Download file 0 from /api/relay/{code}/file/0 and verify 100% byte & SHA-256 integrity
	dlRes, err := http.Get(fmt.Sprintf("%s/api/relay/%s/file/0", ts.URL, code))
	if err != nil {
		t.Fatalf("GET downloaded file: %v", err)
	}
	gotA, _ := io.ReadAll(dlRes.Body)
	_ = dlRes.Body.Close()
	if dlRes.StatusCode != http.StatusOK || !bytes.Equal(gotA, fileA) {
		t.Fatalf("downloaded fileA mismatch: status=%d got=%d want=%d", dlRes.StatusCode, len(gotA), len(fileA))
	}
	filesArr, _ := itemObj["files"].([]any)
	firstFileMeta, _ := filesArr[0].(map[string]any)
	if firstFileMeta["sha256"] != wantHashA {
		t.Fatalf("meta sha256=%v, want %s", firstFileMeta["sha256"], wantHashA)
	}

	// 10. Verify KindImg rejects disguised non-image binary on chunk 0 magic-byte sniff + DELETE abort cleanup
	imgInit, _ := json.Marshal(map[string]any{
		"kind": "img",
		"files": []map[string]any{
			{"name": "fake.png", "size": 128, "mime_type": "image/png"},
		},
	})
	_, bImgInit := doChunkHTTP(t, http.MethodPost, ts.URL+"/api/upload/init", "", "application/json", imgInit, nil)
	imgUID, _ := bImgInit["upload_id"].(string)
	imgTok, _ := bImgInit["upload_token"].(string)

	rFake, bFake := doChunkHTTP(t, http.MethodPost,
		fmt.Sprintf("%s/api/upload/%s/chunk?file=0&offset=0", ts.URL, imgUID),
		imgTok, "application/octet-stream", bytes.Repeat([]byte("NOT_AN_IMAGE_PLAIN_TEXT!"), 4), nil)
	if rFake.StatusCode != http.StatusBadRequest || bFake["error_code"] != ErrCodeUnsupportedMediaType {
		t.Fatalf("expected 400 UNSUPPORTED_MEDIA_TYPE on disguised image chunk, got %d %+v", rFake.StatusCode, bFake)
	}

	rAbort, bAbort := doChunkHTTP(t, http.MethodDelete, ts.URL+"/api/upload/"+imgUID, imgTok, "", nil, nil)
	if rAbort.StatusCode != http.StatusOK || bAbort["ok"] != true {
		t.Fatalf("DELETE abort failed: %d %+v", rAbort.StatusCode, bAbort)
	}
	rGone, bGone := doChunkHTTP(t, http.MethodGet, ts.URL+"/api/upload/"+imgUID, imgTok, "", nil, nil)
	if rGone.StatusCode != http.StatusNotFound || bGone["error_code"] != ErrCodeUploadSessionNotFound {
		t.Fatalf("expected 404 UPLOAD_SESSION_NOT_FOUND after abort, got %d %+v", rGone.StatusCode, bGone)
	}
}
