package admin

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LoginRateLimiter enforces a per-IP sliding-window limit on failed admin login attempts.
type LoginRateLimiter struct {
	mu          sync.Mutex
	maxFailures int
	window      time.Duration
	failures    map[string][]time.Time
	nowFn       func() time.Time
}

// NewLoginRateLimiter creates a rate limiter allowing up to maxFailures failed logins per window per IP.
func NewLoginRateLimiter(maxFailures int, window time.Duration) *LoginRateLimiter {
	if maxFailures <= 0 {
		maxFailures = 10
	}
	if window <= 0 {
		window = time.Minute
	}
	return &LoginRateLimiter{
		maxFailures: maxFailures,
		window:      window,
		failures:    make(map[string][]time.Time),
		nowFn:       time.Now,
	}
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
	recent := l.pruneIP(ip, now)
	return len(recent) < l.maxFailures
}

// RecordFailure records a failed login attempt for ip.
func (l *LoginRateLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	if len(l.failures) > 512 {
		for k := range l.failures {
			l.pruneIP(k, now)
		}
	}
	recent := l.pruneIP(ip, now)
	l.failures[ip] = append(recent, now)
}

// Reset clears recorded login failures for ip upon successful authentication.
func (l *LoginRateLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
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
