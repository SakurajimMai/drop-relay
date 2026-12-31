package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
)

// GET /api/admin/mcp/tokens
func (s *Server) handleAdminListMCPTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.store.Admin().ListMCPTokens(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "加载 MCP 访问令牌失败: "+err.Error(), "", nil)
		return
	}
	pol := s.store.Policy()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"tokens":            tokens,
		"mcp_enabled":       pol.MCPEnabled,
		"mcp_require_token": pol.MCPRequireToken,
	})
}

// POST /api/admin/mcp/tokens
func (s *Server) handleAdminCreateMCPToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionMCPTokenCreate, audit.ActorAdmin, "mcp_tokens", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}

	tok, rawToken, err := s.store.Admin().CreateMCPToken(r.Context(), req.Name)
	if err != nil {
		s.logAuditError(r, audit.CategorySecurity, audit.ActionMCPTokenCreate, audit.ActorAdmin, "mcp_tokens", "reason=create_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}

	s.logAudit(r, audit.CategorySecurity, audit.ActionMCPTokenCreate, audit.ActorAdmin, tok.ID, audit.StatusSuccess,
		fmt.Sprintf("name=%s, prefix=%s", tok.Name, tok.TokenPrefix))

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":      true,
		"token":   rawToken,
		"item":    tok,
		"message": "MCP 访问令牌已生成，请立即复制保存（明文仅展示一次）",
	})
}

// DELETE /api/admin/mcp/tokens/{id}
func (s *Server) handleAdminDeleteMCPToken(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "缺少令牌 ID", "", nil)
		return
	}

	deletedTok, err := s.store.Admin().DeleteMCPToken(r.Context(), id)
	if err != nil {
		if errors.Is(err, admin.ErrMCPTokenNotFound) {
			s.logAudit(r, audit.CategorySecurity, audit.ActionMCPTokenDelete, audit.ActorAdmin, id, audit.StatusFailed, "reason=not_found")
			writeAPIError(w, http.StatusNotFound, ErrCodeNotFound, err.Error(), "", nil)
			return
		}
		s.logAuditError(r, audit.CategorySecurity, audit.ActionMCPTokenDelete, audit.ActorAdmin, id, "reason=delete_failed", err)
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "吊销令牌失败: "+err.Error(), "", nil)
		return
	}

	s.logAudit(r, audit.CategorySecurity, audit.ActionMCPTokenDelete, audit.ActorAdmin, deletedTok.ID, audit.StatusSuccess,
		fmt.Sprintf("name=%s, prefix=%s, use_count=%d", deletedTok.Name, deletedTok.TokenPrefix, deletedTok.UseCount))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": fmt.Sprintf("MCP 访问令牌「%s」已吊销并永久删除", deletedTok.Name),
	})
}

// PUT /api/admin/mcp/settings
func (s *Server) handleAdminUpdateMCPSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MCPEnabled      *bool `json:"mcp_enabled"`
		MCPRequireToken *bool `json:"mcp_require_token"`
	}
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionMCPSettingsUpdate, audit.ActorAdmin, "mcp", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}

	pol := s.store.Policy()
	if req.MCPEnabled != nil {
		pol.MCPEnabled = *req.MCPEnabled
	}
	if req.MCPRequireToken != nil {
		pol.MCPRequireToken = *req.MCPRequireToken
	}

	updated, err := s.store.Admin().UpdatePolicy(pol)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionMCPSettingsUpdate, audit.ActorAdmin, "mcp", "reason=validation_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}

	s.logAudit(r, audit.CategoryAdmin, audit.ActionMCPSettingsUpdate, audit.ActorAdmin, "mcp", audit.StatusSuccess,
		fmt.Sprintf("mcp_enabled=%t, mcp_require_token=%t", updated.MCPEnabled, updated.MCPRequireToken))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"policy":            updated,
		"mcp_enabled":       updated.MCPEnabled,
		"mcp_require_token": updated.MCPRequireToken,
		"message":           "MCP 服务与鉴权策略已更新并立即生效",
	})
}
