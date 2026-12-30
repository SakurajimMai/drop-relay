package config

import (
	"flag"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for the ViToolbox Relay Server.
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
	CleanupInterval      time.Duration
	SecretKey            string
	AdminPassword        string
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

// Default returns sensible production defaults modeled after vitoolbox.com with enhanced limits.
func Default() Config {
	return Config{
		Addr:                 ":8090",
		DataDir:              "./data",
		MaxFileSize:          100 * 1024 * 1024, // 100 MB per single file
		MaxBatchSize:         300 * 1024 * 1024, // 300 MB per multi-file batch
		MaxImageSize:         25 * 1024 * 1024,  // 25 MB per image
		MaxImagesPerBatch:    20,
		MaxFilesPerBatch:     20,
		MaxTextBytes:         512 * 1024, // 512 KB text/credentials
		MaxPanItems:          200,
		MaxImgItems:          1000,
		MaxTxtItems:          2000,
		MaxTotalStorageBytes: 5 * 1024 * 1024 * 1024, // 5 GB total cap
		MinTTLSeconds:        60,                     // 1 min min
		MaxTTLSeconds:        7 * 24 * 3600,          // 7 days max
		DefaultTTLSeconds:    1800,                   // 30 min default
		CleanupInterval:      15 * time.Second,
		MCPURL:               "http://127.0.0.1:8090",
		DBDriver:             "sqlite",
		DBPort:               3306,
	}
}

// FromFlagsAndEnv parses CLI flags and environment variables into Config.
func FromFlagsAndEnv() Config {
	cfg := Default()
	dbExplicit := false

	if v := os.Getenv("PORT"); v != "" {
		cfg.Addr = ":" + v
	}
	if v := os.Getenv("VITOOLBOX_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("VITOOLBOX_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("VITOOLBOX_MAX_FILE_MB"); v != "" {
		if mb, err := strconv.ParseInt(v, 10, 64); err == nil && mb > 0 {
			cfg.MaxFileSize = mb * 1024 * 1024
			if cfg.MaxBatchSize < cfg.MaxFileSize {
				cfg.MaxBatchSize = cfg.MaxFileSize * 3
			}
		}
	}
	if v := os.Getenv("VITOOLBOX_SECRET"); v != "" {
		cfg.SecretKey = v
	}
	if v := os.Getenv("VITOOLBOX_ADMIN_PASSWORD"); v != "" {
		cfg.AdminPassword = v
	}
	if v := os.Getenv("VITOOLBOX_MCP_URL"); v != "" {
		cfg.MCPURL = v
	}
	if v := os.Getenv("VITOOLBOX_MCP_TOKEN"); v != "" {
		cfg.MCPToken = v
	}

	// Database env configuration: VITOOLBOX_DB_DRIVER / VITOOLBOX_DB_DSN or split fields.
	if v := os.Getenv("VITOOLBOX_DB_DRIVER"); v != "" {
		cfg.DBDriver = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_DSN"); v != "" {
		cfg.DBDSN = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_SQLITE_PATH"); v != "" {
		cfg.DBSQLitePath = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_HOST"); v != "" {
		cfg.DBHost = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.DBPort = p
			dbExplicit = true
		}
	}
	if v := os.Getenv("VITOOLBOX_DB_USER"); v != "" {
		cfg.DBUser = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_PASSWORD"); v != "" {
		cfg.DBPassword = v
		dbExplicit = true
	}
	if v := os.Getenv("VITOOLBOX_DB_NAME"); v != "" {
		cfg.DBName = v
		dbExplicit = true
	}

	var maxFileMB int64 = cfg.MaxFileSize / (1024 * 1024)
	var maxBatchMB int64 = cfg.MaxBatchSize / (1024 * 1024)

	flag.StringVar(&cfg.Addr, "addr", cfg.Addr, "HTTP listen address (e.g. :8080)")
	flag.StringVar(&cfg.DataDir, "data", cfg.DataDir, "Directory for temporary relay storage")
	flag.Int64Var(&maxFileMB, "max-file-mb", maxFileMB, "Max single file size in MB")
	flag.Int64Var(&maxBatchMB, "max-batch-mb", maxBatchMB, "Max multi-file batch size in MB")
	flag.StringVar(&cfg.AdminPassword, "admin-password", cfg.AdminPassword, "Initial admin console password (default admin123456 if unset)")
	flag.BoolVar(&cfg.Healthcheck, "healthcheck", false, "Probe local /api/stats for container healthcheck and exit")
	flag.BoolVar(&cfg.MCPStdio, "mcp-stdio", false, "Run as local MCP stdio proxy forwarding to a running ViToolbox HTTP server")
	flag.StringVar(&cfg.MCPURL, "mcp-url", cfg.MCPURL, "Target ViToolbox HTTP base URL or /mcp endpoint for -mcp-stdio (env VITOOLBOX_MCP_URL)")
	flag.StringVar(&cfg.MCPToken, "mcp-token", cfg.MCPToken, "Optional MCP Bearer access token for -mcp-stdio (env VITOOLBOX_MCP_TOKEN)")
	flag.StringVar(&cfg.DBDriver, "db-driver", cfg.DBDriver, "Database driver: sqlite (default) or mysql")
	flag.StringVar(&cfg.DBDSN, "db-dsn", cfg.DBDSN, "Database DSN: SQLite file path or standard MySQL DSN")
	flag.StringVar(&cfg.DBSQLitePath, "db-sqlite-path", cfg.DBSQLitePath, "SQLite database file path (default <data>/vitoolbox.db)")
	flag.StringVar(&cfg.DBHost, "db-host", cfg.DBHost, "MySQL host (when DSN is empty)")
	flag.IntVar(&cfg.DBPort, "db-port", cfg.DBPort, "MySQL port (when DSN is empty)")
	flag.StringVar(&cfg.DBUser, "db-user", cfg.DBUser, "MySQL user (when DSN is empty)")
	flag.StringVar(&cfg.DBPassword, "db-password", cfg.DBPassword, "MySQL password (when DSN is empty)")
	flag.StringVar(&cfg.DBName, "db-name", cfg.DBName, "MySQL database name (when DSN is empty)")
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

	return cfg
}
