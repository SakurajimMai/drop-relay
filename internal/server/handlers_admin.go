package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/storage"
)

func isSecureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func setAdminSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     admin.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(admin.SessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func clearAdminSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     admin.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.store.Admin().IsRequestAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, apiError{
				OK:        false,
				Error:     "未登录或管理员会话已失效，请重新登录",
				ErrorCode: "UNAUTHORIZED",
			})
			return
		}
		next(w, r)
	}
}

func decodeAdminJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("请求体不能为空")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 256*1024))
	if err := dec.Decode(dst); err != nil {
		return errors.New("JSON 请求格式无效")
	}
	return nil
}

// GET /api/admin/session
func (s *Server) handleAdminSession(w http.ResponseWriter, r *http.Request) {
	adm := s.store.Admin()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                      true,
		"authenticated":           adm.IsRequestAuthenticated(r),
		"default_password_in_use": adm.DefaultPasswordInUse(),
	})
}

// POST /api/admin/login
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	adm := s.store.Admin()
	ip := admin.ClientIP(r)
	if !adm.RateLimiter().Allow(ip) {
		s.logAudit(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", audit.StatusFailed, "reason=rate_limited")
		writeJSON(w, http.StatusTooManyRequests, apiError{
			OK:        false,
			Error:     "登录失败次数过多，请 1 分钟后再试",
			ErrorCode: "RATE_LIMITED",
		})
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	token, defInUse, err := adm.Login(req.Password)
	if err != nil {
		adm.RateLimiter().RecordFailure(ip)
		s.logAudit(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", audit.StatusFailed, "reason=invalid_password")
		writeJSON(w, http.StatusUnauthorized, apiError{
			OK:        false,
			Error:     "管理员密码错误",
			ErrorCode: "INVALID_CREDENTIALS",
		})
		return
	}

	adm.RateLimiter().Reset(ip)
	setAdminSessionCookie(w, r, token)
	s.logAudit(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", audit.StatusSuccess,
		fmt.Sprintf("default_password_in_use=%t", defInUse))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                      true,
		"token":                   token,
		"default_password_in_use": defInUse,
	})
}

// POST /api/admin/logout
func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	clearAdminSessionCookie(w, r)
	s.logAudit(r, audit.CategorySecurity, audit.ActionAdminLogout, audit.ActorAdmin, "admin", audit.StatusSuccess, "session_cookie_cleared")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}

// POST /api/admin/password
func (s *Server) handleAdminChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionAdminPasswordChange, audit.ActorAdmin, "admin", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	if err := s.store.Admin().ChangePassword(req.CurrentPassword, req.NewPassword); err != nil {
		reason := "reason=invalid_new_password"
		if errors.Is(err, admin.ErrWrongPassword) {
			reason = "reason=invalid_current_password"
		}
		s.logAudit(r, audit.CategorySecurity, audit.ActionAdminPasswordChange, audit.ActorAdmin, "admin", audit.StatusFailed, reason)
		if errors.Is(err, admin.ErrWrongPassword) {
			writeJSON(w, http.StatusForbidden, apiError{
				OK:        false,
				Error:     err.Error(),
				ErrorCode: "INVALID_PASSWORD",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	s.logAudit(r, audit.CategorySecurity, audit.ActionAdminPasswordChange, audit.ActorAdmin, "admin", audit.StatusSuccess, "password_rotated, old_sessions_invalidated=true")
	clearAdminSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "管理员密码已更新",
	})
}

// GET /api/admin/overview
func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	p2pOnline := 0
	if s.p2pHub != nil {
		p2pOnline = s.p2pHub.OnlineCount()
	}
	uptime := int64(time.Since(s.startedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	dbDriver := ""
	if s.store.Database() != nil {
		dbDriver = s.store.Database().Config().Driver
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"active_storage":    s.store.ActiveStorage(),
		"uptime_seconds":    uptime,
		"p2p_online":        p2pOnline,
		"stats":             s.store.Stats(),
		"storage_breakdown": s.store.StorageBreakdown(),
		"policy":            s.store.Policy(),
		"database_driver":   dbDriver,
	})
}

// GET /api/admin/items?kind=&q=
func (s *Server) handleAdminListItems(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	q := r.URL.Query().Get("q")
	items := s.store.ListAdminItems(kind, q)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"items": items,
	})
}

// DELETE /api/admin/items/{code}
func (s *Server) handleAdminDestroyItem(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !validateCode(code) {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, code, audit.StatusFailed, "reason=invalid_code")
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: "无效的 4 位提取码"})
		return
	}
	if err := s.store.ForceDestroy(code); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, code, "force_destroy=true", err)
		writeStoreErr(w, err)
		return
	}
	s.logAudit(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, code, audit.StatusSuccess, "force_destroy=true")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "已强制销毁该中转项",
	})
}

// POST /api/admin/maintenance/cleanup
func (s *Server) handleAdminCleanup(w http.ResponseWriter, r *http.Request) {
	cleaned := s.store.CleanupExpired()
	s.logAudit(r, audit.CategoryAdmin, audit.ActionMaintenanceCleanup, audit.ActorAdmin, "maintenance", audit.StatusSuccess, fmt.Sprintf("cleaned=%d", cleaned))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"cleaned": cleaned,
		"message": fmt.Sprintf("已完成过期巡检清理，共清理 %d 个过期项", cleaned),
	})
}

// POST /api/admin/maintenance/purge-all
func (s *Server) handleAdminPurgeAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionMaintenancePurgeAll, audit.ActorAdmin, "maintenance", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	if strings.TrimSpace(req.Confirm) != "PURGE" {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionMaintenancePurgeAll, audit.ActorAdmin, "maintenance", audit.StatusFailed, "reason=invalid_confirm")
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: "请输入确认口令 PURGE 以清空全部在存中转项"})
		return
	}
	purged := s.store.PurgeAll()
	s.logAudit(r, audit.CategoryAdmin, audit.ActionMaintenancePurgeAll, audit.ActorAdmin, "maintenance", audit.StatusSuccess, fmt.Sprintf("purged=%d", purged))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"purged":  purged,
		"message": fmt.Sprintf("已清空全部 %d 个在存中转项", purged),
	})
}

// GET /api/admin/settings
func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"policy":         s.store.Policy(),
		"active_storage": s.store.ActiveStorage(),
		"profiles":       s.store.Admin().MaskedProfiles(),
	})
}

// PUT /api/admin/settings/policy
func (s *Server) handleAdminUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	req := s.store.Policy()
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	updated, err := s.store.Admin().UpdatePolicy(req)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", "reason=validation_failed", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	if s.store.Audit() != nil {
		s.store.Audit().ConfigureRetention(updated.AuditRetentionDays, updated.AuditMaxEntries)
		trimCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = s.store.Audit().TrimNow(trimCtx)
		cancel()
	}
	s.logAudit(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", audit.StatusSuccess,
		fmt.Sprintf("site_title=%s, allow_upload=%t, max_file_mb=%d, max_total_storage_mb=%d, default_ttl=%d, audit_retention_days=%d, audit_max_entries=%d, mcp_enabled=%t, mcp_require_token=%t",
			updated.SiteTitle, updated.AllowUpload, updated.MaxFileMB, updated.MaxTotalStorageMB, updated.DefaultTTLSeconds,
			updated.AuditRetentionDays, updated.AuditMaxEntries, updated.MCPEnabled, updated.MCPRequireToken))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"policy":  updated,
		"message": "系统策略已更新并立即生效",
	})
}

// PUT /api/admin/settings/storage
func (s *Server) handleAdminUpdateStorage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActiveStorage storage.BackendType   `json:"active_storage"`
		SetActive     *bool                 `json:"set_active"`
		Profile       storage.StorageConfig `json:"profile"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageUpdate, audit.ActorAdmin, "storage", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	action := audit.ActionStorageUpdate
	if (req.SetActive != nil && *req.SetActive) || req.ActiveStorage != "" {
		action = audit.ActionStorageSwitch
	}
	target := string(req.Profile.Type)
	if target == "" {
		target = string(req.ActiveStorage)
	}

	active, maskedProf, err := s.store.UpdateStorageSettings(req.Profile, req.SetActive, req.ActiveStorage)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, action, audit.ActorAdmin, target, "storage_update_failed", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	detail := storageAuditDetail(maskedProf, active)
	if action == audit.ActionStorageSwitch {
		detail += ", switched=true"
	}
	s.logAudit(r, audit.CategoryAdmin, action, audit.ActorAdmin, string(maskedProf.Type), audit.StatusSuccess, detail)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"active_storage": active,
		"profile":        maskedProf,
		"message":        "存储引擎配置已保存",
	})
}

// POST /api/admin/settings/storage/test
func (s *Server) handleAdminTestStorage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile    storage.StorageConfig `json:"profile"`
		WriteProbe *bool                 `json:"write_probe"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(req.Profile.Type), "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	writeProbe := true
	if req.WriteProbe != nil {
		writeProbe = *req.WriteProbe
	}

	merged, err := s.store.Admin().MergeProfileSecrets(req.Profile)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(req.Profile.Type), "reason=merge_secrets", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	if err := merged.Validate(); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(merged.Type), "reason=validation_failed", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	start := time.Now()
	drv, err := storage.NewDriver(merged, s.store.ItemsDir())
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(merged.Type), "reason=driver_init", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	defer drv.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	if err := drv.TestConnection(ctx, writeProbe); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(merged.Type), fmt.Sprintf("write_probe=%t", writeProbe), err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}
	latencyMs := time.Since(start).Milliseconds()
	s.logAudit(r, audit.CategoryAdmin, audit.ActionStorageTest, audit.ActorAdmin, string(merged.Type), audit.StatusSuccess,
		fmt.Sprintf("%s, write_probe=%t, latency_ms=%d", storageAuditDetail(merged, s.store.ActiveStorage()), writeProbe, latencyMs))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"latency_ms": latencyMs,
		"message":    "连接与读写探针测试通过",
	})
}
