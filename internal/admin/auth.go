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
	// DefaultAdminPassword is a known weak password constant retained solely to detect
	// and warn if an operator explicitly sets ADMIN_PASSWORD=admin123456.
	// Fresh installations without ADMIN_PASSWORD now auto-generate a 16-char random strong password.
	DefaultAdminPassword = "admin123456"

	// SessionCookieName is the HttpOnly session cookie set upon admin login.
	SessionCookieName       = "droprelay_admin_session"
	LegacySessionCookieName = "vitoolbox_admin_session"

	// SessionTTL is the lifetime of an admin login session token.
	SessionTTL = 24 * time.Hour

	// MinPasswordLength is the minimum length required when updating admin password.
	MinPasswordLength = 6

	// MinAdminPathLength and MaxAdminPathLength bound the secret admin entry path segment length (excluding leading '/').
	MinAdminPathLength = 8
	MaxAdminPathLength = 64

	passwordHashRounds = 10000
)

var (
	ErrPasswordTooShort  = errors.New("新管理员密码长度不能少于 6 位")
	ErrPasswordTooLong   = errors.New("管理员密码长度不能超过 128 位")
	ErrWrongPassword     = errors.New("当前管理员密码错误")
	ErrWeakAdminPath     = errors.New("为防止扫描器探测，禁止使用 /admin、/login、/panel 等常见弱路径，请使用至少 8 位随机或自定义组合（如 /panel-x8k2m9p4）")
	ErrReservedAdminPath = errors.New("该路径与系统保留路由冲突，请更换其他后台入口路径")
	ErrAdminPathTooShort = errors.New("安全入口路径长度不能少于 8 位字符（不含前导 /）")
	ErrAdminPathTooLong  = errors.New("安全入口路径长度不能超过 64 位字符")
	ErrAdminPathCharset  = errors.New("安全入口路径仅允许包含字母、数字、连字符 (-) 与下划线 (_)，且不能包含多级子路径")
)

// RandomHex generates byteLen cryptographically random bytes and returns hex string.
func RandomHex(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomFromAlphabet(length int, alphabet string) (string, error) {
	if length <= 0 || len(alphabet) == 0 {
		return "", errors.New("invalid random string parameters")
	}
	maxValid := byte(256 - (256 % len(alphabet)))
	out := make([]byte, 0, length)
	buf := make([]byte, length*2)
	for len(out) < length {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, v := range buf {
			if maxValid != 0 && v >= maxValid {
				continue
			}
			out = append(out, alphabet[int(v)%len(alphabet)])
			if len(out) == length {
				break
			}
		}
	}
	return string(out), nil
}

// GenerateRandomPassword generates a cryptographically random, unambiguous alphanumeric strong password.
func GenerateRandomPassword(length int) (string, error) {
	if length < 12 {
		length = 16
	}
	const (
		upper = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		lower = "abcdefghijkmnopqrstuvwxyz"
		digit = "23456789"
		all   = upper + lower + digit
	)
	raw, err := randomFromAlphabet(length, all)
	if err != nil {
		return "", err
	}
	// Guarantee at least one uppercase, one lowercase, and one digit at distinct positions.
	uCh, err := randomFromAlphabet(1, upper)
	if err != nil {
		return "", err
	}
	lCh, err := randomFromAlphabet(1, lower)
	if err != nil {
		return "", err
	}
	dCh, err := randomFromAlphabet(1, digit)
	if err != nil {
		return "", err
	}
	b := []byte(raw)
	b[0] = uCh[0]
	b[length/2] = lCh[0]
	b[length-1] = dCh[0]
	return string(b), nil
}

// GenerateRandomAdminPath generates a high-entropy secret admin entrance path such as "/panel-k8m4x7p2q9w5".
func GenerateRandomAdminPath() (string, error) {
	const slugAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	suffix, err := randomFromAlphabet(12, slugAlphabet)
	if err != nil {
		return "", err
	}
	return "/panel-" + suffix, nil
}

var (
	weakAdminPathNames = map[string]struct{}{
		"admin": {}, "administrator": {}, "wp-admin": {}, "wp_admin": {},
		"login": {}, "signin": {}, "sign-in": {}, "auth": {},
		"manage": {}, "manager": {}, "management": {},
		"dashboard": {}, "console": {}, "panel": {}, "cpanel": {},
		"backend": {}, "system": {}, "root": {}, "ops": {}, "phpmyadmin": {},
	}
	reservedAdminPathNames = map[string]struct{}{
		"api": {}, "pan": {}, "img": {}, "txt": {}, "p2p": {}, "qq": {},
		"mcp": {}, "mcp-hub": {}, "docs": {}, "css": {}, "js": {}, "static": {}, "assets": {},
		"favicon.svg": {}, "favicon": {}, "health": {}, "healthz": {}, "metrics": {},
	}
)

// NormalizeAndValidateAdminPath normalizes and validates a secret admin console URL path.
// Well-known targets such as /admin, /login, /panel, or reserved public routes are strictly rejected.
func NormalizeAndValidateAdminPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "/" {
		return "", ErrAdminPathTooShort
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	s = strings.TrimRight(s, "/")
	if s == "" {
		return "", ErrAdminPathTooShort
	}

	seg := strings.TrimPrefix(s, "/")
	if strings.Contains(seg, "/") {
		return "", ErrAdminPathCharset
	}
	for i := 0; i < len(seg); i++ {
		ch := seg[i]
		isAlnum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlnum && ch != '-' && ch != '_' {
			return "", ErrAdminPathCharset
		}
	}

	low := strings.ToLower(seg)
	if _, weak := weakAdminPathNames[low]; weak {
		return "", ErrWeakAdminPath
	}
	if _, reserved := reservedAdminPathNames[low]; reserved {
		return "", ErrReservedAdminPath
	}
	if len(seg) < MinAdminPathLength {
		return "", ErrAdminPathTooShort
	}
	if len(seg) > MaxAdminPathLength {
		return "", ErrAdminPathTooLong
	}
	return "/" + seg, nil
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
	if c, err := r.Cookie(SessionCookieName); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			return v
		}
	}
	if c, err := r.Cookie(LegacySessionCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}
