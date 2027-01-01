package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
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
	for _, name := range []string{admin.SessionCookieName, admin.LegacySessionCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isSecureRequest(r),
		})
	}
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

func formatLockoutWait(seconds int) string {
	if seconds >= 3600 {
		h := (seconds + 3599) / 3600
		return fmt.Sprintf("%d 小时", h)
	}
	if seconds >= 60 {
		m := (seconds + 59) / 60
		return fmt.Sprintf("%d 分钟", m)
	}
	if seconds < 1 {
		seconds = 1
	}
	return fmt.Sprintf("%d 秒", seconds)
}

func maskAdminPathForAudit(p string) string {
	seg := strings.TrimPrefix(strings.TrimSpace(p), "/")
	if len(seg) <= 4 {
		return "/***"
	}
	return "/" + seg[:4] + "***"
}

// GET <adminPath>/api/session
func (s *Server) handleAdminSession(w http.ResponseWriter, r *http.Request) {
	adm := s.store.Admin()
	authed := adm.IsRequestAuthenticated(r)
	if !authed {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"authenticated": false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                       true,
		"authenticated":            true,
		"default_password_in_use":  adm.DefaultPasswordInUse(),
		"admin_path":               adm.AdminPath(),
		"admin_path_pinned_by_env": adm.AdminPathPinnedByEnv(),
	})
}

// POST <adminPath>/api/login
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	adm := s.store.Admin()
	ip := admin.ClientIP(r)
	if !adm.RateLimiter().Allow(ip) {
		adm.RateLimiter().RecordFailure(ip)
		retrySec := int(adm.RateLimiter().RetryAfter(ip).Seconds())
		if retrySec < 1 {
			retrySec = 60
		}
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		s.logAudit(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", audit.StatusFailed,
			fmt.Sprintf("reason=rate_limited, retry_after_sec=%d", retrySec))
		writeJSON(w, http.StatusTooManyRequests, apiError{
			OK:        false,
			Error:     fmt.Sprintf("登录失败次数过多，当前 IP 已临时封禁，请 %s后再试", formatLockoutWait(retrySec)),
			ErrorCode: "RATE_LIMITED",
		})
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionAdminLogin, audit.ActorAdmin, "admin", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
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
		"ok":                       true,
		"token":                    token,
		"default_password_in_use":  defInUse,
		"admin_path":               adm.AdminPath(),
		"admin_path_pinned_by_env": adm.AdminPathPinnedByEnv(),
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
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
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
				ErrorCode: ErrCodeInvalidPassword,
			})
			return
		}
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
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
	var fbStats any
	if s.store.Database() != nil {
		dbDriver = s.store.Database().Config().Driver
		if cur := s.store.Database().Current(); cur != nil {
			if st, err := cur.GetFeedbackStats(r.Context(), false); err == nil {
				fbStats = st
			}
		}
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
		"feedback_stats":    fbStats,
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
	rawCode := r.PathValue("code")
	code, ok := normalizeRequestPinCode(rawCode)
	if !ok {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, rawCode, audit.StatusFailed, "reason=invalid_code")
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "无效的提取码格式", "", nil)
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

// POST <adminPath>/api/items/batch-destroy
func (s *Server) handleAdminBatchDestroyItems(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Codes []string `json:"codes"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, "batch", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	if len(req.Codes) == 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "请至少勾选 1 个需要批量销毁的中转项", "", nil)
		return
	}
	if len(req.Codes) > 500 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "单次批量销毁最多支持 500 个提取码", "", nil)
		return
	}

	seen := make(map[string]bool, len(req.Codes))
	var validCodes []string
	for _, raw := range req.Codes {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		c, ok := normalizeRequestPinCode(trimmed)
		if !ok {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, fmt.Sprintf("包含无效的提取码: %s", trimmed), "", nil)
			return
		}
		if seen[c] {
			continue
		}
		seen[c] = true
		validCodes = append(validCodes, c)
	}
	if len(validCodes) == 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "未提供有效的提取码", "", nil)
		return
	}

	destroyed := 0
	skipped := 0
	for _, code := range validCodes {
		if err := s.store.ForceDestroy(code); err == nil {
			destroyed++
		} else {
			skipped++
		}
	}

	s.logAudit(r, audit.CategoryAdmin, audit.ActionItemForceDestroy, audit.ActorAdmin, "batch_items", audit.StatusSuccess,
		fmt.Sprintf("batch=true, requested=%d, destroyed=%d, skipped=%d", len(validCodes), destroyed, skipped))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"destroyed": destroyed,
		"skipped":   skipped,
		"message":   fmt.Sprintf("已完成批量物理销毁：成功销毁 %d 项", destroyed),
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
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	if strings.TrimSpace(req.Confirm) != "PURGE" {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionMaintenancePurgeAll, audit.ActorAdmin, "maintenance", audit.StatusFailed, "reason=invalid_confirm")
		writeAPIError(w, http.StatusBadRequest, ErrCodeConfirmationRequired, "请输入确认口令 PURGE 以清空全部在存中转项", "", nil)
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

// PUT <adminPath>/api/entry-path
func (s *Server) handleAdminChangeEntryPath(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPath         string `json:"new_path"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionAdminPathChange, audit.ActorAdmin, "entry_path", "reason=bad_request", err)
		writeJSON(w, http.StatusBadRequest, apiError{OK: false, Error: err.Error()})
		return
	}

	prevPath := s.store.Admin().AdminPath()
	updatedPath, err := s.store.Admin().ChangeAdminPath(req.CurrentPassword, req.NewPath)
	if err != nil {
		reason := "reason=invalid_path"
		status := http.StatusBadRequest
		code := "INVALID_ADMIN_PATH"
		if errors.Is(err, admin.ErrWrongPassword) {
			reason = "reason=invalid_current_password"
			status = http.StatusForbidden
			code = "INVALID_PASSWORD"
		}
		s.logAudit(r, audit.CategorySecurity, audit.ActionAdminPathChange, audit.ActorAdmin, "entry_path", audit.StatusFailed, reason)
		writeJSON(w, status, apiError{
			OK:        false,
			Error:     err.Error(),
			ErrorCode: code,
		})
		return
	}

	s.logAudit(r, audit.CategorySecurity, audit.ActionAdminPathChange, audit.ActorAdmin, "entry_path", audit.StatusSuccess,
		fmt.Sprintf("previous=%s, current=%s", maskAdminPathForAudit(prevPath), maskAdminPathForAudit(updatedPath)))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                       true,
		"admin_path":               updatedPath,
		"admin_path_pinned_by_env": s.store.Admin().AdminPathPinnedByEnv(),
		"message":                  "后台安全入口路径已更新并立即生效",
	})
}

// GET <adminPath>/api/settings
func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	adm := s.store.Admin()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                       true,
		"policy":                   s.store.Policy(),
		"active_storage":           s.store.ActiveStorage(),
		"profiles":                 adm.MaskedProfiles(),
		"admin_path":               adm.AdminPath(),
		"admin_path_pinned_by_env": adm.AdminPathPinnedByEnv(),
	})
}

// PUT /api/admin/settings/policy
func (s *Server) handleAdminUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	req := s.store.Policy()
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	updated, err := s.store.Admin().UpdatePolicy(req)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", "reason=validation_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}
	if s.store.Audit() != nil {
		s.store.Audit().ConfigureRetention(updated.AuditRetentionDays, updated.AuditMaxEntries)
		trimCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = s.store.Audit().TrimNow(trimCtx)
		cancel()
	}
	s.logAudit(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "policy", audit.StatusSuccess,
		fmt.Sprintf("site_title=%s, allow_upload=%t, max_file_mb=%d, max_total_storage_mb=%d, default_ttl=%d, ip_limit=%d/%ds, ip_max_active=%d, ip_max_active_mb=%d, ip_upload_max_mb=%d, feedback_enabled=%t, feedback_auto_public=%t, audit_retention_days=%d, audit_max_entries=%d, mcp_enabled=%t, mcp_require_token=%t",
			updated.SiteTitle, updated.AllowUpload, updated.MaxFileMB, updated.MaxTotalStorageMB, updated.DefaultTTLSeconds,
			updated.IPUploadLimitCount, updated.IPUploadWindowSeconds, updated.IPMaxActiveItems, updated.IPMaxActiveMB, updated.IPUploadMaxMB,
			updated.FeedbackEnabled, updated.FeedbackAutoPublic,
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
