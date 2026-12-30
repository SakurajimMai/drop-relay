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
	if !norm.AllowUpload || norm.MaxFileMB != 100 || norm.MaxBatchMB != 300 {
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
