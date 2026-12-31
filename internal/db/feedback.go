package db

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ValidFeedbackCategory reports whether c is a supported feedback category.
func ValidFeedbackCategory(c string) bool {
	switch c {
	case FeedbackCategoryFeature, FeedbackCategoryBug, FeedbackCategoryUX, FeedbackCategoryOther:
		return true
	default:
		return false
	}
}

// ValidFeedbackStatus reports whether s is a supported feedback workflow status.
func ValidFeedbackStatus(s string) bool {
	switch s {
	case FeedbackStatusPending, FeedbackStatusReplied, FeedbackStatusAdopted, FeedbackStatusClosed:
		return true
	default:
		return false
	}
}

const feedbackSelectCols = `id, category, nickname, contact, title, content, status, is_public,
	admin_reply, replied_at, adopted_at, client_ip, receipt_token, created_at, updated_at`

func scanFeedbackItem(scanner interface{ Scan(...any) error }) (FeedbackItem, error) {
	var (
		it         FeedbackItem
		isPub      int64
		repliedMs  int64
		adoptedMs  int64
		createdMs  int64
		updatedMs  int64
	)
	if err := scanner.Scan(
		&it.ID, &it.Category, &it.Nickname, &it.Contact, &it.Title, &it.Content,
		&it.Status, &isPub, &it.AdminReply, &repliedMs, &adoptedMs,
		&it.ClientIP, &it.ReceiptToken, &createdMs, &updatedMs,
	); err != nil {
		return FeedbackItem{}, err
	}
	it.IsPublic = isPub != 0
	it.CreatedAt = time.UnixMilli(createdMs)
	if updatedMs > 0 {
		it.UpdatedAt = time.UnixMilli(updatedMs)
	} else {
		it.UpdatedAt = it.CreatedAt
	}
	if repliedMs > 0 {
		t := time.UnixMilli(repliedMs)
		it.RepliedAt = &t
	}
	if adoptedMs > 0 {
		t := time.UnixMilli(adoptedMs)
		it.AdoptedAt = &t
	}
	return it, nil
}

// InsertFeedback persists a new guest feedback record.
func (d *DB) InsertFeedback(ctx context.Context, it FeedbackItem) error {
	now := it.CreatedAt
	if now.IsZero() {
		now = time.Now()
	}
	updated := it.UpdatedAt
	if updated.IsZero() {
		updated = now
	}
	var repliedMs, adoptedMs int64
	if it.RepliedAt != nil && !it.RepliedAt.IsZero() {
		repliedMs = it.RepliedAt.UnixMilli()
	}
	if it.AdoptedAt != nil && !it.AdoptedAt.IsZero() {
		adoptedMs = it.AdoptedAt.UnixMilli()
	}
	_, err := d.sqlDB.ExecContext(ctx,
		`INSERT INTO feedback_items (`+feedbackSelectCols+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.Category, it.Nickname, it.Contact, it.Title, it.Content,
		it.Status, boolToInt(it.IsPublic), it.AdminReply, repliedMs, adoptedMs,
		it.ClientIP, it.ReceiptToken, now.UnixMilli(), updated.UnixMilli(),
	)
	return err
}

// GetFeedbackByID fetches a single feedback item by ID.
func (d *DB) GetFeedbackByID(ctx context.Context, id string) (FeedbackItem, bool, error) {
	row := d.sqlDB.QueryRowContext(ctx,
		`SELECT `+feedbackSelectCols+` FROM feedback_items WHERE id = ?`, id)
	it, err := scanFeedbackItem(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FeedbackItem{}, false, nil
		}
		return FeedbackItem{}, false, err
	}
	return it, true, nil
}

// CountRecentFeedbackByIP counts how many feedback items clientIP submitted since cutoff.
func (d *DB) CountRecentFeedbackByIP(ctx context.Context, clientIP string, cutoff time.Time) (int, time.Time, error) {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		return 0, time.Time{}, nil
	}
	var count int
	var earliestMs sql.NullInt64
	err := d.sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(1), MIN(created_at) FROM feedback_items WHERE client_ip = ? AND created_at >= ?`,
		ip, cutoff.UnixMilli(),
	).Scan(&count, &earliestMs)
	if err != nil {
		return 0, time.Time{}, err
	}
	var earliest time.Time
	if earliestMs.Valid && earliestMs.Int64 > 0 {
		earliest = time.UnixMilli(earliestMs.Int64)
	}
	return count, earliest, nil
}

func (d *DB) buildFeedbackWhere(f FeedbackFilter, publicOnly bool) (string, []any) {
	var conds []string
	var args []any

	if publicOnly {
		conds = append(conds, "is_public = 1")
	} else {
		switch strings.ToLower(strings.TrimSpace(f.Visibility)) {
		case "public":
			conds = append(conds, "is_public = 1")
		case "hidden":
			conds = append(conds, "is_public = 0")
		}
	}

	if c := strings.ToLower(strings.TrimSpace(f.Category)); c != "" && c != "all" {
		conds = append(conds, "category = ?")
		args = append(args, c)
	}
	if s := strings.ToLower(strings.TrimSpace(f.Status)); s != "" && s != "all" {
		conds = append(conds, "status = ?")
		args = append(args, s)
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		like := "%" + q + "%"
		if publicOnly {
			conds = append(conds, "("+strings.Join([]string{
				d.dialect.LikeExpr("title"),
				d.dialect.LikeExpr("content"),
				d.dialect.LikeExpr("nickname"),
				d.dialect.LikeExpr("admin_reply"),
			}, " OR ")+")")
			args = append(args, like, like, like, like)
		} else {
			conds = append(conds, "("+strings.Join([]string{
				d.dialect.LikeExpr("id"),
				d.dialect.LikeExpr("title"),
				d.dialect.LikeExpr("content"),
				d.dialect.LikeExpr("nickname"),
				d.dialect.LikeExpr("contact"),
				d.dialect.LikeExpr("client_ip"),
				d.dialect.LikeExpr("admin_reply"),
			}, " OR ")+")")
			args = append(args, like, like, like, like, like, like, like)
		}
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// QueryPublicFeedback returns paginated public feedback items (adopted items prioritized or chronological, newest first)
// while omitting all private contact/IP columns.
func (d *DB) QueryPublicFeedback(ctx context.Context, f FeedbackFilter, receiptMap map[string]string) ([]PublicFeedbackView, int64, error) {
	where, args := d.buildFeedbackWhere(f, true)
	var total int64
	if err := d.sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM feedback_items"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	page := f.Page
	if page < 1 {
		page = 1
	}
	size := f.PageSize
	if size <= 0 {
		size = 15
	}
	if size > 100 {
		size = 100
	}
	offset := (page - 1) * size
	queryArgs := append(append([]any{}, args...), size, offset)

	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT `+feedbackSelectCols+` FROM feedback_items`+where+
			` ORDER BY CASE WHEN status = 'adopted' THEN 0 ELSE 1 END ASC, created_at DESC, id DESC LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]PublicFeedbackView, 0)
	for rows.Next() {
		it, err := scanFeedbackItem(rows)
		if err != nil {
			return nil, 0, err
		}
		isMine := false
		if tok, ok := receiptMap[it.ID]; ok && tok != "" && it.ReceiptToken != "" {
			isMine = subtle.ConstantTimeCompare([]byte(tok), []byte(it.ReceiptToken)) == 1
		}
		out = append(out, it.ToPublicView(isMine))
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// QueryFeedbackByReceipts returns the caller's own submitted feedback items verified via id->receiptToken pairs,
// allowing visitors to track admin replies & adoption status even when FeedbackAutoPublic is false (pre-moderation).
func (d *DB) QueryFeedbackByReceipts(ctx context.Context, receiptMap map[string]string) ([]PublicFeedbackView, error) {
	if len(receiptMap) == 0 {
		return []PublicFeedbackView{}, nil
	}
	ids := make([]any, 0, len(receiptMap))
	placeholders := make([]string, 0, len(receiptMap))
	for id := range receiptMap {
		clean := strings.TrimSpace(id)
		if clean == "" || len(clean) > 32 {
			continue
		}
		ids = append(ids, clean)
		placeholders = append(placeholders, "?")
		if len(ids) >= 30 {
			break
		}
	}
	if len(ids) == 0 {
		return []PublicFeedbackView{}, nil
	}

	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT `+feedbackSelectCols+` FROM feedback_items WHERE id IN (`+strings.Join(placeholders, ",")+`) ORDER BY created_at DESC`,
		ids...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PublicFeedbackView, 0, len(ids))
	for rows.Next() {
		it, err := scanFeedbackItem(rows)
		if err != nil {
			return nil, err
		}
		tok := receiptMap[it.ID]
		if tok == "" || it.ReceiptToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(it.ReceiptToken)) != 1 {
			continue
		}
		out = append(out, it.ToPublicView(true))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// QueryAdminFeedback returns paginated full feedback items (including private contact & IP) for administrators.
func (d *DB) QueryAdminFeedback(ctx context.Context, f FeedbackFilter) ([]FeedbackItem, int64, error) {
	where, args := d.buildFeedbackWhere(f, false)
	var total int64
	if err := d.sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM feedback_items"+where, args...).Scan(&total); err != nil {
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
	if size > 200 {
		size = 200
	}
	offset := (page - 1) * size
	queryArgs := append(append([]any{}, args...), size, offset)

	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT `+feedbackSelectCols+` FROM feedback_items`+where+
			` ORDER BY CASE WHEN status = 'pending' THEN 0 ELSE 1 END ASC, created_at DESC, id DESC LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]FeedbackItem, 0)
	for rows.Next() {
		it, err := scanFeedbackItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// GetFeedbackStats computes aggregate counts across statuses and visibility.
func (d *DB) GetFeedbackStats(ctx context.Context, publicOnly bool) (FeedbackStats, error) {
	var st FeedbackStats
	where := ""
	if publicOnly {
		where = " WHERE is_public = 1"
	}
	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT status, is_public, COUNT(1) FROM feedback_items`+where+` GROUP BY status, is_public`)
	if err != nil {
		return st, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			status string
			isPub  int64
			cnt    int64
		)
		if err := rows.Scan(&status, &isPub, &cnt); err != nil {
			return st, err
		}
		st.Total += cnt
		if isPub != 0 {
			st.Public += cnt
		} else {
			st.Hidden += cnt
		}
		switch status {
		case FeedbackStatusPending:
			st.Pending += cnt
		case FeedbackStatusReplied:
			st.Replied += cnt
		case FeedbackStatusAdopted:
			st.Adopted += cnt
		case FeedbackStatusClosed:
			st.Closed += cnt
		}
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	return st, nil
}

// FeedbackAdminPatch specifies admin mutations on a feedback item (reply, adopt, status, visibility).
type FeedbackAdminPatch struct {
	Status     *string
	IsPublic   *bool
	AdminReply *string
}

// UpdateFeedbackAdmin updates reply, adoption, workflow status, and/or public visibility of a feedback item.
func (d *DB) UpdateFeedbackAdmin(ctx context.Context, id string, patch FeedbackAdminPatch) (FeedbackItem, bool, error) {
	cur, ok, err := d.GetFeedbackByID(ctx, id)
	if err != nil || !ok {
		return FeedbackItem{}, ok, err
	}

	now := time.Now()
	if patch.AdminReply != nil {
		reply := strings.TrimSpace(*patch.AdminReply)
		cur.AdminReply = reply
		if reply != "" {
			cur.RepliedAt = &now
			if patch.Status == nil && cur.Status == FeedbackStatusPending {
				cur.Status = FeedbackStatusReplied
			}
		} else {
			cur.RepliedAt = nil
		}
	}

	if patch.Status != nil && ValidFeedbackStatus(*patch.Status) {
		nextStatus := *patch.Status
		if nextStatus == FeedbackStatusAdopted && (cur.AdoptedAt == nil || cur.AdoptedAt.IsZero()) {
			cur.AdoptedAt = &now
		} else if nextStatus != FeedbackStatusAdopted {
			cur.AdoptedAt = nil
		}
		cur.Status = nextStatus
	}

	if patch.IsPublic != nil {
		cur.IsPublic = *patch.IsPublic
	}
	cur.UpdatedAt = now

	var repliedMs, adoptedMs int64
	if cur.RepliedAt != nil && !cur.RepliedAt.IsZero() {
		repliedMs = cur.RepliedAt.UnixMilli()
	}
	if cur.AdoptedAt != nil && !cur.AdoptedAt.IsZero() {
		adoptedMs = cur.AdoptedAt.UnixMilli()
	}

	_, err = d.sqlDB.ExecContext(ctx,
		`UPDATE feedback_items
		 SET status = ?, is_public = ?, admin_reply = ?, replied_at = ?, adopted_at = ?, updated_at = ?
		 WHERE id = ?`,
		cur.Status, boolToInt(cur.IsPublic), cur.AdminReply, repliedMs, adoptedMs, now.UnixMilli(), id,
	)
	if err != nil {
		return FeedbackItem{}, false, err
	}
	return cur, true, nil
}

// DeleteFeedback deletes a single feedback item by ID.
func (d *DB) DeleteFeedback(ctx context.Context, id string) (bool, error) {
	res, err := d.sqlDB.ExecContext(ctx, `DELETE FROM feedback_items WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BatchMutateFeedback performs an atomic batch operation ("adopt", "publish", "hide", "close", or "delete")
// across multiple feedback IDs inside one SQL transaction, optionally attaching a shared admin_reply.
func (d *DB) BatchMutateFeedback(ctx context.Context, ids []string, action string, adminReply *string) (int64, error) {
	cleanIDs := make([]any, 0, len(ids))
	placeholders := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > 32 || seen[id] {
			continue
		}
		seen[id] = true
		cleanIDs = append(cleanIDs, id)
		placeholders = append(placeholders, "?")
	}
	if len(cleanIDs) == 0 {
		return 0, nil
	}

	inClause := strings.Join(placeholders, ",")
	nowMs := time.Now().UnixMilli()

	tx, err := d.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var res sql.Result
	switch action {
	case "delete":
		res, err = tx.ExecContext(ctx, "DELETE FROM feedback_items WHERE id IN ("+inClause+")", cleanIDs...)
	case "adopt":
		if adminReply != nil && strings.TrimSpace(*adminReply) != "" {
			args := append([]any{FeedbackStatusAdopted, strings.TrimSpace(*adminReply), nowMs, nowMs, nowMs}, cleanIDs...)
			res, err = tx.ExecContext(ctx,
				"UPDATE feedback_items SET status = ?, is_public = 1, admin_reply = ?, replied_at = ?, adopted_at = ?, updated_at = ? WHERE id IN ("+inClause+")",
				args...)
		} else {
			args := append([]any{FeedbackStatusAdopted, nowMs, nowMs}, cleanIDs...)
			res, err = tx.ExecContext(ctx,
				"UPDATE feedback_items SET status = ?, is_public = 1, adopted_at = CASE WHEN adopted_at > 0 THEN adopted_at ELSE ? END, updated_at = ? WHERE id IN ("+inClause+")",
				args...)
		}
	case "publish":
		args := append([]any{nowMs}, cleanIDs...)
		res, err = tx.ExecContext(ctx, "UPDATE feedback_items SET is_public = 1, updated_at = ? WHERE id IN ("+inClause+")", args...)
	case "hide":
		args := append([]any{nowMs}, cleanIDs...)
		res, err = tx.ExecContext(ctx, "UPDATE feedback_items SET is_public = 0, updated_at = ? WHERE id IN ("+inClause+")", args...)
	case "close":
		args := append([]any{FeedbackStatusClosed, nowMs}, cleanIDs...)
		res, err = tx.ExecContext(ctx, "UPDATE feedback_items SET status = ?, updated_at = ? WHERE id IN ("+inClause+")", args...)
	default:
		return 0, fmt.Errorf("不支持的批量操作类型: %s", action)
	}
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}

// CopyFeedbackTo copies all feedback records from d into dst during runtime database hot-switching.
func (d *DB) CopyFeedbackTo(ctx context.Context, dst *DB) (int, error) {
	if dst == nil {
		return 0, fmt.Errorf("destination database is nil")
	}
	rows, err := d.sqlDB.QueryContext(ctx,
		`SELECT `+feedbackSelectCols+` FROM feedback_items ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	items := make([]FeedbackItem, 0)
	for rows.Next() {
		it, err := scanFeedbackItem(rows)
		if err != nil {
			return 0, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}

	tx, err := dst.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM feedback_items"); err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO feedback_items (`+feedbackSelectCols+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	copied := 0
	for _, it := range items {
		var repliedMs, adoptedMs int64
		if it.RepliedAt != nil && !it.RepliedAt.IsZero() {
			repliedMs = it.RepliedAt.UnixMilli()
		}
		if it.AdoptedAt != nil && !it.AdoptedAt.IsZero() {
			adoptedMs = it.AdoptedAt.UnixMilli()
		}
		if _, err := stmt.ExecContext(ctx,
			it.ID, it.Category, it.Nickname, it.Contact, it.Title, it.Content,
			it.Status, boolToInt(it.IsPublic), it.AdminReply, repliedMs, adoptedMs,
			it.ClientIP, it.ReceiptToken, it.CreatedAt.UnixMilli(), it.UpdatedAt.UnixMilli(),
		); err != nil {
			return copied, err
		}
		copied++
	}
	if err := tx.Commit(); err != nil {
		return copied, err
	}
	return copied, nil
}
