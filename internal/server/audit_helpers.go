package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/storage"
	"vitoolbox/internal/store"
)

func clipRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func (s *Server) logAudit(r *http.Request, category, action, actor, target, status, detail string) {
	if s == nil || s.store == nil || s.store.Audit() == nil {
		return
	}
	ip := admin.ClientIP(r)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.store.Audit().LogSimple(ctx, category, action, actor, ip, clipRunes(target, 200), status, clipRunes(detail, 2000))
}

func (s *Server) logAuditError(r *http.Request, category, action, actor, target, detail string, err error) {
	if err != nil {
		detail = strings.TrimSpace(detail + " error=" + err.Error())
	}
	s.logAudit(r, category, action, actor, target, audit.StatusFailed, detail)
}

func (s *Server) logRelayError(r *http.Request, action, target string, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, store.ErrInvalidPassword) {
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayPasswordFailed, audit.ActorPublic, target, audit.StatusFailed, "reason=invalid_password")
		return
	}
	if errors.Is(err, store.ErrPasswordRequired) {
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayPasswordFailed, audit.ActorPublic, target, audit.StatusFailed, "reason=password_required")
		return
	}
	if errors.Is(err, store.ErrRateLimited) {
		ip := admin.ClientIP(r)
		reason := "rate_limited"
		var rlErr *store.RateLimitError
		if errors.As(err, &rlErr) && rlErr.Reason != "" {
			reason = rlErr.Reason
		}
		var shouldLog bool
		var suppressed int
		if reason == store.RateLimitReasonExtractBruteForce || reason == store.RateLimitReasonItemPasswordLocked {
			shouldLog, suppressed = s.store.ShouldAuditExtractRateLimit(ip)
		} else {
			shouldLog, suppressed = s.store.ShouldAuditRateLimit(ip)
		}
		if shouldLog {
			detail := fmt.Sprintf("reason=%s, suppressed=%d", reason, suppressed)
			s.logAudit(r, audit.CategorySecurity, audit.ActionRelayRateLimited, audit.ActorPublic, target, audit.StatusFailed, detail)
		}
		return
	}
	s.logAudit(r, audit.CategoryRelay, action, audit.ActorPublic, target, audit.StatusFailed, "error="+err.Error())
}

func storageAuditDetail(profile storage.StorageConfig, active storage.BackendType) string {
	parts := []string{
		fmt.Sprintf("type=%s", profile.Type),
		fmt.Sprintf("active=%s", active),
	}
	if profile.Bucket != "" {
		parts = append(parts, "bucket="+profile.Bucket)
	}
	if profile.Endpoint != "" {
		parts = append(parts, "endpoint="+profile.Endpoint)
	}
	if profile.Region != "" {
		parts = append(parts, "region="+profile.Region)
	}
	if profile.KeyPrefix != "" {
		parts = append(parts, "key_prefix="+profile.KeyPrefix)
	}
	if profile.LocalDir != "" {
		parts = append(parts, "local_dir="+profile.LocalDir)
	}
	if profile.SFTPHost != "" {
		parts = append(parts, "sftp_host="+profile.SFTPHost)
	}
	return strings.Join(parts, ", ")
}
