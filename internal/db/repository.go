package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ---------------- Admin KV settings ----------------

// GetKV returns the value stored under key.
func (d *DB) GetKV(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := d.sqlDB.QueryRowContext(ctx, "SELECT v FROM admin_kv_settings WHERE k = ?", key).Scan(&v)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return v, true, nil
}

// SetKV upserts a single key/value setting.
func (d *DB) SetKV(ctx context.Context, key, value string) error {
	_, err := d.sqlDB.ExecContext(ctx, d.dialect.KVUpsertSQL(), key, value, time.Now().UnixMilli())
	return err
}

// SetKVMany upserts all entries in kv inside one transaction.
func (d *DB) SetKVMany(ctx context.Context, kv map[string]string) error {
	if len(kv) == 0 {
		return nil
	}
	tx, err := d.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, d.dialect.KVUpsertSQL())
	if err != nil {
		return err
	}
	defer stmt.Close()
	nowMs := time.Now().UnixMilli()
	for k, v := range kv {
		if _, err := stmt.ExecContext(ctx, k, v, nowMs); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteKV removes one key/value setting.
func (d *DB) DeleteKV(ctx context.Context, key string) error {
	_, err := d.sqlDB.ExecContext(ctx, "DELETE FROM admin_kv_settings WHERE k = ?", key)
	return err
}

// AllKV returns all key/value settings.
func (d *DB) AllKV(ctx context.Context) (map[string]string, error) {
	rows, err := d.sqlDB.QueryContext(ctx, "SELECT k, v FROM admin_kv_settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------- Relay items & files ----------------

// LoadRelayItems loads all persisted relay items with their file entries, plus the total processed counter.
func (d *DB) LoadRelayItems(ctx context.Context) ([]RelayItemRow, int64, error) {
	items := make([]RelayItemRow, 0)
	rows, err := d.sqlDB.QueryContext(ctx, `SELECT code, kind, storage_type, title, created_at, expires_at,
		ttl_seconds, max_downloads, download_count, burn_after_read, has_password,
		password_salt, password_hash, manage_token, total_size, text_disk_name,
		burned, viewer_token, lease_expires_at, e2ee, COALESCE(e2ee_meta, '')
		FROM relay_items ORDER BY created_at ASC, code ASC`)
	if err != nil {
		return nil, 0, err
	}
	indexByCode := make(map[string]int)
	for rows.Next() {
		var (
			item                               RelayItemRow
			burnAfterRead, hasPwd, burned, e2e int64
		)
		if err := rows.Scan(
			&item.Code, &item.Kind, &item.StorageType, &item.Title,
			&item.CreatedAt, &item.ExpiresAt, &item.TTLSeconds, &item.MaxDownloads,
			&item.DownloadCount, &burnAfterRead, &hasPwd,
			&item.PasswordSalt, &item.PasswordHash, &item.ManageToken,
			&item.TotalSize, &item.TextDiskName, &burned, &item.ViewerToken,
			&item.LeaseExpiresAt, &e2e, &item.E2EEMeta,
		); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		item.BurnAfterRead = burnAfterRead != 0
		item.HasPassword = hasPwd != 0
		item.Burned = burned != 0
		item.E2EE = e2e != 0
		indexByCode[item.Code] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	_ = rows.Close()

	fileRows, err := d.sqlDB.QueryContext(ctx, `SELECT code, file_id, name, mime_type, size, sha256, disk_name, sort_order
		FROM relay_files ORDER BY code ASC, sort_order ASC, id ASC`)
	if err != nil {
		return nil, 0, err
	}
	for fileRows.Next() {
		var (
			code string
			f    RelayFileRow
		)
		if err := fileRows.Scan(&code, &f.FileID, &f.Name, &f.MimeType, &f.Size, &f.SHA256, &f.DiskName, &f.SortOrder); err != nil {
			_ = fileRows.Close()
			return nil, 0, err
		}
		if idx, ok := indexByCode[code]; ok {
			items[idx].Files = append(items[idx].Files, f)
		}
	}
	if err := fileRows.Err(); err != nil {
		_ = fileRows.Close()
		return nil, 0, err
	}
	_ = fileRows.Close()

	var totalProcessed int64
	if raw, ok, err := d.GetKV(ctx, KVTotalProcessed); err == nil && ok {
		if parsed, perr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); perr == nil {
			totalProcessed = parsed
		}
	}
	return items, totalProcessed, nil
}

// SyncRelayState applies incremental relay item upserts, deletes and optional total-processed counter in one transaction.
func (d *DB) SyncRelayState(ctx context.Context, upserts []RelayItemRow, deletes []string, totalProcessed *int64) error {
	if len(upserts) == 0 && len(deletes) == 0 && totalProcessed == nil {
		return nil
	}
	tx, err := d.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, code := range deletes {
		if _, err := tx.ExecContext(ctx, "DELETE FROM relay_files WHERE code = ?", code); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM relay_items WHERE code = ?", code); err != nil {
			return err
		}
	}

	itemStmt, err := tx.PrepareContext(ctx, d.dialect.RelayItemUpsertSQL())
	if err != nil {
		return err
	}
	defer itemStmt.Close()
	fileDelStmt, err := tx.PrepareContext(ctx, "DELETE FROM relay_files WHERE code = ?")
	if err != nil {
		return err
	}
	defer fileDelStmt.Close()
	fileInsStmt, err := tx.PrepareContext(ctx, "INSERT INTO relay_files (code, file_id, name, mime_type, size, sha256, disk_name, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer fileInsStmt.Close()

	nowMs := time.Now().UnixMilli()
	for _, row := range upserts {
		if _, err := itemStmt.ExecContext(ctx,
			row.Code, row.Kind, row.StorageType, row.Title,
			row.CreatedAt, row.ExpiresAt, row.TTLSeconds, row.MaxDownloads, row.DownloadCount,
			boolToInt(row.BurnAfterRead), boolToInt(row.HasPassword),
			row.PasswordSalt, row.PasswordHash, row.ManageToken,
			row.TotalSize, row.TextDiskName, boolToInt(row.Burned), row.ViewerToken,
			row.LeaseExpiresAt, boolToInt(row.E2EE), row.E2EEMeta, nowMs,
		); err != nil {
			return err
		}
		if _, err := fileDelStmt.ExecContext(ctx, row.Code); err != nil {
			return err
		}
		for i, f := range row.Files {
			order := i
			if f.SortOrder != 0 {
				order = f.SortOrder
			}
			if _, err := fileInsStmt.ExecContext(ctx, row.Code, f.FileID, f.Name, f.MimeType, f.Size, f.SHA256, f.DiskName, order); err != nil {
				return err
			}
		}
	}

	if totalProcessed != nil {
		if _, err := tx.ExecContext(ctx, d.dialect.KVUpsertSQL(), KVTotalProcessed, strconv.FormatInt(*totalProcessed, 10), nowMs); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReplaceRelayState replaces the complete relay items/files state in one transaction.
func (d *DB) ReplaceRelayState(ctx context.Context, items []RelayItemRow, totalProcessed int64) error {
	tx, err := d.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM relay_files"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM relay_items"); err != nil {
		return err
	}
	itemStmt, err := tx.PrepareContext(ctx, d.dialect.RelayItemUpsertSQL())
	if err != nil {
		return err
	}
	defer itemStmt.Close()
	fileInsStmt, err := tx.PrepareContext(ctx, "INSERT INTO relay_files (code, file_id, name, mime_type, size, sha256, disk_name, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer fileInsStmt.Close()

	nowMs := time.Now().UnixMilli()
	for _, row := range items {
		if _, err := itemStmt.ExecContext(ctx,
			row.Code, row.Kind, row.StorageType, row.Title,
			row.CreatedAt, row.ExpiresAt, row.TTLSeconds, row.MaxDownloads, row.DownloadCount,
			boolToInt(row.BurnAfterRead), boolToInt(row.HasPassword),
			row.PasswordSalt, row.PasswordHash, row.ManageToken,
			row.TotalSize, row.TextDiskName, boolToInt(row.Burned), row.ViewerToken,
			row.LeaseExpiresAt, boolToInt(row.E2EE), row.E2EEMeta, nowMs,
		); err != nil {
			return err
		}
		for i, f := range row.Files {
			order := i
			if f.SortOrder != 0 {
				order = f.SortOrder
			}
			if _, err := fileInsStmt.ExecContext(ctx, row.Code, f.FileID, f.Name, f.MimeType, f.Size, f.SHA256, f.DiskName, order); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, d.dialect.KVUpsertSQL(), KVTotalProcessed, strconv.FormatInt(totalProcessed, 10), nowMs); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------- Audit logs ----------------

// InsertAuditLog appends one audit record and returns its generated ID.
func (d *DB) InsertAuditLog(ctx context.Context, entry AuditLog) (int64, error) {
	createdAt := entry.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	res, err := d.sqlDB.ExecContext(ctx,
		`INSERT INTO audit_logs (created_at, category, action, actor, ip, target, status, detail)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		createdAt.UnixMilli(), entry.Category, entry.Action, entry.Actor, entry.IP, entry.Target, entry.Status, entry.Detail,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) buildAuditWhere(f AuditFilter) (string, []any) {
	var conds []string
	var args []any
	if c := strings.TrimSpace(f.Category); c != "" {
		conds = append(conds, "category = ?")
		args = append(args, c)
	}
	if a := strings.TrimSpace(f.Action); a != "" {
		conds = append(conds, "action = ?")
		args = append(args, a)
	}
	if a := strings.TrimSpace(f.Actor); a != "" {
		conds = append(conds, "actor = ?")
		args = append(args, a)
	}
	if s := strings.TrimSpace(f.Status); s != "" {
		conds = append(conds, "status = ?")
		args = append(args, s)
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		like := "%" + q + "%"
		conds = append(conds, "("+strings.Join([]string{
			d.dialect.LikeExpr("ip"),
			d.dialect.LikeExpr("target"),
			d.dialect.LikeExpr("detail"),
			d.dialect.LikeExpr("action"),
			d.dialect.LikeExpr("actor"),
		}, " OR ")+")")
		args = append(args, like, like, like, like, like)
	}
	if !f.Since.IsZero() {
		conds = append(conds, "created_at >= ?")
		args = append(args, f.Since.UnixMilli())
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func scanAuditLog(scanner interface{ Scan(...any) error }) (AuditLog, error) {
	var (
		entry     AuditLog
		createdMs int64
	)
	if err := scanner.Scan(&entry.ID, &createdMs, &entry.Category, &entry.Action, &entry.Actor, &entry.IP, &entry.Target, &entry.Status, &entry.Detail); err != nil {
		return AuditLog{}, err
	}
	entry.CreatedAt = time.UnixMilli(createdMs)
	return entry, nil
}

// QueryAuditLogs returns one page of audit logs matching f plus the total match count.
func (d *DB) QueryAuditLogs(ctx context.Context, f AuditFilter) ([]AuditLog, int64, error) {
	where, args := d.buildAuditWhere(f)
	var total int64
	if err := d.sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM audit_logs"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	size := f.PageSize
	if size <= 0 {
		size = 20
	}
	if size > 500 {
		size = 500
	}
	offset := (page - 1) * size
	queryArgs := append(append([]any{}, args...), size, offset)
	rows, err := d.sqlDB.QueryContext(ctx,
		"SELECT id, created_at, category, action, actor, ip, target, status, detail FROM audit_logs"+where+
			" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?", queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]AuditLog, 0)
	for rows.Next() {
		entry, err := scanAuditLog(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// QueryAuditLogsLimit returns up to limit audit logs matching f (newest first).
func (d *DB) QueryAuditLogsLimit(ctx context.Context, f AuditFilter, limit int) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 1000
	}
	if limit > 50000 {
		limit = 50000
	}
	where, args := d.buildAuditWhere(f)
	queryArgs := append(append([]any{}, args...), limit)
	rows, err := d.sqlDB.QueryContext(ctx,
		"SELECT id, created_at, category, action, actor, ip, target, status, detail FROM audit_logs"+where+
			" ORDER BY created_at DESC, id DESC LIMIT ?", queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AuditLog, 0)
	for rows.Next() {
		entry, err := scanAuditLog(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// DeleteAuditLogsBefore deletes audit logs older than cutoff.
func (d *DB) DeleteAuditLogsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := d.sqlDB.ExecContext(ctx, "DELETE FROM audit_logs WHERE created_at < ?", cutoff.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteAllAuditLogs deletes every audit log row.
func (d *DB) DeleteAllAuditLogs(ctx context.Context) (int64, error) {
	res, err := d.sqlDB.ExecContext(ctx, "DELETE FROM audit_logs")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TrimAuditLogs enforces retention by age (retentionDays > 0) and by max row count (maxEntries > 0).
func (d *DB) TrimAuditLogs(ctx context.Context, retentionDays, maxEntries int) (int64, error) {
	var deleted int64
	if retentionDays > 0 {
		cutoff := time.Now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
		n, err := d.DeleteAuditLogsBefore(ctx, cutoff)
		if err != nil {
			return deleted, err
		}
		deleted += n
	}
	if maxEntries > 0 {
		var count int64
		if err := d.sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM audit_logs").Scan(&count); err != nil {
			return deleted, err
		}
		if count > int64(maxEntries) {
			var thresholdCreated, thresholdID int64
			err := d.sqlDB.QueryRowContext(ctx,
				"SELECT created_at, id FROM audit_logs ORDER BY created_at DESC, id DESC LIMIT 1 OFFSET ?",
				maxEntries-1,
			).Scan(&thresholdCreated, &thresholdID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return deleted, nil
				}
				return deleted, err
			}
			res, err := d.sqlDB.ExecContext(ctx,
				"DELETE FROM audit_logs WHERE created_at < ? OR (created_at = ? AND id < ?)",
				thresholdCreated, thresholdCreated, thresholdID,
			)
			if err != nil {
				return deleted, err
			}
			n, _ := res.RowsAffected()
			deleted += n
		}
	}
	return deleted, nil
}

// CopyAuditLogsTo copies up to limit most recent audit logs from d into dst (used during hot DB switch).
func (d *DB) CopyAuditLogsTo(ctx context.Context, dst *DB, limit int) (int, error) {
	if dst == nil {
		return 0, fmt.Errorf("destination database is nil")
	}
	if limit <= 0 {
		limit = 5000
	}
	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT created_at, category, action, actor, ip, target, status, detail
		 FROM audit_logs ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	entries := make([]AuditLog, 0)
	for rows.Next() {
		var (
			entry     AuditLog
			createdMs int64
		)
		if err := rows.Scan(&createdMs, &entry.Category, &entry.Action, &entry.Actor, &entry.IP, &entry.Target, &entry.Status, &entry.Detail); err != nil {
			return 0, err
		}
		entry.CreatedAt = time.UnixMilli(createdMs)
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	// Insert oldest first so auto-increment IDs preserve chronological order.
	tx, err := dst.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO audit_logs (created_at, category, action, actor, ip, target, status, detail)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	copied := 0
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if _, err := stmt.ExecContext(ctx, e.CreatedAt.UnixMilli(), e.Category, e.Action, e.Actor, e.IP, e.Target, e.Status, e.Detail); err != nil {
			return copied, err
		}
		copied++
	}
	if err := tx.Commit(); err != nil {
		return copied, err
	}
	return copied, nil
}

// ---------------- MCP access tokens ----------------

func scanMCPToken(scanner interface{ Scan(...any) error }) (MCPToken, error) {
	var (
		tok        MCPToken
		createdMs  int64
		lastUsedMs int64
	)
	if err := scanner.Scan(&tok.ID, &tok.Name, &tok.TokenPrefix, &tok.TokenHash, &createdMs, &lastUsedMs, &tok.UseCount); err != nil {
		return MCPToken{}, err
	}
	tok.CreatedAt = time.UnixMilli(createdMs)
	if lastUsedMs > 0 {
		t := time.UnixMilli(lastUsedMs)
		tok.LastUsedAt = &t
	}
	return tok, nil
}

// InsertMCPToken stores a new MCP token metadata & hash record.
func (d *DB) InsertMCPToken(ctx context.Context, tok MCPToken) error {
	createdAt := tok.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	var lastUsedMs int64
	if tok.LastUsedAt != nil && !tok.LastUsedAt.IsZero() {
		lastUsedMs = tok.LastUsedAt.UnixMilli()
	}
	_, err := d.sqlDB.ExecContext(ctx,
		`INSERT INTO mcp_tokens (id, name, token_prefix, token_hash, created_at, last_used_at, use_count)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		tok.ID, tok.Name, tok.TokenPrefix, tok.TokenHash, createdAt.UnixMilli(), lastUsedMs, tok.UseCount,
	)
	return err
}

// ListMCPTokens returns all created MCP tokens sorted newest first.
func (d *DB) ListMCPTokens(ctx context.Context) ([]MCPToken, error) {
	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT id, name, token_prefix, token_hash, created_at, last_used_at, use_count
		 FROM mcp_tokens ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MCPToken, 0)
	for rows.Next() {
		tok, err := scanMCPToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, tok)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetMCPTokenByID fetches one MCP token by its primary ID.
func (d *DB) GetMCPTokenByID(ctx context.Context, id string) (MCPToken, bool, error) {
	row := d.sqlDB.QueryRowContext(ctx,
		`SELECT id, name, token_prefix, token_hash, created_at, last_used_at, use_count
		 FROM mcp_tokens WHERE id = ?`, id)
	tok, err := scanMCPToken(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MCPToken{}, false, nil
		}
		return MCPToken{}, false, err
	}
	return tok, true, nil
}

// GetMCPTokenByHash fetches one MCP token by its SHA-256 hex digest.
func (d *DB) GetMCPTokenByHash(ctx context.Context, tokenHash string) (MCPToken, bool, error) {
	row := d.sqlDB.QueryRowContext(ctx,
		`SELECT id, name, token_prefix, token_hash, created_at, last_used_at, use_count
		 FROM mcp_tokens WHERE token_hash = ?`, tokenHash)
	tok, err := scanMCPToken(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MCPToken{}, false, nil
		}
		return MCPToken{}, false, err
	}
	return tok, true, nil
}

// TouchMCPTokenUsage increments use_count and updates last_used_at for token id.
func (d *DB) TouchMCPTokenUsage(ctx context.Context, id string, usedAt time.Time) (bool, error) {
	if usedAt.IsZero() {
		usedAt = time.Now()
	}
	res, err := d.sqlDB.ExecContext(ctx,
		`UPDATE mcp_tokens SET last_used_at = ?, use_count = use_count + 1 WHERE id = ?`,
		usedAt.UnixMilli(), id,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DeleteMCPToken removes one MCP token by id and reports whether a row was deleted.
func (d *DB) DeleteMCPToken(ctx context.Context, id string) (bool, error) {
	res, err := d.sqlDB.ExecContext(ctx, `DELETE FROM mcp_tokens WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CopyMCPTokensTo copies MCP tokens from d into dst (used during runtime hot DB switch).
func (d *DB) CopyMCPTokensTo(ctx context.Context, dst *DB) (int, error) {
	if dst == nil {
		return 0, fmt.Errorf("destination database is nil")
	}
	tokens, err := d.ListMCPTokens(ctx)
	if err != nil {
		return 0, err
	}
	if len(tokens) == 0 {
		return 0, nil
	}
	tx, err := dst.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "DELETE FROM mcp_tokens"); err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO mcp_tokens (id, name, token_prefix, token_hash, created_at, last_used_at, use_count)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	copied := 0
	for _, tok := range tokens {
		var lastMs int64
		if tok.LastUsedAt != nil && !tok.LastUsedAt.IsZero() {
			lastMs = tok.LastUsedAt.UnixMilli()
		}
		if _, err := stmt.ExecContext(ctx, tok.ID, tok.Name, tok.TokenPrefix, tok.TokenHash, tok.CreatedAt.UnixMilli(), lastMs, tok.UseCount); err != nil {
			return copied, err
		}
		copied++
	}
	if err := tx.Commit(); err != nil {
		return copied, err
	}
	return copied, nil
}
