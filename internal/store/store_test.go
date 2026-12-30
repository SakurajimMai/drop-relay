package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/storage"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.CleanupInterval = time.Hour // manual trigger in unit tests
	cfg.SecretKey = "unit-test-secret-key"

	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	t.Cleanup(s.Close)
	return s, dir
}

func stageFile(t *testing.T, s *Store, name, mime string, data []byte) IncomingFile {
	t.Helper()
	f, err := s.NewTempFile()
	if err != nil {
		t.Fatalf("NewTempFile: %v", err)
	}
	if _, err := f.Write(data); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	path := f.Name()
	_ = f.Close()
	return IncomingFile{
		Name:     name,
		MimeType: mime,
		TempPath: path,
		Size:     int64(len(data)),
		SHA256:   "deadbeef",
	}
}

func TestTextRelay_ByteFidelityAndBurnAfterRead(t *testing.T) {
	s, dir := newTestStore(t)

	payload := []byte("P@ssw0rd! \x00\xff 中文与特殊符号\r\nLine2\n\tEnd")
	view, manageTok, err := s.CreateTextItem(CreateOptions{
		Kind:          KindTxt,
		TTLSeconds:    300,
		BurnAfterRead: true,
		Password:      "sec123",
	}, payload)
	if err != nil {
		t.Fatalf("CreateTextItem: %v", err)
	}
	if len(view.Code) != 4 || manageTok == "" {
		t.Fatalf("unexpected code=%q manageTok=%q", view.Code, manageTok)
	}

	// Wrong or missing password must be rejected without burning the note.
	if _, _, err := s.ExtractText(view.Code, "", ""); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}
	if _, _, err := s.ExtractText(view.Code, "wrong", ""); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}

	// Valid password returns exact bytes and burns immediately.
	extView, got, err := s.ExtractText(view.Code, "sec123", "")
	if err != nil {
		t.Fatalf("ExtractText valid: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("byte mismatch: got %x want %x", got, payload)
	}
	if !extView.BurnedNow {
		t.Fatalf("expected BurnedNow=true")
	}

	// Directory on disk must be physically removed.
	if _, err := os.Stat(filepath.Join(dir, "items", view.Code)); !os.IsNotExist(err) {
		t.Fatalf("expected physical directory wiped, stat err=%v", err)
	}

	// Subsequent lookup returns ErrNotFound.
	if _, _, err := s.ExtractText(view.Code, "sec123", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after burn, got %v", err)
	}
}

func TestImageRelay_BurnViewerLeaseBlocksSecondExtractor(t *testing.T) {
	s, dir := newTestStore(t)
	now := time.Now()
	s.nowFn = func() time.Time { return now }

	inc := stageFile(t, s, "screen.png", "image/png", []byte("PNGDATA123456"))
	view, _, err := s.CreateFilesItem(CreateOptions{
		Kind:          KindImg,
		TTLSeconds:    1800,
		BurnAfterRead: true,
	}, []IncomingFile{inc})
	if err != nil {
		t.Fatalf("CreateFilesItem: %v", err)
	}

	// First viewer extracts the gallery -> gets one-time viewer token.
	v1, vTok, err := s.ExtractImages(view.Code, "", "")
	if err != nil {
		t.Fatalf("ExtractImages first: %v", err)
	}
	if !v1.BurnedNow || vTok == "" {
		t.Fatalf("expected BurnedNow with viewer token, got burned=%v tok=%q", v1.BurnedNow, vTok)
	}

	// Second viewer without vTok is immediately blocked!
	if _, _, err := s.ExtractImages(view.Code, "", ""); !errors.Is(err, ErrBurned) {
		t.Fatalf("expected ErrBurned for second viewer, got %v", err)
	}

	// First viewer CAN still load the image file using vTok during the 3-min lease.
	_, files, release, err := s.AcquireFiles(view.Code, "0", "", vTok, false)
	if err != nil || len(files) != 1 {
		t.Fatalf("AcquireFiles with viewer token failed: %v", err)
	}
	release()

	// Advance clock past 3-minute viewer lease -> janitor physically wipes disk.
	now = now.Add(4 * time.Minute)
	wiped := s.CleanupExpired()
	if wiped != 1 {
		t.Fatalf("expected 1 wiped item, got %d", wiped)
	}
	if _, err := os.Stat(filepath.Join(dir, "items", view.Code)); !os.IsNotExist(err) {
		t.Fatalf("expected disk dir wiped after lease")
	}
}

func TestPanRelay_StreamingDownloadWipesOnReleaseAndPersistence(t *testing.T) {
	s, dir := newTestStore(t)

	f1 := stageFile(t, s, "报告.pdf", "application/pdf", []byte("PDF-CONTENT-1"))
	f2 := stageFile(t, s, "数据.xlsx", "application/vnd.ms-excel", []byte("XLSX-CONTENT-2"))
	view, _, err := s.CreateFilesItem(CreateOptions{
		Kind:         KindPan,
		TTLSeconds:   1800,
		MaxDownloads: 1,
	}, []IncomingFile{f1, f2})
	if err != nil {
		t.Fatalf("CreateFilesItem: %v", err)
	}

	// Acquire bundle (fileID="") for ZIP download; consumes the 1 allowed download.
	_, files, release, err := s.AcquireFiles(view.Code, "", "", "", true)
	if err != nil || len(files) != 2 {
		t.Fatalf("AcquireFiles bundle: %v", err)
	}

	// While streaming is active, a second concurrent download is immediately rejected.
	if _, _, _, err := s.AcquireFiles(view.Code, "", "", "", true); !errors.Is(err, ErrBurned) {
		t.Fatalf("expected concurrent download blocked with ErrBurned, got %v", err)
	}
	// Files MUST still exist on disk while active stream hasn't finished.
	if _, err := os.Stat(files[0].DiskPath); err != nil {
		t.Fatalf("file deleted mid-stream: %v", err)
	}

	// Finishing stream triggers immediate physical wipe.
	release()
	if _, err := os.Stat(filepath.Join(dir, "items", view.Code)); !os.IsNotExist(err) {
		t.Fatalf("expected immediate physical wipe on stream release")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("simulated mid-batch stream failure")
}

func TestStore_LegacySnapshotDefaultLocalAndPartialBatchCleanup(t *testing.T) {
	dir := t.TempDir()
	itemsDir := filepath.Join(dir, "items", "7788")
	if err := os.MkdirAll(itemsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(itemsDir, "f_0.bin"), []byte("LEGACY-DATA"), 0o600); err != nil {
		t.Fatalf("write legacy file: %v", err)
	}

	// Write legacy metadata.json WITHOUT storage_type field.
	ps := persistedState{
		TotalProcessed: 5,
		Items: []*RelayItem{
			{
				Code:      "7788",
				Kind:      KindPan,
				CreatedAt: time.Now().Add(-time.Minute),
				ExpiresAt: time.Now().Add(time.Hour),
				TotalSize: 11,
				Files: []FileEntry{
					{ID: "0", Name: "legacy.txt", MimeType: "text/plain", Size: 11, DiskName: "f_0.bin"},
				},
			},
		},
	}
	rawMeta, _ := json.Marshal(ps)
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), rawMeta, 0o600); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	cfg := config.Default()
	cfg.DataDir = dir
	cfg.CleanupInterval = time.Hour

	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	defer s.Close()

	// Legacy item defaults to StorageType == "local" and streams via OpenFileStream.
	adminItems := s.ListAdminItems("", "legacy")
	if len(adminItems) != 1 || adminItems[0].StorageType != storage.BackendLocal {
		t.Fatalf("expected legacy item defaulted to local, got %+v", adminItems)
	}

	_, entry, rc, release, err := s.OpenFileStream(context.Background(), "7788", "0", "", "", false)
	if err != nil {
		t.Fatalf("OpenFileStream on legacy item: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	release()
	if entry.Name != "legacy.txt" || string(got) != "LEGACY-DATA" {
		t.Fatalf("unexpected legacy file stream: name=%q data=%q", entry.Name, string(got))
	}

	// Mid-batch failure cleans up first uploaded file via DeletePrefix(code+"/").
	goodFile := stageFile(t, s, "first.txt", "text/plain", []byte("FIRST-OK"))
	badFile := IncomingFile{
		Name:     "second.txt",
		MimeType: "text/plain",
		Reader:   failingReader{},
		Size:     100,
	}
	if _, _, err := s.CreateFilesItem(CreateOptions{Kind: KindPan, TTLSeconds: 600}, []IncomingFile{goodFile, badFile}); err == nil {
		t.Fatalf("expected error on mid-batch Put failure")
	}

	// Ensure no orphan directory besides "7788" remains in itemsDir.
	entries, err := os.ReadDir(filepath.Join(dir, "items"))
	if err != nil {
		t.Fatalf("ReadDir items: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "7788" {
		t.Fatalf("expected partial batch directory cleaned up, found entries=%v", entries)
	}
}
