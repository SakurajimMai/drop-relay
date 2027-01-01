package admin

import (
	"net/http/httptest"
	"testing"
	"time"

	"vitoolbox/internal/config"
)

func TestPasswordHashAndSessionInvalidationOnPasswordChange(t *testing.T) {
	salt1, err := RandomHex(16)
	if err != nil {
		t.Fatalf("RandomHex: %v", err)
	}
	hash1 := HashPassword(salt1, "secretPass123")
	if !VerifyPasswordHash(salt1, hash1, "secretPass123") {
		t.Fatalf("expected valid password verification")
	}
	if VerifyPasswordHash(salt1, hash1, "wrongPass") {
		t.Fatalf("expected wrong password rejected")
	}

	secret := []byte("0123456789abcdef0123456789abcdef")
	now := time.Unix(1700000000, 0)

	tok, err := IssueSessionToken(secret, hash1, now)
	if err != nil {
		t.Fatalf("IssueSessionToken: %v", err)
	}
	if !VerifySessionToken(secret, hash1, tok, now.Add(time.Hour)) {
		t.Fatalf("expected token valid within 24h")
	}
	if VerifySessionToken(secret, hash1, tok, now.Add(25*time.Hour)) {
		t.Fatalf("expected token expired after 24h")
	}

	// Changing password produces a new hash and immediately invalidates old token.
	salt2, _ := RandomHex(16)
	hash2 := HashPassword(salt2, "newSecret456")
	if VerifySessionToken(secret, hash2, tok, now.Add(time.Minute)) {
		t.Fatalf("expected old session token invalidated after password change")
	}
}

func TestLoginRateLimiter(t *testing.T) {
	rl := NewLoginRateLimiter(3, time.Minute)
	now := time.Unix(1700000000, 0)
	rl.SetNowFunc(func() time.Time { return now })

	ip := "192.0.2.10"
	for i := 0; i < 3; i++ {
		if !rl.Allow(ip) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		rl.RecordFailure(ip)
	}
	if rl.Allow(ip) {
		t.Fatalf("4th attempt within window should be blocked")
	}
	if !rl.Allow("192.0.2.99") {
		t.Fatalf("other IP should still be allowed")
	}

	// Advance past 1-minute window -> allowed again.
	now = now.Add(61 * time.Second)
	if !rl.Allow(ip) {
		t.Fatalf("expected IP unblocked after window elapsed")
	}

	// Reset clears failures immediately.
	rl.RecordFailure(ip)
	rl.RecordFailure(ip)
	rl.RecordFailure(ip)
	if rl.Allow(ip) {
		t.Fatalf("expected blocked before Reset")
	}
	rl.Reset(ip)
	if !rl.Allow(ip) {
		t.Fatalf("expected allowed after Reset")
	}

	// ClientIP extraction trusts X-Forwarded-For from loopback proxy but not public peers.
	reqProxy := httptest.NewRequest("POST", "/api/admin/login", nil)
	reqProxy.RemoteAddr = "127.0.0.1:54321"
	reqProxy.Header.Set("X-Forwarded-For", "203.0.113.7, 127.0.0.1")
	if got := ClientIP(reqProxy); got != "203.0.113.7" {
		t.Fatalf("expected forwarded IP 203.0.113.7, got %q", got)
	}

	reqDirect := httptest.NewRequest("POST", "/api/admin/login", nil)
	reqDirect.RemoteAddr = "198.51.100.42:54321"
	reqDirect.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := ClientIP(reqDirect); got != "198.51.100.42" {
		t.Fatalf("expected direct peer IP 198.51.100.42, got %q", got)
	}
}

func TestPolicyValidation(t *testing.T) {
	p := PolicyFromConfig(config.Default())
	norm, err := p.ValidateAndNormalize()
	if err != nil {
		t.Fatalf("default policy should validate: %v", err)
	}
	if !norm.AllowUpload || norm.MaxFileMB != 2048 || norm.MaxBatchMB != 6144 {
		t.Fatalf("unexpected default policy: %+v", norm)
	}

	bad := p
	bad.MaxFileMB = 0
	if _, err := bad.ValidateAndNormalize(); err == nil {
		t.Fatalf("expected error for MaxFileMB=0")
	}

	badTTL := p
	badTTL.DefaultTTLSeconds = 10000
	badTTL.MaxTTLSeconds = 3600
	if _, err := badTTL.ValidateAndNormalize(); err == nil {
		t.Fatalf("expected error when DefaultTTLSeconds > MaxTTLSeconds")
	}
}

func TestAdminPathValidationAndRandomGenerators(t *testing.T) {
	for _, bad := range []string{
		"", "/", "/admin", "admin", "/ADMIN/", "/administrator", "/wp-admin",
		"/login", "/panel", "/console", "/dashboard", "/manage",
		"/api", "/pan", "/img", "/txt", "/p2p", "/mcp", "/mcp-hub", "/docs", "/js", "/css",
		"/short7", "/nested/secret-path", "/bad$char123",
	} {
		if got, err := NormalizeAndValidateAdminPath(bad); err == nil {
			t.Fatalf("expected NormalizeAndValidateAdminPath(%q) to fail, got %q", bad, got)
		}
	}

	norm, err := NormalizeAndValidateAdminPath("my-stealth-entry_99/")
	if err != nil || norm != "/my-stealth-entry_99" {
		t.Fatalf("unexpected normalized path: norm=%q err=%v", norm, err)
	}

	genPath, err := GenerateRandomAdminPath()
	if err != nil {
		t.Fatalf("GenerateRandomAdminPath: %v", err)
	}
	if validPath, err := NormalizeAndValidateAdminPath(genPath); err != nil || validPath != genPath {
		t.Fatalf("generated path %q failed validation: %v", genPath, err)
	}

	pwd1, err := GenerateRandomPassword(16)
	if err != nil {
		t.Fatalf("GenerateRandomPassword: %v", err)
	}
	pwd2, err := GenerateRandomPassword(16)
	if err != nil {
		t.Fatalf("GenerateRandomPassword #2: %v", err)
	}
	if len(pwd1) != 16 || pwd1 == pwd2 || pwd1 == DefaultAdminPassword {
		t.Fatalf("unexpected generated passwords: %q vs %q", pwd1, pwd2)
	}
}

func TestLoginRateLimiter_ExponentialLockout(t *testing.T) {
	rl := NewLoginRateLimiter(3, 5*time.Minute)
	now := time.Unix(1700000000, 0)
	rl.SetNowFunc(func() time.Time { return now })

	ip := "198.51.100.77"
	// Strike 1: 3 failures -> 5m lockout
	for i := 0; i < 3; i++ {
		rl.RecordFailure(ip)
	}
	if rl.Allow(ip) {
		t.Fatalf("expected locked after strike 1")
	}
	if rem := rl.RetryAfter(ip); rem != 5*time.Minute {
		t.Fatalf("strike 1 RetryAfter = %v, want 5m", rem)
	}

	// Wait 5m+1s -> unlocked; fail 3 more times -> Strike 2: 15m (3x) lockout!
	now = now.Add(5*time.Minute + time.Second)
	if !rl.Allow(ip) {
		t.Fatalf("expected unblocked after strike 1 expired")
	}
	for i := 0; i < 3; i++ {
		rl.RecordFailure(ip)
	}
	if rl.Allow(ip) {
		t.Fatalf("expected locked after strike 2")
	}
	if rem := rl.RetryAfter(ip); rem != 15*time.Minute {
		t.Fatalf("strike 2 RetryAfter = %v, want 15m", rem)
	}

	// Hammering DURING active lockout escalates immediately to Strike 3 (12x = 60m)!
	rl.RecordFailure(ip)
	if rem := rl.RetryAfter(ip); rem != 60*time.Minute {
		t.Fatalf("strike 3 RetryAfter = %v, want 60m", rem)
	}

	rl.Reset(ip)
	if !rl.Allow(ip) || rl.RetryAfter(ip) != 0 {
		t.Fatalf("expected clean state after Reset")
	}
}
