package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"vitoolbox/internal/audit"
	"vitoolbox/internal/db"
)

func parseAuditFilter(r *http.Request) (db.AuditFilter, int, int, error) {
	q := r.URL.Query()
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if category == "all" {
		category = ""
	}
	if category != "" && !audit.ValidCategory(category) {
		return db.AuditFilter{}, 0, 0, fmt.Errorf("无效的审计日志分类: %s", category)
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status == "all" {
		status = ""
	}
	if status != "" && !audit.ValidStatus(status) {
		return db.AuditFilter{}, 0, 0, fmt.Errorf("无效的审计状态: %s", status)
	}
	action := strings.TrimSpace(q.Get("action"))
	if action == "all" {
		action = ""
	}
	keyword := strings.TrimSpace(q.Get("q"))
	page := 1
	if v := strings.TrimSpace(q.Get("page")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	pageSize := 20
	if v := strings.TrimSpace(q.Get("page_size")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pageSize = n
		}
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return db.AuditFilter{
		Category: category,
		Action:   action,
		Status:   status,
		Query:    keyword,
		Page:     page,
		PageSize: pageSize,
	}, page, pageSize, nil
}

// GET /api/admin/audit-logs?category=&action=&status=&q=&page=1&page_size=20
func (s *Server) handleAdminAuditLogs(w http.ResponseWriter, r *http.Request) {
	filter, page, pageSize, err := parseAuditFilter(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, err.Error(), "", nil)
		return
	}
	items, total, err := s.store.Audit().Query(r.Context(), filter)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "查询审计日志失败: "+err.Error(), "", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GET /api/admin/audit-logs/export?format=csv|json&category=&action=&status=&q=
func (s *Server) handleAdminExportAuditLogs(w http.ResponseWriter, r *http.Request) {
	filter, _, _, err := parseAuditFilter(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, err.Error(), "", nil)
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "导出格式仅支持 csv 或 json", "", nil)
		return
	}

	items, err := s.store.Audit().QueryAll(r.Context(), filter, 10000)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "导出审计日志失败: "+err.Error(), "", nil)
		return
	}

	filenameBase := "drop-relay-audit-" + time.Now().Format("20060102-150405")
	s.logAudit(r, audit.CategoryAdmin, audit.ActionAuditExport, audit.ActorAdmin, "audit_logs", audit.StatusSuccess,
		fmt.Sprintf("format=%s, exported=%d", format, len(items)))

	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.json"`, filenameBase))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"exported_at": time.Now(),
			"total":       len(items),
			"items":       items,
		})
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, filenameBase))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "created_at", "category", "action", "actor", "ip", "target", "status", "detail"})
	for _, it := range items {
		_ = cw.Write([]string{
			strconv.FormatInt(it.ID, 10),
			it.CreatedAt.Format(time.RFC3339),
			it.Category,
			it.Action,
			it.Actor,
			it.IP,
			it.Target,
			it.Status,
			it.Detail,
		})
	}
	cw.Flush()
}

// DELETE /api/admin/audit-logs?mode=clear | ?keep_days=7
func (s *Server) handleAdminCleanupAuditLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mode := strings.ToLower(strings.TrimSpace(q.Get("mode")))
	clearAll := mode == "clear" || mode == "all" || q.Get("all") == "1" || q.Get("clear") == "1"
	keepDays := 7
	if v := strings.TrimSpace(q.Get("keep_days")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 3650 {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "keep_days 需为 0 ~ 3650 的整数", "", nil)
			return
		}
		keepDays = n
	} else if v := strings.TrimSpace(q.Get("days")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 3650 {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "days 需为 0 ~ 3650 的整数", "", nil)
			return
		}
		keepDays = n
	}
	if keepDays == 0 {
		clearAll = true
	}

	var (
		deleted int64
		err     error
		action  string
		modeOut string
	)
	if clearAll {
		action = audit.ActionAuditClear
		modeOut = "clear"
		deleted, err = s.store.Audit().ClearAll(r.Context())
	} else {
		action = audit.ActionAuditCleanup
		modeOut = "older_than"
		cutoff := time.Now().Add(-time.Duration(keepDays) * 24 * time.Hour)
		deleted, err = s.store.Audit().DeleteBefore(r.Context(), cutoff)
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "清理审计日志失败: "+err.Error(), "", nil)
		return
	}

	detail := fmt.Sprintf("deleted=%d, mode=%s, keep_days=%d", deleted, modeOut, keepDays)
	s.logAudit(r, audit.CategoryAdmin, action, audit.ActorAdmin, "audit_logs", audit.StatusSuccess, detail)

	msg := fmt.Sprintf("已清理 %d 条历史审计日志（清理动作已写入新审计记录）", deleted)
	if clearAll {
		msg = fmt.Sprintf("已清空 %d 条历史审计日志（清理动作已写入新审计记录）", deleted)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"deleted":   deleted,
		"mode":      modeOut,
		"keep_days": keepDays,
		"message":   msg,
	})
}
