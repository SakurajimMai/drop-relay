package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"vitoolbox/internal/db"
	"vitoolbox/internal/storage"
)

func timeToNanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func timeFromNanos(ns int64) time.Time {
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func relayItemToRow(it *RelayItem) db.RelayItemRow {
	if it == nil {
		return db.RelayItemRow{}
	}
	row := db.RelayItemRow{
		Code:           it.Code,
		Kind:           string(it.Kind),
		StorageType:    string(it.StorageType),
		Title:          it.Title,
		CreatedAt:      timeToNanos(it.CreatedAt),
		ExpiresAt:      timeToNanos(it.ExpiresAt),
		TTLSeconds:     it.TTLSeconds,
		MaxDownloads:   it.MaxDownloads,
		DownloadCount:  it.DownloadCount,
		BurnAfterRead:  it.BurnAfterRead,
		HasPassword:    it.HasPassword,
		PasswordSalt:   it.PasswordSalt,
		PasswordHash:   it.PasswordHash,
		ManageToken:    it.ManageToken,
		TotalSize:      it.TotalSize,
		TextDiskName:   it.TextDiskName,
		Burned:         it.Burned,
		ViewerToken:    it.ViewerToken,
		LeaseExpiresAt: timeToNanos(it.LeaseExpiresAt),
		E2EE:           it.E2EE,
		E2EEMeta:       it.E2EEMeta,
	}
	if len(it.Files) > 0 {
		row.Files = make([]db.RelayFileRow, 0, len(it.Files))
		for i, f := range it.Files {
			row.Files = append(row.Files, db.RelayFileRow{
				FileID:    f.ID,
				Name:      f.Name,
				MimeType:  f.MimeType,
				Size:      f.Size,
				SHA256:    f.SHA256,
				DiskName:  f.DiskName,
				SortOrder: i,
			})
		}
	}
	return row
}

func relayItemFromRow(row db.RelayItemRow) *RelayItem {
	if row.Code == "" {
		return nil
	}
	stType := storage.BackendType(row.StorageType)
	if stType == "" {
		stType = storage.BackendLocal
	}
	it := &RelayItem{
		Code:           row.Code,
		Kind:           Kind(row.Kind),
		StorageType:    stType,
		Title:          row.Title,
		CreatedAt:      timeFromNanos(row.CreatedAt),
		ExpiresAt:      timeFromNanos(row.ExpiresAt),
		TTLSeconds:     row.TTLSeconds,
		MaxDownloads:   row.MaxDownloads,
		DownloadCount:  row.DownloadCount,
		BurnAfterRead:  row.BurnAfterRead,
		HasPassword:    row.HasPassword,
		PasswordSalt:   row.PasswordSalt,
		PasswordHash:   row.PasswordHash,
		ManageToken:    row.ManageToken,
		TotalSize:      row.TotalSize,
		TextDiskName:   row.TextDiskName,
		Burned:         row.Burned,
		ViewerToken:    row.ViewerToken,
		LeaseExpiresAt: timeFromNanos(row.LeaseExpiresAt),
		E2EE:           row.E2EE,
		E2EEMeta:       row.E2EEMeta,
	}
	if len(row.Files) > 0 {
		it.Files = make([]FileEntry, 0, len(row.Files))
		for _, f := range row.Files {
			it.Files = append(it.Files, FileEntry{
				ID:       f.FileID,
				Name:     f.Name,
				MimeType: f.MimeType,
				Size:     f.Size,
				SHA256:   f.SHA256,
				DiskName: f.DiskName,
			})
		}
	}
	return it
}

func fingerprintItem(it *RelayItem) string {
	raw, err := json.Marshal(it)
	if err != nil {
		return fmt.Sprintf("%+v", *it)
	}
	return string(raw)
}

// loadLegacyMetadata reads <DataDir>/metadata.json without modifying or deleting the legacy file.
func (s *Store) loadLegacyMetadata() ([]db.RelayItemRow, int64, bool) {
	raw, err := os.ReadFile(s.metaPath)
	if err != nil || len(raw) == 0 {
		return nil, 0, false
	}
	var ps persistedState
	if err := json.Unmarshal(raw, &ps); err != nil {
		return nil, 0, false
	}
	rows := make([]db.RelayItemRow, 0, len(ps.Items))
	for _, it := range ps.Items {
		if it == nil || it.Code == "" {
			continue
		}
		if it.StorageType == "" {
			it.StorageType = storage.BackendLocal
		}
		rows = append(rows, relayItemToRow(it))
	}
	return rows, ps.TotalProcessed, true
}

// ExportStateToDB writes the complete in-memory relay state to target (used for runtime DB hot switch).
func (s *Store) ExportStateToDB(ctx context.Context, target *db.DB) error {
	if target == nil {
		return fmt.Errorf("target database is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows := make([]db.RelayItemRow, 0, len(s.items))
	fps := make(map[string]string, len(s.items))
	for code, it := range s.items {
		rows = append(rows, relayItemToRow(it))
		fps[code] = fingerprintItem(it)
	}
	if err := target.ReplaceRelayState(ctx, rows, s.totalProcessed); err != nil {
		return err
	}
	s.lastPersisted = fps
	s.lastTotalProcessed = s.totalProcessed
	return nil
}

// SwitchDatabase performs a runtime hot switch to cfg: it opens/migrates the target DB,
// re-persists the current relay state and admin settings, copies recent audit logs, then swaps.
func (s *Store) SwitchDatabase(ctx context.Context, cfg db.Config, adm interface {
	ExportSettingsToDB(context.Context, *db.DB) error
}) error {
	oldDB := s.dbMgr.Current()
	sameDatabase := false
	if oldDB != nil {
		oldCfg := oldDB.Config()
		newCfg := cfg.Normalize()
		if oldCfg.Driver == db.DriverSQLite && newCfg.Driver == db.DriverSQLite {
			oldPath := oldCfg.SQLitePath
			newPath := newCfg.SQLiteFile(db.DefaultSQLitePath(s.dbMgr.DataDir()))
			if abs, err := filepath.Abs(oldPath); err == nil {
				oldPath = abs
			}
			if abs, err := filepath.Abs(newPath); err == nil {
				newPath = abs
			}
			sameDatabase = oldPath != "" && oldPath == newPath
		} else if oldCfg.Driver == db.DriverMySQL && newCfg.Driver == db.DriverMySQL {
			sameDatabase = oldCfg.MySQLDSN() == newCfg.MySQLDSN()
		}
	}
	_, err := s.dbMgr.Switch(ctx, cfg, func(newDB *db.DB) error {
		if adm != nil {
			if err := adm.ExportSettingsToDB(ctx, newDB); err != nil {
				return fmt.Errorf("migrate admin settings: %w", err)
			}
		}
		if oldDB != nil && !sameDatabase {
			if _, err := oldDB.CopyAuditLogsTo(ctx, newDB, 5000); err != nil {
				log.Printf("⚠️ 热切换数据库时复制审计日志失败（忽略）: %v", err)
			}
			if _, err := oldDB.CopyMCPTokensTo(ctx, newDB); err != nil {
				log.Printf("⚠️ 热切换数据库时复制 MCP 访问令牌失败（忽略）: %v", err)
			}
			if _, err := oldDB.CopyFeedbackTo(ctx, newDB); err != nil {
				log.Printf("⚠️ 热切换数据库时复制游客反馈记录失败（忽略）: %v", err)
			}
		}
		if err := s.ExportStateToDB(ctx, newDB); err != nil {
			return fmt.Errorf("migrate relay state: %w", err)
		}
		return nil
	})
	return err
}
