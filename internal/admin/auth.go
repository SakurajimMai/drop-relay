package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAdminPassword is used only when VITOOLBOX_ADMIN_PASSWORD / -admin-password
	// is unset and no custom password has been saved in admin_settings.json yet.
	DefaultAdminPassword = "admin123456"

	// SessionCookieName is the HttpOnly session cookie set on /api/admin/login.
	SessionCookieName = "vitoolbox_admin_session"

	// SessionTTL is the lifetime of an admin login session token.
	SessionTTL = 24 * time.Hour

	// MinPasswordLength is the minimum length required when updating admin password.
	MinPasswordLength = 6

	passwordHashRounds = 10000
)

var (
	ErrPasswordTooShort = errors.New("新管理员密码长度不能少于 6 位")
	ErrPasswordTooLong  = errors.New("管理员密码长度不能超过 128 位")
	ErrWrongPassword    = errors.New("当前管理员密码错误")
)

// RandomHex generates byteLen cryptographically random bytes and returns hex string.
func RandomHex(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashPassword derives an iterated HMAC-SHA256 password digest using only Go stdlib.
func HashPassword(saltHex, password string) string {
	key := []byte("vitoolbox-admin-pwd:" + saltHex)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(password))
	sum := mac.Sum(nil)

	buf := make([]byte, len(sum)+4)
	for i := 1; i < passwordHashRounds; i++ {
		mac.Reset()
		copy(buf, sum)
		buf[len(sum)] = byte(i >> 24)
		buf[len(sum)+1] = byte(i >> 16)
		buf[len(sum)+2] = byte(i >> 8)
		buf[len(sum)+3] = byte(i)
		mac.Write(buf)
		sum = mac.Sum(sum[:0])
	}
	return hex.EncodeToString(sum)
}

// VerifyPasswordHash compares candidate against expectedHashHex in constant time.
func VerifyPasswordHash(saltHex, expectedHashHex, candidate string) bool {
	if saltHex == "" || expectedHashHex == "" || candidate == "" {
		return false
	}
	got := HashPassword(saltHex, candidate)
	return subtle.ConstantTimeCompare([]byte(got), []byte(expectedHashHex)) == 1
}

// IssueSessionToken mints a 24h HMAC-SHA256 signed session token bound to passwordHash.
// Changing the admin password alters passwordHash and immediately invalidates all prior tokens.
func IssueSessionToken(secret []byte, passwordHash string, now time.Time) (string, error) {
	if len(secret) == 0 || passwordHash == "" {
		return "", errors.New("missing session signing material")
	}
	nonceHex, err := RandomHex(16)
	if err != nil {
		return "", err
	}
	expUnix := now.Add(SessionTTL).Unix()
	payload := fmt.Sprintf("%d.%s", expUnix, nonceHex)
	sig := signSessionPayload(secret, passwordHash, payload)
	return payload + "." + sig, nil
}

// VerifySessionToken validates a session token's format, expiration, and HMAC signature.
func VerifySessionToken(secret []byte, passwordHash, token string, now time.Time) bool {
	if len(secret) == 0 || passwordHash == "" || token == "" {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	expUnix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || len(parts[1]) < 16 || len(parts[2]) != 64 {
		return false
	}
	if now.Unix() >= expUnix {
		return false
	}
	payload := parts[0] + "." + parts[1]
	expectedSig := signSessionPayload(secret, passwordHash, payload)
	return subtle.ConstantTimeCompare([]byte(parts[2]), []byte(expectedSig)) == 1
}

func signSessionPayload(secret []byte, passwordHash, payload string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("vitoolbox-admin-session-v1:"))
	mac.Write([]byte(passwordHash))
	mac.Write([]byte(":"))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// ExtractBearerToken returns the Bearer token from an Authorization header if present.
func ExtractBearerToken(r *http.Request) string {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(hdr) > 7 && strings.EqualFold(hdr[:7], "Bearer ") {
		return strings.TrimSpace(hdr[7:])
	}
	return ""
}

// ExtractCookieToken returns the token stored in the admin session cookie if present.
func ExtractCookieToken(r *http.Request) string {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}
