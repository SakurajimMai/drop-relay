package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type migration struct {
	Version int
	Name    string
}

var migrations = []migration{
	{Version: 1, Name: "init_schema"},
	{Version: 2, Name: "add_mcp_tokens"},
	{Version: 3, Name: "add_feedback_items"},
	{Version: 4, Name: "add_relay_items_e2ee"},
}

// Migrate creates the schema_migrations table, all tables and composite indexes idempotently.
func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.sqlDB.ExecContext(ctx, d.dialect.MigrationsTableSQL()); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	applied := make(map[int]bool)
	rows, err := d.sqlDB.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("query schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate schema_migrations: %w", err)
	}
	_ = rows.Close()

	for _, m := range migrations {
		if applied[m.Version] {
			continue
		}
		for _, stmt := range d.dialect.SchemaStatements() {
			if _, err := d.sqlDB.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migration %d create table: %w", m.Version, err)
			}
		}
		if m.Version == 4 {
			for _, col := range []string{"e2ee", "e2ee_meta"} {
				hasCol, err := d.HasColumn(ctx, "relay_items", col)
				if err != nil {
					return fmt.Errorf("migration %d check column relay_items.%s: %w", m.Version, col, err)
				}
				if !hasCol {
					if _, err := d.sqlDB.ExecContext(ctx, d.dialect.AddRelayE2EEColumnSQL(col)); err != nil {
						return fmt.Errorf("migration %d add column relay_items.%s: %w", m.Version, col, err)
					}
				}
			}
		}
		for _, idx := range d.dialect.IndexDefinitions() {
			exists, err := d.HasIndex(ctx, idx.Table, idx.Name)
			if err != nil {
				return fmt.Errorf("migration %d check index %s: %w", m.Version, idx.Name, err)
			}
			if exists {
				continue
			}
			unique := ""
			if idx.Unique {
				unique = "UNIQUE "
			}
			stmt := fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", unique, idx.Name, idx.Table, idx.Columns)
			if _, err := d.sqlDB.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migration %d create index %s: %w", m.Version, idx.Name, err)
			}
		}
		if _, err := d.sqlDB.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
			m.Version, m.Name, time.Now().UnixMilli(),
		); err != nil {
			return fmt.Errorf("migration %d record version: %w", m.Version, err)
		}
	}
	return nil
}

// HasIndex reports whether a named index exists on table.
func (d *DB) HasIndex(ctx context.Context, table, index string) (bool, error) {
	var count int64
	err := d.sqlDB.QueryRowContext(ctx, d.dialect.HasIndexQuery(), d.dialect.HasIndexArgs(table, index)...).Scan(&count)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

// HasColumn reports whether a column exists on table.
func (d *DB) HasColumn(ctx context.Context, table, column string) (bool, error) {
	var count int64
	err := d.sqlDB.QueryRowContext(ctx, d.dialect.HasColumnQuery(), d.dialect.HasColumnArgs(table, column)...).Scan(&count)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}
