package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/db"
)

const (
	defaultGuestNickname     = "匿名游客"
	maxFeedbackNicknameRunes = 32
	maxFeedbackContactRunes  = 120
	maxFeedbackTitleRunes    = 80
	maxFeedbackReplyRunes    = 2000
)

// parseReceiptHeader parses compact "id:token,id2:token2" pairs from X-Feedback-Receipts.
func parseReceiptHeader(raw string) map[string]string {
	out := make(map[string]string)
	s := strings.TrimSpace(raw)
	if s == "" {
		return out
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			continue
		}
		id := strings.TrimSpace(kv[0])
		tok := strings.TrimSpace(kv[1])
		if id != "" && tok != "" && len(id) <= 32 && len(tok) <= 128 {
			out[id] = tok
		}
		if len(out) >= 30 {
			break
		}
	}
	return out
}

func parseFeedbackQueryFilter(r *http.Request, defaultPageSize, maxPageSize int) (db.FeedbackFilter, error) {
	q := r.URL.Query()
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if category == "all" {
		category = ""
	}
	if category != "" && !db.ValidFeedbackCategory(category) {
		return db.FeedbackFilter{}, fmt.Errorf("无效的反馈分类: %s", category)
	}

	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status == "all" {
		status = ""
	}
	if status != "" && !db.ValidFeedbackStatus(status) {
		return db.FeedbackFilter{}, fmt.Errorf("无效的反馈状态: %s", status)
	}

	visibility := strings.ToLower(strings.TrimSpace(q.Get("visibility")))
	if visibility == "all" {
		visibility = ""
	}
	if visibility != "" && visibility != "public" && visibility != "hidden" {
		return db.FeedbackFilter{}, fmt.Errorf("无效的可见性筛选: %s", visibility)
	}

	page := 1
	if v := strings.TrimSpace(q.Get("page")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	pageSize := defaultPageSize
	if v := strings.TrimSpace(q.Get("page_size")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pageSize = n
		}
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	return db.FeedbackFilter{
		Category:   category,
		Status:     status,
		Visibility: visibility,
		Query:      strings.TrimSpace(q.Get("q")),
		Page:       page,
		PageSize:   pageSize,
	}, nil
}

// GET /api/feedback
func (s *Server) handleListPublicFeedback(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	filter, err := parseFeedbackQueryFilter(r, 15, 60)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, err.Error(), "", nil)
		return
	}

	receipts := parseReceiptHeader(r.Header.Get("X-Feedback-Receipts"))

	if !pol.FeedbackEnabled {
		mine, _ := dbHandle.QueryFeedbackByReceipts(r.Context(), receipts)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"enabled":     false,
			"auto_public": pol.FeedbackAutoPublic,
			"max_chars":   pol.FeedbackMaxChars,
			"items":       []db.PublicFeedbackView{},
			"mine":        mine,
			"stats":       db.FeedbackStats{},
			"total":       0,
			"page":        filter.Page,
			"page_size":   filter.PageSize,
		})
		return
	}

	items, total, err := dbHandle.QueryPublicFeedback(r.Context(), filter, receipts)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "加载反馈列表失败", "", nil)
		return
	}
	mine, _ := dbHandle.QueryFeedbackByReceipts(r.Context(), receipts)
	stats, _ := dbHandle.GetFeedbackStats(r.Context(), true)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"enabled":     true,
		"auto_public": pol.FeedbackAutoPublic,
		"max_chars":   pol.FeedbackMaxChars,
		"items":       items,
		"mine":        mine,
		"stats":       stats,
		"total":       total,
		"page":        filter.Page,
		"page_size":   filter.PageSize,
	})
}

type createFeedbackRequest struct {
	Category string `json:"category"`
	Nickname string `json:"nickname"`
	Contact  string `json:"contact"`
	Title    string `json:"title"`
	Content  string `json:"content"`
}

// POST /api/feedback
func (s *Server) handleCreatePublicFeedback(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.FeedbackEnabled {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeFeedbackDisabled,
			"游客反馈建议栏目当前已暂停开放",
			"管理员已临时关闭新反馈提交，请稍后再试", nil)
		return
	}

	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var req createFeedbackRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "请求体 JSON 解析失败",
			"请确认提交数据为合法 UTF-8 JSON", nil)
		return
	}

	category := strings.ToLower(strings.TrimSpace(req.Category))
	if category == "" {
		category = db.FeedbackCategoryFeature
	}
	if !db.ValidFeedbackCategory(category) {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter,
			"无效的反馈分类（仅支持 feature / bug / ux / other）", "", nil)
		return
	}

	nickname := strings.TrimSpace(req.Nickname)
	if utf8.RuneCountInString(nickname) > maxFeedbackNicknameRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("昵称长度不能超过 %d 个字符", maxFeedbackNicknameRunes), "",
			map[string]any{"field": "nickname", "max_chars": maxFeedbackNicknameRunes})
		return
	}
	if nickname == "" {
		nickname = defaultGuestNickname
	}

	contact := strings.TrimSpace(req.Contact)
	if utf8.RuneCountInString(contact) > maxFeedbackContactRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("联系方式长度不能超过 %d 个字符", maxFeedbackContactRunes), "",
			map[string]any{"field": "contact", "max_chars": maxFeedbackContactRunes})
		return
	}

	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "反馈建议内容不能为空",
			"请填写具体的功能需求、问题复现步骤或改进建议", map[string]any{"field": "content"})
		return
	}
	maxChars := pol.FeedbackMaxChars
	if maxChars < 50 {
		maxChars = 1000
	}
	contentRunes := utf8.RuneCountInString(content)
	if contentRunes > maxChars {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("反馈内容不能超过 %d 个字符（当前 %d 字符）", maxChars, contentRunes),
			"请精简反馈描述后再提交",
			map[string]any{"field": "content", "max_chars": maxChars, "actual_chars": contentRunes})
		return
	}

	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > maxFeedbackTitleRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("反馈标题不能超过 %d 个字符", maxFeedbackTitleRunes), "",
			map[string]any{"field": "title", "max_chars": maxFeedbackTitleRunes})
		return
	}
	if title == "" {
		firstLine := strings.TrimSpace(strings.Split(content, "\n")[0])
		title = clipRunes(firstLine, 28)
		if utf8.RuneCountInString(firstLine) > 28 {
			title += "…"
		}
	}

	clientIP := admin.ClientIP(r)
	now := time.Now()

	// Per-IP feedback anti-spam rate limiting
	if pol.FeedbackIPLimitCount > 0 && clientIP != "" && clientIP != "unknown" {
		winSec := pol.FeedbackIPWindowSeconds
		if winSec < 10 {
			winSec = 600
		}
		windowDur := time.Duration(winSec) * time.Second
		recentCount, earliest, err := dbHandle.CountRecentFeedbackByIP(r.Context(), clientIP, now.Add(-windowDur))
		if err == nil && recentCount >= pol.FeedbackIPLimitCount {
			retrySec := winSec
			if !earliest.IsZero() {
				rem := earliest.Add(windowDur).Sub(now)
				retrySec = int((rem + 999*time.Millisecond) / time.Second)
			}
			if retrySec < 1 {
				retrySec = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retrySec))
			if shouldLog, suppressed := s.store.ShouldAuditRateLimit("fb:" + clientIP); shouldLog {
				s.logAudit(r, audit.CategorySecurity, audit.ActionFeedbackRateLimited, audit.ActorPublic, "feedback", audit.StatusFailed,
					fmt.Sprintf("limit=%d/%ds, suppressed=%d", pol.FeedbackIPLimitCount, winSec, suppressed))
			}
			writeJSON(w, http.StatusTooManyRequests, apiError{
				OK:            false,
				Error:         fmt.Sprintf("当前 IP 提交反馈过于频繁（限每 %d 秒 %d 条），请 %d 秒后再试", winSec, pol.FeedbackIPLimitCount, retrySec),
				ErrorCode:     ErrCodeFeedbackRateLimited,
				Hint:          "您的前序反馈已记录，请稍候片刻再提交新的建议",
				RetryAfterSec: retrySec,
				Details: map[string]any{
					"limit_count":    pol.FeedbackIPLimitCount,
					"window_seconds": winSec,
				},
			})
			return
		}
	}

	idSuffix, err := admin.RandomHex(5)
	if err != nil {
		idSuffix = strconv.FormatInt(now.UnixNano()%1000000000, 16)
	}
	receiptToken, err := admin.RandomHex(16)
	if err != nil {
		receiptToken = strconv.FormatInt(now.UnixNano(), 16)
	}

	item := db.FeedbackItem{
		ID:           "fb_" + idSuffix,
		Category:     category,
		Nickname:     nickname,
		Contact:      contact,
		Title:        title,
		Content:      content,
		Status:       db.FeedbackStatusPending,
		IsPublic:     pol.FeedbackAutoPublic,
		ClientIP:     clientIP,
		ReceiptToken: receiptToken,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := dbHandle.InsertFeedback(r.Context(), item); err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "保存反馈建议失败", "", nil)
		return
	}

	s.logAudit(r, audit.CategoryRelay, audit.ActionFeedbackCreate, audit.ActorPublic, item.ID, audit.StatusSuccess,
		fmt.Sprintf("category=%s, nickname=%s, chars=%d, is_public=%t, has_contact=%t",
			item.Category, item.Nickname, contentRunes, item.IsPublic, item.Contact != ""))

	msg := "感谢您的反馈建议！已成功发布至公开反馈墙"
	if !pol.FeedbackAutoPublic {
		msg = "感谢您的反馈建议！已提交至管理员后台，审核或回复后将公开展示（您可在本机随时查看处理进度）"
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":            true,
		"item":          item.ToPublicView(true),
		"receipt_token": receiptToken,
		"auto_public":   pol.FeedbackAutoPublic,
		"message":       msg,
	})
}

// ---------------- Admin Console Feedback Management APIs ----------------

// GET <adminPath>/api/feedback
func (s *Server) handleAdminListFeedback(w http.ResponseWriter, r *http.Request) {
	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	filter, err := parseFeedbackQueryFilter(r, 20, 200)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, err.Error(), "", nil)
		return
	}

	items, total, err := dbHandle.QueryAdminFeedback(r.Context(), filter)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "查询游客反馈失败: "+err.Error(), "", nil)
		return
	}
	stats, _ := dbHandle.GetFeedbackStats(r.Context(), false)
	pol := s.store.Policy()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                          true,
		"items":                       items,
		"total":                       total,
		"page":                        filter.Page,
		"page_size":                   filter.PageSize,
		"stats":                       stats,
		"feedback_enabled":            pol.FeedbackEnabled,
		"feedback_auto_public":        pol.FeedbackAutoPublic,
		"feedback_max_chars":          pol.FeedbackMaxChars,
		"feedback_ip_limit_count":     pol.FeedbackIPLimitCount,
		"feedback_ip_window_seconds":  pol.FeedbackIPWindowSeconds,
	})
}

// PUT <adminPath>/api/feedback/{id}
func (s *Server) handleAdminUpdateFeedback(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "缺少反馈 ID", "", nil)
		return
	}

	var req struct {
		Status     *string `json:"status"`
		Adopt      *bool   `json:"adopt"`
		IsPublic   *bool   `json:"is_public"`
		AdminReply *string `json:"admin_reply"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}

	if req.AdminReply != nil && utf8.RuneCountInString(strings.TrimSpace(*req.AdminReply)) > maxFeedbackReplyRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("管理员回复长度不能超过 %d 个字符", maxFeedbackReplyRunes), "",
			map[string]any{"field": "admin_reply", "max_chars": maxFeedbackReplyRunes})
		return
	}

	var patch db.FeedbackAdminPatch
	patch.AdminReply = req.AdminReply
	patch.IsPublic = req.IsPublic

	if req.Adopt != nil && *req.Adopt {
		adopted := db.FeedbackStatusAdopted
		patch.Status = &adopted
		if patch.IsPublic == nil {
			pub := true
			patch.IsPublic = &pub
		}
	} else if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if !db.ValidFeedbackStatus(st) {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter,
				"无效的反馈状态（仅支持 pending / replied / adopted / closed）", "", nil)
			return
		}
		patch.Status = &st
		if st == db.FeedbackStatusAdopted && patch.IsPublic == nil {
			pub := true
			patch.IsPublic = &pub
		}
	}

	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	updated, found, err := dbHandle.UpdateFeedbackAdmin(r.Context(), id, patch)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "更新反馈状态失败: "+err.Error(), "", nil)
		return
	}
	if !found {
		writeAPIError(w, http.StatusNotFound, ErrCodeFeedbackNotFound, "该反馈记录不存在或已被删除", "", nil)
		return
	}

	auditAction := audit.ActionFeedbackUpdate
	msg := "反馈状态已更新"
	switch {
	case updated.Status == db.FeedbackStatusAdopted && ((req.Adopt != nil && *req.Adopt) || (req.Status != nil && *req.Status == db.FeedbackStatusAdopted)):
		auditAction = audit.ActionFeedbackAdopt
		msg = "已采纳该游客建议并同步公开标记"
	case req.AdminReply != nil && strings.TrimSpace(*req.AdminReply) != "":
		auditAction = audit.ActionFeedbackReply
		msg = "管理员回复已保存"
	}

	s.logAudit(r, audit.CategoryAdmin, auditAction, audit.ActorAdmin, id, audit.StatusSuccess,
		fmt.Sprintf("status=%s, is_public=%t, has_reply=%t", updated.Status, updated.IsPublic, updated.AdminReply != ""))

	stats, _ := dbHandle.GetFeedbackStats(r.Context(), false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"item":    updated,
		"stats":   stats,
		"message": msg,
	})
}

// DELETE <adminPath>/api/feedback/{id}
func (s *Server) handleAdminDeleteFeedback(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "缺少反馈 ID", "", nil)
		return
	}
	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	deleted, err := dbHandle.DeleteFeedback(r.Context(), id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "删除反馈记录失败: "+err.Error(), "", nil)
		return
	}
	if !deleted {
		writeAPIError(w, http.StatusNotFound, ErrCodeFeedbackNotFound, "该反馈记录不存在或已被删除", "", nil)
		return
	}

	s.logAudit(r, audit.CategoryAdmin, audit.ActionFeedbackDelete, audit.ActorAdmin, id, audit.StatusSuccess, "deleted=true")
	stats, _ := dbHandle.GetFeedbackStats(r.Context(), false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"stats":   stats,
		"message": "已永久删除该条反馈记录",
	})
}

// POST <adminPath>/api/feedback/batch
func (s *Server) handleAdminBatchFeedback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs        []string `json:"ids"`
		Action     string   `json:"action"`
		AdminReply *string  `json:"admin_reply"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	if len(req.IDs) == 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "请至少勾选 1 条需要批量处理的反馈记录", "", nil)
		return
	}
	if len(req.IDs) > 200 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "单次批量处理最多支持 200 条记录", "", nil)
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "adopt", "publish", "hide", "close", "delete":
	default:
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter,
			"无效的批量动作（仅支持 adopt / publish / hide / close / delete）", "", nil)
		return
	}

	if req.AdminReply != nil && utf8.RuneCountInString(strings.TrimSpace(*req.AdminReply)) > maxFeedbackReplyRunes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeFeedbackTooLong,
			fmt.Sprintf("管理员回复长度不能超过 %d 个字符", maxFeedbackReplyRunes), "", nil)
		return
	}

	dbHandle := s.store.Database().Current()
	if dbHandle == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库未就绪", "", nil)
		return
	}

	affected, err := dbHandle.BatchMutateFeedback(r.Context(), req.IDs, action, req.AdminReply)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "批量处理反馈失败: "+err.Error(), "", nil)
		return
	}

	auditAct := audit.ActionFeedbackUpdate
	msg := fmt.Sprintf("已批量处理 %d 条反馈记录", affected)
	switch action {
	case "adopt":
		auditAct = audit.ActionFeedbackAdopt
		msg = fmt.Sprintf("已批量采纳并公开 %d 条游客建议", affected)
	case "publish":
		msg = fmt.Sprintf("已批量设为公开上墙 %d 条反馈", affected)
	case "hide":
		msg = fmt.Sprintf("已批量隐藏 %d 条反馈", affected)
	case "close":
		msg = fmt.Sprintf("已批量归档 %d 条反馈", affected)
	case "delete":
		auditAct = audit.ActionFeedbackDelete
		msg = fmt.Sprintf("已批量永久删除 %d 条反馈记录", affected)
	}

	s.logAudit(r, audit.CategoryAdmin, auditAct, audit.ActorAdmin, "batch_feedback", audit.StatusSuccess,
		fmt.Sprintf("batch=true, action=%s, requested=%d, affected=%d", action, len(req.IDs), affected))

	stats, _ := dbHandle.GetFeedbackStats(r.Context(), false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"action":   action,
		"affected": affected,
		"stats":    stats,
		"message":  msg,
	})
}

// PUT <adminPath>/api/feedback-settings
func (s *Server) handleAdminUpdateFeedbackSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FeedbackEnabled         *bool `json:"feedback_enabled"`
		FeedbackAutoPublic      *bool `json:"feedback_auto_public"`
		FeedbackMaxChars        *int  `json:"feedback_max_chars"`
		FeedbackIPLimitCount    *int  `json:"feedback_ip_limit_count"`
		FeedbackIPWindowSeconds *int  `json:"feedback_ip_window_seconds"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}

	pol := s.store.Policy()
	if req.FeedbackEnabled != nil {
		pol.FeedbackEnabled = *req.FeedbackEnabled
	}
	if req.FeedbackAutoPublic != nil {
		pol.FeedbackAutoPublic = *req.FeedbackAutoPublic
	}
	if req.FeedbackMaxChars != nil {
		pol.FeedbackMaxChars = *req.FeedbackMaxChars
	}
	if req.FeedbackIPLimitCount != nil {
		pol.FeedbackIPLimitCount = *req.FeedbackIPLimitCount
	}
	if req.FeedbackIPWindowSeconds != nil {
		pol.FeedbackIPWindowSeconds = *req.FeedbackIPWindowSeconds
	}

	updated, err := s.store.Admin().UpdatePolicy(pol)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "feedback_settings", "reason=validation_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}

	s.logAudit(r, audit.CategoryAdmin, audit.ActionPolicyUpdate, audit.ActorAdmin, "feedback_settings", audit.StatusSuccess,
		fmt.Sprintf("feedback_enabled=%t, feedback_auto_public=%t, max_chars=%d, ip_limit=%d/%ds",
			updated.FeedbackEnabled, updated.FeedbackAutoPublic, updated.FeedbackMaxChars,
			updated.FeedbackIPLimitCount, updated.FeedbackIPWindowSeconds))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                   true,
		"policy":               updated,
		"feedback_enabled":     updated.FeedbackEnabled,
		"feedback_auto_public": updated.FeedbackAutoPublic,
		"message":              "游客反馈栏目设置已热更新生效",
	})
}
