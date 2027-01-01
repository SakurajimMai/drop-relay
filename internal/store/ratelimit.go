package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"vitoolbox/internal/admin"
)

// RateLimitReason classifies why a per-IP creation request was rejected.
const (
	RateLimitReasonWindowFrequency    = "ip_window_limit"
	RateLimitReasonWindowTraffic      = "ip_window_traffic"
	RateLimitReasonActiveItemsCap     = "ip_active_cap"
	RateLimitReasonActiveBytesCap     = "ip_active_bytes"
	RateLimitReasonConcurrentSessions = "ip_upload_sessions"
	RateLimitReasonExtractBruteForce  = "ip_extract_brute_force"
	RateLimitReasonItemPasswordLocked = "item_password_locked"
)

// QuotaReason classifies why a node-wide capacity check rejected a creation request.
const (
	QuotaReasonTotalStorage = "total_storage_exceeded"
	QuotaReasonPoolCapacity = "pool_capacity_exceeded"
	QuotaReasonCodePool     = "code_pool_exhausted"
)

// RateLimitError is returned when a client IP exceeds the configured per-IP upload/create frequency,
// sliding-window upload traffic (MB), concurrent active items count, or concurrent active storage (MB).
type RateLimitError struct {
	Reason        string
	ErrorCode     string
	RetryAfterSec int
	Limit         int
	WindowSec     int
	LimitBytes    int64
	UsedBytes     int64
	IncomingBytes int64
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

// QuotaError is returned when node-wide pool item capacity, total storage cap, or 4-digit PIN space is full.
type QuotaError struct {
	Reason        string
	ErrorCode     string
	Kind          Kind
	UsedItems     int
	MaxItems      int
	UsedBytes     int64
	MaxBytes      int64
	IncomingBytes int64
	Message       string
}

func (e *QuotaError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return ErrQuotaExceeded.Error()
}

func (e *QuotaError) Unwrap() error {
	return ErrQuotaExceeded
}

type ipCreateEvent struct {
	at   time.Time
	size int64
}

type ipAuditDebounceState struct {
	lastLogged time.Time
	suppressed int
}

type ipExtractState struct {
	failures      []time.Time
	lockedUntil   time.Time
	strikes       int
	strikeUpdated time.Time
}

const (
	rateLimitAuditDebounceWindow = 10 * time.Second
	maxExtractLockoutCap         = 24 * time.Hour
	itemMaxPasswordFailures      = 8
)

func normalizeClientIP(ip string) string {
	s := strings.TrimSpace(ip)
	if s == "" || s == "unknown" {
		return ""
	}
	return s
}

func formatBytesShort(b int64) string {
	const (
		kb = 1024
		mb = 1024 * 1024
		gb = 1024 * 1024 * 1024
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func hasAnyIPLimit(pol admin.PolicyConfig) bool {
	return pol.IPUploadLimitCount > 0 ||
		pol.IPUploadMaxMB > 0 ||
		pol.IPMaxActiveItems > 0 ||
		pol.IPMaxActiveMB > 0
}

// CheckIPCreateAllowed performs a fast 0-byte pre-flight check before reading/staging upload streams.
func (s *Store) CheckIPCreateAllowed(clientIP string) error {
	return s.CheckIPCreateWithBytes(clientIP, 0)
}

// IPQuota returns live per-IP quota consumption across active storage, active items,
// sliding-window upload traffic, and sliding-window upload frequency for clientIP.
func (s *Store) IPQuota(clientIP string) IPQuotaStatus {
	ip := normalizeClientIP(clientIP)
	pol := s.Policy()
	winSec := pol.IPUploadWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	out := IPQuotaStatus{
		ActiveItemsMax: pol.IPMaxActiveItems,
		ActiveBytesMax: pol.IPMaxActiveMB * 1024 * 1024,
		WindowCountMax: pol.IPUploadLimitCount,
		WindowBytesMax: pol.IPUploadMaxMB * 1024 * 1024,
		WindowSeconds:  winSec,
	}
	if ip == "" {
		return out
	}

	windowDur := time.Duration(winSec) * time.Second

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	inFlightCount := 0
	var inFlightBytes int64
	for _, r := range s.reserved {
		if r.clientIP == ip {
			inFlightCount++
			inFlightBytes += r.size
		}
	}
	for _, sess := range s.uploadSessions {
		if sess.aborted || sess.committed || sess.committing || !now.Before(sess.expiresAt) {
			continue
		}
		if sess.clientIP == ip {
			inFlightCount++
			inFlightBytes += sess.totalSize
		}
	}

	recent := s.pruneIPHistoryLocked(ip, now, windowDur)
	var recentBytes int64
	for _, ev := range recent {
		recentBytes += ev.size
	}
	out.WindowCountUsed = len(recent) + inFlightCount
	out.WindowBytesUsed = recentBytes + inFlightBytes

	activeItems := inFlightCount
	activeBytes := inFlightBytes
	for _, it := range s.items {
		if it.creatorIP != ip {
			continue
		}
		expired := !now.Before(it.ExpiresAt)
		leaseDone := it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))
		if expired || leaseDone {
			continue
		}
		activeItems++
		activeBytes += it.TotalSize
	}
	out.ActiveItemsUsed = activeItems
	out.ActiveBytesUsed = activeBytes
	return out
}

// CheckIPCreateWithBytes verifies all 4 per-IP dimensions (window count, window traffic bytes,
// concurrent active items, and concurrent active storage bytes) for incomingBytes.
func (s *Store) CheckIPCreateWithBytes(clientIP string, incomingBytes int64) error {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return nil
	}
	pol := s.Policy()
	if !hasAnyIPLimit(pol) {
		return nil
	}
	if incomingBytes < 0 {
		incomingBytes = 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkIPCreateLocked(ip, incomingBytes, s.nowFn(), pol)
}

func (s *Store) checkIPCreateLocked(ip string, incomingBytes int64, now time.Time, pol admin.PolicyConfig) error {
	return s.checkIPCreateWithExcludeLocked(ip, incomingBytes, now, pol, "")
}

func (s *Store) checkIPCreateWithExcludeLocked(ip string, incomingBytes int64, now time.Time, pol admin.PolicyConfig, excludeUploadID string) error {
	if ip == "" || !hasAnyIPLimit(pol) {
		return nil
	}
	if incomingBytes < 0 {
		incomingBytes = 0
	}

	inFlightCount := 0
	var inFlightBytes int64
	for _, r := range s.reserved {
		if r.clientIP == ip {
			inFlightCount++
			inFlightBytes += r.size
		}
	}
	for id, sess := range s.uploadSessions {
		if id == excludeUploadID || sess.aborted || sess.committed || sess.committing || !now.Before(sess.expiresAt) {
			continue
		}
		if sess.clientIP == ip {
			inFlightCount++
			inFlightBytes += sess.totalSize
		}
	}

	winSec := pol.IPUploadWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	windowDur := time.Duration(winSec) * time.Second
	var recent []ipCreateEvent
	if pol.IPUploadLimitCount > 0 || pol.IPUploadMaxMB > 0 {
		recent = s.pruneIPHistoryLocked(ip, now, windowDur)
	}

	// 1. Sliding-window creation frequency limit (e.g. max 20 creations per 60s per IP).
	if pol.IPUploadLimitCount > 0 {
		if len(recent)+inFlightCount >= pol.IPUploadLimitCount {
			retrySec := winSec
			if len(recent) > 0 {
				rem := recent[0].at.Add(windowDur).Sub(now)
				retrySec = int((rem + 999*time.Millisecond) / time.Second)
			}
			if retrySec < 1 {
				retrySec = 1
			}
			return &RateLimitError{
				Reason:        RateLimitReasonWindowFrequency,
				ErrorCode:     "RATE_LIMITED",
				RetryAfterSec: retrySec,
				Limit:         pol.IPUploadLimitCount,
				WindowSec:     winSec,
				Message:       fmt.Sprintf("当前 IP 上传过于频繁（限每 %d 秒 %d 次），请 %d 秒后再试", winSec, pol.IPUploadLimitCount, retrySec),
			}
		}
	}

	// 2. Sliding-window cumulative upload traffic size limit per IP (e.g. max 1024 MB per window).
	if pol.IPUploadMaxMB > 0 {
		maxTrafficBytes := pol.IPUploadMaxMB * 1024 * 1024
		var recentBytes int64
		for _, ev := range recent {
			recentBytes += ev.size
		}
		usedWindowBytes := recentBytes + inFlightBytes
		exceeded := (incomingBytes == 0 && usedWindowBytes >= maxTrafficBytes) ||
			(incomingBytes > 0 && usedWindowBytes+incomingBytes > maxTrafficBytes)
		if exceeded {
			retrySec := winSec
			if len(recent) > 0 {
				needFree := (usedWindowBytes + incomingBytes) - maxTrafficBytes
				if needFree <= 0 {
					needFree = 1
				}
				var freed int64
				for _, ev := range recent {
					freed += ev.size
					rem := ev.at.Add(windowDur).Sub(now)
					sec := int((rem + 999*time.Millisecond) / time.Second)
					if sec > 0 {
						retrySec = sec
					}
					if freed >= needFree {
						break
					}
				}
			}
			if retrySec < 1 {
				retrySec = 1
			}
			return &RateLimitError{
				Reason:        RateLimitReasonWindowTraffic,
				ErrorCode:     "IP_UPLOAD_TRAFFIC_EXCEEDED",
				RetryAfterSec: retrySec,
				WindowSec:     winSec,
				LimitBytes:    maxTrafficBytes,
				UsedBytes:     usedWindowBytes,
				IncomingBytes: incomingBytes,
				Message: fmt.Sprintf("当前 IP 在 %d 秒窗口内累计上传流量已达上限（上限 %d MB，已用 %s），请 %d 秒后再试",
					winSec, pol.IPUploadMaxMB, formatBytesShort(usedWindowBytes), retrySec),
			}
		}
	}

	// 3 & 4. Concurrent active items count & active storage bytes per IP (released immediately on expire/burn/destroy).
	if pol.IPMaxActiveItems > 0 || pol.IPMaxActiveMB > 0 {
		activeForIP := inFlightCount
		activeBytesForIP := inFlightBytes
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
			activeBytesForIP += it.TotalSize
			exp := it.ExpiresAt
			if it.Burned && !it.LeaseExpiresAt.IsZero() && it.LeaseExpiresAt.Before(exp) {
				exp = it.LeaseExpiresAt
			}
			if earliestExpiry.IsZero() || exp.Before(earliestExpiry) {
				earliestExpiry = exp
			}
		}

		calcRetry := func() int {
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
			return retrySec
		}

		if pol.IPMaxActiveItems > 0 && activeForIP >= pol.IPMaxActiveItems {
			return &RateLimitError{
				Reason:        RateLimitReasonActiveItemsCap,
				ErrorCode:     "IP_ACTIVE_ITEMS_EXCEEDED",
				RetryAfterSec: calcRetry(),
				Limit:         pol.IPMaxActiveItems,
				Message:       fmt.Sprintf("当前 IP 同时在存中转项已达上限（最多 %d 项），请等待旧内容到期或手动销毁后再试", pol.IPMaxActiveItems),
			}
		}

		if pol.IPMaxActiveMB > 0 {
			maxActiveBytes := pol.IPMaxActiveMB * 1024 * 1024
			exceeded := (incomingBytes == 0 && activeBytesForIP >= maxActiveBytes) ||
				(incomingBytes > 0 && activeBytesForIP+incomingBytes > maxActiveBytes)
			if exceeded {
				return &RateLimitError{
					Reason:        RateLimitReasonActiveBytesCap,
					ErrorCode:     "IP_ACTIVE_STORAGE_EXCEEDED",
					RetryAfterSec: calcRetry(),
					LimitBytes:    maxActiveBytes,
					UsedBytes:     activeBytesForIP,
					IncomingBytes: incomingBytes,
					Message: fmt.Sprintf("当前 IP 同时占用在存空间已超上限（上限 %d MB，当前已占 %s），请先手动销毁旧中转项或等待到期释放",
						pol.IPMaxActiveMB, formatBytesShort(activeBytesForIP)),
				}
			}
		}
	}

	return nil
}

func (s *Store) recordIPCreateLocked(ip string, size int64, now time.Time, pol admin.PolicyConfig) {
	if ip == "" {
		return
	}
	if size < 0 {
		size = 0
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
	s.ipCreateHistory[ip] = append(recent, ipCreateEvent{at: now, size: size})
}

func (s *Store) pruneIPHistoryLocked(ip string, now time.Time, windowDur time.Duration) []ipCreateEvent {
	list := s.ipCreateHistory[ip]
	if len(list) == 0 {
		return nil
	}
	cutoff := now.Add(-windowDur)
	keep := list[:0]
	for _, ev := range list {
		if ev.at.After(cutoff) {
			keep = append(keep, ev)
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
	for ip, st := range s.ipExtractAudit {
		if st.lastLogged.Before(auditCutoff) {
			delete(s.ipExtractAudit, ip)
		}
	}
	extractWinSec := s.Policy().IPExtractWindowSeconds
	if extractWinSec < 10 {
		extractWinSec = 60
	}
	extractWinDur := time.Duration(extractWinSec) * time.Second
	for ip, st := range s.ipExtract {
		s.pruneIPExtractLocked(st, now, extractWinDur)
		locked := !st.lockedUntil.IsZero() && now.Before(st.lockedUntil)
		strikeFresh := st.strikes > 0 && now.Sub(st.strikeUpdated) <= maxExtractLockoutCap
		if len(st.failures) == 0 && !locked && !strikeFresh {
			delete(s.ipExtract, ip)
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

func extractLockoutMultiplier(strike int) time.Duration {
	switch {
	case strike <= 1:
		return 1
	case strike == 2:
		return 3
	case strike == 3:
		return 10
	case strike == 4:
		return 30
	case strike == 5:
		return 120
	default:
		return 360
	}
}

func calcExtractLockoutDuration(window time.Duration, strike int) time.Duration {
	dur := window * extractLockoutMultiplier(strike)
	if dur > maxExtractLockoutCap {
		return maxExtractLockoutCap
	}
	return dur
}

func calcItemPasswordCooldown(strike int) time.Duration {
	switch {
	case strike <= 1:
		return 30 * time.Second
	case strike == 2:
		return 2 * time.Minute
	case strike == 3:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

func (s *Store) pruneIPExtractLocked(st *ipExtractState, now time.Time, windowDur time.Duration) []time.Time {
	if st == nil || len(st.failures) == 0 {
		return nil
	}
	cutoff := now.Add(-windowDur)
	keep := st.failures[:0]
	for _, ts := range st.failures {
		if ts.After(cutoff) {
			keep = append(keep, ts)
		}
	}
	if len(keep) == 0 {
		st.failures = nil
		return nil
	}
	st.failures = keep
	return keep
}

// CheckIPExtractAllowed verifies that clientIP is not currently locked out from PIN enumeration
// or password brute-force attempts.
func (s *Store) CheckIPExtractAllowed(clientIP string) error {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return nil
	}
	pol := s.Policy()
	if pol.IPExtractFailLimit <= 0 {
		return nil
	}
	winSec := pol.IPExtractWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	windowDur := time.Duration(winSec) * time.Second

	s.mu.Lock()
	defer s.mu.Unlock()

	st, ok := s.ipExtract[ip]
	if !ok || st == nil {
		return nil
	}
	now := s.nowFn()
	if !st.lockedUntil.IsZero() {
		if now.Before(st.lockedUntil) {
			retrySec := int((st.lockedUntil.Sub(now) + 999*time.Millisecond) / time.Second)
			if retrySec < 1 {
				retrySec = 1
			}
			return &RateLimitError{
				Reason:        RateLimitReasonExtractBruteForce,
				ErrorCode:     "EXTRACT_RATE_LIMITED",
				RetryAfterSec: retrySec,
				Limit:         pol.IPExtractFailLimit,
				WindowSec:     winSec,
				Message:       fmt.Sprintf("当前 IP 提取码或密码尝试失败次数过多，已触发防扫封禁，请 %d 秒后再试", retrySec),
			}
		}
		st.lockedUntil = time.Time{}
	}

	recent := s.pruneIPExtractLocked(st, now, windowDur)
	if len(recent) >= pol.IPExtractFailLimit {
		retrySec := winSec
		if len(recent) > 0 {
			rem := recent[0].Add(windowDur).Sub(now)
			retrySec = int((rem + 999*time.Millisecond) / time.Second)
		}
		if retrySec < 1 {
			retrySec = 1
		}
		return &RateLimitError{
			Reason:        RateLimitReasonExtractBruteForce,
			ErrorCode:     "EXTRACT_RATE_LIMITED",
			RetryAfterSec: retrySec,
			Limit:         pol.IPExtractFailLimit,
			WindowSec:     winSec,
			Message:       fmt.Sprintf("当前 IP 提取码或密码尝试失败次数过多，已触发防扫封禁，请 %d 秒后再试", retrySec),
		}
	}
	return nil
}

// RecordIPExtractFailure records a failed PIN probe (404 NotFound) or failed password attempt
// for clientIP and applies progressive exponential lockout once IPExtractFailLimit is reached.
// Note: successful extractions deliberately do NOT reset this counter, preventing attackers from
// creating one self-owned PIN to reset their failure count while scanning the PIN space.
func (s *Store) RecordIPExtractFailure(clientIP string) {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return
	}
	pol := s.Policy()
	if pol.IPExtractFailLimit <= 0 {
		return
	}
	winSec := pol.IPExtractWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	windowDur := time.Duration(winSec) * time.Second

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	if len(s.ipExtract) > 1024 {
		s.gcIPRateStateLocked(now, windowDur)
	}

	st, ok := s.ipExtract[ip]
	if !ok || st == nil {
		st = &ipExtractState{}
		s.ipExtract[ip] = st
	}

	if st.strikes > 0 && now.Sub(st.strikeUpdated) > maxExtractLockoutCap {
		st.strikes = 0
		st.strikeUpdated = time.Time{}
	}

	if !st.lockedUntil.IsZero() && now.Before(st.lockedUntil) {
		st.strikes++
		if st.strikes > 6 {
			st.strikes = 6
		}
		st.strikeUpdated = now
		nextUntil := now.Add(calcExtractLockoutDuration(windowDur, st.strikes))
		if nextUntil.After(st.lockedUntil) {
			st.lockedUntil = nextUntil
		}
		return
	}

	recent := s.pruneIPExtractLocked(st, now, windowDur)
	recent = append(recent, now)
	st.failures = recent

	if len(recent) >= pol.IPExtractFailLimit {
		st.strikes++
		if st.strikes > 6 {
			st.strikes = 6
		}
		st.strikeUpdated = now
		st.lockedUntil = now.Add(calcExtractLockoutDuration(windowDur, st.strikes))
		st.failures = nil
	}
}

// IsExtractBruteForceFailure reports whether err represents a failed PIN lookup or wrong password
// that should count toward per-IP anti-enumeration lockout.
func IsExtractBruteForceFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidPassword) {
		return true
	}
	var rlErr *RateLimitError
	if errors.As(err, &rlErr) && rlErr.Reason == RateLimitReasonItemPasswordLocked {
		return true
	}
	return false
}

// ShouldAuditExtractRateLimit debounces per-IP extraction brute-force audit logs so high-rate
// PIN scanning attacks cannot amplify database writes.
func (s *Store) ShouldAuditExtractRateLimit(clientIP string) (shouldLog bool, suppressed int) {
	ip := normalizeClientIP(clientIP)
	if ip == "" {
		return true, 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	if len(s.ipExtractAudit) > 1024 {
		winSec := s.Policy().IPUploadWindowSeconds
		if winSec < 10 {
			winSec = 60
		}
		s.gcIPRateStateLocked(now, time.Duration(winSec)*time.Second)
	}

	st, exists := s.ipExtractAudit[ip]
	if !exists || now.Sub(st.lastLogged) >= rateLimitAuditDebounceWindow {
		prevSuppressed := st.suppressed
		s.ipExtractAudit[ip] = ipAuditDebounceState{
			lastLogged: now,
			suppressed: 0,
		}
		return true, prevSuppressed
	}

	st.suppressed++
	s.ipExtractAudit[ip] = st
	return false, 0
}
