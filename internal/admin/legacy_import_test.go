package admin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"vitoolbox/internal/config"
	"vitoolbox/internal/storage"
)

func TestLegacyAdminSettingsJSONImportIntoDatabase(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir

	salt, err := RandomHex(16)
	if err != nil {
		t.Fatalf("RandomHex: %v", err)
	}
	hash := HashPassword(salt, "legacyPass123")
	pol := PolicyFromConfig(cfg)
	pol.SiteTitle = "旧版管理站点"
	pol.AllowUpload = false
	pol.AuditRetentionDays = 15
	pol.AuditMaxEntries = 5000

	legacy := persistedSettings{
		SessionSecret: "legacy-session-secret",
		PasswordSalt:  salt,
		PasswordHash:  hash,
		Policy:        &pol,
		ActiveStorage: storage.BackendR2,
		Profiles: map[storage.BackendType]storage.StorageConfig{
			storage.BackendR2: {
				Type:            storage.BackendR2,
				AccountID:       "legacy-acc",
				Bucket:          "legacy-bucket",
				AccessKeyID:     "AKIA-LEGACY",
				SecretAccessKey: "legacy-real-secret",
				Region:          "auto",
				UseSSL:          true,
			},
		},
	}
	raw, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatalf("marshal legacy: %v", err)
	}
	legacyPath := filepath.Join(dir, "admin_settings.json")
	if err := os.WriteFile(legacyPath, raw, 0o600); err != nil {
		t.Fatalf("write legacy admin_settings.json: %v", err)
	}

	m, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer m.Close()

	// Legacy password, policy, storage and secret must be imported.
	if _, _, err := m.Login(DefaultAdminPassword); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected default password rejected after legacy import, got %v", err)
	}
	if _, _, err := m.Login("legacyPass123"); err != nil {
		t.Fatalf("expected legacy password accepted: %v", err)
	}
	if m.DefaultPasswordInUse() {
		t.Fatalf("expected default_password_in_use=false")
	}
	gotPol := m.Policy()
	if gotPol.SiteTitle != "旧版管理站点" || gotPol.AllowUpload || gotPol.AuditRetentionDays != 15 || gotPol.AuditMaxEntries != 5000 {
		t.Fatalf("unexpected imported policy: %+v", gotPol)
	}
	if m.ActiveStorage() != storage.BackendR2 {
		t.Fatalf("expected active storage r2, got %s", m.ActiveStorage())
	}
	r2, ok := m.Profile(storage.BackendR2)
	if !ok || r2.SecretAccessKey != "legacy-real-secret" || r2.Bucket != "legacy-bucket" {
		t.Fatalf("unexpected imported R2 profile: %+v", r2)
	}

	// Legacy file must remain untouched.
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy admin_settings.json should be preserved: %v", err)
	}

	// New DB should contain the imported KV rows.
	kv, err := m.dbMgr.Current().AllKV(context.Background())
	if err != nil {
		t.Fatalf("AllKV: %v", err)
	}
	if kv[kvPolicy] == "" || kv[kvPasswordHash] == "" || kv[kvProfilePrefix+string(storage.BackendR2)] == "" {
		t.Fatalf("expected imported admin_* KV rows, got %+v", kv)
	}

	// Reload from database (legacy file still present, but DB now non-empty so no re-import).
	m2, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	defer m2.Close()
	if _, _, err := m2.Login("legacyPass123"); err != nil {
		t.Fatalf("expected legacy password persisted in DB: %v", err)
	}
	if m2.Policy().SiteTitle != "旧版管理站点" {
		t.Fatalf("expected policy persisted in DB, got %+v", m2.Policy())
	}
}
