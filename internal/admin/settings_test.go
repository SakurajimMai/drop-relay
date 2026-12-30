package admin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"vitoolbox/internal/config"
	"vitoolbox/internal/storage"
)

func TestManagerPersistenceAuthAndSecretMerging(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir

	m, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if !m.DefaultPasswordInUse() {
		t.Fatalf("expected default_password_in_use=true when VITOOLBOX_ADMIN_PASSWORD unset")
	}

	// Wrong password fails
	if _, _, err := m.Login("bad"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}

	// Default password succeeds
	tok, defInUse, err := m.Login(DefaultAdminPassword)
	if err != nil || tok == "" || !defInUse {
		t.Fatalf("Login with default password failed: err=%v tok=%q def=%v", err, tok, defInUse)
	}

	// Check Bearer and Cookie request authentication
	reqBearer := httptest.NewRequest("GET", "/api/admin/settings", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+tok)
	if !m.IsRequestAuthenticated(reqBearer) {
		t.Fatalf("expected Bearer authenticated")
	}

	reqCookie := httptest.NewRequest("GET", "/api/admin/settings", nil)
	reqCookie.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
	if !m.IsRequestAuthenticated(reqCookie) {
		t.Fatalf("expected Cookie authenticated")
	}

	// Save R2 profile with secret, verify MaskedProfiles and MergeProfileSecrets
	r2Prof := storage.StorageConfig{
		Type:            storage.BackendR2,
		AccountID:       "acc123",
		Bucket:          "my-bucket",
		AccessKeyID:     "AKIA123",
		SecretAccessKey: "real-super-secret-key",
		Region:          "auto",
		UseSSL:          true,
	}
	if err := m.SaveStorageState(&r2Prof, ""); err != nil {
		t.Fatalf("SaveStorageState: %v", err)
	}

	maskedMap := m.MaskedProfiles()
	if len(maskedMap) != 6 {
		t.Fatalf("expected 6 profiles, got %d", len(maskedMap))
	}
	if maskedMap[storage.BackendR2].SecretAccessKey != storage.SecretMask {
		t.Fatalf("expected masked secret %q, got %q", storage.SecretMask, maskedMap[storage.BackendR2].SecretAccessKey)
	}

	// Re-saving with "********" preserves real secret
	incomingEdit := maskedMap[storage.BackendR2]
	incomingEdit.KeyPrefix = "relay/v2"
	merged, err := m.MergeProfileSecrets(incomingEdit)
	if err != nil {
		t.Fatalf("MergeProfileSecrets: %v", err)
	}
	if merged.SecretAccessKey != "real-super-secret-key" || merged.KeyPrefix != "relay/v2" {
		t.Fatalf("expected real secret preserved, got %+v", merged)
	}

	// Update policy & rotate password
	pol := m.Policy()
	pol.SiteTitle = "企业内网中转中心"
	pol.Announcement = "今晚 23:00 例行维护"
	pol.AllowUpload = false
	if _, err := m.UpdatePolicy(pol); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}

	if err := m.ChangePassword(DefaultAdminPassword, "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("expected ErrPasswordTooShort, got %v", err)
	}
	if err := m.ChangePassword("wrong-cur", "newAdminPass99"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}
	if err := m.ChangePassword(DefaultAdminPassword, "newAdminPass99"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	// Old session tokens (both Bearer and Cookie) must be immediately invalid!
	if m.IsRequestAuthenticated(reqBearer) || m.IsRequestAuthenticated(reqCookie) {
		t.Fatalf("expected old session token invalidated after ChangePassword")
	}
	if m.DefaultPasswordInUse() {
		t.Fatalf("expected default_password_in_use=false after password update")
	}

	// Reload manager from disk -> custom password, policy, and profiles must persist!
	_ = m.Close()
	m2, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m2.Close() })
	if m2.DefaultPasswordInUse() {
		t.Fatalf("expected reloaded manager default_password_in_use=false")
	}
	if _, _, err := m2.Login(DefaultAdminPassword); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected default password rejected after reload")
	}
	if _, _, err := m2.Login("newAdminPass99"); err != nil {
		t.Fatalf("expected new password accepted after reload: %v", err)
	}
	gotPol := m2.Policy()
	if gotPol.SiteTitle != "企业内网中转中心" || gotPol.AllowUpload {
		t.Fatalf("unexpected reloaded policy: %+v", gotPol)
	}
	rawR2, ok := m2.Profile(storage.BackendR2)
	if !ok || rawR2.SecretAccessKey != "real-super-secret-key" {
		t.Fatalf("expected persisted R2 real secret, got %+v", rawR2)
	}
}
