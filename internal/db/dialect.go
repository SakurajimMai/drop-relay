package db

import (
	"fmt"
	"strings"
)

// IndexDef describes a secondary index created during schema migration.
type IndexDef struct {
	Name    string
	Table   string
	Columns string
	Unique  bool
}

// Dialect abstracts SQL syntax differences between SQLite and MySQL 8.0+.
type Dialect interface {
	Name() string
	Placeholder(n int) string
	Rebind(query string) string
	AutoIncrementPK() string
	KVUpsertSQL() string
	RelayItemUpsertSQL() string
	LimitOffsetSQL(limit, offset int) string
	SchemaStatements() []string
	MigrationsTableSQL() string
	IndexDefinitions() []IndexDef
	HasIndexQuery() string
	HasIndexArgs(table, index string) []any
	HasColumnQuery() string
	HasColumnArgs(table, column string) []any
	AddRelayE2EEColumnSQL(column string) string
	VersionQuery() string
	LikeExpr(column string) string
	BoolInt(v bool) int
}

// DialectFor returns the SQL dialect implementation for driver ("sqlite" or "mysql").
func DialectFor(driver string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", DriverSQLite:
		return sqliteDialect{}, nil
	case DriverMySQL:
		return mysqlDialect{}, nil
	default:
		return nil, fmt.Errorf("不支持的数据库驱动: %s（仅支持 sqlite / mysql）", driver)
	}
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ---------------- SQLite dialect ----------------

type sqliteDialect struct{}

func (sqliteDialect) Name() string        { return DriverSQLite }
func (sqliteDialect) Placeholder(int) string { return "?" }
func (sqliteDialect) Rebind(query string) string {
	return query
}
func (sqliteDialect) AutoIncrementPK() string { return "INTEGER PRIMARY KEY AUTOINCREMENT" }
func (sqliteDialect) KVUpsertSQL() string {
	return "INSERT INTO admin_kv_settings (k, v, updated_at) VALUES (?, ?, ?) " +
		"ON CONFLICT(k) DO UPDATE SET v = excluded.v, updated_at = excluded.updated_at"
}
func (sqliteDialect) RelayItemUpsertSQL() string {
	return "INSERT INTO relay_items (" + relayItemColumns + ") VALUES (" + relayItemPlaceholders + ") " +
		"ON CONFLICT(code) DO UPDATE SET " + relayItemUpdateSQLite
}
func (sqliteDialect) LimitOffsetSQL(int, int) string { return "LIMIT ? OFFSET ?" }
func (sqliteDialect) MigrationsTableSQL() string {
	return "CREATE TABLE IF NOT EXISTS schema_migrations (" +
		"version INTEGER PRIMARY KEY, " +
		"name TEXT NOT NULL, " +
		"applied_at INTEGER NOT NULL DEFAULT 0)"
}
func (sqliteDialect) SchemaStatements() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS relay_items (
			code TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			storage_type TEXT NOT NULL DEFAULT 'local',
			title TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			ttl_seconds INTEGER NOT NULL DEFAULT 0,
			max_downloads INTEGER NOT NULL DEFAULT 0,
			download_count INTEGER NOT NULL DEFAULT 0,
			burn_after_read INTEGER NOT NULL DEFAULT 0,
			has_password INTEGER NOT NULL DEFAULT 0,
			password_salt TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL DEFAULT '',
			manage_token TEXT NOT NULL DEFAULT '',
			total_size INTEGER NOT NULL DEFAULT 0,
			text_disk_name TEXT NOT NULL DEFAULT '',
			burned INTEGER NOT NULL DEFAULT 0,
			viewer_token TEXT NOT NULL DEFAULT '',
			lease_expires_at INTEGER NOT NULL DEFAULT 0,
			e2ee INTEGER NOT NULL DEFAULT 0,
			e2ee_meta TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS relay_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL,
			file_id TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			mime_type TEXT NOT NULL DEFAULT '',
			size INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			disk_name TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			FOREIGN KEY (code) REFERENCES relay_items(code) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS admin_kv_settings (
			k TEXT PRIMARY KEY,
			v TEXT NOT NULL,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			created_at INTEGER NOT NULL,
			category TEXT NOT NULL,
			action TEXT NOT NULL,
			actor TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'success',
			detail TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS mcp_tokens (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			token_prefix TEXT NOT NULL DEFAULT '',
			token_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			last_used_at INTEGER NOT NULL DEFAULT 0,
			use_count INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS feedback_items (
			id TEXT PRIMARY KEY,
			category TEXT NOT NULL DEFAULT 'feature',
			nickname TEXT NOT NULL DEFAULT '',
			contact TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			is_public INTEGER NOT NULL DEFAULT 1,
			admin_reply TEXT NOT NULL DEFAULT '',
			replied_at INTEGER NOT NULL DEFAULT 0,
			adopted_at INTEGER NOT NULL DEFAULT 0,
			client_ip TEXT NOT NULL DEFAULT '',
			receipt_token TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
	}
}
func (sqliteDialect) IndexDefinitions() []IndexDef {
	return []IndexDef{
		{Name: "idx_relay_items_expires_at", Table: "relay_items", Columns: "expires_at"},
		{Name: "idx_relay_items_kind_created_at", Table: "relay_items", Columns: "kind, created_at"},
		{Name: "idx_relay_items_storage_type", Table: "relay_items", Columns: "storage_type"},
		{Name: "idx_relay_items_burned_lease", Table: "relay_items", Columns: "burned, lease_expires_at"},
		{Name: "uq_relay_files_code_file", Table: "relay_files", Columns: "code, file_id", Unique: true},
		{Name: "idx_relay_files_code_sort", Table: "relay_files", Columns: "code, sort_order"},
		{Name: "idx_audit_logs_created_at", Table: "audit_logs", Columns: "created_at"},
		{Name: "idx_audit_logs_category_created_at", Table: "audit_logs", Columns: "category, created_at"},
		{Name: "idx_audit_logs_action_created_at", Table: "audit_logs", Columns: "action, created_at"},
		{Name: "idx_audit_logs_status_created_at", Table: "audit_logs", Columns: "status, created_at"},
		{Name: "uq_mcp_tokens_hash", Table: "mcp_tokens", Columns: "token_hash", Unique: true},
		{Name: "idx_mcp_tokens_created_at", Table: "mcp_tokens", Columns: "created_at"},
		{Name: "idx_feedback_created_at", Table: "feedback_items", Columns: "created_at"},
		{Name: "idx_feedback_status_created_at", Table: "feedback_items", Columns: "status, created_at"},
		{Name: "idx_feedback_public_created_at", Table: "feedback_items", Columns: "is_public, created_at"},
		{Name: "idx_feedback_ip_created_at", Table: "feedback_items", Columns: "client_ip, created_at"},
	}
}
func (sqliteDialect) HasIndexQuery() string {
	return "SELECT COUNT(1) FROM sqlite_master WHERE type = 'index' AND name = ?"
}
func (sqliteDialect) HasIndexArgs(_, index string) []any { return []any{index} }
func (sqliteDialect) HasColumnQuery() string {
	return "SELECT COUNT(1) FROM pragma_table_info(?) WHERE name = ?"
}
func (sqliteDialect) HasColumnArgs(table, column string) []any { return []any{table, column} }
func (sqliteDialect) AddRelayE2EEColumnSQL(column string) string {
	if column == "e2ee" {
		return "ALTER TABLE relay_items ADD COLUMN e2ee INTEGER NOT NULL DEFAULT 0"
	}
	return "ALTER TABLE relay_items ADD COLUMN e2ee_meta TEXT NOT NULL DEFAULT ''"
}
func (sqliteDialect) VersionQuery() string                { return "SELECT sqlite_version()" }
func (sqliteDialect) LikeExpr(column string) string       { return "LOWER(" + column + ") LIKE ?" }
func (sqliteDialect) BoolInt(v bool) int                  { return boolToInt(v) }

// ---------------- MySQL 8.0+ dialect ----------------

type mysqlDialect struct{}

func (mysqlDialect) Name() string        { return DriverMySQL }
func (mysqlDialect) Placeholder(int) string { return "?" }
func (mysqlDialect) Rebind(query string) string {
	return query
}
func (mysqlDialect) AutoIncrementPK() string { return "BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY" }
func (mysqlDialect) KVUpsertSQL() string {
	return "INSERT INTO admin_kv_settings (k, v, updated_at) VALUES (?, ?, ?) " +
		"ON DUPLICATE KEY UPDATE v = VALUES(v), updated_at = VALUES(updated_at)"
}
func (mysqlDialect) RelayItemUpsertSQL() string {
	return "INSERT INTO relay_items (" + relayItemColumns + ") VALUES (" + relayItemPlaceholders + ") " +
		"ON DUPLICATE KEY UPDATE " + relayItemUpdateMySQL
}
func (mysqlDialect) LimitOffsetSQL(int, int) string { return "LIMIT ? OFFSET ?" }
func (mysqlDialect) MigrationsTableSQL() string {
	return "CREATE TABLE IF NOT EXISTS schema_migrations (" +
		"version INT NOT NULL, " +
		"name VARCHAR(128) NOT NULL, " +
		"applied_at BIGINT NOT NULL DEFAULT 0, " +
		"PRIMARY KEY (version)" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"
}
func (mysqlDialect) SchemaStatements() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS relay_items (
			code VARCHAR(16) NOT NULL,
			kind VARCHAR(16) NOT NULL,
			storage_type VARCHAR(32) NOT NULL DEFAULT 'local',
			title TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			expires_at BIGINT NOT NULL,
			ttl_seconds INT NOT NULL DEFAULT 0,
			max_downloads INT NOT NULL DEFAULT 0,
			download_count INT NOT NULL DEFAULT 0,
			burn_after_read TINYINT(1) NOT NULL DEFAULT 0,
			has_password TINYINT(1) NOT NULL DEFAULT 0,
			password_salt VARCHAR(128) NOT NULL DEFAULT '',
			password_hash VARCHAR(128) NOT NULL DEFAULT '',
			manage_token VARCHAR(128) NOT NULL DEFAULT '',
			total_size BIGINT NOT NULL DEFAULT 0,
			text_disk_name VARCHAR(255) NOT NULL DEFAULT '',
			burned TINYINT(1) NOT NULL DEFAULT 0,
			viewer_token VARCHAR(128) NOT NULL DEFAULT '',
			lease_expires_at BIGINT NOT NULL DEFAULT 0,
			e2ee TINYINT(1) NOT NULL DEFAULT 0,
			e2ee_meta MEDIUMTEXT,
			updated_at BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (code)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS relay_files (
			id BIGINT NOT NULL AUTO_INCREMENT,
			code VARCHAR(16) NOT NULL,
			file_id VARCHAR(64) NOT NULL,
			name TEXT NOT NULL,
			mime_type VARCHAR(255) NOT NULL DEFAULT '',
			size BIGINT NOT NULL DEFAULT 0,
			sha256 VARCHAR(128) NOT NULL DEFAULT '',
			disk_name VARCHAR(255) NOT NULL DEFAULT '',
			sort_order INT NOT NULL DEFAULT 0,
			PRIMARY KEY (id),
			CONSTRAINT fk_relay_files_item FOREIGN KEY (code) REFERENCES relay_items(code) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS admin_kv_settings (
			k VARCHAR(191) NOT NULL,
			v LONGTEXT NOT NULL,
			updated_at BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (k)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id BIGINT NOT NULL AUTO_INCREMENT,
			created_at BIGINT NOT NULL,
			category VARCHAR(32) NOT NULL,
			action VARCHAR(64) NOT NULL,
			actor VARCHAR(128) NOT NULL DEFAULT '',
			ip VARCHAR(64) NOT NULL DEFAULT '',
			target VARCHAR(255) NOT NULL DEFAULT '',
			status VARCHAR(16) NOT NULL DEFAULT 'success',
			detail TEXT NOT NULL,
			PRIMARY KEY (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS mcp_tokens (
			id VARCHAR(64) NOT NULL,
			name VARCHAR(128) NOT NULL DEFAULT '',
			token_prefix VARCHAR(64) NOT NULL DEFAULT '',
			token_hash VARCHAR(128) NOT NULL,
			created_at BIGINT NOT NULL,
			last_used_at BIGINT NOT NULL DEFAULT 0,
			use_count BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS feedback_items (
			id VARCHAR(32) NOT NULL,
			category VARCHAR(32) NOT NULL DEFAULT 'feature',
			nickname VARCHAR(64) NOT NULL DEFAULT '',
			contact VARCHAR(255) NOT NULL DEFAULT '',
			title VARCHAR(191) NOT NULL DEFAULT '',
			content TEXT NOT NULL,
			status VARCHAR(32) NOT NULL DEFAULT 'pending',
			is_public TINYINT(1) NOT NULL DEFAULT 1,
			admin_reply TEXT NOT NULL,
			replied_at BIGINT NOT NULL DEFAULT 0,
			adopted_at BIGINT NOT NULL DEFAULT 0,
			client_ip VARCHAR(64) NOT NULL DEFAULT '',
			receipt_token VARCHAR(128) NOT NULL DEFAULT '',
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
}
func (mysqlDialect) IndexDefinitions() []IndexDef {
	return []IndexDef{
		{Name: "idx_relay_items_expires_at", Table: "relay_items", Columns: "expires_at"},
		{Name: "idx_relay_items_kind_created_at", Table: "relay_items", Columns: "kind, created_at"},
		{Name: "idx_relay_items_storage_type", Table: "relay_items", Columns: "storage_type"},
		{Name: "idx_relay_items_burned_lease", Table: "relay_items", Columns: "burned, lease_expires_at"},
		{Name: "uq_relay_files_code_file", Table: "relay_files", Columns: "code, file_id", Unique: true},
		{Name: "idx_relay_files_code_sort", Table: "relay_files", Columns: "code, sort_order"},
		{Name: "idx_audit_logs_created_at", Table: "audit_logs", Columns: "created_at"},
		{Name: "idx_audit_logs_category_created_at", Table: "audit_logs", Columns: "category, created_at"},
		{Name: "idx_audit_logs_action_created_at", Table: "audit_logs", Columns: "action, created_at"},
		{Name: "idx_audit_logs_status_created_at", Table: "audit_logs", Columns: "status, created_at"},
		{Name: "uq_mcp_tokens_hash", Table: "mcp_tokens", Columns: "token_hash", Unique: true},
		{Name: "idx_mcp_tokens_created_at", Table: "mcp_tokens", Columns: "created_at"},
		{Name: "idx_feedback_created_at", Table: "feedback_items", Columns: "created_at"},
		{Name: "idx_feedback_status_created_at", Table: "feedback_items", Columns: "status, created_at"},
		{Name: "idx_feedback_public_created_at", Table: "feedback_items", Columns: "is_public, created_at"},
		{Name: "idx_feedback_ip_created_at", Table: "feedback_items", Columns: "client_ip, created_at"},
	}
}
func (mysqlDialect) HasIndexQuery() string {
	return "SELECT COUNT(1) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?"
}
func (mysqlDialect) HasIndexArgs(table, index string) []any { return []any{table, index} }
func (mysqlDialect) HasColumnQuery() string {
	return "SELECT COUNT(1) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?"
}
func (mysqlDialect) HasColumnArgs(table, column string) []any { return []any{table, column} }
func (mysqlDialect) AddRelayE2EEColumnSQL(column string) string {
	if column == "e2ee" {
		return "ALTER TABLE relay_items ADD COLUMN e2ee TINYINT(1) NOT NULL DEFAULT 0"
	}
	return "ALTER TABLE relay_items ADD COLUMN e2ee_meta MEDIUMTEXT"
}
func (mysqlDialect) VersionQuery() string                    { return "SELECT VERSION()" }
func (mysqlDialect) LikeExpr(column string) string           { return "LOWER(" + column + ") LIKE ?" }
func (mysqlDialect) BoolInt(v bool) int                      { return boolToInt(v) }

const relayItemColumns = "code, kind, storage_type, title, created_at, expires_at, ttl_seconds, max_downloads, " +
	"download_count, burn_after_read, has_password, password_salt, password_hash, manage_token, total_size, " +
	"text_disk_name, burned, viewer_token, lease_expires_at, e2ee, e2ee_meta, updated_at"

const relayItemPlaceholders = "?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?"

const relayItemUpdateSQLite = "kind = excluded.kind, storage_type = excluded.storage_type, title = excluded.title, " +
	"created_at = excluded.created_at, expires_at = excluded.expires_at, ttl_seconds = excluded.ttl_seconds, " +
	"max_downloads = excluded.max_downloads, download_count = excluded.download_count, " +
	"burn_after_read = excluded.burn_after_read, has_password = excluded.has_password, " +
	"password_salt = excluded.password_salt, password_hash = excluded.password_hash, " +
	"manage_token = excluded.manage_token, total_size = excluded.total_size, " +
	"text_disk_name = excluded.text_disk_name, burned = excluded.burned, viewer_token = excluded.viewer_token, " +
	"lease_expires_at = excluded.lease_expires_at, e2ee = excluded.e2ee, e2ee_meta = excluded.e2ee_meta, " +
	"updated_at = excluded.updated_at"

const relayItemUpdateMySQL = "kind = VALUES(kind), storage_type = VALUES(storage_type), title = VALUES(title), " +
	"created_at = VALUES(created_at), expires_at = VALUES(expires_at), ttl_seconds = VALUES(ttl_seconds), " +
	"max_downloads = VALUES(max_downloads), download_count = VALUES(download_count), " +
	"burn_after_read = VALUES(burn_after_read), has_password = VALUES(has_password), " +
	"password_salt = VALUES(password_salt), password_hash = VALUES(password_hash), " +
	"manage_token = VALUES(manage_token), total_size = VALUES(total_size), " +
	"text_disk_name = VALUES(text_disk_name), burned = VALUES(burned), viewer_token = VALUES(viewer_token), " +
	"lease_expires_at = VALUES(lease_expires_at), e2ee = VALUES(e2ee), e2ee_meta = VALUES(e2ee_meta), " +
	"updated_at = VALUES(updated_at)"
