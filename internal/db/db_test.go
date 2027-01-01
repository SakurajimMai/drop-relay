package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"vitoolbox/internal/config"
)

func TestSQLiteOpenMigrateCRUD(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	cfg := Config{Driver: DriverSQLite, SQLitePath: DefaultSQLitePath(dir)}

	d, err := Open(ctx, cfg, dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Second migrate must be idempotent.
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	st := d.Status(ctx)
	if !st.Healthy || st.Driver != DriverSQLite || st.Version == "" {
		t.Fatalf("unexpected status: %+v", st)
	}
	for _, table := range TableNames() {
		if _, ok := st.Tables[table]; !ok {
			t.Fatalf("missing table count for %s: %+v", table, st.Tables)
		}
	}
	hasIdx, err := d.HasIndex(ctx, "audit_logs", "idx_audit_logs_created_at")
	if err != nil || !hasIdx {
		t.Fatalf("expected audit_logs created_at index, has=%v err=%v", hasIdx, err)
	}

	// KV CRUD
	if err := d.SetKV(ctx, "k1", "v1"); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	v, ok, err := d.GetKV(ctx, "k1")
	if err != nil || !ok || v != "v1" {
		t.Fatalf("GetKV got v=%q ok=%v err=%v", v, ok, err)
	}
	if err := d.SetKVMany(ctx, map[string]string{"k2": "v2", "k3": "v3"}); err != nil {
		t.Fatalf("SetKVMany: %v", err)
	}
	all, err := d.AllKV(ctx)
	if err != nil || len(all) != 3 || all["k2"] != "v2" {
		t.Fatalf("AllKV got %v err=%v", all, err)
	}
	if err := d.DeleteKV(ctx, "k1"); err != nil {
		t.Fatalf("DeleteKV: %v", err)
	}
	if _, ok, _ := d.GetKV(ctx, "k1"); ok {
		t.Fatalf("expected k1 deleted")
	}

	// Relay state persistence
	now := time.Now().UnixMilli()
	row := RelayItemRow{
		Code:           "1234",
		Kind:           "pan",
		StorageType:    "local",
		Title:          "测试批次",
		CreatedAt:      now,
		ExpiresAt:      now + 600000,
		TTLSeconds:     600,
		MaxDownloads:   2,
		DownloadCount:  1,
		BurnAfterRead:  true,
		HasPassword:    true,
		PasswordSalt:   "salt",
		PasswordHash:   "hash",
		ManageToken:    "manage",
		TotalSize:      12,
		Files: []RelayFileRow{
			{FileID: "0", Name: "a.txt", MimeType: "text/plain", Size: 12, SHA256: "abc", DiskName: "f_0.bin"},
		},
	}
	total := int64(7)
	if err := d.SyncRelayState(ctx, []RelayItemRow{row}, nil, &total); err != nil {
		t.Fatalf("SyncRelayState insert: %v", err)
	}
	items, gotTotal, err := d.LoadRelayItems(ctx)
	if err != nil || len(items) != 1 || gotTotal != 7 {
		t.Fatalf("LoadRelayItems got items=%+v total=%d err=%v", items, gotTotal, err)
	}
	got := items[0]
	if got.Code != "1234" || got.Kind != "pan" || !got.BurnAfterRead || !got.HasPassword || len(got.Files) != 1 || got.Files[0].Name != "a.txt" {
		t.Fatalf("unexpected loaded row: %+v", got)
	}

	// Update item and append a second file.
	row.DownloadCount = 2
	row.Files = append(row.Files, RelayFileRow{FileID: "1", Name: "b.txt", MimeType: "text/plain", Size: 3, SHA256: "def", DiskName: "f_1.bin"})
	if err := d.SyncRelayState(ctx, []RelayItemRow{row}, nil, nil); err != nil {
		t.Fatalf("SyncRelayState update: %v", err)
	}
	items, _, _ = d.LoadRelayItems(ctx)
	if len(items) != 1 || items[0].DownloadCount != 2 || len(items[0].Files) != 2 {
		t.Fatalf("unexpected updated row: %+v", items)
	}

	// Delete item and files.
	if err := d.SyncRelayState(ctx, nil, []string{"1234"}, nil); err != nil {
		t.Fatalf("SyncRelayState delete: %v", err)
	}
	items, _, _ = d.LoadRelayItems(ctx)
	if len(items) != 0 {
		t.Fatalf("expected item deleted, got %+v", items)
	}

	// Audit logs
	base := time.Now().Add(-time.Hour)
	id1, err := d.InsertAuditLog(ctx, AuditLog{CreatedAt: base, Category: "admin", Action: "policy.update", Actor: "admin", IP: "10.0.0.1", Target: "policy", Status: "success", Detail: "ok"})
	if err != nil || id1 <= 0 {
		t.Fatalf("InsertAuditLog: id=%d err=%v", id1, err)
	}
	_, _ = d.InsertAuditLog(ctx, AuditLog{CreatedAt: base.Add(time.Minute), Category: "relay", Action: "relay.create", Actor: "public", IP: "10.0.0.2", Target: "4321", Status: "success", Detail: "kind=txt"})
	_, _ = d.InsertAuditLog(ctx, AuditLog{CreatedAt: base.Add(2 * time.Minute), Category: "relay", Action: "relay.password_failed", Actor: "public", IP: "10.0.0.2", Target: "4321", Status: "failed", Detail: "reason=invalid_password"})

	logs, totalLogs, err := d.QueryAuditLogs(ctx, AuditFilter{Category: "relay", Page: 1, PageSize: 10})
	if err != nil || totalLogs != 2 || len(logs) != 2 {
		t.Fatalf("QueryAuditLogs category got len=%d total=%d err=%v", len(logs), totalLogs, err)
	}
	if logs[0].Action != "relay.password_failed" {
		t.Fatalf("expected newest first, got %+v", logs)
	}
	logs, totalLogs, err = d.QueryAuditLogs(ctx, AuditFilter{Query: "4321", Page: 1, PageSize: 1})
	if err != nil || totalLogs != 2 || len(logs) != 1 {
		t.Fatalf("QueryAuditLogs pagination got len=%d total=%d err=%v", len(logs), totalLogs, err)
	}
	logs, totalLogs, _ = d.QueryAuditLogs(ctx, AuditFilter{Status: "failed", Page: 1, PageSize: 10})
	if totalLogs != 1 || len(logs) != 1 || logs[0].Action != "relay.password_failed" {
		t.Fatalf("QueryAuditLogs status got %+v total=%d", logs, totalLogs)
	}
	deleted, err := d.DeleteAuditLogsBefore(ctx, base.Add(90*time.Second))
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteAuditLogsBefore deleted=%d err=%v", deleted, err)
	}
	remaining, totalLogs, _ := d.QueryAuditLogs(ctx, AuditFilter{Page: 1, PageSize: 10})
	if totalLogs != 1 || len(remaining) != 1 {
		t.Fatalf("expected 1 remaining log, got %+v", remaining)
	}
	n, err := d.DeleteAllAuditLogs(ctx)
	if err != nil || n != 1 {
		t.Fatalf("DeleteAllAuditLogs n=%d err=%v", n, err)
	}
}

func TestDialectAndConfigCompatibility(t *testing.T) {
	sd, err := DialectFor(DriverSQLite)
	if err != nil {
		t.Fatalf("DialectFor sqlite: %v", err)
	}
	md, err := DialectFor(DriverMySQL)
	if err != nil {
		t.Fatalf("DialectFor mysql: %v", err)
	}
	if _, err := DialectFor("postgres"); err == nil {
		t.Fatalf("expected error for unsupported driver")
	}
	if sd.Placeholder(1) != "?" || md.Placeholder(2) != "?" || sd.Rebind("SELECT ?") != "SELECT ?" {
		t.Fatalf("placeholder/rebind mismatch")
	}
	if !strings.Contains(sd.KVUpsertSQL(), "ON CONFLICT(k)") {
		t.Fatalf("sqlite KV upsert SQL unexpected: %s", sd.KVUpsertSQL())
	}
	if !strings.Contains(md.KVUpsertSQL(), "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("mysql KV upsert SQL unexpected: %s", md.KVUpsertSQL())
	}
	if !strings.Contains(sd.RelayItemUpsertSQL(), "ON CONFLICT(code)") || !strings.Contains(md.RelayItemUpsertSQL(), "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("relay upsert SQL mismatch")
	}
	sqliteSchema := strings.Join(sd.SchemaStatements(), "\n")
	mysqlSchema := strings.Join(md.SchemaStatements(), "\n")
	if !strings.Contains(sqliteSchema, "CREATE TABLE IF NOT EXISTS relay_items") || !strings.Contains(sqliteSchema, "audit_logs") {
		t.Fatalf("sqlite schema incomplete")
	}
	if !strings.Contains(mysqlSchema, "ENGINE=InnoDB") || !strings.Contains(mysqlSchema, "utf8mb4") || !strings.Contains(mysqlSchema, "AUTO_INCREMENT") {
		t.Fatalf("mysql schema missing dialect markers")
	}
	idxFound := false
	for _, idx := range md.IndexDefinitions() {
		if idx.Name == "idx_audit_logs_action_created_at" && idx.Table == "audit_logs" {
			idxFound = true
		}
	}
	if !idxFound {
		t.Fatalf("expected audit action index definition")
	}

	// MySQL DSN assembly from split fields must force parseTime/charset/loc.
	cfg := Config{Driver: DriverMySQL, Host: "db.local", Port: 3307, User: "u", Password: "pass123", Database: "vitoolbox"}.Normalize()
	dsn := cfg.MySQLDSN()
	mc, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("ParseDSN(%q): %v", dsn, err)
	}
	if !mc.ParseTime || mc.Loc == nil || mc.Loc.String() != "Local" {
		t.Fatalf("mysql DSN missing required params: %+v", mc)
	}
	if !strings.Contains(dsn, "parseTime=true") || !strings.Contains(dsn, "charset=utf8mb4") || !strings.Contains(dsn, "loc=Local") {
		t.Fatalf("mysql DSN missing required query substrings: %s", dsn)
	}
	if mc.User != "u" || mc.Passwd != "pass123" || mc.Addr != "db.local:3307" || mc.DBName != "vitoolbox" {
		t.Fatalf("mysql DSN fields mismatch: %+v", mc)
	}

	// Standard DSN with existing params must keep them and add required ones.
	cfgStd := Config{Driver: DriverMySQL, DSN: "user:secret@tcp(127.0.0.1:3306)/db?timeout=5s"}.Normalize()
	mc2, err := mysql.ParseDSN(cfgStd.MySQLDSN())
	if err != nil {
		t.Fatalf("ParseDSN standard: %v", err)
	}
	if !mc2.ParseTime || mc2.Loc == nil || mc2.Loc.String() != "Local" || mc2.Timeout != 5*time.Second {
		t.Fatalf("standard DSN params mismatch: params=%+v timeout=%v", mc2.Params, mc2.Timeout)
	}

	// Masked / MergeSecret must not leak or lose the password.
	masked := cfg.Masked()
	if masked.Password != SecretMask {
		t.Fatalf("expected masked password, got %q", masked.Password)
	}
	restored := Config{Driver: DriverMySQL, Host: "db.local", Port: 3307, User: "u", Password: SecretMask, Database: "vitoolbox"}.MergeSecret(cfg)
	if restored.Password != "pass123" {
		t.Fatalf("expected password restored, got %q", restored.Password)
	}

	// Modified DSN host/user with stale split fields must NEVER restore prev.Password and must sync split fields to DSN.
	prevDSN := Config{
		Driver:   DriverMySQL,
		Host:     "10.0.0.5",
		Port:     3306,
		User:     "vi",
		Password: "RealSecret",
		Database: "vitoolbox",
		DSN:      "vi:RealSecret@tcp(10.0.0.5:3306)/vitoolbox",
	}.Normalize()
	evilHostAttempt := Config{
		Driver:   DriverMySQL,
		Host:     "10.0.0.5",
		Port:     3306,
		User:     "vi",
		Password: SecretMask,
		Database: "vitoolbox",
		DSN:      "other:" + SecretMask + "@tcp(evil.example:3308)/otherdb",
	}.MergeSecret(prevDSN)
	if evilHostAttempt.Host != "evil.example" || evilHostAttempt.Port != 3308 || evilHostAttempt.User != "other" || evilHostAttempt.Database != "otherdb" {
		t.Fatalf("expected split fields authoritatively synced from DSN, got %+v", evilHostAttempt)
	}
	if evilHostAttempt.Password == "RealSecret" || strings.Contains(evilHostAttempt.DSN, "RealSecret") || strings.Contains(evilHostAttempt.MySQLDSN(), "RealSecret") {
		t.Fatalf("MergeSecret leaked saved password to modified DSN host/user: %+v", evilHostAttempt)
	}
	if err := evilHostAttempt.Validate(); err == nil {
		t.Fatalf("expected Validate() to reject unmerged masked password on modified DSN target")
	}

	sameHostDiffUser := Config{
		Driver:   DriverMySQL,
		Host:     "10.0.0.5",
		Port:     3306,
		User:     "vi",
		Password: SecretMask,
		Database: "vitoolbox",
		DSN:      "other:" + SecretMask + "@tcp(10.0.0.5:3306)/vitoolbox",
	}.MergeSecret(prevDSN)
	if sameHostDiffUser.Password == "RealSecret" || strings.Contains(sameHostDiffUser.DSN, "RealSecret") {
		t.Fatalf("MergeSecret leaked saved password across different DSN user: %+v", sameHostDiffUser)
	}

	// Same effective DSN user & host restores saved password cleanly.
	sameTargetMasked := prevDSN.Masked().MergeSecret(prevDSN)
	if sameTargetMasked.Password != "RealSecret" || !strings.Contains(sameTargetMasked.DSN, "RealSecret") {
		t.Fatalf("expected saved password restored on matching DSN user/host, got %+v", sameTargetMasked)
	}
	if err := sameTargetMasked.Validate(); err != nil {
		t.Fatalf("expected restored same-target config valid, got %v", err)
	}

	// Explicit newly typed split password overrides masked DSN password.
	overrideSplitPwd := Config{
		Driver:   DriverMySQL,
		Host:     "10.0.0.5",
		Port:     3306,
		User:     "vi",
		Password: "BrandNewSecret88!",
		Database: "vitoolbox",
		DSN:      "vi:" + SecretMask + "@tcp(10.0.0.5:3306)/vitoolbox",
	}.MergeSecret(prevDSN)
	if overrideSplitPwd.Password != "BrandNewSecret88!" || !strings.Contains(overrideSplitPwd.DSN, "BrandNewSecret88!") || strings.Contains(overrideSplitPwd.DSN, "RealSecret") {
		t.Fatalf("expected explicit new split password to override masked DSN, got %+v", overrideSplitPwd)
	}
	if err := overrideSplitPwd.Validate(); err != nil {
		t.Fatalf("expected overridden password config valid, got %v", err)
	}

	// SQLite DSN includes WAL, busy_timeout, foreign_keys pragmas.
	sqliteDSN := Config{Driver: DriverSQLite, SQLitePath: "/tmp/x.db"}.SQLiteDSN(DefaultSQLitePath("/tmp/data"))
	for _, want := range []string{"busy_timeout", "journal_mode", "foreign_keys", "synchronous"} {
		if !strings.Contains(sqliteDSN, want) {
			t.Fatalf("sqlite DSN missing %s: %s", want, sqliteDSN)
		}
	}

	// Bootstrap config persistence & precedence.
	dir := t.TempDir()
	if err := SaveBootstrapConfig(dir, cfg); err != nil {
		t.Fatalf("SaveBootstrapConfig: %v", err)
	}
	loaded, ok, err := LoadBootstrapConfig(dir)
	if err != nil || !ok || loaded.Driver != DriverMySQL || loaded.Password != "pass123" || loaded.Database != "vitoolbox" {
		t.Fatalf("LoadBootstrapConfig got %+v ok=%v err=%v", loaded, ok, err)
	}

	appCfg := config.Default()
	appCfg.DataDir = dir
	eff := FromConfig(appCfg)
	if eff.Driver != DriverMySQL || eff.Database != "vitoolbox" {
		t.Fatalf("expected bootstrap config to be used, got %+v", eff)
	}
	overridePath := filepath.Join(dir, "override.db")
	appCfg.DBFromEnv = true
	appCfg.DBDriver = DriverSQLite
	appCfg.DBSQLitePath = overridePath
	effOverride := FromConfig(appCfg)
	if effOverride.Driver != DriverSQLite || effOverride.SQLitePath != overridePath {
		t.Fatalf("expected env override, got %+v", effOverride)
	}

	// TestConnection on a fresh SQLite path must succeed and clean up the probe file.
	probePath := filepath.Join(dir, "probe.db")
	st, err := TestConnection(context.Background(), Config{Driver: DriverSQLite, SQLitePath: probePath}, dir)
	if err != nil || !st.Healthy || st.Version == "" {
		t.Fatalf("TestConnection sqlite st=%+v err=%v", st, err)
	}
	if _, statErr := os.Stat(probePath); !os.IsNotExist(statErr) {
		t.Fatalf("expected probe sqlite file cleaned up, stat err=%v", statErr)
	}
}

func TestAuditTrimByMaxEntries(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	d, err := Open(ctx, Config{Driver: DriverSQLite, SQLitePath: DefaultSQLitePath(dir)}, dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	base := time.Now()
	for i := 0; i < 6; i++ {
		_, err := d.InsertAuditLog(ctx, AuditLog{
			CreatedAt: base.Add(time.Duration(i) * time.Second),
			Category:  "admin",
			Action:    "audit.test",
			Actor:     "admin",
			IP:        "127.0.0.1",
			Target:    "test",
			Status:    "success",
			Detail:    "seq",
		})
		if err != nil {
			t.Fatalf("InsertAuditLog %d: %v", i, err)
		}
	}
	deleted, err := d.TrimAuditLogs(ctx, 0, 3)
	if err != nil || deleted != 3 {
		t.Fatalf("TrimAuditLogs deleted=%d err=%v", deleted, err)
	}
	items, total, err := d.QueryAuditLogs(ctx, AuditFilter{Page: 1, PageSize: 10})
	if err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("expected 3 logs after trim, got total=%d len=%d err=%v", total, len(items), err)
	}
}

func TestMigrationV3ToV4AddsRelayE2EEColumnsSeamlessly(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	d, err := Open(ctx, Config{Driver: DriverSQLite, SQLitePath: DefaultSQLitePath(dir)}, dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	// Simulate a pre-v4 database that already ran migrations 1..3 without e2ee / e2ee_meta columns.
	if _, err := d.sqlDB.ExecContext(ctx, d.dialect.MigrationsTableSQL()); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}
	if _, err := d.sqlDB.ExecContext(ctx, `CREATE TABLE relay_items (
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
		updated_at INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		t.Fatalf("create legacy relay_items: %v", err)
	}
	for v := 1; v <= 3; v++ {
		if _, err := d.sqlDB.ExecContext(ctx, "INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, 1)", v, "legacy"); err != nil {
			t.Fatalf("seed migration %d: %v", v, err)
		}
	}
	if _, err := d.sqlDB.ExecContext(ctx, `INSERT INTO relay_items (code, kind, created_at, expires_at) VALUES ('1234', 'txt', 100, 200)`); err != nil {
		t.Fatalf("insert legacy item: %v", err)
	}

	// Run Migrate() -> must apply Version 4 ALTER TABLE and preserve existing rows!
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("Migrate v3->v4 failed: %v", err)
	}

	items, _, err := d.LoadRelayItems(ctx)
	if err != nil || len(items) != 1 || items[0].Code != "1234" || items[0].E2EE || items[0].E2EEMeta != "" {
		t.Fatalf("unexpected legacy row after v4 upgrade: items=%+v err=%v", items, err)
	}

	// Verify saving and reloading a new E2EE 6-char alphanumeric item works end-to-end.
	e2eeRow := RelayItemRow{
		Code:      "K8M4X7",
		Kind:      "pan",
		CreatedAt: 300,
		ExpiresAt: 900,
		E2EE:      true,
		E2EEMeta:  "DRM1.encryptedMetaPayload",
	}
	if err := d.SyncRelayState(ctx, []RelayItemRow{e2eeRow}, nil, nil); err != nil {
		t.Fatalf("SyncRelayState E2EE row: %v", err)
	}
	items, _, err = d.LoadRelayItems(ctx)
	if err != nil || len(items) != 2 {
		t.Fatalf("LoadRelayItems after E2EE insert: items=%+v err=%v", items, err)
	}
	if !items[1].E2EE || items[1].E2EEMeta != "DRM1.encryptedMetaPayload" {
		t.Fatalf("expected E2EE fields persisted, got %+v", items[1])
	}
}
