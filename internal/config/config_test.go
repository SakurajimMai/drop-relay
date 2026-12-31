package config

import (
	"flag"
	"os"
	"testing"
)

func resetDefaultFlagSet(t *testing.T) {
	t.Helper()
	origCommandLine := flag.CommandLine
	origArgs := os.Args
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	os.Args = []string{os.Args[0]}
	t.Cleanup(func() {
		flag.CommandLine = origCommandLine
		os.Args = origArgs
	})
}

func TestFromFlagsAndEnvUnprefixedAndLegacyFallback(t *testing.T) {
	t.Run("unprefixed env vars take effect and override legacy VITOOLBOX_*", func(t *testing.T) {
		resetDefaultFlagSet(t)

		t.Setenv("ADDR", ":9091")
		t.Setenv("VITOOLBOX_ADDR", ":8088")
		t.Setenv("DATA_DIR", "/tmp/drop-relay-data")
		t.Setenv("VITOOLBOX_DATA_DIR", "/tmp/legacy-data")
		t.Setenv("MAX_FILE_MB", "250")
		t.Setenv("MAX_BATCH_MB", "800")
		t.Setenv("SECRET", "new-secret")
		t.Setenv("ADMIN_PASSWORD", "new-admin-pass")
		t.Setenv("ADMIN_PATH", "/ops-secret-8899")
		t.Setenv("DB_DRIVER", "sqlite")
		t.Setenv("DB_SQLITE_PATH", "/tmp/drop-relay-data/custom.db")
		t.Setenv("VITOOLBOX_DB_SQLITE_PATH", "/tmp/legacy-data/vitoolbox.db")
		t.Setenv("MCP_URL", "http://127.0.0.1:9091")
		t.Setenv("MCP_TOKEN", "vtk_test_token")

		cfg := FromFlagsAndEnv()
		if cfg.Addr != ":9091" {
			t.Fatalf("Addr = %q, want :9091", cfg.Addr)
		}
		if cfg.DataDir != "/tmp/drop-relay-data" {
			t.Fatalf("DataDir = %q, want /tmp/drop-relay-data", cfg.DataDir)
		}
		if cfg.MaxFileSize != 250*1024*1024 {
			t.Fatalf("MaxFileSize = %d, want 250MB", cfg.MaxFileSize)
		}
		if cfg.MaxBatchSize != 800*1024*1024 {
			t.Fatalf("MaxBatchSize = %d, want 800MB", cfg.MaxBatchSize)
		}
		if cfg.SecretKey != "new-secret" || cfg.AdminPassword != "new-admin-pass" || cfg.AdminPath != "/ops-secret-8899" {
			t.Fatalf("unexpected credentials/path: secret=%q admin=%q path=%q", cfg.SecretKey, cfg.AdminPassword, cfg.AdminPath)
		}
		if !cfg.DBFromEnv || cfg.DBSQLitePath != "/tmp/drop-relay-data/custom.db" {
			t.Fatalf("unexpected DB config: DBFromEnv=%v DBSQLitePath=%q", cfg.DBFromEnv, cfg.DBSQLitePath)
		}
		if cfg.MCPURL != "http://127.0.0.1:9091" || cfg.MCPToken != "vtk_test_token" {
			t.Fatalf("unexpected MCP config: url=%q token=%q", cfg.MCPURL, cfg.MCPToken)
		}
	})

	t.Run("legacy VITOOLBOX_* env vars remain supported as fallback", func(t *testing.T) {
		resetDefaultFlagSet(t)

		t.Setenv("VITOOLBOX_ADDR", ":8099")
		t.Setenv("VITOOLBOX_DATA_DIR", "/tmp/legacy-only")
		t.Setenv("VITOOLBOX_DB_SQLITE_PATH", "/tmp/legacy-only/legacy.db")
		t.Setenv("VITOOLBOX_MCP_TOKEN", "vtk_legacy")

		cfg := FromFlagsAndEnv()
		if cfg.Addr != ":8099" || cfg.DataDir != "/tmp/legacy-only" {
			t.Fatalf("legacy addr/data fallback failed: addr=%q data=%q", cfg.Addr, cfg.DataDir)
		}
		if !cfg.DBFromEnv || cfg.DBSQLitePath != "/tmp/legacy-only/legacy.db" {
			t.Fatalf("legacy DB_SQLITE_PATH fallback failed: DBFromEnv=%v path=%q", cfg.DBFromEnv, cfg.DBSQLitePath)
		}
		if cfg.MCPToken != "vtk_legacy" {
			t.Fatalf("legacy MCP_TOKEN fallback failed: %q", cfg.MCPToken)
		}
	})
}
