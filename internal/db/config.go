package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"vitoolbox/internal/config"
)

const (
	// DriverSQLite is the default embedded pure-Go SQLite engine.
	DriverSQLite = "sqlite"
	// DriverMySQL is the external MySQL / MariaDB engine.
	DriverMySQL = "mysql"

	// SecretMask mirrors the storage profile secret mask used across the admin API.
	SecretMask = "********"

	// DefaultMySQLPort is used when MySQL split configuration omits a port.
	DefaultMySQLPort = 3306
	// DefaultSQLiteFileName is the SQLite database file created inside DataDir by default.
	DefaultSQLiteFileName = "drop-relay.db"
	// LegacySQLiteFileName is checked when drop-relay.db does not exist yet so existing deployments upgrade seamlessly.
	LegacySQLiteFileName = "vitoolbox.db"
	// BootstrapFileName stores admin-saved database connection settings.
	BootstrapFileName = "db_config.json"
)

// Config describes database connection settings for either SQLite or MySQL.
// It can be persisted verbatim to <DataDir>/db_config.json (bootstrap config).
type Config struct {
	Driver     string `json:"driver"`
	DSN        string `json:"dsn,omitempty"`         // SQLite file path or standard MySQL DSN
	SQLitePath string `json:"sqlite_path,omitempty"` // SQLite database file path
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	User       string `json:"user,omitempty"`
	Password   string `json:"password,omitempty"`
	Database   string `json:"database,omitempty"`
}

// Normalize trims fields, lowercases the driver and applies sensible defaults.
func (c Config) Normalize() Config {
	c.Driver = strings.ToLower(strings.TrimSpace(c.Driver))
	if c.Driver == "" {
		c.Driver = DriverSQLite
	}
	c.DSN = strings.TrimSpace(c.DSN)
	c.SQLitePath = strings.TrimSpace(c.SQLitePath)
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.Database = strings.TrimSpace(c.Database)

	if c.Driver == DriverSQLite {
		if c.SQLitePath == "" && c.DSN != "" {
			c.SQLitePath = c.DSN
		}
		if c.SQLitePath != "" {
			c.DSN = c.SQLitePath
		}
		c.Host = ""
		c.Port = 0
		c.User = ""
		c.Password = ""
		c.Database = ""
		return c
	}

	if c.Port <= 0 {
		c.Port = DefaultMySQLPort
	}
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	// When a standard MySQL DSN is supplied, it takes priority in MySQLDSN(), so
	// authoritatively sync split fields from the parsed DSN (while allowing a newly
	// typed unmasked c.Password to override an empty or masked DSN password).
	if c.DSN != "" {
		if parsed, err := mysql.ParseDSN(c.DSN); err == nil {
			c.User = strings.TrimSpace(parsed.User)
			c.Database = strings.TrimSpace(parsed.DBName)
			if h, p, ok := splitAddr(parsed.Addr); ok {
				if h != "" {
					c.Host = h
				} else {
					c.Host = "127.0.0.1"
				}
				c.Port = p
			} else {
				c.Host = "127.0.0.1"
				c.Port = DefaultMySQLPort
			}
			if (parsed.Passwd == "" || parsed.Passwd == SecretMask) && c.Password != "" && c.Password != SecretMask {
				parsed.Passwd = c.Password
				c.DSN = parsed.FormatDSN()
			} else {
				c.Password = parsed.Passwd
			}
		}
	}
	return c
}

// Validate checks that a normalized Config has all required fields.
func (c Config) Validate() error {
	c = c.Normalize()
	switch c.Driver {
	case DriverSQLite:
		if strings.ContainsRune(c.SQLitePath, '\x00') {
			return errors.New("SQLite 数据库路径包含非法字符")
		}
		return nil
	case DriverMySQL:
		if c.Password == SecretMask {
			return errors.New("MySQL 密码已脱敏或连接目标已变更，请重新输入数据库密码")
		}
		if c.DSN != "" {
			parsed, err := mysql.ParseDSN(c.DSN)
			if err != nil {
				return fmt.Errorf("MySQL DSN 格式无效: %w", err)
			}
			if parsed.Passwd == SecretMask {
				return errors.New("MySQL DSN 密码已脱敏或连接目标已变更，请重新输入数据库密码")
			}
			if parsed.DBName == "" {
				return errors.New("MySQL DSN 必须包含数据库名")
			}
			return nil
		}
		if c.Host == "" {
			return errors.New("MySQL 主机地址不能为空")
		}
		if c.Port < 1 || c.Port > 65535 {
			return errors.New("MySQL 端口号必须在 1 ~ 65535 之间")
		}
		if c.User == "" {
			return errors.New("MySQL 用户名不能为空")
		}
		if c.Database == "" {
			return errors.New("MySQL 数据库名不能为空")
		}
		return nil
	default:
		return fmt.Errorf("不支持的数据库驱动: %s（仅支持 sqlite / mysql）", c.Driver)
	}
}

// SQLiteFile returns the resolved SQLite database file path, using defaultPath when unset.
func (c Config) SQLiteFile(defaultPath string) string {
	c = c.Normalize()
	if c.SQLitePath != "" {
		return c.SQLitePath
	}
	if c.DSN != "" {
		return c.DSN
	}
	return defaultPath
}

// MySQLDSN returns a normalized standard MySQL DSN. When DSN is empty it is assembled
// from the split host/port/user/password/database fields. Required parameters
// parseTime=true, charset=utf8mb4 and loc=Local are always ensured.
func (c Config) MySQLDSN() string {
	c = c.Normalize()
	var mc *mysql.Config
	if c.DSN != "" {
		if parsed, err := mysql.ParseDSN(c.DSN); err == nil {
			mc = parsed
		}
	}
	if mc == nil {
		addr := c.Host
		if addr == "" {
			addr = "127.0.0.1"
		}
		port := c.Port
		if port <= 0 {
			port = DefaultMySQLPort
		}
		mc = mysql.NewConfig()
		mc.User = c.User
		mc.Passwd = c.Password
		mc.Net = "tcp"
		mc.Addr = fmt.Sprintf("%s:%d", addr, port)
		mc.DBName = c.Database
	}
	if mc.Net == "" {
		mc.Net = "tcp"
	}
	if mc.Params == nil {
		mc.Params = map[string]string{}
	}
	mc.ParseTime = true
	mc.Params["charset"] = "utf8mb4"
	mc.Loc = time.Local
	dsn := mc.FormatDSN()
	// Guarantee the required parameter substrings even on hosts where time.Local equals UTC.
	if !strings.Contains(dsn, "parseTime=true") {
		dsn = appendDSNParam(dsn, "parseTime", "true")
	}
	if !strings.Contains(dsn, "charset=utf8mb4") {
		dsn = appendDSNParam(dsn, "charset", "utf8mb4")
	}
	if !strings.Contains(dsn, "loc=") {
		dsn = appendDSNParam(dsn, "loc", "Local")
	}
	return dsn
}

func appendDSNParam(dsn, key, value string) string {
	if strings.Contains(dsn, "?") {
		return dsn + "&" + key + "=" + value
	}
	return dsn + "?" + key + "=" + value
}

// SQLiteDSN returns a modernc.org/sqlite DSN with WAL, busy_timeout and foreign key pragmas
// applied to every pooled connection.
func (c Config) SQLiteDSN(defaultPath string) string {
	file := c.SQLiteFile(defaultPath)
	if strings.HasPrefix(file, "file:") {
		return file
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	return "file:" + filepath.ToSlash(file) + "?" + q.Encode()
}

// EffectiveDSN returns the DSN used to open the database for the configured driver.
func (c Config) EffectiveDSN(defaultSQLitePath string) string {
	c = c.Normalize()
	if c.Driver == DriverMySQL {
		return c.MySQLDSN()
	}
	return c.SQLiteDSN(defaultSQLitePath)
}

// Masked returns a copy safe for API responses and audit details: MySQL password is replaced
// by SecretMask while SQLite paths remain visible.
func (c Config) Masked() Config {
	c = c.Normalize()
	out := c
	if out.Driver == DriverMySQL {
		if out.Password != "" {
			out.Password = SecretMask
		}
		if out.DSN != "" {
			out.DSN = maskMySQLDSN(out.DSN)
		}
	}
	return out
}

// MergeSecret merges masked/empty secret values from incoming with the saved config prev.
// Saved MySQL credentials are only restored when the effective target user and host
// (derived from DSN when DSN is non-empty, otherwise from split fields) match prev.
func (c Config) MergeSecret(prev Config) Config {
	rawHost := strings.TrimSpace(c.Host)
	out := c.Normalize()
	prev = prev.Normalize()
	if out.Driver != DriverMySQL || prev.Driver != DriverMySQL || prev.Password == "" || prev.Password == SecretMask {
		return out
	}

	if out.DSN != "" {
		mc, err := mysql.ParseDSN(out.DSN)
		if err != nil {
			// Invalid DSN: never restore saved credentials from stale split fields.
			return out
		}
		// Keep any newly supplied unmasked password (either from DSN or split-password override).
		if mc.Passwd != "" && mc.Passwd != SecretMask {
			out.Password = mc.Passwd
			return out
		}
		dsnHost := "127.0.0.1"
		if h, _, ok := splitAddr(mc.Addr); ok && h != "" {
			dsnHost = h
		}
		if mc.User == prev.User && dsnHost == prev.Host {
			if prev.DSN != "" && out.DSN == maskMySQLDSN(prev.DSN) {
				out.DSN = prev.DSN
			} else {
				mc.Passwd = prev.Password
				out.DSN = mc.FormatDSN()
			}
			out.Password = prev.Password
		}
		return out
	}

	if out.Password == SecretMask || out.Password == "" {
		if out.User == prev.User && (out.Host == prev.Host || rawHost == "") {
			out.Password = prev.Password
		}
	}
	return out
}

var rawDSNMaskPattern = regexp.MustCompile(`([A-Za-z0-9_.-]+):([^@\s]+)@`)

func maskMySQLDSN(dsn string) string {
	mc, err := mysql.ParseDSN(dsn)
	if err != nil {
		return rawDSNMaskPattern.ReplaceAllString(dsn, "${1}:"+SecretMask+"@")
	}
	if mc.Passwd != "" {
		mc.Passwd = SecretMask
	}
	return mc.FormatDSN()
}

func splitAddr(addr string) (string, int, bool) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", 0, false
	}
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return addr, DefaultMySQLPort, true
	}
	host := strings.Trim(addr[:idx], "[]")
	port, err := strconv.Atoi(addr[idx+1:])
	if err != nil || port <= 0 {
		return host, DefaultMySQLPort, true
	}
	return host, port, true
}

// DefaultSQLitePath returns <DataDir>/drop-relay.db by default, falling back to an
// existing legacy <DataDir>/vitoolbox.db file when present so upgrades preserve data.
func DefaultSQLitePath(dataDir string) string {
	primary := filepath.Join(dataDir, DefaultSQLiteFileName)
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	legacy := filepath.Join(dataDir, LegacySQLiteFileName)
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return primary
}

// BootstrapPath returns <DataDir>/db_config.json.
func BootstrapPath(dataDir string) string {
	return filepath.Join(dataDir, BootstrapFileName)
}

// LoadBootstrapConfig reads <DataDir>/db_config.json. The second return value is false
// when the file does not exist.
func LoadBootstrapConfig(dataDir string) (Config, bool, error) {
	path := BootstrapPath(dataDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, false, nil
		}
		return Config{}, false, err
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, false, fmt.Errorf("解析数据库引导配置失败: %w", err)
	}
	return c.Normalize(), true, nil
}

// SaveBootstrapConfig atomically writes <DataDir>/db_config.json with 0600 permissions.
func SaveBootstrapConfig(dataDir string, c Config) error {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(c.Normalize(), "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据库引导配置失败: %w", err)
	}
	path := BootstrapPath(dataDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("写入数据库引导配置失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("提交数据库引导配置失败: %w", err)
	}
	return nil
}

// FromConfig resolves the effective DB Config from startup Config (env/CLI) and the
// bootstrap config file. Explicit env/CLI settings (cfg.DBFromEnv) win; otherwise a saved
// bootstrap file is used; otherwise SQLite at <DataDir>/drop-relay.db is selected.
func FromConfig(cfg config.Config) Config {
	if cfg.DBFromEnv {
		c := Config{
			Driver:     cfg.DBDriver,
			DSN:        cfg.DBDSN,
			SQLitePath: cfg.DBSQLitePath,
			Host:       cfg.DBHost,
			Port:       cfg.DBPort,
			User:       cfg.DBUser,
			Password:   cfg.DBPassword,
			Database:   cfg.DBName,
		}.Normalize()
		if c.Driver == DriverSQLite && c.SQLitePath == "" && c.DSN == "" {
			c.SQLitePath = DefaultSQLitePath(cfg.DataDir)
			c.DSN = c.SQLitePath
		}
		return c
	}
	if saved, ok, err := LoadBootstrapConfig(cfg.DataDir); err == nil && ok {
		saved = saved.Normalize()
		if saved.Driver == DriverSQLite && saved.SQLitePath == "" && saved.DSN == "" {
			saved.SQLitePath = DefaultSQLitePath(cfg.DataDir)
			saved.DSN = saved.SQLitePath
		}
		return saved
	}
	return Config{Driver: DriverSQLite, SQLitePath: DefaultSQLitePath(cfg.DataDir)}.Normalize()
}
