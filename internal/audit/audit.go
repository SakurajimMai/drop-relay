package audit

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/db"
)

// Audit categories.
const (
	CategoryAdmin    = "admin"
	CategorySecurity = "security"
	CategoryRelay    = "relay"
)

// Audit statuses.
const (
	StatusSuccess = "success"
	StatusFailed  = "failed"
)

// Audit actors.
const (
	ActorAdmin  = "admin"
	ActorPublic = "public"
	ActorMCP    = "mcp"
)

// Audit actions.
const (
	ActionAdminLogin           = "admin.login"
	ActionAdminLogout          = "admin.logout"
	ActionAdminPasswordChange  = "admin.password.change"
	ActionAdminPathChange      = "admin.path.change"
	ActionPolicyUpdate         = "policy.update"
	ActionStorageUpdate        = "storage.update"
	ActionStorageSwitch        = "storage.switch"
	ActionStorageTest          = "storage.test"
	ActionDBUpdate             = "db.update"
	ActionDBSwitch             = "db.switch"
	ActionDBTest               = "db.test"
	ActionItemForceDestroy     = "item.force_destroy"
	ActionMaintenanceCleanup   = "maintenance.cleanup"
	ActionMaintenancePurgeAll  = "maintenance.purge_all"
	ActionAuditCleanup         = "audit.cleanup"
	ActionAuditClear           = "audit.clear"
	ActionAuditExport          = "audit.export"
	ActionMCPTokenCreate       = "mcp.token.create"
	ActionMCPTokenDelete       = "mcp.token.delete"
	ActionMCPSettingsUpdate    = "mcp.settings.update"
	ActionMCPAuthFailed        = "mcp.auth_failed"
	ActionRelayCreate          = "relay.create"
	ActionRelayExtract         = "relay.extract"
	ActionRelayDownload        = "relay.download"
	ActionRelayBurn            = "relay.burn"
	ActionRelayDestroy         = "relay.destroy"
	ActionRelayPasswordFailed  = "relay.password_failed"
	ActionRelayRateLimited     = "relay.rate_limited"
	ActionFeedbackCreate       = "feedback.create"
	ActionFeedbackReply        = "feedback.reply"
	ActionFeedbackAdopt        = "feedback.adopt"
	ActionFeedbackUpdate       = "feedback.update"
	ActionFeedbackDelete       = "feedback.delete"
	ActionFeedbackRateLimited  = "feedback.rate_limited"
)

// ValidCategory reports whether c is one of admin/security/relay.
func ValidCategory(c string) bool {
	switch c {
	case CategoryAdmin, CategorySecurity, CategoryRelay:
		return true
	default:
		return false
	}
}

// ValidStatus reports whether s is success or failed.
func ValidStatus(s string) bool {
	return s == StatusSuccess || s == StatusFailed
}

var (
	jsonSecretKVPattern = regexp.MustCompile(`(?i)"(password|passwd|pwd|secret|secret_key|secretkey|secret_access_key|access_key_secret|sftp_password|sftp_private_key|private_key|db_password|session_secret|token)"(\s*:\s*)"[^"]*"`)
	secretKVPattern     = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|secret_key|secretkey|secret_access_key|access_key_secret|sftp_password|sftp_private_key|private_key|db_password|session_secret|token)\b(\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s,;]+)`)
	dsnPattern          = regexp.MustCompile(`([A-Za-z0-9_.-]+):([^@\s]+)@((?:tcp|unix)?\()`)
	urlCredPattern      = regexp.MustCompile(`(://[^:/\s]+):([^@\s]+)@`)
	mcpRawTokenPattern  = regexp.MustCompile(`\bvtk_[A-Za-z0-9]{20,}\b`)
)

// RedactDetail masks password/secret/token values in JSON, key=value pairs, URLs, and DSN credentials.
func RedactDetail(detail string) string {
	out := jsonSecretKVPattern.ReplaceAllString(detail, `"${1}"${2}"`+db.SecretMask+`"`)
	out = secretKVPattern.ReplaceAllString(out, "${1}${2}"+db.SecretMask)
	out = dsnPattern.ReplaceAllString(out, "${1}:"+db.SecretMask+"@${3}")
	out = urlCredPattern.ReplaceAllString(out, "${1}:"+db.SecretMask+"@")
	out = mcpRawTokenPattern.ReplaceAllString(out, "vtk_"+db.SecretMask)
	return out
}

// Service writes and queries audit logs through the active database manager.
type Service struct {
	mgr           *db.Manager
	nowFn         func() time.Time
	mu            sync.Mutex
	retentionDays int
	maxEntries    int
	writes        int
}

// NewService creates an audit service backed by mgr.
func NewService(mgr *db.Manager) *Service {
	return &Service{
		mgr:           mgr,
		nowFn:         time.Now,
		retentionDays: 30,
		maxEntries:    10000,
	}
}

// SetNowFunc overrides the internal clock for deterministic tests.
func (s *Service) SetNowFunc(fn func() time.Time) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.nowFn = fn
	s.mu.Unlock()
}

// ConfigureRetention updates automatic retention limits (days and max entries).
func (s *Service) ConfigureRetention(days, maxEntries int) {
	s.mu.Lock()
	if days > 0 {
		s.retentionDays = days
	}
	if maxEntries > 0 {
		s.maxEntries = maxEntries
	}
	s.mu.Unlock()
}

func (s *Service) retention() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.retentionDays, s.maxEntries
}

// Log persists one audit entry, applying defaults and redaction.
func (s *Service) Log(ctx context.Context, entry db.AuditLog) error {
	if s == nil || s.mgr == nil {
		return nil
	}
	s.mu.Lock()
	now := s.nowFn
	s.mu.Unlock()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now()
	}
	if entry.Category == "" {
		entry.Category = CategoryAdmin
	}
	if entry.Status == "" {
		entry.Status = StatusSuccess
	}
	if entry.Actor == "" {
		entry.Actor = ActorAdmin
	}
	entry.Action = strings.TrimSpace(entry.Action)
	entry.IP = strings.TrimSpace(entry.IP)
	entry.Target = strings.TrimSpace(entry.Target)
	entry.Detail = RedactDetail(strings.TrimSpace(entry.Detail))

	handle := s.mgr.Current()
	if handle == nil {
		return nil
	}
	if _, err := handle.InsertAuditLog(ctx, entry); err != nil {
		return err
	}

	s.mu.Lock()
	s.writes++
	shouldTrim := s.writes%32 == 0
	days, maxEntries := s.retentionDays, s.maxEntries
	s.mu.Unlock()
	if shouldTrim {
		_, _ = handle.TrimAuditLogs(ctx, days, maxEntries)
	}
	return nil
}

// LogSimple is a convenience wrapper around Log.
func (s *Service) LogSimple(ctx context.Context, category, action, actor, ip, target, status, detail string) error {
	return s.Log(ctx, db.AuditLog{
		Category: category,
		Action:   action,
		Actor:    actor,
		IP:       ip,
		Target:   target,
		Status:   status,
		Detail:   detail,
	})
}

// Query returns a filtered page of audit logs.
func (s *Service) Query(ctx context.Context, f db.AuditFilter) ([]db.AuditLog, int64, error) {
	handle := s.mgr.Current()
	if handle == nil {
		return []db.AuditLog{}, 0, nil
	}
	return handle.QueryAuditLogs(ctx, f)
}

// QueryAll returns up to limit matching audit logs (for exports).
func (s *Service) QueryAll(ctx context.Context, f db.AuditFilter, limit int) ([]db.AuditLog, error) {
	handle := s.mgr.Current()
	if handle == nil {
		return []db.AuditLog{}, nil
	}
	return handle.QueryAuditLogsLimit(ctx, f, limit)
}

// TrimNow enforces the configured retention policy immediately.
func (s *Service) TrimNow(ctx context.Context) (int64, error) {
	handle := s.mgr.Current()
	if handle == nil {
		return 0, nil
	}
	days, maxEntries := s.retention()
	return handle.TrimAuditLogs(ctx, days, maxEntries)
}

// DeleteBefore deletes logs older than cutoff.
func (s *Service) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	handle := s.mgr.Current()
	if handle == nil {
		return 0, nil
	}
	return handle.DeleteAuditLogsBefore(ctx, cutoff)
}

// ClearAll deletes every audit log.
func (s *Service) ClearAll(ctx context.Context) (int64, error) {
	handle := s.mgr.Current()
	if handle == nil {
		return 0, nil
	}
	return handle.DeleteAllAuditLogs(ctx)
}
