package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/db"
)

func TestSQLitePersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.CleanupInterval = time.Hour
	cfg.SecretKey = "persist-test-secret"

	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}

	view, _, err := s.CreateTextItem(CreateOptions{
		Kind:       KindTxt,
		Title:      "重启持久化测试",
		TTLSeconds: 3600,
	}, []byte("hello-persist-db"))
	if err != nil {
		s.Close()
		t.Fatalf("CreateTextItem: %v", err)
	}
	code := view.Code

	if _, err := os.Stat(filepath.Join(dir, "drop-relay.db")); err != nil {
		s.Close()
		t.Fatalf("expected SQLite database file: %v", err)
	}
	counts, err := s.Database().Current().TableCounts(context.Background())
	if err != nil {
		s.Close()
		t.Fatalf("TableCounts: %v", err)
	}
	if counts["relay_items"] < 1 {
		s.Close()
		t.Fatalf("expected relay_items row persisted, counts=%+v", counts)
	}
	s.Close()

	s2, err := New(cfg)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer s2.Close()

	peek, err := s2.Peek(code, "")
	if err != nil {
		t.Fatalf("Peek after restart: %v", err)
	}
	if peek.Title != "重启持久化测试" {
		t.Fatalf("unexpected restored item: %+v", peek)
	}
	_, raw, err := s2.ExtractText(code, "", "")
	if err != nil {
		t.Fatalf("ExtractText after restart: %v", err)
	}
	if string(raw) != "hello-persist-db" {
		t.Fatalf("unexpected restored content: %q", string(raw))
	}
}

func TestLegacyMetadataJSONImportPreservesFile(t *testing.T) {
	dir := t.TempDir()
	itemDir := filepath.Join(dir, "items", "5566")
	if err := os.MkdirAll(itemDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(itemDir, "f_0.bin"), []byte("LEGACY-PERSIST"), 0o600); err != nil {
		t.Fatalf("write item file: %v", err)
	}
	legacy := persistedState{
		TotalProcessed: 11,
		Items: []*RelayItem{
			{
				Code:         "5566",
				Kind:         KindPan,
				CreatedAt:    time.Now().Add(-time.Minute),
				ExpiresAt:    time.Now().Add(time.Hour),
				TTLSeconds:   3600,
				MaxDownloads: 5,
				TotalSize:    14,
				Files: []FileEntry{
					{ID: "0", Name: "legacy.bin", MimeType: "application/octet-stream", Size: 14, DiskName: "f_0.bin"},
				},
			},
		},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal legacy: %v", err)
	}
	metaPath := filepath.Join(dir, "metadata.json")
	if err := os.WriteFile(metaPath, raw, 0o600); err != nil {
		t.Fatalf("write metadata.json: %v", err)
	}

	cfg := config.Default()
	cfg.DataDir = dir
	cfg.CleanupInterval = time.Hour
	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	defer s.Close()

	items := s.ListAdminItems("", "legacy")
	if len(items) != 1 || items[0].Code != "5566" {
		t.Fatalf("expected imported legacy item, got %+v", items)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("legacy metadata.json should be preserved: %v", err)
	}
	counts, err := s.Database().Current().TableCounts(context.Background())
	if err != nil {
		t.Fatalf("TableCounts: %v", err)
	}
	if counts["relay_items"] != 1 || counts["relay_files"] != 1 {
		t.Fatalf("expected legacy item imported into DB tables, counts=%+v", counts)
	}
	if s.Stats().TotalProcessedCount != 11 {
		t.Fatalf("expected total processed 11, got %d", s.Stats().TotalProcessedCount)
	}
}

func TestHotSwitchDatabaseMigratesStateAndAdminSettings(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.CleanupInterval = time.Hour
	cfg.SecretKey = "switch-test-secret"

	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	defer s.Close()

	view, _, err := s.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 3600}, []byte("hot-switch-data"))
	if err != nil {
		t.Fatalf("CreateTextItem: %v", err)
	}
	pol := s.Policy()
	pol.SiteTitle = "热切换后的站点"
	if _, err := s.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	ctx := context.Background()
	if err := s.Audit().LogSimple(ctx, "admin", "test.before_switch", "admin", "127.0.0.1", "test", "success", "before switch"); err != nil {
		t.Fatalf("LogSimple: %v", err)
	}

	newPath := filepath.Join(dir, "hot-switched.db")
	if err := s.SwitchDatabase(ctx, db.Config{Driver: db.DriverSQLite, SQLitePath: newPath}, s.Admin()); err != nil {
		t.Fatalf("SwitchDatabase: %v", err)
	}
	if s.Database().Config().SQLitePath != newPath {
		t.Fatalf("expected active sqlite path %s, got %s", newPath, s.Database().Config().SQLitePath)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("expected new sqlite file: %v", err)
	}
	rows, total, err := s.Database().Current().LoadRelayItems(ctx)
	if err != nil || len(rows) != 1 || rows[0].Code != view.Code || total != 1 {
		t.Fatalf("expected relay state migrated, rows=%+v total=%d err=%v", rows, total, err)
	}
	if s.Policy().SiteTitle != "热切换后的站点" {
		t.Fatalf("expected policy still active, got %+v", s.Policy())
	}
	kv, err := s.Database().Current().AllKV(ctx)
	if err != nil {
		t.Fatalf("AllKV: %v", err)
	}
	if kv["admin_policy"] == "" {
		t.Fatalf("expected admin settings exported to new DB, kv=%+v", kv)
	}
	logs, logTotal, err := s.Audit().Query(ctx, db.AuditFilter{Page: 1, PageSize: 10})
	if err != nil || logTotal != 1 || len(logs) != 1 || logs[0].Action != "test.before_switch" {
		t.Fatalf("expected audit logs copied to new DB, logs=%+v total=%d err=%v", logs, logTotal, err)
	}
}
