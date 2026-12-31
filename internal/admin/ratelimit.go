package admin

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LoginRateLimiter enforces a per-IP sliding-window limit on failed admin login attempts
// with progressive exponential lockout durations against sustained brute-force attacks.
type LoginRateLimiter struct {
	mu            sync.Mutex
	maxFailures   int
	window        time.Duration
	failures      map[string][]time.Time
	lockedUntil   map[string]time.Time
	strikes       map[string]int
	strikeUpdated map[string]time.Time
	nowFn         func() time.Time
}

const maxLockoutCap = 24 * time.Hour

// NewLoginRateLimiter creates a rate limiter allowing up to maxFailures failed logins per window per IP.
func NewLoginRateLimiter(maxFailures int, window time.Duration) *LoginRateLimiter {
	if maxFailures <= 0 {
		maxFailures = 5
	}
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &LoginRateLimiter{
		maxFailures:   maxFailures,
		window:        window,
		failures:      make(map[string][]time.Time),
		lockedUntil:   make(map[string]time.Time),
		strikes:       make(map[string]int),
		strikeUpdated: make(map[string]time.Time),
		nowFn:         time.Now,
	}
}

func lockoutMultiplier(strike int) time.Duration {
	switch {
	case strike <= 1:
		return 1
	case strike == 2:
		return 3
	case strike == 3:
		return 12
	case strike == 4:
		return 36
	default:
		return 72
	}
}

func (l *LoginRateLimiter) calcLockoutDuration(strike int) time.Duration {
	dur := l.window * lockoutMultiplier(strike)
	if dur > maxLockoutCap {
		return maxLockoutCap
	}
	return dur
}

// SetNowFunc overrides the time source (for deterministic unit testing).
func (l *LoginRateLimiter) SetNowFunc(fn func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if fn != nil {
		l.nowFn = fn
	}
}

// Allow reports whether ip is currently permitted to attempt a login.
func (l *LoginRateLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if until, ok := l.lockedUntil[ip]; ok {
		if now.Before(until) {
			return false
		}
		delete(l.lockedUntil, ip)
	}
	recent := l.pruneIP(ip, now)
	return len(recent) < l.maxFailures
}

// RetryAfter returns the remaining lockout duration for ip (0 if not currently blocked).
func (l *LoginRateLimiter) RetryAfter(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if until, ok := l.lockedUntil[ip]; ok && now.Before(until) {
		return until.Sub(now)
	}
	recent := l.pruneIP(ip, now)
	if len(recent) >= l.maxFailures {
		oldest := recent[0]
		if rem := oldest.Add(l.window).Sub(now); rem > 0 {
			return rem
		}
	}
	return 0
}

// RecordFailure records a failed login attempt for ip and applies progressive exponential lockout
// once maxFailures is reached or if repeated waves occur within 24 hours.
func (l *LoginRateLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if len(l.failures) > 512 || len(l.lockedUntil) > 512 {
		l.gcLocked(now)
	}

	if lastStrikeAt, ok := l.strikeUpdated[ip]; ok && now.Sub(lastStrikeAt) > maxLockoutCap {
		delete(l.strikes, ip)
		delete(l.strikeUpdated, ip)
	}

	if until, ok := l.lockedUntil[ip]; ok && now.Before(until) {
		strike := l.strikes[ip] + 1
		if strike > 6 {
			strike = 6
		}
		l.strikes[ip] = strike
		l.strikeUpdated[ip] = now
		nextUntil := now.Add(l.calcLockoutDuration(strike))
		if nextUntil.After(until) {
			l.lockedUntil[ip] = nextUntil
		}
		return
	}

	recent := l.pruneIP(ip, now)
	recent = append(recent, now)
	l.failures[ip] = recent

	if len(recent) >= l.maxFailures {
		strike := l.strikes[ip] + 1
		if strike > 6 {
			strike = 6
		}
		l.strikes[ip] = strike
		l.strikeUpdated[ip] = now
		l.lockedUntil[ip] = now.Add(l.calcLockoutDuration(strike))
		delete(l.failures, ip)
	}
}

// Reset clears recorded login failures and lockout strikes for ip upon successful authentication.
func (l *LoginRateLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
	delete(l.lockedUntil, ip)
	delete(l.strikes, ip)
	delete(l.strikeUpdated, ip)
}

func (l *LoginRateLimiter) gcLocked(now time.Time) {
	for k := range l.failures {
		l.pruneIP(k, now)
	}
	for k, until := range l.lockedUntil {
		if !now.Before(until) {
			delete(l.lockedUntil, k)
		}
	}
	for k, ts := range l.strikeUpdated {
		if now.Sub(ts) > maxLockoutCap {
			delete(l.strikes, k)
			delete(l.strikeUpdated, k)
		}
	}
}

func (l *LoginRateLimiter) pruneIP(ip string, now time.Time) []time.Time {
	list := l.failures[ip]
	if len(list) == 0 {
		return nil
	}
	cutoff := now.Add(-l.window)
	keep := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			keep = append(keep, ts)
		}
	}
	if len(keep) == 0 {
		delete(l.failures, ip)
		return nil
	}
	l.failures[ip] = keep
	return keep
}

// ClientIP extracts a normalized client IP for rate limiting, trusting X-Forwarded-For / X-Real-IP
// only when the immediate peer is loopback or private LAN (e.g. local reverse proxy).
func ClientIP(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}
	remoteIP := net.ParseIP(remoteHost)
	trustForwarded := remoteIP == nil || remoteIP.IsLoopback() || remoteIP.IsPrivate()

	if trustForwarded {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if first != "" {
				return first
			}
		}
		if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
			return xrip
		}
	}
	if remoteHost == "" {
		return "unknown"
	}
	return remoteHost
}
