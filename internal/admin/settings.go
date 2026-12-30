package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/db"
	"vitoolbox/internal/storage"
)

const (
	kvSessionSecret   = "admin_session_secret"
	kvPasswordSalt    = "admin_password_salt"
	kvPasswordHash    = "admin_password_hash"
	kvCustomPassword  = "admin_custom_password_saved"
	kvPolicy          = "admin_policy"
	kvActiveStorage   = "admin_active_storage"
	kvProfilePrefix   = "admin_storage_profile_"
)

type persistedSettings struct {
	SessionSecret string                                        `json:"session_secret,omitempty"`
	PasswordSalt  string                                        `json:"password_salt,omitempty"`
	PasswordHash  string                                        `json:"password_hash,omitempty"`
	Policy        *PolicyConfig                                 `json:"policy,omitempty"`
	ActiveStorage storage.BackendType                           `json:"active_storage,omitempty"`
	Profiles      map[storage.BackendType]storage.StorageConfig `json:"profiles,omitempty"`
}

// Manager manages persistent admin settings (admin_kv_settings table in SQLite/MySQL),
// authentication, session validation, rate limiting, dynamic policy, and storage backend profiles.
type Manager struct {
	mu                  sync.RWMutex
	settingsPath        string // legacy admin_settings.json path (read-only import source)
	dataDir             string
	dbMgr               *db.Manager
	ownsDB              bool
	sessionSecret       []byte
	persistedSecretHex  string
	passwordSalt        string
	passwordHash        string
	customPasswordSaved bool
	defaultPwdInUse     bool
	policy              PolicyConfig
	activeStorage       storage.BackendType
	profiles            map[storage.BackendType]storage.StorageConfig
	limiter             *LoginRateLimiter
	nowFn               func() time.Time
}

// NewManager opens its own database manager (SQLite/MySQL per config) and loads admin settings.
func NewManager(cfg config.Config) (*Manager, error) {
	return NewManagerWithDB(cfg, nil)
}

// NewManagerWithDB loads admin settings using the shared database manager. When dbMgr is nil,
// a private manager is opened from cfg and closed by Manager.Close.
func NewManagerWithDB(cfg config.Config, dbMgr *db.Manager) (*Manager, error) {
	owns := false
	if dbMgr == nil {
		if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		dbCfg := db.FromConfig(cfg)
		var err error
		dbMgr, err = db.OpenManager(context.Background(), cfg.DataDir, dbCfg)
		if err != nil {
			return nil, fmt.Errorf("init admin database: %w", err)
		}
		owns = true
	}
	m, err := newManager(cfg, dbMgr, owns)
	if err != nil {
		if owns {
			_ = dbMgr.Close()
		}
		return nil, err
	}
	return m, nil
}

func newManager(cfg config.Config, dbMgr *db.Manager, ownsDB bool) (*Manager, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	m := &Manager{
		settingsPath:  filepath.Join(cfg.DataDir, "admin_settings.json"),
		dataDir:       cfg.DataDir,
		dbMgr:         dbMgr,
		ownsDB:        ownsDB,
		policy:        PolicyFromConfig(cfg),
		activeStorage: storage.BackendLocal,
		profiles:      defaultProfiles(),
		limiter:       NewLoginRateLimiter(10, time.Minute),
		nowFn:         time.Now,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	handle := dbMgr.Current()
	kv, err := handle.AllKV(ctx)
	if err != nil {
		return nil, fmt.Errorf("load admin settings from database: %w", err)
	}

	// Smooth legacy migration: if the new DB has no admin_* keys and admin_settings.json exists, import it
	// without modifying or deleting the legacy file.
	if !hasAdminKeys(kv) {
		if ps, ok := loadLegacySettings(m.settingsPath); ok {
			legacyKV := legacySettingsKV(ps)
			if len(legacyKV) > 0 {
				if err := handle.SetKVMany(ctx, legacyKV); err != nil {
					log.Printf("⚠️ 导入旧版 admin_settings.json 到数据库失败: %v", err)
				}
				for k, v := range legacyKV {
					if _, exists := kv[k]; !exists {
						kv[k] = v
					}
				}
			}
		}
	}

	// 1. Session signing secret
	if cfg.SecretKey != "" {
		m.sessionSecret = []byte(cfg.SecretKey)
	} else if sec := strings.TrimSpace(kv[kvSessionSecret]); sec != "" {
		m.persistedSecretHex = sec
		m.sessionSecret = []byte(sec)
	} else {
		secHex, err := RandomHex(32)
		if err != nil {
			return nil, fmt.Errorf("generate admin session secret: %w", err)
		}
		m.persistedSecretHex = secHex
		m.sessionSecret = []byte(secHex)
	}

	// 2. Admin password initialization
	salt := strings.TrimSpace(kv[kvPasswordSalt])
	hash := strings.TrimSpace(kv[kvPasswordHash])
	if salt != "" && hash != "" {
		m.passwordSalt = salt
		m.passwordHash = hash
		m.customPasswordSaved = true
		m.defaultPwdInUse = VerifyPasswordHash(m.passwordSalt, m.passwordHash, DefaultAdminPassword)
	} else {
		initPwd := cfg.AdminPassword
		if initPwd == "" {
			initPwd = DefaultAdminPassword
		}
		saltHex, err := RandomHex(16)
		if err != nil {
			return nil, fmt.Errorf("generate admin password salt: %w", err)
		}
		m.passwordSalt = saltHex
		m.passwordHash = HashPassword(saltHex, initPwd)
		m.customPasswordSaved = false
		m.defaultPwdInUse = (initPwd == DefaultAdminPassword)
	}

	// 3. Policy
	if raw := strings.TrimSpace(kv[kvPolicy]); raw != "" {
		pol := m.policy
		if err := json.Unmarshal([]byte(raw), &pol); err == nil {
			if norm, err := pol.ValidateAndNormalize(); err == nil {
				m.policy = norm
			}
		}
	}

	// 4. Profiles & ActiveStorage
	for _, bt := range storage.ValidBackendTypes() {
		if raw := strings.TrimSpace(kv[kvProfilePrefix+string(bt)]); raw != "" {
			var saved storage.StorageConfig
			if err := json.Unmarshal([]byte(raw), &saved); err == nil {
				saved.Type = bt
				if bt == storage.BackendSFTP && saved.SFTPPort <= 0 {
					saved.SFTPPort = 22
				}
				m.profiles[bt] = saved
			}
		}
	}
	if raw := strings.TrimSpace(kv[kvActiveStorage]); raw != "" {
		if bt := storage.BackendType(raw); isValidBackendType(bt) {
			m.activeStorage = bt
		}
	}

	return m, nil
}

func hasAdminKeys(kv map[string]string) bool {
	for k := range kv {
		if strings.HasPrefix(k, "admin_") {
			return true
		}
	}
	return false
}

func loadLegacySettings(path string) (persistedSettings, bool) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return persistedSettings{}, false
	}
	var ps persistedSettings
	if err := json.Unmarshal(raw, &ps); err != nil {
		return persistedSettings{}, false
	}
	return ps, true
}

func legacySettingsKV(ps persistedSettings) map[string]string {
	kv := make(map[string]string)
	if ps.SessionSecret != "" {
		kv[kvSessionSecret] = ps.SessionSecret
	}
	if ps.PasswordSalt != "" && ps.PasswordHash != "" {
		kv[kvPasswordSalt] = ps.PasswordSalt
		kv[kvPasswordHash] = ps.PasswordHash
		kv[kvCustomPassword] = "1"
	}
	if ps.Policy != nil {
		if raw, err := json.Marshal(ps.Policy); err == nil {
			kv[kvPolicy] = string(raw)
		}
	}
	if ps.ActiveStorage != "" {
		kv[kvActiveStorage] = string(ps.ActiveStorage)
	}
	for bt, prof := range ps.Profiles {
		if !isValidBackendType(bt) {
			continue
		}
		prof.Type = bt
		if raw, err := json.Marshal(prof); err == nil {
			kv[kvProfilePrefix+string(bt)] = string(raw)
		}
	}
	return kv
}

// Close releases the private database manager when this Manager owns it.
func (m *Manager) Close() error {
	if m == nil || !m.ownsDB || m.dbMgr == nil {
		return nil
	}
	return m.dbMgr.Close()
}

// ExportSettingsToDB writes the current in-memory settings to target (used during hot DB switch).
func (m *Manager) ExportSettingsToDB(ctx context.Context, target *db.DB) error {
	if target == nil {
		return errors.New("target database is nil")
	}
	m.mu.RLock()
	kv := m.settingsKVLocked()
	m.mu.RUnlock()
	return target.SetKVMany(ctx, kv)
}

func defaultProfiles() map[storage.BackendType]storage.StorageConfig {
	return map[storage.BackendType]storage.StorageConfig{
		storage.BackendLocal: {
			Type: storage.BackendLocal,
		},
		storage.BackendS3: {
			Type:   storage.BackendS3,
			UseSSL: true,
		},
		storage.BackendR2: {
			Type:   storage.BackendR2,
			Region: "auto",
			UseSSL: true,
		},
		storage.BackendOSS: {
			Type:   storage.BackendOSS,
			UseSSL: true,
		},
		storage.BackendCOS: {
			Type:   storage.BackendCOS,
			UseSSL: true,
		},
		storage.BackendSFTP: {
			Type:     storage.BackendSFTP,
			SFTPPort: 22,
		},
	}
}

func isValidBackendType(bt storage.BackendType) bool {
	for _, valid := range storage.ValidBackendTypes() {
		if bt == valid {
			return true
		}
	}
	return false
}

// RateLimiter returns the IP login failure rate limiter.
func (m *Manager) RateLimiter() *LoginRateLimiter {
	return m.limiter
}

// SetNowFunc overrides the internal clock for testing.
func (m *Manager) SetNowFunc(fn func() time.Time) {
	m.mu.Lock()
	if fn != nil {
		m.nowFn = fn
	}
	m.mu.Unlock()
	m.limiter.SetNowFunc(fn)
}

// DefaultPasswordInUse reports whether the default "admin123456" password is currently active.
func (m *Manager) DefaultPasswordInUse() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultPwdInUse
}

// IsRequestAuthenticated checks Authorization: Bearer <token> or vitoolbox_admin_session cookie.
func (m *Manager) IsRequestAuthenticated(r *http.Request) bool {
	m.mu.RLock()
	secret := m.sessionSecret
	pwdHash := m.passwordHash
	now := m.nowFn()
	m.mu.RUnlock()

	if bearer := ExtractBearerToken(r); bearer != "" {
		if VerifySessionToken(secret, pwdHash, bearer, now) {
			return true
		}
	}
	if cookieTok := ExtractCookieToken(r); cookieTok != "" {
		if VerifySessionToken(secret, pwdHash, cookieTok, now) {
			return true
		}
	}
	return false
}

// Login verifies the admin password and mints a 24-hour signed session token.
func (m *Manager) Login(password string) (string, bool, error) {
	m.mu.RLock()
	salt := m.passwordSalt
	hash := m.passwordHash
	secret := m.sessionSecret
	defInUse := m.defaultPwdInUse
	now := m.nowFn()
	m.mu.RUnlock()

	if !VerifyPasswordHash(salt, hash, password) {
		return "", false, ErrWrongPassword
	}
	tok, err := IssueSessionToken(secret, hash, now)
	if err != nil {
		return "", false, err
	}
	return tok, defInUse, nil
}

// ChangePassword rotates the admin password, persists the new salted hash,
// and automatically invalidates all previously issued session tokens.
func (m *Manager) ChangePassword(currentPassword, newPassword string) error {
	if len(newPassword) < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if len(newPassword) > 128 {
		return ErrPasswordTooLong
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if !VerifyPasswordHash(m.passwordSalt, m.passwordHash, currentPassword) {
		return ErrWrongPassword
	}

	newSalt, err := RandomHex(16)
	if err != nil {
		return err
	}
	newHash := HashPassword(newSalt, newPassword)

	prevSalt, prevHash, prevSaved, prevDef := m.passwordSalt, m.passwordHash, m.customPasswordSaved, m.defaultPwdInUse
	m.passwordSalt = newSalt
	m.passwordHash = newHash
	m.customPasswordSaved = true
	m.defaultPwdInUse = (newPassword == DefaultAdminPassword)

	if err := m.saveLocked(); err != nil {
		m.passwordSalt, m.passwordHash, m.customPasswordSaved, m.defaultPwdInUse = prevSalt, prevHash, prevSaved, prevDef
		return err
	}
	return nil
}

// Policy returns a snapshot of the active PolicyConfig.
func (m *Manager) Policy() PolicyConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.policy
}

// UpdatePolicy validates, hot-applies, and persists a new PolicyConfig.
func (m *Manager) UpdatePolicy(next PolicyConfig) (PolicyConfig, error) {
	norm, err := next.ValidateAndNormalize()
	if err != nil {
		return PolicyConfig{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	prev := m.policy
	m.policy = norm
	if err := m.saveLocked(); err != nil {
		m.policy = prev
		return PolicyConfig{}, err
	}
	return norm, nil
}

// ActiveStorage returns the currently active storage backend type.
func (m *Manager) ActiveStorage() storage.BackendType {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeStorage
}

// Profile returns the unmasked StorageConfig for bt (for internal driver initialization).
func (m *Manager) Profile(bt storage.BackendType) (storage.StorageConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.profiles[bt]
	return p, ok
}

// MaskedProfiles returns all 6 storage profiles with secrets masked as "********".
func (m *Manager) MaskedProfiles() map[storage.BackendType]storage.StorageConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make(map[storage.BackendType]storage.StorageConfig, len(m.profiles))
	for _, bt := range storage.ValidBackendTypes() {
		p, ok := m.profiles[bt]
		if !ok {
			p = storage.StorageConfig{Type: bt}
		}
		p.Type = bt
		out[bt] = p.Masked()
	}
	return out
}

// MergeProfileSecrets merges "********" placeholders in incoming with saved real secrets for incoming.Type.
func (m *Manager) MergeProfileSecrets(incoming storage.StorageConfig) (storage.StorageConfig, error) {
	bt := incoming.Type
	if !isValidBackendType(bt) {
		if strings.TrimSpace(string(bt)) == "" {
			return storage.StorageConfig{}, errors.New("存储引擎类型不能为空")
		}
		return storage.StorageConfig{}, fmt.Errorf("不支持的存储引擎类型: %s", bt)
	}
	m.mu.RLock()
	prev := m.profiles[bt]
	m.mu.RUnlock()

	merged := incoming.MergeSecretsFrom(prev)
	merged.Type = bt
	if bt == storage.BackendSFTP && merged.SFTPPort == 0 {
		merged.SFTPPort = 22
	}
	return merged, nil
}

// SaveStorageState atomically updates an optional profile and/or activeStorage and persists to database.
func (m *Manager) SaveStorageState(updatedProfile *storage.StorageConfig, newActive storage.BackendType) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var prevProfile storage.StorageConfig
	var hadPrev bool
	if updatedProfile != nil {
		if !isValidBackendType(updatedProfile.Type) {
			return fmt.Errorf("不支持的存储引擎类型: %s", updatedProfile.Type)
		}
		prevProfile, hadPrev = m.profiles[updatedProfile.Type]
		m.profiles[updatedProfile.Type] = *updatedProfile
	}

	prevActive := m.activeStorage
	if newActive != "" {
		if !isValidBackendType(newActive) {
			if updatedProfile != nil && hadPrev {
				m.profiles[updatedProfile.Type] = prevProfile
			}
			return fmt.Errorf("不支持的存储引擎类型: %s", newActive)
		}
		m.activeStorage = newActive
	}

	if err := m.saveLocked(); err != nil {
		m.activeStorage = prevActive
		if updatedProfile != nil && hadPrev {
			m.profiles[updatedProfile.Type] = prevProfile
		}
		return err
	}
	return nil
}

func (m *Manager) settingsKVLocked() map[string]string {
	kv := map[string]string{
		kvActiveStorage: string(m.activeStorage),
	}
	if m.persistedSecretHex != "" {
		kv[kvSessionSecret] = m.persistedSecretHex
	}
	if m.customPasswordSaved {
		kv[kvPasswordSalt] = m.passwordSalt
		kv[kvPasswordHash] = m.passwordHash
		kv[kvCustomPassword] = "1"
	}
	if raw, err := json.Marshal(m.policy); err == nil {
		kv[kvPolicy] = string(raw)
	}
	for _, bt := range storage.ValidBackendTypes() {
		if prof, ok := m.profiles[bt]; ok {
			prof.Type = bt
			if raw, err := json.Marshal(prof); err == nil {
				kv[kvProfilePrefix+string(bt)] = string(raw)
			}
		}
	}
	return kv
}

func (m *Manager) saveLocked() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if m.dbMgr == nil || m.dbMgr.Current() == nil {
		return errors.New("database not initialized")
	}
	if err := m.dbMgr.Current().SetKVMany(ctx, m.settingsKVLocked()); err != nil {
		return fmt.Errorf("persist admin settings: %w", err)
	}
	return nil
}
