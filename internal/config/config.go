package config

import (
	"flag"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for the DropRelay server.
type Config struct {
	Addr                 string
	DataDir              string
	MaxFileSize          int64
	MaxBatchSize         int64
	MaxImageSize         int64
	MaxImagesPerBatch    int
	MaxFilesPerBatch     int
	MaxTextBytes         int64
	MaxPanItems          int
	MaxImgItems          int
	MaxTxtItems          int
	MaxTotalStorageBytes int64
	MinTTLSeconds        int
	MaxTTLSeconds        int
	DefaultTTLSeconds    int
	IPUploadLimitCount   int
	IPUploadWindowSec    int
	IPMaxActiveItems     int
	IPMaxActiveMB        int64
	IPUploadMaxMB        int64
	IPExtractFailLimit   int
	IPExtractWindowSec   int
	PinCodeMode          string
	CleanupInterval      time.Duration
	SecretKey            string
	AdminPassword        string
	AdminPath            string
	PublicBaseURL        string
	TrustedProxies       string
	Healthcheck          bool

	// MCP CLI stdio proxy configuration.
	MCPStdio bool
	MCPURL   string
	MCPToken string

	// Database engine configuration (SQLite default, MySQL optional).
	DBDriver     string
	DBDSN        string
	DBSQLitePath string
	DBHost       string
	DBPort       int
	DBUser       string
	DBPassword   string
	DBName       string
	DBFromEnv    bool
}

// Default returns sensible production defaults for DropRelay.
func Default() Config {
	return Config{
		Addr:                 ":8090",
		DataDir:              "./data",
		MaxFileSize:          2 * 1024 * 1024 * 1024, // 2 GB (2048 MB) per single file by default (any file type)
		MaxBatchSize:         6 * 1024 * 1024 * 1024, // 6 GB (6144 MB) per multi-file batch by default
		MaxImageSize:         25 * 1024 * 1024,       // 25 MB per image
		MaxImagesPerBatch:    20,
		MaxFilesPerBatch:     50,
		MaxTextBytes:         512 * 1024, // 512 KB text/credentials
		MaxPanItems:          200,
		MaxImgItems:          1000,
		MaxTxtItems:          2000,
		MaxTotalStorageBytes: 20 * 1024 * 1024 * 1024, // 20 GB total cap
		MinTTLSeconds:        60,                      // 1 min min
		MaxTTLSeconds:        7 * 24 * 3600,           // 7 days max
		DefaultTTLSeconds:    1800,                    // 30 min default
		IPUploadLimitCount:   20,                      // 20 creations per 60s window per IP by default
		IPUploadWindowSec:    60,                      // 60s sliding window
		IPMaxActiveItems:     30,                      // max 30 concurrent active items per IP
		IPMaxActiveMB:        6144,                    // max 6 GB (6144 MB) concurrent active storage per IP
		IPUploadMaxMB:        10240,                   // max 10 GB (10240 MB) cumulative upload traffic per window per IP
		IPExtractFailLimit:   15,                      // max 15 failed PIN/password probes per 60s window per IP before lockout
		IPExtractWindowSec:   60,                      // 60s sliding window for anti-enumeration lockout
		PinCodeMode:          "4d",                    // "4d" (4-digit default), "6d" (6-digit), or "6a" (6-char alphanumeric)
		CleanupInterval:      15 * time.Second,
		MCPURL:               "http://127.0.0.1:8090",
		DBDriver:             "sqlite",
		DBPort:               3306,
	}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// NormalizePinCodeMode normalizes user-configured PIN mode values to "4d", "6d", or "6a".
func NormalizePinCodeMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "4d", "4", "4-digit", "digit4":
		return "4d", true
	case "6d", "6", "6-digit", "digit6":
		return "6d", true
	case "6a", "alnum6", "6-alnum", "alnum":
		return "6a", true
	default:
		return "", false
	}
}

// FromFlagsAndEnv parses CLI flags and environment variables into Config.
// Primary environment variables use concise unprefixed names (e.g. ADDR, DATA_DIR,
// DB_SQLITE_PATH, ADMIN_PASSWORD, MCP_TOKEN), while legacy VITOOLBOX_* names remain
// supported as a backward-compatible fallback.
func FromFlagsAndEnv() Config {
	cfg := Default()
	dbExplicit := false
	explicitBatchMB := false

	if v := os.Getenv("PORT"); v != "" {
		cfg.Addr = ":" + v
	}
	if v := firstEnv("ADDR", "VITOOLBOX_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := firstEnv("DATA_DIR", "VITOOLBOX_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := firstEnv("PUBLIC_BASE_URL", "BASE_URL", "SITE_URL"); v != "" {
		cfg.PublicBaseURL = v
	}
	if v := firstEnv("TRUSTED_PROXIES", "VITOOLBOX_TRUSTED_PROXIES"); v != "" {
		cfg.TrustedProxies = v
	}
	if v := firstEnv("MAX_FILE_MB", "VITOOLBOX_MAX_FILE_MB"); v != "" {
		if mb, err := strconv.ParseInt(v, 10, 64); err == nil && mb > 0 {
			cfg.MaxFileSize = mb * 1024 * 1024
			if cfg.MaxBatchSize < cfg.MaxFileSize {
				cfg.MaxBatchSize = cfg.MaxFileSize * 3
			}
		}
	}
	if v := firstEnv("MAX_BATCH_MB", "VITOOLBOX_MAX_BATCH_MB"); v != "" {
		if mb, err := strconv.ParseInt(v, 10, 64); err == nil && mb > 0 {
			cfg.MaxBatchSize = mb * 1024 * 1024
			explicitBatchMB = true
		}
	}
	if v := firstEnv("SECRET", "VITOOLBOX_SECRET"); v != "" {
		cfg.SecretKey = v
	}
	if v := firstEnv("ADMIN_PASSWORD", "VITOOLBOX_ADMIN_PASSWORD"); v != "" {
		cfg.AdminPassword = v
	}
	if v := firstEnv("ADMIN_PATH", "VITOOLBOX_ADMIN_PATH"); v != "" {
		cfg.AdminPath = v
	}
	if v := os.Getenv("IP_UPLOAD_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.IPUploadLimitCount = n
		}
	}
	if v := os.Getenv("IP_UPLOAD_WINDOW_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 10 {
			cfg.IPUploadWindowSec = n
		}
	}
	if v := os.Getenv("IP_MAX_ACTIVE_ITEMS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.IPMaxActiveItems = n
		}
	}
	if v := os.Getenv("IP_MAX_ACTIVE_MB"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			cfg.IPMaxActiveMB = n
		}
	}
	if v := os.Getenv("IP_UPLOAD_MAX_MB"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			cfg.IPUploadMaxMB = n
		}
	}
	if v := os.Getenv("IP_EXTRACT_FAIL_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.IPExtractFailLimit = n
		}
	}
	if v := os.Getenv("IP_EXTRACT_WINDOW_SEC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 10 {
			cfg.IPExtractWindowSec = n
		}
	}
	if v := firstEnv("PIN_MODE", "PIN_CODE_MODE"); v != "" {
		if norm, ok := NormalizePinCodeMode(v); ok {
			cfg.PinCodeMode = norm
		}
	}
	if v := firstEnv("MCP_URL", "VITOOLBOX_MCP_URL"); v != "" {
		cfg.MCPURL = v
	}
	if v := firstEnv("MCP_TOKEN", "VITOOLBOX_MCP_TOKEN"); v != "" {
		cfg.MCPToken = v
	}

	// Database env configuration: DB_DRIVER / DB_DSN / DB_SQLITE_PATH or split MySQL fields
	// (with legacy VITOOLBOX_DB_* fallback).
	if v := firstEnv("DB_DRIVER", "VITOOLBOX_DB_DRIVER"); v != "" {
		cfg.DBDriver = v
		dbExplicit = true
	}
	if v := firstEnv("DB_DSN", "VITOOLBOX_DB_DSN"); v != "" {
		cfg.DBDSN = v
		dbExplicit = true
	}
	if v := firstEnv("DB_SQLITE_PATH", "VITOOLBOX_DB_SQLITE_PATH"); v != "" {
		cfg.DBSQLitePath = v
		dbExplicit = true
	}
	if v := firstEnv("DB_HOST", "VITOOLBOX_DB_HOST"); v != "" {
		cfg.DBHost = v
		dbExplicit = true
	}
	if v := firstEnv("DB_PORT", "VITOOLBOX_DB_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.DBPort = p
			dbExplicit = true
		}
	}
	if v := firstEnv("DB_USER", "VITOOLBOX_DB_USER"); v != "" {
		cfg.DBUser = v
		dbExplicit = true
	}
	if v := firstEnv("DB_PASSWORD", "VITOOLBOX_DB_PASSWORD"); v != "" {
		cfg.DBPassword = v
		dbExplicit = true
	}
	if v := firstEnv("DB_NAME", "VITOOLBOX_DB_NAME"); v != "" {
		cfg.DBName = v
		dbExplicit = true
	}

	var maxFileMB int64 = cfg.MaxFileSize / (1024 * 1024)
	var maxBatchMB int64 = cfg.MaxBatchSize / (1024 * 1024)
	if !explicitBatchMB && cfg.MaxBatchSize < cfg.MaxFileSize*3 {
		maxBatchMB = maxFileMB * 3
	}

	flag.StringVar(&cfg.Addr, "addr", cfg.Addr, "HTTP listen address (env ADDR / PORT)")
	flag.StringVar(&cfg.DataDir, "data", cfg.DataDir, "Directory for temporary relay storage (env DATA_DIR)")
	flag.Int64Var(&maxFileMB, "max-file-mb", maxFileMB, "Max single file size in MB (env MAX_FILE_MB)")
	flag.Int64Var(&maxBatchMB, "max-batch-mb", maxBatchMB, "Max multi-file batch size in MB (env MAX_BATCH_MB)")
	flag.StringVar(&cfg.AdminPassword, "admin-password", cfg.AdminPassword, "Initial admin console password (env ADMIN_PASSWORD; auto-generated strong password on first boot if unset)")
	flag.StringVar(&cfg.AdminPath, "admin-path", cfg.AdminPath, "Secret admin console entry path, e.g. /panel-x8k2m9p4 (env ADMIN_PATH; /admin is forbidden; auto-generated if unset)")
	flag.StringVar(&cfg.PublicBaseURL, "public-url", cfg.PublicBaseURL, "Canonical public origin URL for SEO sitemap, OpenGraph & hreflang, e.g. https://drop.example.com (env PUBLIC_BASE_URL)")
	flag.StringVar(&cfg.TrustedProxies, "trusted-proxies", cfg.TrustedProxies, "Comma-separated extra trusted proxy IPs or CIDRs in addition to loopback, RFC1918 & official Cloudflare edge CIDRs (env TRUSTED_PROXIES)")
	flag.IntVar(&cfg.IPUploadLimitCount, "ip-upload-limit", cfg.IPUploadLimitCount, "Max creations/uploads per IP within window; 0 disables limit (env IP_UPLOAD_LIMIT)")
	flag.IntVar(&cfg.IPUploadWindowSec, "ip-upload-window", cfg.IPUploadWindowSec, "Sliding window seconds for per-IP upload rate limit (env IP_UPLOAD_WINDOW_SEC)")
	flag.IntVar(&cfg.IPMaxActiveItems, "ip-max-active", cfg.IPMaxActiveItems, "Max concurrent active relay items per IP; 0 disables limit (env IP_MAX_ACTIVE_ITEMS)")
	flag.Int64Var(&cfg.IPMaxActiveMB, "ip-max-active-mb", cfg.IPMaxActiveMB, "Max concurrent active storage MB per IP; 0 disables limit (env IP_MAX_ACTIVE_MB)")
	flag.Int64Var(&cfg.IPUploadMaxMB, "ip-upload-max-mb", cfg.IPUploadMaxMB, "Max cumulative upload MB per IP within window; 0 disables limit (env IP_UPLOAD_MAX_MB)")
	flag.IntVar(&cfg.IPExtractFailLimit, "ip-extract-fail-limit", cfg.IPExtractFailLimit, "Max failed PIN/password attempts per IP within window before exponential lockout; 0 disables limit (env IP_EXTRACT_FAIL_LIMIT)")
	flag.IntVar(&cfg.IPExtractWindowSec, "ip-extract-window", cfg.IPExtractWindowSec, "Sliding window seconds for per-IP PIN/password anti-brute-force limiter (env IP_EXTRACT_WINDOW_SEC)")
	flag.StringVar(&cfg.PinCodeMode, "pin-mode", cfg.PinCodeMode, "Extraction PIN code generation mode: 4d (4-digit default), 6d (6-digit), or 6a (6-char alphanumeric) (env PIN_MODE)")
	flag.BoolVar(&cfg.Healthcheck, "healthcheck", false, "Probe local /api/stats for container healthcheck and exit")
	flag.BoolVar(&cfg.MCPStdio, "mcp-stdio", false, "Run as local MCP stdio proxy forwarding to a running DropRelay HTTP server")
	flag.StringVar(&cfg.MCPURL, "mcp-url", cfg.MCPURL, "Target DropRelay HTTP base URL or /mcp endpoint for -mcp-stdio (env MCP_URL)")
	flag.StringVar(&cfg.MCPToken, "mcp-token", cfg.MCPToken, "Optional MCP Bearer access token for -mcp-stdio (env MCP_TOKEN)")
	flag.StringVar(&cfg.DBDriver, "db-driver", cfg.DBDriver, "Database driver: sqlite (default) or mysql (env DB_DRIVER)")
	flag.StringVar(&cfg.DBDSN, "db-dsn", cfg.DBDSN, "Database DSN: SQLite file path or standard MySQL DSN (env DB_DSN)")
	flag.StringVar(&cfg.DBSQLitePath, "db-sqlite-path", cfg.DBSQLitePath, "SQLite database file path (env DB_SQLITE_PATH; default <data>/drop-relay.db)")
	flag.StringVar(&cfg.DBHost, "db-host", cfg.DBHost, "MySQL host when DSN is empty (env DB_HOST)")
	flag.IntVar(&cfg.DBPort, "db-port", cfg.DBPort, "MySQL port when DSN is empty (env DB_PORT)")
	flag.StringVar(&cfg.DBUser, "db-user", cfg.DBUser, "MySQL user when DSN is empty (env DB_USER)")
	flag.StringVar(&cfg.DBPassword, "db-password", cfg.DBPassword, "MySQL password when DSN is empty (env DB_PASSWORD)")
	flag.StringVar(&cfg.DBName, "db-name", cfg.DBName, "MySQL database name when DSN is empty (env DB_NAME)")
	flag.Parse()

	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "db-driver", "db-dsn", "db-sqlite-path", "db-host", "db-port", "db-user", "db-password", "db-name":
			dbExplicit = true
		}
	})
	cfg.DBFromEnv = dbExplicit

	if maxFileMB > 0 {
		cfg.MaxFileSize = maxFileMB * 1024 * 1024
	}
	if maxBatchMB > 0 {
		cfg.MaxBatchSize = maxBatchMB * 1024 * 1024
	}
	if cfg.MaxBatchSize < cfg.MaxFileSize {
		cfg.MaxBatchSize = cfg.MaxFileSize
	}
	if norm, ok := NormalizePinCodeMode(cfg.PinCodeMode); ok {
		cfg.PinCodeMode = norm
	} else {
		cfg.PinCodeMode = "4d"
	}

	return cfg
}
