package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"vitoolbox/internal/db"
)

// MCPTokenPrefix is the leading identifier of generated ViToolbox MCP API keys.
const MCPTokenPrefix = "vtk_"

var (
	ErrMCPTokenNotFound = errors.New("指定的 MCP 访问令牌不存在或已被吊销")
	ErrMCPTokenName     = errors.New("令牌名称不能为空且不能超过 64 个字符")
)

func hashMCPToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func maskMCPTokenPrefix(rawToken string) string {
	if len(rawToken) <= 16 {
		if len(rawToken) <= 6 {
			return MCPTokenPrefix + "****"
		}
		return rawToken[:6] + "..."
	}
	return rawToken[:12] + "..." + rawToken[len(rawToken)-4:]
}

// CreateMCPToken generates a one-time plaintext "vtk_..." API key, persists only its SHA-256 hash
// and masked prefix to the active database, and returns (metadata, rawPlaintextToken, error).
func (m *Manager) CreateMCPToken(ctx context.Context, name string) (db.MCPToken, string, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || utf8.RuneCountInString(cleanName) > 64 {
		return db.MCPToken{}, "", ErrMCPTokenName
	}
	if m == nil || m.dbMgr == nil || m.dbMgr.Current() == nil {
		return db.MCPToken{}, "", errors.New("database not initialized")
	}

	idHex, err := RandomHex(8)
	if err != nil {
		return db.MCPToken{}, "", fmt.Errorf("generate token id: %w", err)
	}
	secretHex, err := RandomHex(24)
	if err != nil {
		return db.MCPToken{}, "", fmt.Errorf("generate token secret: %w", err)
	}
	rawToken := MCPTokenPrefix + secretHex

	m.mu.RLock()
	now := m.nowFn()
	m.mu.RUnlock()

	tok := db.MCPToken{
		ID:          "mtk_" + idHex,
		Name:        cleanName,
		TokenPrefix: maskMCPTokenPrefix(rawToken),
		TokenHash:   hashMCPToken(rawToken),
		CreatedAt:   now,
		LastUsedAt:  nil,
		UseCount:    0,
	}
	if err := m.dbMgr.Current().InsertMCPToken(ctx, tok); err != nil {
		return db.MCPToken{}, "", fmt.Errorf("persist mcp token: %w", err)
	}
	return tok, rawToken, nil
}

// ListMCPTokens returns all persisted MCP tokens (without plaintext or hash).
func (m *Manager) ListMCPTokens(ctx context.Context) ([]db.MCPToken, error) {
	if m == nil || m.dbMgr == nil || m.dbMgr.Current() == nil {
		return []db.MCPToken{}, nil
	}
	return m.dbMgr.Current().ListMCPTokens(ctx)
}

// DeleteMCPToken revokes and deletes the MCP token identified by id, returning its metadata for auditing.
func (m *Manager) DeleteMCPToken(ctx context.Context, id string) (db.MCPToken, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return db.MCPToken{}, ErrMCPTokenNotFound
	}
	if m == nil || m.dbMgr == nil || m.dbMgr.Current() == nil {
		return db.MCPToken{}, errors.New("database not initialized")
	}
	handle := m.dbMgr.Current()
	tok, found, err := handle.GetMCPTokenByID(ctx, cleanID)
	if err != nil {
		return db.MCPToken{}, err
	}
	if !found {
		return db.MCPToken{}, ErrMCPTokenNotFound
	}
	deleted, err := handle.DeleteMCPToken(ctx, cleanID)
	if err != nil {
		return db.MCPToken{}, err
	}
	if !deleted {
		return db.MCPToken{}, ErrMCPTokenNotFound
	}
	return tok, nil
}

// VerifyAndTouchMCPToken validates a raw Bearer/query MCP token against persisted SHA-256 hashes
// and updates last_used_at + use_count when matched.
func (m *Manager) VerifyAndTouchMCPToken(ctx context.Context, rawToken string) (db.MCPToken, bool, error) {
	clean := strings.TrimSpace(rawToken)
	if clean == "" {
		return db.MCPToken{}, false, nil
	}
	if m == nil || m.dbMgr == nil || m.dbMgr.Current() == nil {
		return db.MCPToken{}, false, errors.New("database not initialized")
	}
	handle := m.dbMgr.Current()
	hash := hashMCPToken(clean)
	tok, found, err := handle.GetMCPTokenByHash(ctx, hash)
	if err != nil || !found {
		return db.MCPToken{}, false, err
	}
	m.mu.RLock()
	now := m.nowFn()
	m.mu.RUnlock()
	_, _ = handle.TouchMCPTokenUsage(ctx, tok.ID, now)
	tok.UseCount++
	tok.LastUsedAt = &now
	return tok, true, nil
}

// TouchMCPTokenByID verifies a previously authenticated session token ID still exists (was not revoked)
// and updates its usage counters.
func (m *Manager) TouchMCPTokenByID(ctx context.Context, id string) (db.MCPToken, bool, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return db.MCPToken{}, false, nil
	}
	if m == nil || m.dbMgr == nil || m.dbMgr.Current() == nil {
		return db.MCPToken{}, false, errors.New("database not initialized")
	}
	handle := m.dbMgr.Current()
	tok, found, err := handle.GetMCPTokenByID(ctx, cleanID)
	if err != nil || !found {
		return db.MCPToken{}, false, err
	}
	m.mu.RLock()
	now := m.nowFn()
	m.mu.RUnlock()
	ok, err := handle.TouchMCPTokenUsage(ctx, cleanID, now)
	if err != nil || !ok {
		return db.MCPToken{}, false, err
	}
	tok.UseCount++
	tok.LastUsedAt = &now
	return tok, true, nil
}
