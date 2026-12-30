package audit

import (
	"context"
	"strings"
	"testing"
	"time"

	"vitoolbox/internal/db"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	mgr, err := db.OpenManager(context.Background(), dir, db.Config{
		Driver:     db.DriverSQLite,
		SQLitePath: db.DefaultSQLitePath(dir),
	})
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	return NewService(mgr)
}

func TestRedactDetail(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		notWant string
	}{
		{"password=supersecret, user=admin", "password=" + db.SecretMask, "supersecret"},
		{"secret_access_key=AKIA123456, bucket=b", "secret_access_key=" + db.SecretMask, "AKIA123456"},
		{"sftp_password=abc123; sftp_private_key=KEYDATA", "sftp_password=" + db.SecretMask, "KEYDATA"},
		{"dsn=user:topsecret@tcp(127.0.0.1:3306)/db", "user:" + db.SecretMask + "@tcp(", "topsecret"},
		{"dsn=user:socksecret@(127.0.0.1:3306)/db", "user:" + db.SecretMask + "@(", "socksecret"},
		{`body={"password":"json-secret-123","secret_access_key":"AK-JSON"}`, `"password":"` + db.SecretMask + `"`, "json-secret-123"},
		{"url=mysql://user:urlpass@db.local:3306/vitoolbox", "user:" + db.SecretMask + "@", "urlpass"},
		{"kind=pan, files=2, burn=true", "kind=pan, files=2, burn=true", ""},
	}
	for _, tc := range cases {
		got := RedactDetail(tc.in)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("RedactDetail(%q) = %q, want contains %q", tc.in, got, tc.want)
		}
		if tc.notWant != "" && strings.Contains(got, tc.notWant) {
			t.Fatalf("RedactDetail(%q) = %q, still contains %q", tc.in, got, tc.notWant)
		}
	}
}

func TestLoggerFilterPaginationAndRetention(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	base := time.Now().Add(-2 * time.Hour)

	entries := []db.AuditLog{
		{CreatedAt: base, Category: CategorySecurity, Action: ActionAdminLogin, Actor: ActorAdmin, IP: "10.0.0.1", Target: "admin", Status: StatusFailed, Detail: "reason=invalid_password, password=leakme"},
		{CreatedAt: base.Add(time.Minute), Category: CategorySecurity, Action: ActionAdminLogin, Actor: ActorAdmin, IP: "10.0.0.1", Target: "admin", Status: StatusSuccess, Detail: "default_password_in_use=true"},
		{CreatedAt: base.Add(2 * time.Minute), Category: CategoryRelay, Action: ActionRelayCreate, Actor: ActorPublic, IP: "10.0.0.2", Target: "4321", Status: StatusSuccess, Detail: "kind=txt, size=11"},
		{CreatedAt: base.Add(3 * time.Minute), Category: CategoryRelay, Action: ActionRelayPasswordFailed, Actor: ActorPublic, IP: "10.0.0.2", Target: "4321", Status: StatusFailed, Detail: "reason=invalid_password"},
		{CreatedAt: base.Add(4 * time.Minute), Category: CategoryAdmin, Action: ActionPolicyUpdate, Actor: ActorAdmin, IP: "10.0.0.1", Target: "policy", Status: StatusSuccess, Detail: "site_title=测试"},
	}
	for _, e := range entries {
		if err := svc.Log(ctx, e); err != nil {
			t.Fatalf("Log %s: %v", e.Action, err)
		}
	}

	// Stored detail must be redacted.
	items, total, err := svc.Query(ctx, db.AuditFilter{Query: db.SecretMask, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("query redacted detail got total=%d len=%d err=%v", total, len(items), err)
	}
	if strings.Contains(items[0].Detail, "leakme") {
		t.Fatalf("stored detail leaked password: %q", items[0].Detail)
	}

	// Category filter + newest-first ordering.
	items, total, err = svc.Query(ctx, db.AuditFilter{Category: CategoryRelay, Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("category filter got total=%d len=%d err=%v", total, len(items), err)
	}
	if items[0].Action != ActionRelayPasswordFailed || items[1].Action != ActionRelayCreate {
		t.Fatalf("unexpected relay ordering: %+v", items)
	}

	// Status + keyword search across IP/target/detail.
	items, total, err = svc.Query(ctx, db.AuditFilter{Status: StatusFailed, Query: "10.0.0.2", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].Action != ActionRelayPasswordFailed {
		t.Fatalf("status+query filter got total=%d items=%+v err=%v", total, items, err)
	}

	// Pagination.
	items, total, err = svc.Query(ctx, db.AuditFilter{Page: 1, PageSize: 2})
	if err != nil || total != 5 || len(items) != 2 {
		t.Fatalf("page 1 got total=%d len=%d err=%v", total, len(items), err)
	}
	items, total, err = svc.Query(ctx, db.AuditFilter{Page: 3, PageSize: 2})
	if err != nil || total != 5 || len(items) != 1 {
		t.Fatalf("page 3 got total=%d len=%d err=%v", total, len(items), err)
	}

	// Max-entries retention keeps newest 3.
	svc.ConfigureRetention(30, 3)
	deleted, err := svc.TrimNow(ctx)
	if err != nil || deleted != 2 {
		t.Fatalf("TrimNow max entries deleted=%d err=%v", deleted, err)
	}
	items, total, _ = svc.Query(ctx, db.AuditFilter{Page: 1, PageSize: 10})
	if total != 3 || len(items) != 3 {
		t.Fatalf("expected 3 logs after max trim, got total=%d", total)
	}

	// Age retention removes entries older than 1 day.
	if err := svc.Log(ctx, db.AuditLog{
		CreatedAt: time.Now().Add(-72 * time.Hour),
		Category:  CategoryAdmin,
		Action:    ActionAuditCleanup,
		Actor:     ActorAdmin,
		IP:        "10.0.0.9",
		Target:    "audit_logs",
		Status:    StatusSuccess,
		Detail:    "old entry",
	}); err != nil {
		t.Fatalf("Log old: %v", err)
	}
	svc.ConfigureRetention(1, 10000)
	deleted, err = svc.TrimNow(ctx)
	if err != nil || deleted != 1 {
		t.Fatalf("TrimNow age deleted=%d err=%v", deleted, err)
	}

	// DeleteBefore and ClearAll.
	cutoff := time.Now().Add(-90 * time.Minute)
	deleted, err = svc.DeleteBefore(ctx, cutoff)
	if err != nil {
		t.Fatalf("DeleteBefore: %v", err)
	}
	if deleted == 0 {
		t.Fatalf("expected DeleteBefore to remove old entries")
	}
	remaining, total, _ := svc.Query(ctx, db.AuditFilter{Page: 1, PageSize: 10})
	if total > 0 && len(remaining) != int(total) {
		t.Fatalf("inconsistent query")
	}
	n, err := svc.ClearAll(ctx)
	if err != nil {
		t.Fatalf("ClearAll: %v", err)
	}
	if n != total {
		t.Fatalf("ClearAll deleted %d want %d", n, total)
	}
	_, total, _ = svc.Query(ctx, db.AuditFilter{Page: 1, PageSize: 10})
	if total != 0 {
		t.Fatalf("expected 0 logs after ClearAll, got %d", total)
	}
}
