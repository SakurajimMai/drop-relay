package store

import (
	"fmt"
	"strings"
	"time"

	"vitoolbox/internal/admin"
)

// RateLimitReason classifies why a per-IP creation request was rejected.
const (
	RateLimitReasonWindowFrequency = "ip_window_limit"
	RateLimitReasonActiveItemsCap  = "ip_active_cap"
)

// RateLimitError is returned when a client IP exceeds the configured per-IP upload/create frequency
// or concurrent active items quota.
type RateLimitError struct {
	Reason        string
	RetryAfterSec int
	Limit         int
	WindowSec     int
	Message       string
}

func (e *RateLimitError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *RateLimitError) Unwrap() error {
	return ErrRateLimited
}

type ipAuditDebounceState struct {
	lastLogged time.Time
	suppressed int
}

const rateLimitAuditDebounceWindow = 10 * time.Second

func normalizeClientIP(ip string) string {
	s := strings.TrimSpace(ip)
	if s == "" || s == "unknown" {
		return ""
	}
	return s
}

// CheckIPCreateAllowed performs a fast pre-flight check before reading/staging upload streams.
// Returns nil if allowed, or *RateLimitError if the client IP has exhausted its creation frequency window
// or concurrent active items cap.
func (s *Store) CheckIPCreateAllowed(clientIP string) error {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return nil
	}
	pol := s.Policy()
	if pol.IPUploadLimitCount <= 0 && pol.IPMaxActiveItems <= 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkIPCreateLocked(ip, s.nowFn(), pol)
}

func (s *Store) checkIPCreateLocked(ip string, now time.Time, pol admin.PolicyConfig) error {
	if ip == "" || (pol.IPUploadLimitCount <= 0 && pol.IPMaxActiveItems <= 0) {
		return nil
	}

	inFlight := 0
	for _, r := range s.reserved {
		if r.clientIP == ip {
			inFlight++
		}
	}

	// 1. Sliding-window creation frequency limit (e.g. max 20 creations per 60s per IP).
	if pol.IPUploadLimitCount > 0 {
		winSec := pol.IPUploadWindowSeconds
		if winSec < 10 {
			winSec = 60
		}
		windowDur := time.Duration(winSec) * time.Second
		recent := s.pruneIPHistoryLocked(ip, now, windowDur)
		if len(recent)+inFlight >= pol.IPUploadLimitCount {
			retrySec := winSec
			if len(recent) > 0 {
				rem := recent[0].Add(windowDur).Sub(now)
				retrySec = int((rem + 999*time.Millisecond) / time.Second)
			}
			if retrySec < 1 {
				retrySec = 1
			}
			return &RateLimitError{
				Reason:        RateLimitReasonWindowFrequency,
				RetryAfterSec: retrySec,
				Limit:         pol.IPUploadLimitCount,
				WindowSec:     winSec,
				Message:       fmt.Sprintf("当前 IP 上传过于频繁（限每 %d 秒 %d 次），请 %d 秒后再试", winSec, pol.IPUploadLimitCount, retrySec),
			}
		}
	}

	// 2. Concurrent active items cap per IP (released immediately when items expire, burn, or are destroyed).
	if pol.IPMaxActiveItems > 0 {
		activeForIP := inFlight
		var earliestExpiry time.Time
		for _, it := range s.items {
			if it.creatorIP != ip {
				continue
			}
			expired := !now.Before(it.ExpiresAt)
			leaseDone := it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))
			if expired || leaseDone {
				continue
			}
			activeForIP++
			exp := it.ExpiresAt
			if it.Burned && !it.LeaseExpiresAt.IsZero() && it.LeaseExpiresAt.Before(exp) {
				exp = it.LeaseExpiresAt
			}
			if earliestExpiry.IsZero() || exp.Before(earliestExpiry) {
				earliestExpiry = exp
			}
		}
		if activeForIP >= pol.IPMaxActiveItems {
			retrySec := 60
			if !earliestExpiry.IsZero() {
				rem := earliestExpiry.Sub(now)
				retrySec = int((rem + 999*time.Millisecond) / time.Second)
			}
			if retrySec < 1 {
				retrySec = 1
			}
			if retrySec > 3600 {
				retrySec = 3600
			}
			return &RateLimitError{
				Reason:        RateLimitReasonActiveItemsCap,
				RetryAfterSec: retrySec,
				Limit:         pol.IPMaxActiveItems,
				Message:       fmt.Sprintf("当前 IP 同时在存中转项已达上限（最多 %d 项），请等待旧内容到期或手动销毁后再试", pol.IPMaxActiveItems),
			}
		}
	}

	return nil
}

func (s *Store) recordIPCreateLocked(ip string, now time.Time, pol admin.PolicyConfig) {
	if ip == "" {
		return
	}
	winSec := pol.IPUploadWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	windowDur := time.Duration(winSec) * time.Second
	if len(s.ipCreateHistory) > 1024 {
		s.gcIPRateStateLocked(now, windowDur)
	}
	recent := s.pruneIPHistoryLocked(ip, now, windowDur)
	s.ipCreateHistory[ip] = append(recent, now)
}

func (s *Store) pruneIPHistoryLocked(ip string, now time.Time, windowDur time.Duration) []time.Time {
	list := s.ipCreateHistory[ip]
	if len(list) == 0 {
		return nil
	}
	cutoff := now.Add(-windowDur)
	keep := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			keep = append(keep, ts)
		}
	}
	if len(keep) == 0 {
		delete(s.ipCreateHistory, ip)
		return nil
	}
	s.ipCreateHistory[ip] = keep
	return keep
}

func (s *Store) gcIPRateStateLocked(now time.Time, windowDur time.Duration) {
	for ip := range s.ipCreateHistory {
		s.pruneIPHistoryLocked(ip, now, windowDur)
	}
	auditCutoff := now.Add(-10 * rateLimitAuditDebounceWindow)
	for ip, st := range s.ipRateAudit {
		if st.lastLogged.Before(auditCutoff) {
			delete(s.ipRateAudit, ip)
		}
	}
}

// ShouldAuditRateLimit debounces per-IP rate-limit audit writes so high-rate flood attacks
// cannot amplify database disk writes while still recording accurate suppressed hit counts.
func (s *Store) ShouldAuditRateLimit(clientIP string) (shouldLog bool, suppressed int) {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return true, 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	if len(s.ipRateAudit) > 1024 {
		winSec := s.Policy().IPUploadWindowSeconds
		if winSec < 10 {
			winSec = 60
		}
		s.gcIPRateStateLocked(now, time.Duration(winSec)*time.Second)
	}

	st, exists := s.ipRateAudit[ip]
	if !exists || now.Sub(st.lastLogged) >= rateLimitAuditDebounceWindow {
		prevSuppressed := st.suppressed
		s.ipRateAudit[ip] = ipAuditDebounceState{
			lastLogged: now,
			suppressed: 0,
		}
		return true, prevSuppressed
	}

	st.suppressed++
	s.ipRateAudit[ip] = st
	return false, 0
}
