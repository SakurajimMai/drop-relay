package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vitoolbox/internal/config"
)

type failingHalfReader struct {
	data []byte
	pos  int
	cut  int
}

func (r *failingHalfReader) Read(p []byte) (int, error) {
	if r.pos >= r.cut {
		return 0, io.ErrUnexpectedEOF
	}
	rem := r.cut - r.pos
	if len(p) > rem {
		p = p[:rem]
	}
	n := copy(p, r.data[r.pos:r.pos+len(p)])
	r.pos += n
	if r.pos >= r.cut {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestChunkedUpload_MidStreamDropChecksumRollbackAndRebootRecovery(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.CleanupInterval = time.Hour

	st, err := New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}

	// Build 2 deterministic test files (1.5 MiB binary + 128 KiB text)
	file0 := make([]byte, 1536*1024)
	if _, err := rand.Read(file0); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	file1 := bytes.Repeat([]byte("DropRelay-Resumable-Line\n"), 5200)
	wantHash0 := sha256HexBytes(file0)
	wantHash1 := sha256HexBytes(file1)

	sess, err := st.InitChunkedUpload(CreateOptions{
		Kind:          KindPan,
		Title:         "2GB 弱网断点续传验证",
		TTLSeconds:    1800,
		BurnAfterRead: false,
		Password:      "secret2026",
		ClientIP:      "203.0.113.55",
	}, []ChunkedFileDecl{
		{Name: "archive.bin", Size: int64(len(file0)), MimeType: "application/octet-stream"},
		{Name: "manifest.txt", Size: int64(len(file1)), MimeType: "text/plain"},
	})
	if err != nil {
		t.Fatalf("InitChunkedUpload: %v", err)
	}
	if sess.UploadID == "" || sess.UploadToken == "" {
		t.Fatalf("expected upload_id and upload_token, got %+v", sess)
	}

	// Verify session.json on disk NEVER contains plaintext password or plaintext upload_token!
	rawMeta, err := os.ReadFile(filepath.Join(dataDir, "tmp", "chunks", sess.UploadID, "session.json"))
	if err != nil {
		t.Fatalf("read session.json: %v", err)
	}
	if strings.Contains(string(rawMeta), "secret2026") || strings.Contains(string(rawMeta), sess.UploadToken) {
		t.Fatalf("security violation: session.json leaked plaintext password or upload token!")
	}

	// 1. Upload first 512 KiB of file 0 normally
	c1Len := 512 * 1024
	v1, err := st.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 0, 0, bytes.NewReader(file0[:c1Len]), "")
	if err != nil {
		t.Fatalf("chunk 1 failed: %v", err)
	}
	if v1.Files[0].ReceivedBytes != int64(c1Len) {
		t.Fatalf("expected received=%d, got %d", c1Len, v1.Files[0].ReceivedBytes)
	}

	// 2. Simulate weak-network TCP drop halfway through the next 512 KiB chunk (cuts at +200 KiB)
	cutBytes := 200 * 1024
	halfReader := &failingHalfReader{
		data: file0[c1Len : c1Len+512*1024],
		cut:  cutBytes,
	}
	_, err = st.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 0, int64(c1Len), halfReader, "")
	var intrErr *UploadInterruptedError
	if !errors.As(err, &intrErr) {
		t.Fatalf("expected *UploadInterruptedError, got %v", err)
	}
	wantSavedOffset := int64(c1Len + cutBytes)
	if intrErr.ReceivedBytes != wantSavedOffset {
		t.Fatalf("expected partial bytes preserved at %d, got %d", wantSavedOffset, intrErr.ReceivedBytes)
	}

	// 3. Test optional chunk SHA-256 mismatch rollback (corrupt chunk should NOT advance offset or corrupt hash state)
	corruptSlice := bytes.Repeat([]byte{0xFF}, 64*1024)
	_, err = st.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 0, wantSavedOffset, bytes.NewReader(corruptSlice), strings.Repeat("0", 64))
	if !errors.Is(err, ErrUploadChecksumMismatch) {
		t.Fatalf("expected ErrUploadChecksumMismatch, got %v", err)
	}
	statusAfterRollback, err := st.GetChunkedUploadStatus(sess.UploadID, sess.UploadToken)
	if err != nil {
		t.Fatalf("GetChunkedUploadStatus: %v", err)
	}
	if statusAfterRollback.Files[0].ReceivedBytes != wantSavedOffset {
		t.Fatalf("offset changed after checksum rollback: want %d, got %d", wantSavedOffset, statusAfterRollback.Files[0].ReceivedBytes)
	}

	// 4. Simulate full server restart (Close + New) mid-upload!
	st.Close()

	st2, err := New(cfg)
	if err != nil {
		t.Fatalf("reopen store.New: %v", err)
	}
	defer st2.Close()

	// Wrong token must be rejected after reboot
	if _, err := st2.GetChunkedUploadStatus(sess.UploadID, "wrong_token"); !errors.Is(err, ErrUploadTokenInvalid) {
		t.Fatalf("expected ErrUploadTokenInvalid on wrong token, got %v", err)
	}

	recovered, err := st2.GetChunkedUploadStatus(sess.UploadID, sess.UploadToken)
	if err != nil {
		t.Fatalf("GetChunkedUploadStatus after reboot: %v", err)
	}
	if recovered.Files[0].ReceivedBytes != wantSavedOffset || recovered.Files[1].ReceivedBytes != 0 {
		t.Fatalf("unexpected recovered offsets after reboot: %+v", recovered.Files)
	}

	// 5. Resume remaining tail of file 0 with valid chunk SHA-256, and upload file 1
	remFile0 := file0[wantSavedOffset:]
	if _, err := st2.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 0, wantSavedOffset, bytes.NewReader(remFile0), sha256HexBytes(remFile0)); err != nil {
		t.Fatalf("resume tail of file 0 failed: %v", err)
	}

	// Calling Complete before file 1 is uploaded must return *UploadIncompleteError
	if _, _, err := st2.CompleteChunkedUpload(context.Background(), sess.UploadID, sess.UploadToken); !errors.Is(err, ErrUploadIncomplete) {
		t.Fatalf("expected ErrUploadIncomplete before file 1 uploaded, got %v", err)
	}

	if _, err := st2.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 1, 0, bytes.NewReader(file1), ""); err != nil {
		t.Fatalf("upload file 1 failed: %v", err)
	}

	// 6. Complete upload & verify idempotent retry returns exact same PIN
	item, manageTok, err := st2.CompleteChunkedUpload(context.Background(), sess.UploadID, sess.UploadToken)
	if err != nil {
		t.Fatalf("CompleteChunkedUpload: %v", err)
	}
	itemRetry, manageTokRetry, err := st2.CompleteChunkedUpload(context.Background(), sess.UploadID, sess.UploadToken)
	if err != nil {
		t.Fatalf("idempotent CompleteChunkedUpload retry: %v", err)
	}
	if itemRetry.Code != item.Code || manageTokRetry != manageTok {
		t.Fatalf("idempotent retry mismatch: %s vs %s", item.Code, itemRetry.Code)
	}

	if len(item.Files) != 2 || item.Files[0].SHA256 != wantHash0 || item.Files[1].SHA256 != wantHash1 {
		t.Fatalf("SHA-256 mismatch after chunked resume! got=%+v want0=%s want1=%s", item.Files, wantHash0, wantHash1)
	}

	// 7. Verify password protection & byte-exact content readback from committed item
	_, _, rc0, rel0, err := st2.OpenFileStream(context.Background(), item.Code, "0", "secret2026", "", true)
	if err != nil {
		t.Fatalf("OpenFileStream file 0: %v", err)
	}
	got0, err := io.ReadAll(rc0)
	_ = rc0.Close()
	rel0()
	if err != nil || !bytes.Equal(got0, file0) {
		t.Fatalf("downloaded file 0 bytes do not match original!")
	}
}

func TestChunkedUpload_PerIPQuotaReservationAndExpiryCleanup(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.IPMaxActiveMB = 2 // 2 MB per-IP concurrent active storage cap
	cfg.CleanupInterval = time.Hour

	st, err := New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer st.Close()

	now := time.Now()
	st.mu.Lock()
	st.nowFn = func() time.Time { return now }
	st.mu.Unlock()

	clientIP := "198.51.100.77"
	size15MB := int64(1536 * 1024) // 1.5 MB

	// 1. Start a 1.5 MB session -> succeeds and reserves 1.5 MB of the IP's 2 MB active cap
	sess, err := st.InitChunkedUpload(CreateOptions{Kind: KindPan, ClientIP: clientIP}, []ChunkedFileDecl{
		{Name: "big1.bin", Size: size15MB},
	})
	if err != nil {
		t.Fatalf("1st 1.5MB session init failed: %v", err)
	}

	// 2. Starting a 2nd 1.5 MB session from same IP must fail with IP_ACTIVE_STORAGE_EXCEEDED (1.5 + 1.5 > 2.0 MB)
	_, err = st.InitChunkedUpload(CreateOptions{Kind: KindPan, ClientIP: clientIP}, []ChunkedFileDecl{
		{Name: "big2.bin", Size: size15MB},
	})
	var rlErr *RateLimitError
	if !errors.As(err, &rlErr) || rlErr.ErrorCode != "IP_ACTIVE_STORAGE_EXCEEDED" {
		t.Fatalf("expected IP_ACTIVE_STORAGE_EXCEEDED while 1st session active, got %v", err)
	}

	// 3. Verify completing a session whose size is 1.5 MB out of 2.0 MB cap does NOT double-count itself!
	payload := bytes.Repeat([]byte("K"), int(size15MB))
	if _, err := st.WriteUploadChunk(context.Background(), sess.UploadID, sess.UploadToken, 0, 0, bytes.NewReader(payload), ""); err != nil {
		t.Fatalf("WriteUploadChunk: %v", err)
	}
	item, _, err := st.CompleteChunkedUpload(context.Background(), sess.UploadID, sess.UploadToken)
	if err != nil {
		t.Fatalf("CompleteChunkedUpload must not double-count its own staging reservation: %v", err)
	}
	if err := st.ForceDestroy(item.Code); err != nil {
		t.Fatalf("ForceDestroy: %v", err)
	}

	// 4. Start an abandoned session, advance clock past UploadSessionIdleTTL, run CleanupExpired -> quota freed & staging dir wiped!
	abandoned, err := st.InitChunkedUpload(CreateOptions{Kind: KindPan, ClientIP: clientIP}, []ChunkedFileDecl{
		{Name: "abandoned.bin", Size: size15MB},
	})
	if err != nil {
		t.Fatalf("abandoned init: %v", err)
	}
	abandonedDir := filepath.Join(dataDir, "tmp", "chunks", abandoned.UploadID)
	if _, err := os.Stat(abandonedDir); err != nil {
		t.Fatalf("expected staging dir to exist: %v", err)
	}

	st.mu.Lock()
	now = now.Add(UploadSessionIdleTTL + time.Minute)
	st.mu.Unlock()

	st.CleanupExpired()

	if _, err := os.Stat(abandonedDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected staging dir to be wiped on expiry, stat err=%v", err)
	}

	// Now IP can initialize a new 1.5 MB session again!
	if _, err := st.InitChunkedUpload(CreateOptions{Kind: KindPan, ClientIP: clientIP}, []ChunkedFileDecl{
		{Name: "fresh.bin", Size: size15MB},
	}); err != nil {
		t.Fatalf("expected quota freed after expired session cleanup, got %v", err)
	}
}
