package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// TableNames lists all schema tables in display order.
func TableNames() []string {
	return []string{
		"relay_items",
		"relay_files",
		"admin_kv_settings",
		"audit_logs",
		"mcp_tokens",
		"feedback_items",
		"schema_migrations",
	}
}

// DB wraps a database/sql pool together with its SQL dialect and resolved config.
type DB struct {
	sqlDB    *sql.DB
	dialect  Dialect
	cfg      Config
	dataDir  string
	openedAt time.Time
}

// Open connects to SQLite or MySQL and verifies connectivity with PingContext.
func Open(ctx context.Context, cfg Config, dataDir string) (*DB, error) {
	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	var (
		sqlDB *sql.DB
		err   error
	)
	if cfg.Driver == DriverSQLite {
		path := cfg.SQLiteFile(DefaultSQLitePath(dataDir))
		if path == "" {
			path = DefaultSQLitePath(dataDir)
		}
		if !strings.HasPrefix(path, "file:") && !strings.HasPrefix(path, ":memory:") {
			if abs, absErr := filepath.Abs(path); absErr == nil {
				path = abs
			}
			if mkErr := os.MkdirAll(filepath.Dir(path), 0o750); mkErr != nil {
				return nil, fmt.Errorf("创建 SQLite 数据目录失败: %w", mkErr)
			}
		}
		cfg.SQLitePath = path
		cfg.DSN = path
		sqlDB, err = sql.Open("sqlite", cfg.SQLiteDSN(path))
		if err != nil {
			return nil, fmt.Errorf("打开 SQLite 数据库失败: %w", err)
		}
		// Single writer connection prevents SQLITE_BUSY under concurrent writes while WAL keeps reads fast.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		sqlDB.SetConnMaxLifetime(0)
		for _, pragma := range []string{
			"PRAGMA busy_timeout = 5000",
			"PRAGMA journal_mode = WAL",
			"PRAGMA foreign_keys = ON",
			"PRAGMA synchronous = NORMAL",
		} {
			var out string
			_ = sqlDB.QueryRowContext(ctx, pragma).Scan(&out)
		}
	} else {
		dsn := cfg.MySQLDSN()
		if cfg.DSN != "" {
			cfg.DSN = dsn
		}
		sqlDB, err = sql.Open("mysql", dsn)
		if err != nil {
			return nil, fmt.Errorf("打开 MySQL 数据库失败: %w", err)
		}
		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(30 * time.Minute)
		sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	}

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("连接 %s 数据库失败: %w", cfg.Driver, err)
	}
	dialect, err := DialectFor(cfg.Driver)
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &DB{
		sqlDB:    sqlDB,
		dialect:  dialect,
		cfg:      cfg,
		dataDir:  dataDir,
		openedAt: time.Now(),
	}, nil
}

// SQL returns the underlying *sql.DB.
func (d *DB) SQL() *sql.DB { return d.sqlDB }

// Dialect returns the SQL dialect for this database.
func (d *DB) Dialect() Dialect { return d.dialect }

// Config returns a copy of the resolved connection config.
func (d *DB) Config() Config { return d.cfg }

// DataDir returns the application data directory used to resolve relative SQLite paths.
func (d *DB) DataDir() string { return d.dataDir }

// Close closes the underlying connection pool.
func (d *DB) Close() error {
	if d == nil || d.sqlDB == nil {
		return nil
	}
	return d.sqlDB.Close()
}

// Ping verifies the database connection is alive.
func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.sqlDB == nil {
		return fmt.Errorf("database is not open")
	}
	return d.sqlDB.PingContext(ctx)
}

// Version returns the SQLite or MySQL server version string.
func (d *DB) Version(ctx context.Context) (string, error) {
	var v string
	if err := d.sqlDB.QueryRowContext(ctx, d.dialect.VersionQuery()).Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

func isAllowedTable(table string) bool {
	for _, name := range TableNames() {
		if name == table {
			return true
		}
	}
	return false
}

// TableCount returns the row count of one schema table (validated against TableNames allowlist).
func (d *DB) TableCount(ctx context.Context, table string) (int64, error) {
	if !isAllowedTable(table) {
		return 0, fmt.Errorf("disallowed table name: %q", table)
	}
	var count int64
	if err := d.sqlDB.QueryRowContext(ctx, "SELECT COUNT(1) FROM "+table).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// TableCounts returns row counts for all schema tables, skipping tables that do not exist yet.
func (d *DB) TableCounts(ctx context.Context) (map[string]int64, error) {
	counts := make(map[string]int64, len(TableNames()))
	for _, table := range TableNames() {
		count, err := d.TableCount(ctx, table)
		if err != nil {
			continue
		}
		counts[table] = count
	}
	return counts, nil
}

// PoolStats snapshots database/sql pool metrics.
func (d *DB) PoolStats() PoolStats {
	if d == nil || d.sqlDB == nil {
		return PoolStats{}
	}
	st := d.sqlDB.Stats()
	return PoolStats{
		MaxOpenConnections: st.MaxOpenConnections,
		OpenConnections:    st.OpenConnections,
		InUse:              st.InUse,
		Idle:               st.Idle,
		WaitCount:          st.WaitCount,
		WaitDurationMs:     st.WaitDuration.Milliseconds(),
	}
}

// Status pings the database, measures latency and collects engine metadata and table counts.
func (d *DB) Status(ctx context.Context) Status {
	st := Status{
		Driver: d.cfg.Driver,
		Pool:   d.PoolStats(),
	}
	if d.cfg.Driver == DriverSQLite {
		st.SQLitePath = d.cfg.SQLitePath
	} else {
		st.Host = d.cfg.Host
		st.Port = d.cfg.Port
		st.Database = d.cfg.Database
	}

	start := time.Now()
	err := d.Ping(ctx)
	st.LatencyMs = float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		st.Healthy = false
		st.Error = err.Error()
		return st
	}
	st.Healthy = true
	if v, verr := d.Version(ctx); verr == nil {
		st.Version = v
	}
	if tables, terr := d.TableCounts(ctx); terr == nil {
		st.Tables = tables
	}
	return st
}

// TestConnection opens a temporary connection with cfg, pings it and reports latency/version
// without creating schema. A newly created empty SQLite test file is cleaned up afterwards.
func TestConnection(ctx context.Context, cfg Config, dataDir string) (Status, error) {
	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Status{Driver: cfg.Driver, Healthy: false, Error: err.Error()}, err
	}

	var createdSQLitePath string
	if cfg.Driver == DriverSQLite {
		p := cfg.SQLiteFile(DefaultSQLitePath(dataDir))
		if p != "" && !strings.HasPrefix(p, "file:") && !strings.HasPrefix(p, ":memory:") {
			if abs, absErr := filepath.Abs(p); absErr == nil {
				p = abs
			}
			if _, err := os.Stat(p); os.IsNotExist(err) {
				createdSQLitePath = p
			}
		}
	}

	d, err := Open(ctx, cfg, dataDir)
	if err != nil {
		if createdSQLitePath != "" {
			_ = os.Remove(createdSQLitePath)
			_ = os.Remove(createdSQLitePath + "-wal")
			_ = os.Remove(createdSQLitePath + "-shm")
		}
		return Status{Driver: cfg.Driver, Healthy: false, Error: err.Error()}, err
	}
	st := d.Status(ctx)
	_ = d.Close()

	if createdSQLitePath != "" {
		_ = os.Remove(createdSQLitePath)
		_ = os.Remove(createdSQLitePath + "-wal")
		_ = os.Remove(createdSQLitePath + "-shm")
	}
	if !st.Healthy {
		if st.Error == "" {
			st.Error = "database ping failed"
		}
		return st, fmt.Errorf("%s", st.Error)
	}
	return st, nil
}
