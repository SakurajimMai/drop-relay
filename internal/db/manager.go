package db

import (
	"context"
	"sync"
)

// Manager holds the active DB handle and supports runtime hot switching between engines.
type Manager struct {
	mu       sync.RWMutex
	current  *DB
	retired  []*DB
	dataDir  string
	onSwitch func()
}

// OpenManager opens and migrates the initial database described by cfg.
func OpenManager(ctx context.Context, dataDir string, cfg Config) (*Manager, error) {
	if cfg.Driver == "" && cfg.SQLitePath == "" && cfg.DSN == "" && cfg.Host == "" && cfg.User == "" && cfg.Database == "" {
		cfg = Config{Driver: DriverSQLite, SQLitePath: DefaultSQLitePath(dataDir)}
	}
	d, err := Open(ctx, cfg, dataDir)
	if err != nil {
		return nil, err
	}
	if err := d.Migrate(ctx); err != nil {
		_ = d.Close()
		return nil, err
	}
	return &Manager{
		current: d,
		dataDir: dataDir,
	}, nil
}

// Current returns the currently active DB handle.
func (m *Manager) Current() *DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// DataDir returns the configured application data directory.
func (m *Manager) DataDir() string { return m.dataDir }

// BootstrapPath returns <DataDir>/db_config.json.
func (m *Manager) BootstrapPath() string { return BootstrapPath(m.dataDir) }

// Config returns the effective config of the active database.
func (m *Manager) Config() Config {
	if d := m.Current(); d != nil {
		return d.Config()
	}
	return Config{}
}

// Status returns health and table counts for the active database.
func (m *Manager) Status(ctx context.Context) Status {
	d := m.Current()
	if d == nil {
		return Status{Healthy: false, Error: "database not initialized"}
	}
	return d.Status(ctx)
}

// SaveBootstrap persists cfg to <DataDir>/db_config.json.
func (m *Manager) SaveBootstrap(cfg Config) error {
	return SaveBootstrapConfig(m.dataDir, cfg)
}

// Switch opens cfg, migrates its schema, runs migrateFn against the new DB, then atomically
// swaps it in as the active database. The previous handle is kept open until Manager.Close
// so in-flight queries never observe a closed pool.
func (m *Manager) Switch(ctx context.Context, cfg Config, migrateFn func(newDB *DB) error) (*DB, error) {
	newDB, err := Open(ctx, cfg, m.dataDir)
	if err != nil {
		return nil, err
	}
	if err := newDB.Migrate(ctx); err != nil {
		_ = newDB.Close()
		return nil, err
	}
	if migrateFn != nil {
		if err := migrateFn(newDB); err != nil {
			_ = newDB.Close()
			return nil, err
		}
	}
	m.mu.Lock()
	old := m.current
	m.current = newDB
	if old != nil {
		m.retired = append(m.retired, old)
	}
	cb := m.onSwitch
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
	return newDB, nil
}

// Close closes the active database and all retired handles.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var firstErr error
	if m.current != nil {
		if err := m.current.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		m.current = nil
	}
	for _, d := range m.retired {
		if d != nil {
			if err := d.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	m.retired = nil
	return firstErr
}
