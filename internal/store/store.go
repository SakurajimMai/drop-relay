package store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/config"
	"vitoolbox/internal/db"
	"vitoolbox/internal/storage"
)

var (
	ErrNotFound         = errors.New("提取码不存在、已过期或已物理销毁")
	ErrBurned           = errors.New("该内容已触发阅后即焚或达到提取次数上限，已自动销毁")
	ErrPasswordRequired = errors.New("该内容受访问密码保护，请输入密码")
	ErrInvalidPassword  = errors.New("访问密码错误")
	ErrQuotaExceeded    = errors.New("服务器当前中转配额已满，请稍后再试")
	ErrRateLimited      = errors.New("当前 IP 上传或创建过于频繁，请稍后再试")
	ErrInvalidInput     = errors.New("请求参数不合法")
)

type persistedState struct {
	TotalProcessed int64        `json:"total_processed"`
	Items          []*RelayItem `json:"items"`
}

type itemWipeTarget struct {
	code        string
	storageType storage.BackendType
}

type inFlightReservation struct {
	kind     Kind
	size     int64
	clientIP string
}

// Store manages temporary relay items across pluggable storage backends with automatic expiration cleanup.
type Store struct {
	cfg             config.Config
	adminMgr        *admin.Manager
	dbMgr           *db.Manager
	audit           *audit.Service
	mu              sync.Mutex
	items           map[string]*RelayItem
	reserved        map[string]inFlightReservation
	uploadSessions  map[string]*chunkedUploadSession
	ipCreateHistory map[string][]ipCreateEvent
	ipRateAudit     map[string]ipAuditDebounceState
	ipExtract       map[string]*ipExtractState
	ipExtractAudit  map[string]ipAuditDebounceState
	totalProcessed  int64
	secret          []byte
	itemsDir        string
	tmpDir          string
	chunksDir       string
	metaPath        string

	lastPersisted      map[string]string
	lastTotalProcessed int64

	drvMu              sync.Mutex
	defaultLocalDriver storage.Driver
	drivers            map[storage.BackendType]storage.Driver

	stopCh chan struct{}
	wg     sync.WaitGroup
	nowFn  func() time.Time
}

// New initializes a Store at cfg.DataDir, opens SQLite/MySQL, loads persistent admin settings & storage drivers,
// and starts the background janitor.
func New(cfg config.Config) (*Store, error) {
	itemsDir := filepath.Join(cfg.DataDir, "items")
	tmpDir := filepath.Join(cfg.DataDir, "tmp")
	chunksDir := filepath.Join(tmpDir, "chunks")
	if err := os.MkdirAll(itemsDir, 0o750); err != nil {
		return nil, fmt.Errorf("create items dir: %w", err)
	}
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return nil, fmt.Errorf("create tmp dir: %w", err)
	}
	if err := os.MkdirAll(chunksDir, 0o750); err != nil {
		return nil, fmt.Errorf("create chunks dir: %w", err)
	}

	// Clean stale one-shot temp uploads from previous runs while preserving resumable chunks/ directory.
	if entries, err := os.ReadDir(tmpDir); err == nil {
		for _, e := range entries {
			if e.Name() == "chunks" {
				continue
			}
			_ = os.RemoveAll(filepath.Join(tmpDir, e.Name()))
		}
	}

	dbCfg := db.FromConfig(cfg)
	dbMgr, err := db.OpenManager(context.Background(), cfg.DataDir, dbCfg)
	if err != nil {
		return nil, fmt.Errorf("init database (%s): %w", dbCfg.Driver, err)
	}

	adminMgr, err := admin.NewManagerWithDB(cfg, dbMgr)
	if err != nil {
		_ = dbMgr.Close()
		return nil, fmt.Errorf("init admin settings: %w", err)
	}

	defaultLocalDrv, err := storage.NewDriver(storage.StorageConfig{Type: storage.BackendLocal}, itemsDir)
	if err != nil {
		_ = dbMgr.Close()
		return nil, fmt.Errorf("init local storage driver: %w", err)
	}

	secret := []byte(cfg.SecretKey)
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			_ = dbMgr.Close()
			return nil, fmt.Errorf("generate secret: %w", err)
		}
	}

	s := &Store{
		cfg:                cfg,
		adminMgr:           adminMgr,
		dbMgr:              dbMgr,
		audit:              audit.NewService(dbMgr),
		items:              make(map[string]*RelayItem),
		reserved:           make(map[string]inFlightReservation),
		uploadSessions:     make(map[string]*chunkedUploadSession),
		ipCreateHistory:    make(map[string][]ipCreateEvent),
		ipRateAudit:        make(map[string]ipAuditDebounceState),
		ipExtract:          make(map[string]*ipExtractState),
		ipExtractAudit:     make(map[string]ipAuditDebounceState),
		secret:             secret,
		itemsDir:           itemsDir,
		tmpDir:             tmpDir,
		chunksDir:          chunksDir,
		metaPath:           filepath.Join(cfg.DataDir, "metadata.json"),
		lastPersisted:      make(map[string]string),
		defaultLocalDriver: defaultLocalDrv,
		drivers:            make(map[storage.BackendType]storage.Driver),
		stopCh:             make(chan struct{}),
		nowFn:              time.Now,
	}

	pol := adminMgr.Policy()
	s.audit.ConfigureRetention(pol.AuditRetentionDays, pol.AuditMaxEntries)
	trimCtx, trimCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, _ = s.audit.TrimNow(trimCtx)
	trimCancel()

	// Initialize configured local profile driver (or share defaultLocalDriver if LocalDir is empty).
	if localProf, ok := adminMgr.Profile(storage.BackendLocal); ok && strings.TrimSpace(localProf.LocalDir) != "" {
		if customLocal, err := storage.NewDriver(localProf, itemsDir); err == nil {
			s.drivers[storage.BackendLocal] = customLocal
		} else {
			log.Printf("⚠️ 自定义本地存储目录初始化失败 (%v)，回退至默认目录 %s", err, itemsDir)
			s.drivers[storage.BackendLocal] = defaultLocalDrv
		}
	} else {
		s.drivers[storage.BackendLocal] = defaultLocalDrv
	}

	// Pre-initialize active non-local driver if configured.
	activeType := adminMgr.ActiveStorage()
	if activeType != "" && activeType != storage.BackendLocal {
		if prof, ok := adminMgr.Profile(activeType); ok {
			if drv, err := storage.NewDriver(prof, itemsDir); err == nil {
				s.drivers[activeType] = drv
			} else {
				log.Printf("⚠️ 当前生效存储引擎 [%s] 初始化失败 (%v)，已自动回退至本地存储 [local]", activeType, err)
				_ = adminMgr.SaveStorageState(nil, storage.BackendLocal)
			}
		}
	}

	s.loadSnapshot()
	s.loadChunkedSessions()
	s.CleanupExpired()

	interval := cfg.CleanupInterval
	if interval <= 0 {
		interval = 15 * time.Second
	}
	s.wg.Add(1)
	go s.janitorLoop(interval)

	return s, nil
}

// Close stops the background janitor, closes all cached storage drivers and the database pool cleanly.
func (s *Store) Close() {
	close(s.stopCh)
	s.wg.Wait()

	s.drvMu.Lock()
	closed := make(map[storage.Driver]bool)
	for _, drv := range s.drivers {
		if drv != nil && !closed[drv] {
			_ = drv.Close()
			closed[drv] = true
		}
	}
	if s.defaultLocalDriver != nil && !closed[s.defaultLocalDriver] {
		_ = s.defaultLocalDriver.Close()
	}
	s.drvMu.Unlock()

	if s.dbMgr != nil {
		_ = s.dbMgr.Close()
	}
}

// Admin returns the persistent admin settings & auth manager.
func (s *Store) Admin() *admin.Manager {
	return s.adminMgr
}

// Database returns the database manager (SQLite/MySQL) for status, config and hot switch.
func (s *Store) Database() *db.Manager {
	return s.dbMgr
}

// Audit returns the audit log service backed by the active database.
func (s *Store) Audit() *audit.Service {
	return s.audit
}

// ItemsDir returns the default local items directory (<DataDir>/items).
func (s *Store) ItemsDir() string {
	return s.itemsDir
}

// Policy returns the live, hot-reloadable PolicyConfig.
func (s *Store) Policy() admin.PolicyConfig {
	return s.adminMgr.Policy()
}

// ActiveStorage returns the currently active storage backend type.
func (s *Store) ActiveStorage() storage.BackendType {
	st := s.adminMgr.ActiveStorage()
	if st == "" {
		return storage.BackendLocal
	}
	return st
}

// resolveDriver returns the storage.Driver for stType, initializing and caching it from saved
// profiles on demand, and falling back to the default local driver if stType is empty.
func (s *Store) resolveDriver(stType storage.BackendType) (storage.Driver, error) {
	if stType == "" {
		stType = storage.BackendLocal
	}

	s.drvMu.Lock()
	defer s.drvMu.Unlock()

	if drv, ok := s.drivers[stType]; ok && drv != nil {
		return drv, nil
	}
	if stType == storage.BackendLocal {
		s.drivers[storage.BackendLocal] = s.defaultLocalDriver
		return s.defaultLocalDriver, nil
	}

	prof, ok := s.adminMgr.Profile(stType)
	if !ok {
		return nil, fmt.Errorf("未找到存储引擎 [%s] 的配置", stType)
	}
	prof.Type = stType
	drv, err := storage.NewDriver(prof, s.itemsDir)
	if err != nil {
		return nil, err
	}
	s.drivers[stType] = drv
	return drv, nil
}

// UpdateStorageSettings updates a storage profile (merging masked "********" secrets) and optionally
// validates, initializes, and switches the active storage engine.
func (s *Store) UpdateStorageSettings(incoming storage.StorageConfig, setActive *bool, requestedActive storage.BackendType) (storage.BackendType, storage.StorageConfig, error) {
	currentActive := s.ActiveStorage()

	var mergedProfile *storage.StorageConfig
	if strings.TrimSpace(string(incoming.Type)) != "" {
		merged, err := s.adminMgr.MergeProfileSecrets(incoming)
		if err != nil {
			return "", storage.StorageConfig{}, err
		}
		mergedProfile = &merged
	}

	wantActivate := false
	var targetActive storage.BackendType
	if setActive != nil {
		if *setActive {
			wantActivate = true
			targetActive = requestedActive
			if targetActive == "" && mergedProfile != nil {
				targetActive = mergedProfile.Type
			}
			if targetActive == "" {
				return "", storage.StorageConfig{}, errors.New("请指定需要设为当前生效的存储引擎类型")
			}
		}
	} else if requestedActive != "" {
		wantActivate = true
		targetActive = requestedActive
	}

	// Determine if we must validate & build a driver now (either activating targetActive,
	// or updating the profile of the backend that is ALREADY active).
	var newActiveToSave storage.BackendType
	if wantActivate {
		var targetProf storage.StorageConfig
		if mergedProfile != nil && mergedProfile.Type == targetActive {
			targetProf = *mergedProfile
		} else {
			saved, ok := s.adminMgr.Profile(targetActive)
			if !ok {
				return "", storage.StorageConfig{}, fmt.Errorf("不支持的存储引擎类型: %s", targetActive)
			}
			saved.Type = targetActive
			targetProf = saved
		}

		if err := targetProf.Validate(); err != nil {
			return "", storage.StorageConfig{}, err
		}
		drv, err := storage.NewDriver(targetProf, s.itemsDir)
		if err != nil {
			return "", storage.StorageConfig{}, err
		}

		newActiveToSave = targetActive
		if err := s.adminMgr.SaveStorageState(mergedProfile, newActiveToSave); err != nil {
			_ = drv.Close()
			return "", storage.StorageConfig{}, err
		}

		s.drvMu.Lock()
		s.drivers[targetActive] = drv
		s.drvMu.Unlock()
	} else {
		// Not switching active storage. If updating the currently active profile, validate & refresh its driver.
		if mergedProfile != nil && mergedProfile.Type == currentActive {
			if err := mergedProfile.Validate(); err != nil {
				return "", storage.StorageConfig{}, err
			}
			drv, err := storage.NewDriver(*mergedProfile, s.itemsDir)
			if err != nil {
				return "", storage.StorageConfig{}, err
			}
			if err := s.adminMgr.SaveStorageState(mergedProfile, ""); err != nil {
				_ = drv.Close()
				return "", storage.StorageConfig{}, err
			}
			s.drvMu.Lock()
			s.drivers[currentActive] = drv
			s.drvMu.Unlock()
		} else {
			if err := s.adminMgr.SaveStorageState(mergedProfile, ""); err != nil {
				return "", storage.StorageConfig{}, err
			}
			// Drop any cached inactive driver for the modified profile so future operations rebuild with new config.
			if mergedProfile != nil {
				s.drvMu.Lock()
				delete(s.drivers, mergedProfile.Type)
				s.drvMu.Unlock()
			}
		}
	}

	finalActive := s.ActiveStorage()
	returnType := finalActive
	if mergedProfile != nil {
		returnType = mergedProfile.Type
	}
	outProf, _ := s.adminMgr.Profile(returnType)
	outProf.Type = returnType
	return finalActive, outProf.Masked(), nil
}

func (s *Store) janitorLoop(interval time.Duration) {
	defer s.wg.Done()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.CleanupExpired()
		case <-s.stopCh:
			return
		}
	}
}

func (s *Store) localBaseDir() string {
	if prof, ok := s.adminMgr.Profile(storage.BackendLocal); ok && strings.TrimSpace(prof.LocalDir) != "" {
		if abs, err := filepath.Abs(strings.TrimSpace(prof.LocalDir)); err == nil {
			return abs
		}
	}
	if abs, err := filepath.Abs(s.itemsDir); err == nil {
		return abs
	}
	return s.itemsDir
}

func (s *Store) wipeTargets(targets []itemWipeTarget) {
	if len(targets) == 0 {
		return
	}
	for _, t := range targets {
		s.wipeSingleTarget(t)
	}
}

func (s *Store) wipeSingleTarget(t itemWipeTarget) {
	if t.code == "" {
		return
	}
	stType := t.storageType
	if stType == "" {
		stType = storage.BackendLocal
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if drv, err := s.resolveDriver(stType); err == nil && drv != nil {
		_ = drv.DeletePrefix(ctx, t.code+"/")
		if stType == storage.BackendLocal && drv != s.defaultLocalDriver && s.defaultLocalDriver != nil {
			_ = s.defaultLocalDriver.DeletePrefix(ctx, t.code+"/")
		}
	} else if stType == storage.BackendLocal && s.defaultLocalDriver != nil {
		_ = s.defaultLocalDriver.DeletePrefix(ctx, t.code+"/")
	}
}

func (s *Store) loadSnapshot() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	handle := s.dbMgr.Current()
	rows, totalProcessed, err := handle.LoadRelayItems(ctx)
	if err != nil {
		log.Printf("⚠️ 从数据库加载中转项失败: %v", err)
	}
	// Smooth legacy import: if the new DB has no relay data and metadata.json exists, import it
	// without modifying or deleting the legacy file.
	if err == nil && len(rows) == 0 && totalProcessed == 0 {
		if legacyRows, legacyTotal, ok := s.loadLegacyMetadata(); ok {
			rows = legacyRows
			totalProcessed = legacyTotal
			if impErr := handle.ReplaceRelayState(ctx, rows, totalProcessed); impErr != nil {
				log.Printf("⚠️ 导入旧版 metadata.json 到数据库失败: %v", impErr)
			}
		}
	}

	s.totalProcessed = totalProcessed
	now := s.nowFn()
	localBase := s.localBaseDir()

	// Track what the database currently holds so incremental saves know what to delete/update.
	for _, row := range rows {
		if row.Code == "" {
			continue
		}
		it := relayItemFromRow(row)
		if it != nil {
			s.lastPersisted[it.Code] = fingerprintItem(it)
		}
	}
	s.lastTotalProcessed = totalProcessed

	changed := false
	var expiredTargets []itemWipeTarget
	for _, row := range rows {
		it := relayItemFromRow(row)
		if it == nil || it.Code == "" {
			continue
		}
		if it.StorageType == "" {
			it.StorageType = storage.BackendLocal
		}
		if it.StorageType == storage.BackendLocal {
			dirPrimary := filepath.Join(localBase, it.Code)
			dirFallback := filepath.Join(s.itemsDir, it.Code)
			_, err1 := os.Stat(dirPrimary)
			_, err2 := os.Stat(dirFallback)
			if err1 != nil && err2 != nil {
				changed = true
				continue
			}
		}
		if now.After(it.ExpiresAt) || (it.Burned && (it.LeaseExpiresAt.IsZero() || now.After(it.LeaseExpiresAt))) {
			expiredTargets = append(expiredTargets, itemWipeTarget{code: it.Code, storageType: it.StorageType})
			changed = true
			continue
		}
		s.items[it.Code] = it
	}

	s.wipeTargets(expiredTargets)

	// Remove any orphan directories in default itemsDir not tracked in s.items.
	if entries, err := os.ReadDir(s.itemsDir); err == nil {
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if _, ok := s.items[name]; !ok {
				_ = s.defaultLocalDriver.DeletePrefix(context.Background(), name+"/")
			}
		}
	}

	if changed {
		s.saveSnapshotLocked()
	}
}

func (s *Store) saveSnapshotLocked() {
	if s.dbMgr == nil {
		return
	}
	handle := s.dbMgr.Current()
	if handle == nil {
		return
	}

	current := make(map[string]string, len(s.items))
	upserts := make([]db.RelayItemRow, 0)
	for code, it := range s.items {
		fp := fingerprintItem(it)
		current[code] = fp
		if s.lastPersisted[code] != fp {
			upserts = append(upserts, relayItemToRow(it))
		}
	}
	var deletes []string
	for code := range s.lastPersisted {
		if _, ok := s.items[code]; !ok {
			deletes = append(deletes, code)
		}
	}
	var totalPtr *int64
	if s.totalProcessed != s.lastTotalProcessed {
		t := s.totalProcessed
		totalPtr = &t
	}
	if len(upserts) == 0 && len(deletes) == 0 && totalPtr == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := handle.SyncRelayState(ctx, upserts, deletes, totalPtr); err != nil {
		log.Printf("⚠️ 持久化中转项状态到数据库失败: %v", err)
		return
	}
	for _, code := range deletes {
		delete(s.lastPersisted, code)
	}
	for code, fp := range current {
		s.lastPersisted[code] = fp
	}
	s.lastTotalProcessed = s.totalProcessed
}

// CleanupExpired sweeps expired or burned-past-lease items and deletes their stored objects.
func (s *Store) CleanupExpired() int {
	var toWipe []itemWipeTarget
	now := s.nowFn()

	s.mu.Lock()
	changed := false
	for code, it := range s.items {
		expired := !now.Before(it.ExpiresAt)
		leaseDone := it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))
		if (expired || leaseDone) && it.activeStreams == 0 {
			delete(s.items, code)
			toWipe = append(toWipe, itemWipeTarget{code: code, storageType: it.StorageType})
			changed = true
		}
	}
	if changed {
		s.saveSnapshotLocked()
	}
	winSec := s.Policy().IPUploadWindowSeconds
	if winSec < 10 {
		winSec = 60
	}
	s.gcIPRateStateLocked(now, time.Duration(winSec)*time.Second)
	expiredSessions := s.collectExpiredChunkedSessionsLocked(now)
	s.mu.Unlock()

	s.wipeTargets(toWipe)
	s.wipeChunkedSessions(expiredSessions)
	return len(toWipe)
}

// PurgeAll force-destroys all active relay items across all storage backends.
func (s *Store) PurgeAll() int {
	var toWipe []itemWipeTarget
	purged := 0

	s.mu.Lock()
	now := s.nowFn()
	for code, it := range s.items {
		purged++
		if it.activeStreams == 0 {
			delete(s.items, code)
			toWipe = append(toWipe, itemWipeTarget{code: code, storageType: it.StorageType})
		} else {
			it.Burned = true
			it.LeaseExpiresAt = time.Time{}
			it.ExpiresAt = now.Add(-time.Second)
		}
	}
	if purged > 0 {
		s.saveSnapshotLocked()
	}
	abortedSessions := s.collectAllChunkedSessionsLocked()
	s.mu.Unlock()

	s.wipeTargets(toWipe)
	s.wipeChunkedSessions(abortedSessions)
	return purged
}

// ForceDestroy immediately destroys an item by code without requiring the item's user password.
func (s *Store) ForceDestroy(code string) error {
	var target *itemWipeTarget

	s.mu.Lock()
	now := s.nowFn()
	it, ok := s.items[code]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	alreadyExpired := !now.Before(it.ExpiresAt)
	if it.activeStreams == 0 {
		delete(s.items, code)
		t := itemWipeTarget{code: code, storageType: it.StorageType}
		target = &t
	} else {
		it.Burned = true
		it.LeaseExpiresAt = time.Time{}
		it.ExpiresAt = now.Add(-time.Second)
	}
	s.saveSnapshotLocked()
	s.mu.Unlock()

	if target != nil {
		s.wipeSingleTarget(*target)
	}
	if alreadyExpired {
		return ErrNotFound
	}
	return nil
}

// ListAdminItems returns active items sorted newest-first, optionally filtered by kind and search query q.
func (s *Store) ListAdminItems(kindFilter, query string) []AdminItemView {
	kf := strings.ToLower(strings.TrimSpace(kindFilter))
	if kf == "all" {
		kf = ""
	}
	q := strings.ToLower(strings.TrimSpace(query))

	s.mu.Lock()
	now := s.nowFn()
	out := make([]AdminItemView, 0, len(s.items))
	for _, it := range s.items {
		if !now.Before(it.ExpiresAt) || (it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))) {
			continue
		}
		if kf != "" && string(it.Kind) != kf {
			continue
		}
		if q != "" && !matchesAdminQuery(it, q) {
			continue
		}
		out = append(out, it.ToAdminView(now))
	}
	s.mu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func matchesAdminQuery(it *RelayItem, q string) bool {
	if strings.Contains(strings.ToLower(it.Code), q) {
		return true
	}
	if it.Title != "" && strings.Contains(strings.ToLower(it.Title), q) {
		return true
	}
	for _, f := range it.Files {
		if strings.Contains(strings.ToLower(f.Name), q) {
			return true
		}
	}
	return false
}

// StorageBreakdown returns active item counts grouped across all 6 supported storage backends.
func (s *Store) StorageBreakdown() map[string]int {
	bd := make(map[string]int, 6)
	for _, bt := range storage.ValidBackendTypes() {
		bd[string(bt)] = 0
	}

	s.mu.Lock()
	now := s.nowFn()
	for _, it := range s.items {
		if !now.Before(it.ExpiresAt) || (it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))) {
			continue
		}
		st := it.StorageType
		if st == "" {
			st = storage.BackendLocal
		}
		bd[string(st)]++
	}
	s.mu.Unlock()
	return bd
}

// NewTempFile creates a staging file inside DataDir/tmp on the local filesystem.
func (s *Store) NewTempFile() (*os.File, error) {
	return os.CreateTemp(s.tmpDir, "upload-*.tmp")
}

// PublicLimits returns configured item/batch/TTL limits for public UI without node-wide counters.
func (s *Store) PublicLimits() PublicLimits {
	pol := s.Policy()
	return PublicLimits{
		MaxFileSize:       pol.MaxFileMB * 1024 * 1024,
		MaxBatchSize:      pol.MaxBatchMB * 1024 * 1024,
		MaxImageSize:      pol.MaxImageMB * 1024 * 1024,
		MaxTextBytes:      pol.MaxTextKB * 1024,
		MaxFilesPerBatch:  pol.MaxFilesPerBatch,
		MaxImagesPerBatch: pol.MaxImagesPerBatch,
		DefaultTTLSeconds: pol.DefaultTTLSeconds,
		MaxTTLSeconds:     pol.MaxTTLSeconds,
	}
}

// Stats returns live capacity and quota figures reflecting the active PolicyConfig.
func (s *Store) Stats() Stats {
	pol := s.Policy()

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	st := Stats{
		PanMax:              pol.MaxPanItems,
		ImgBatchesMax:       pol.MaxImgItems,
		ImgFilesMax:         pol.MaxImgItems * 10,
		TxtMax:              pol.MaxTxtItems,
		TotalBytesMax:       pol.MaxTotalStorageMB * 1024 * 1024,
		MaxFileSize:         pol.MaxFileMB * 1024 * 1024,
		MaxBatchSize:        pol.MaxBatchMB * 1024 * 1024,
		MaxImageSize:        pol.MaxImageMB * 1024 * 1024,
		MaxTextBytes:        pol.MaxTextKB * 1024,
		MaxFilesPerBatch:    pol.MaxFilesPerBatch,
		MaxImagesPerBatch:   pol.MaxImagesPerBatch,
		DefaultTTLSeconds:   pol.DefaultTTLSeconds,
		MaxTTLSeconds:       pol.MaxTTLSeconds,
		TotalProcessedCount: s.totalProcessed,
	}

	for _, it := range s.items {
		if !now.Before(it.ExpiresAt) || (it.Burned && (it.LeaseExpiresAt.IsZero() || !now.Before(it.LeaseExpiresAt))) {
			continue
		}
		st.TotalBytesUsed += it.TotalSize
		switch it.Kind {
		case KindPan:
			st.PanUsed++
		case KindImg:
			st.ImgBatchesUsed++
			st.ImgFilesUsed += len(it.Files)
		case KindTxt:
			st.TxtUsed++
		}
	}
	return st
}

func (s *Store) normalizeTTL(ttl int, pol admin.PolicyConfig) int {
	if ttl <= 0 {
		ttl = pol.DefaultTTLSeconds
	}
	minTTL := s.cfg.MinTTLSeconds
	if minTTL <= 0 {
		minTTL = 60
	}
	if ttl < minTTL {
		ttl = minTTL
	}
	if ttl > pol.MaxTTLSeconds {
		ttl = pol.MaxTTLSeconds
	}
	return ttl
}

// MaxE2EEMetaBytes bounds the encrypted client-side metadata envelope size per item.
const MaxE2EEMetaBytes = 128 * 1024

// E2EECipherOverheadForFile returns the maximum framing/tag overhead added by client-side E2EE
// (32-byte header + 16-byte GCM auth tag per 4 MiB plaintext segment, plus safety margin).
func E2EECipherOverheadForFile(maxPlainBytes int64) int64 {
	const segBytes = 4 * 1024 * 1024
	segs := (maxPlainBytes + segBytes - 1) / segBytes
	if segs < 1 {
		segs = 1
	}
	return 64 + segs*16 + 4096
}

// ValidatePinCode normalizes and validates an incoming extraction PIN across all supported modes:
//   - 4-digit numeric ("0000".."9999")
//   - 6-digit numeric ("000000".."999999")
//   - 6-char uppercase alphanumeric ("A2B3C4", case-insensitive input normalized to uppercase)
func ValidatePinCode(raw string) (string, bool) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	switch len(c) {
	case 4:
		for i := 0; i < 4; i++ {
			if c[i] < '0' || c[i] > '9' {
				return "", false
			}
		}
		return c, true
	case 6:
		for i := 0; i < 6; i++ {
			ch := c[i]
			isDigit := ch >= '0' && ch <= '9'
			isUpper := ch >= 'A' && ch <= 'Z'
			if !isDigit && !isUpper {
				return "", false
			}
		}
		return c, true
	default:
		return "", false
	}
}

const (
	pinAlnumAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	pinAlphaOnly     = "ABCDEFGHJKLMNPQRSTUVWXYZ"
)

func generateSixCharAlnumPin() (string, error) {
	var out [6]byte
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pinAlnumAlphabet))))
		if err != nil {
			return "", err
		}
		out[i] = pinAlnumAlphabet[n.Int64()]
	}
	hasAlpha := false
	for i := 0; i < 6; i++ {
		if out[i] >= 'A' && out[i] <= 'Z' {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha {
		pos, err := rand.Int(rand.Reader, big.NewInt(6))
		if err != nil {
			return "", err
		}
		chIdx, err := rand.Int(rand.Reader, big.NewInt(int64(len(pinAlphaOnly))))
		if err != nil {
			return "", err
		}
		out[pos.Int64()] = pinAlphaOnly[chIdx.Int64()]
	}
	return string(out[:]), nil
}

func (s *Store) allocateCodeLocked() (string, error) {
	isTaken := func(c string) bool {
		if _, ok := s.items[c]; ok {
			return true
		}
		_, res := s.reserved[c]
		return res
	}

	mode, _ := config.NormalizePinCodeMode(s.Policy().PinCodeMode)
	switch mode {
	case "6a":
		for attempt := 0; attempt < 120; attempt++ {
			code, err := generateSixCharAlnumPin()
			if err != nil {
				return "", err
			}
			if !isTaken(code) {
				return code, nil
			}
		}
		return "", &QuotaError{
			Reason:    QuotaReasonCodePool,
			ErrorCode: "CODE_POOL_EXHAUSTED",
			UsedItems: len(s.items) + len(s.reserved),
			MaxItems:  1000000000,
			Message:   "当前提取码池分配冲突过多，请稍后再试",
		}

	case "6d":
		if len(s.items)+len(s.reserved) >= 999999 {
			return "", &QuotaError{
				Reason:    QuotaReasonCodePool,
				ErrorCode: "CODE_POOL_EXHAUSTED",
				UsedItems: len(s.items) + len(s.reserved),
				MaxItems:  999999,
				Message:   "当前 6 位数字提取码池已全部分配满载，请稍后再试",
			}
		}
		for attempt := 0; attempt < 80; attempt++ {
			n, err := rand.Int(rand.Reader, big.NewInt(900000))
			if err != nil {
				return "", err
			}
			code := fmt.Sprintf("%06d", 100000+n.Int64())
			if !isTaken(code) {
				return code, nil
			}
		}
		for i := 100000; i <= 999999; i++ {
			code := fmt.Sprintf("%06d", i)
			if !isTaken(code) {
				return code, nil
			}
		}
		for i := 1; i < 100000; i++ {
			code := fmt.Sprintf("%06d", i)
			if !isTaken(code) {
				return code, nil
			}
		}
		return "", &QuotaError{
			Reason:    QuotaReasonCodePool,
			ErrorCode: "CODE_POOL_EXHAUSTED",
			UsedItems: len(s.items) + len(s.reserved),
			MaxItems:  999999,
			Message:   "当前 6 位数字提取码池已全部分配满载，请稍后再试",
		}

	default:
		if len(s.items)+len(s.reserved) >= 9999 {
			return "", &QuotaError{
				Reason:    QuotaReasonCodePool,
				ErrorCode: "CODE_POOL_EXHAUSTED",
				UsedItems: len(s.items) + len(s.reserved),
				MaxItems:  9999,
				Message:   "当前 4 位提取码池已全部分配满载，请稍后再试",
			}
		}
		// Prefer 1000..9999 (4 digits without leading zero), fallback to 0001..0999.
		for attempt := 0; attempt < 60; attempt++ {
			n, err := rand.Int(rand.Reader, big.NewInt(9000))
			if err != nil {
				return "", err
			}
			code := fmt.Sprintf("%04d", 1000+n.Int64())
			if !isTaken(code) {
				return code, nil
			}
		}
		for i := 1000; i <= 9999; i++ {
			code := fmt.Sprintf("%04d", i)
			if !isTaken(code) {
				return code, nil
			}
		}
		for i := 1; i < 1000; i++ {
			code := fmt.Sprintf("%04d", i)
			if !isTaken(code) {
				return code, nil
			}
		}
		return "", &QuotaError{
			Reason:    QuotaReasonCodePool,
			ErrorCode: "CODE_POOL_EXHAUSTED",
			UsedItems: len(s.items) + len(s.reserved),
			MaxItems:  9999,
			Message:   "当前 4 位提取码池已全部分配满载，请稍后再试",
		}
	}
}

func (s *Store) countKindAndBytesLocked(now time.Time) (panCount, imgCount, txtCount int, totalBytes int64) {
	return s.countKindAndBytesWithExcludeLocked(now, "")
}

func (s *Store) countKindAndBytesWithExcludeLocked(now time.Time, excludeUploadID string) (panCount, imgCount, txtCount int, totalBytes int64) {
	for _, it := range s.items {
		if !now.Before(it.ExpiresAt) {
			continue
		}
		totalBytes += it.TotalSize
		switch it.Kind {
		case KindPan:
			panCount++
		case KindImg:
			imgCount++
		case KindTxt:
			txtCount++
		}
	}
	for _, r := range s.reserved {
		totalBytes += r.size
		switch r.kind {
		case KindPan:
			panCount++
		case KindImg:
			imgCount++
		case KindTxt:
			txtCount++
		}
	}
	for id, sess := range s.uploadSessions {
		if id == excludeUploadID || sess.aborted || sess.committed || sess.committing || !now.Before(sess.expiresAt) {
			continue
		}
		totalBytes += sess.totalSize
		switch sess.kind {
		case KindPan:
			panCount++
		case KindImg:
			imgCount++
		}
	}
	return
}

// CreateFilesItem uploads staged IncomingFile entries to the active storage driver and registers the item.
// If any multi-file Put fails mid-batch, already-uploaded keys under <code/> are cleaned up via DeletePrefix.
func (s *Store) CreateFilesItem(opts CreateOptions, incoming []IncomingFile) (ItemView, string, error) {
	return s.CreateFilesItemWithContext(context.Background(), opts, incoming)
}

// CreateFilesItemWithContext uploads staged files using ctx for driver operations.
func (s *Store) CreateFilesItemWithContext(ctx context.Context, opts CreateOptions, incoming []IncomingFile) (ItemView, string, error) {
	var saltHex, hashHex string
	hasPwd := strings.TrimSpace(opts.Password) != ""
	if hasPwd {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return ItemView{}, "", err
		}
		saltHex = hex.EncodeToString(salt)
		hashHex = hashPassword(saltHex, opts.Password)
	}
	return s.createFilesItemInternal(ctx, opts, incoming, hasPwd, saltHex, hashHex, "", nil, nil)
}

func (s *Store) createFilesItemInternal(
	ctx context.Context,
	opts CreateOptions,
	incoming []IncomingFile,
	hasPwd bool,
	saltHex string,
	hashHex string,
	excludeUploadID string,
	onReservedLocked func(),
	onRollbackLocked func(),
) (ItemView, string, error) {
	if opts.Kind != KindPan && opts.Kind != KindImg {
		return ItemView{}, "", ErrInvalidInput
	}
	if len(incoming) == 0 {
		return ItemView{}, "", ErrInvalidInput
	}
	if len(opts.E2EEMeta) > MaxE2EEMetaBytes {
		return ItemView{}, "", ErrInvalidInput
	}

	var totalSize int64
	for _, f := range incoming {
		totalSize += f.Size
	}

	pol := s.Policy()
	ttl := s.normalizeTTL(opts.TTLSeconds, pol)
	maxDL := opts.MaxDownloads
	if maxDL < 0 {
		maxDL = 0
	}
	burn := opts.BurnAfterRead || maxDL == 1
	if opts.BurnAfterRead && maxDL == 0 {
		maxDL = 1
	}

	manageToken := randomHex(24)

	activeType := s.ActiveStorage()
	drv, err := s.resolveDriver(activeType)
	if err != nil {
		return ItemView{}, "", fmt.Errorf("存储引擎 [%s] 不可用: %w", activeType, err)
	}

	clientIP := normalizeClientIP(opts.ClientIP)

	s.mu.Lock()
	now := s.nowFn()
	if err := s.checkIPCreateWithExcludeLocked(clientIP, totalSize, now, pol, excludeUploadID); err != nil {
		s.mu.Unlock()
		return ItemView{}, "", err
	}
	panCount, imgCount, _, usedBytes := s.countKindAndBytesWithExcludeLocked(now, excludeUploadID)
	maxTotalBytes := pol.MaxTotalStorageMB * 1024 * 1024
	if usedBytes+totalSize > maxTotalBytes {
		s.mu.Unlock()
		return ItemView{}, "", &QuotaError{
			Reason:        QuotaReasonTotalStorage,
			ErrorCode:     "TOTAL_STORAGE_EXCEEDED",
			Kind:          opts.Kind,
			UsedBytes:     usedBytes,
			MaxBytes:      maxTotalBytes,
			IncomingBytes: totalSize,
			Message:       fmt.Sprintf("服务器总存储配额已满（已用 %s / 上限 %d MB），请稍后再试", formatBytesShort(usedBytes), pol.MaxTotalStorageMB),
		}
	}
	if opts.Kind == KindPan && panCount >= pol.MaxPanItems {
		s.mu.Unlock()
		return ItemView{}, "", &QuotaError{
			Reason:    QuotaReasonPoolCapacity,
			ErrorCode: "POOL_CAPACITY_EXCEEDED",
			Kind:      KindPan,
			UsedItems: panCount,
			MaxItems:  pol.MaxPanItems,
			Message:   fmt.Sprintf("文件中转池在存批数已满（%d / %d 批），请稍后再试", panCount, pol.MaxPanItems),
		}
	}
	if opts.Kind == KindImg && imgCount >= pol.MaxImgItems {
		s.mu.Unlock()
		return ItemView{}, "", &QuotaError{
			Reason:    QuotaReasonPoolCapacity,
			ErrorCode: "POOL_CAPACITY_EXCEEDED",
			Kind:      KindImg,
			UsedItems: imgCount,
			MaxItems:  pol.MaxImgItems,
			Message:   fmt.Sprintf("图片中转池在存容量已满（%d / %d 批），请稍后再试", imgCount, pol.MaxImgItems),
		}
	}

	code, err := s.allocateCodeLocked()
	if err != nil {
		s.mu.Unlock()
		return ItemView{}, "", err
	}
	s.reserved[code] = inFlightReservation{kind: opts.Kind, size: totalSize, clientIP: clientIP}
	if onReservedLocked != nil {
		onReservedLocked()
	}
	s.mu.Unlock()

	cleanupReservation := func(cleanUploaded bool) {
		if cleanUploaded {
			cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_ = drv.DeletePrefix(cleanCtx, code+"/")
			cancel()
		}
		s.mu.Lock()
		delete(s.reserved, code)
		if onRollbackLocked != nil {
			onRollbackLocked()
		}
		s.mu.Unlock()
	}

	entries := make([]FileEntry, 0, len(incoming))
	for idx, inc := range incoming {
		diskName := fmt.Sprintf("f_%d.bin", idx)
		objectKey := code + "/" + diskName
		contentType := inc.MimeType
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		var putErr error
		movedDirectly := false
		if inc.Reader != nil {
			putErr = drv.Put(ctx, objectKey, inc.Reader, inc.Size, contentType)
		} else if mover, ok := drv.(storage.LocalFileMover); ok && inc.TempPath != "" {
			putErr = mover.MoveLocalFile(ctx, objectKey, inc.TempPath)
			movedDirectly = putErr == nil
		} else {
			f, openErr := os.Open(inc.TempPath)
			if openErr != nil {
				cleanupReservation(idx > 0)
				return ItemView{}, "", fmt.Errorf("打开上传暂存文件失败: %w", openErr)
			}
			putErr = drv.Put(ctx, objectKey, f, inc.Size, contentType)
			_ = f.Close()
		}

		if putErr != nil {
			cleanupReservation(true)
			return ItemView{}, "", fmt.Errorf("写入存储引擎 [%s] 失败: %w", activeType, putErr)
		}
		if !movedDirectly && inc.TempPath != "" {
			_ = os.Remove(inc.TempPath)
		}

		entries = append(entries, FileEntry{
			ID:       fmt.Sprintf("%d", idx),
			Name:     sanitizeFilename(inc.Name, idx),
			MimeType: contentType,
			Size:     inc.Size,
			SHA256:   inc.SHA256,
			DiskName: diskName,
		})
	}

	s.mu.Lock()
	delete(s.reserved, code)
	commitNow := s.nowFn()
	item := &RelayItem{
		Code:          code,
		Kind:          opts.Kind,
		StorageType:   activeType,
		Title:         strings.TrimSpace(opts.Title),
		CreatedAt:     commitNow,
		ExpiresAt:     commitNow.Add(time.Duration(ttl) * time.Second),
		TTLSeconds:    ttl,
		MaxDownloads:  maxDL,
		BurnAfterRead: burn,
		HasPassword:   hasPwd,
		PasswordSalt:  saltHex,
		PasswordHash:  hashHex,
		ManageToken:   manageToken,
		TotalSize:     totalSize,
		Files:         entries,
		E2EE:          opts.E2EE,
		E2EEMeta:      strings.TrimSpace(opts.E2EEMeta),
		creatorIP:     clientIP,
	}
	s.items[code] = item
	s.recordIPCreateLocked(clientIP, totalSize, commitNow, pol)
	s.totalProcessed++
	s.saveSnapshotLocked()
	view := item.ToView(commitNow, true, false)
	s.mu.Unlock()

	return view, manageToken, nil
}

// CreateTextItem stores a byte-accurate temporary text/credential note via the active storage driver.
func (s *Store) CreateTextItem(opts CreateOptions, content []byte) (ItemView, string, error) {
	return s.CreateTextItemWithContext(context.Background(), opts, content)
}

// CreateTextItemWithContext stores a byte-accurate temporary text note using ctx for driver operations.
func (s *Store) CreateTextItemWithContext(ctx context.Context, opts CreateOptions, content []byte) (ItemView, string, error) {
	pol := s.Policy()
	maxAllowed := pol.MaxTextKB * 1024
	if opts.E2EE {
		// Allow Base64 + AES-256-GCM header/tag envelope overhead for zero-knowledge encrypted text notes.
		maxAllowed = (maxAllowed*4)/3 + 1024
	}
	if len(content) == 0 || int64(len(content)) > maxAllowed || len(opts.E2EEMeta) > MaxE2EEMetaBytes {
		return ItemView{}, "", ErrInvalidInput
	}

	ttl := s.normalizeTTL(opts.TTLSeconds, pol)
	maxDL := opts.MaxDownloads
	if maxDL < 0 {
		maxDL = 0
	}
	burn := opts.BurnAfterRead || maxDL == 1
	if opts.BurnAfterRead && maxDL == 0 {
		maxDL = 1
	}

	var saltHex, hashHex string
	hasPwd := strings.TrimSpace(opts.Password) != ""
	if hasPwd {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return ItemView{}, "", err
		}
		saltHex = hex.EncodeToString(salt)
		hashHex = hashPassword(saltHex, opts.Password)
	}
	manageToken := randomHex(24)

	activeType := s.ActiveStorage()
	drv, err := s.resolveDriver(activeType)
	if err != nil {
		return ItemView{}, "", fmt.Errorf("存储引擎 [%s] 不可用: %w", activeType, err)
	}

	clientIP := normalizeClientIP(opts.ClientIP)

	s.mu.Lock()
	now := s.nowFn()
	contentSize := int64(len(content))
	if err := s.checkIPCreateLocked(clientIP, contentSize, now, pol); err != nil {
		s.mu.Unlock()
		return ItemView{}, "", err
	}
	_, _, txtCount, usedBytes := s.countKindAndBytesLocked(now)
	if txtCount >= pol.MaxTxtItems {
		s.mu.Unlock()
		return ItemView{}, "", &QuotaError{
			Reason:    QuotaReasonPoolCapacity,
			ErrorCode: "POOL_CAPACITY_EXCEEDED",
			Kind:      KindTxt,
			UsedItems: txtCount,
			MaxItems:  pol.MaxTxtItems,
			Message:   fmt.Sprintf("文本便签池在存条数已满（%d / %d 条），请稍后再试", txtCount, pol.MaxTxtItems),
		}
	}
	maxTotalBytes := pol.MaxTotalStorageMB * 1024 * 1024
	if usedBytes+contentSize > maxTotalBytes {
		s.mu.Unlock()
		return ItemView{}, "", &QuotaError{
			Reason:        QuotaReasonTotalStorage,
			ErrorCode:     "TOTAL_STORAGE_EXCEEDED",
			Kind:          KindTxt,
			UsedBytes:     usedBytes,
			MaxBytes:      maxTotalBytes,
			IncomingBytes: contentSize,
			Message:       fmt.Sprintf("服务器总存储配额已满（已用 %s / 上限 %d MB），请稍后再试", formatBytesShort(usedBytes), pol.MaxTotalStorageMB),
		}
	}

	code, err := s.allocateCodeLocked()
	if err != nil {
		s.mu.Unlock()
		return ItemView{}, "", err
	}
	s.reserved[code] = inFlightReservation{kind: KindTxt, size: int64(len(content)), clientIP: clientIP}
	s.mu.Unlock()

	diskName := "text.bin"
	objectKey := code + "/" + diskName
	if err := drv.Put(ctx, objectKey, bytes.NewReader(content), int64(len(content)), "text/plain; charset=utf-8"); err != nil {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = drv.DeletePrefix(cleanCtx, code+"/")
		cancel()
		s.mu.Lock()
		delete(s.reserved, code)
		s.mu.Unlock()
		return ItemView{}, "", fmt.Errorf("写入存储引擎 [%s] 失败: %w", activeType, err)
	}

	s.mu.Lock()
	delete(s.reserved, code)
	commitNow := s.nowFn()
	item := &RelayItem{
		Code:          code,
		Kind:          KindTxt,
		StorageType:   activeType,
		Title:         strings.TrimSpace(opts.Title),
		CreatedAt:     commitNow,
		ExpiresAt:     commitNow.Add(time.Duration(ttl) * time.Second),
		TTLSeconds:    ttl,
		MaxDownloads:  maxDL,
		BurnAfterRead: burn,
		HasPassword:   hasPwd,
		PasswordSalt:  saltHex,
		PasswordHash:  hashHex,
		ManageToken:   manageToken,
		TotalSize:     int64(len(content)),
		TextDiskName:  diskName,
		E2EE:          opts.E2EE,
		E2EEMeta:      strings.TrimSpace(opts.E2EEMeta),
		creatorIP:     clientIP,
	}
	s.items[code] = item
	s.recordIPCreateLocked(clientIP, contentSize, commitNow, pol)
	s.totalProcessed++
	s.saveSnapshotLocked()
	view := item.ToView(commitNow, true, false)
	s.mu.Unlock()

	return view, manageToken, nil
}

// Peek returns basic metadata for a 4-digit code without consuming any download quota.
func (s *Store) Peek(code string, token string) (ItemView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	it, err := s.getActiveLocked(code, now, token)
	if err != nil {
		return ItemView{}, err
	}
	unlocked := !it.HasPassword || s.verifyAccessLocked(it, "", token, now)
	return it.ToView(now, unlocked, it.Burned), nil
}

// KindOf returns the Kind of an active item (even if burned-within-lease when token matches).
func (s *Store) KindOf(code string, token string) (Kind, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it, err := s.getActiveLocked(code, s.nowFn(), token)
	if err != nil {
		return "", err
	}
	return it.Kind, nil
}

// InspectFiles verifies password/token for a file (pan) item and returns its file list + access token.
func (s *Store) InspectFiles(code, password, token string) (ItemView, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	it, err := s.getActiveLocked(code, now, token)
	if err != nil {
		return ItemView{}, "", err
	}
	if err := s.checkAndVerifyAccessLocked(it, password, token, now); err != nil {
		return ItemView{}, "", err
	}

	outToken := token
	if it.Burned && it.ViewerToken != "" {
		outToken = it.ViewerToken
	} else if it.HasPassword {
		outToken = s.issueAccessToken(it)
	}
	return it.ToView(now, true, it.Burned), outToken, nil
}

// ExtractText verifies access, reads the raw text bytes from the item's storage backend,
// and deletes immediately if burned/maxed.
func (s *Store) ExtractText(code, password, token string) (ItemView, []byte, error) {
	return s.ExtractTextWithContext(context.Background(), code, password, token)
}

// ExtractTextWithContext reads raw text bytes using ctx and deletes immediately if burned/maxed.
func (s *Store) ExtractTextWithContext(ctx context.Context, code, password, token string) (ItemView, []byte, error) {
	s.mu.Lock()
	now := s.nowFn()
	it, err := s.getActiveLocked(code, now, token)
	if err != nil {
		s.mu.Unlock()
		return ItemView{}, nil, err
	}
	if it.Kind != KindTxt {
		s.mu.Unlock()
		return ItemView{}, nil, ErrInvalidInput
	}
	if err := s.checkAndVerifyAccessLocked(it, password, token, now); err != nil {
		s.mu.Unlock()
		return ItemView{}, nil, err
	}

	stType := it.StorageType
	if stType == "" {
		stType = storage.BackendLocal
	}
	diskName := it.TextDiskName
	if diskName == "" {
		diskName = "text.bin"
	}
	objectKey := it.Code + "/" + diskName
	it.activeStreams++
	s.mu.Unlock()

	raw, readErr := s.readAllObject(ctx, stType, objectKey)

	var wipeTarget *itemWipeTarget
	s.mu.Lock()
	cur, exists := s.items[code]
	if !exists {
		s.mu.Unlock()
		return ItemView{}, nil, ErrNotFound
	}
	cur.activeStreams--
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) && cur.activeStreams <= 0 {
			delete(s.items, code)
			s.saveSnapshotLocked()
			s.mu.Unlock()
			return ItemView{}, nil, ErrNotFound
		}
		s.mu.Unlock()
		if errors.Is(readErr, os.ErrNotExist) {
			return ItemView{}, nil, ErrNotFound
		}
		return ItemView{}, nil, readErr
	}

	nowDone := s.nowFn()
	if cur.Burned || !nowDone.Before(cur.ExpiresAt) {
		if cur.activeStreams <= 0 {
			delete(s.items, code)
			t := itemWipeTarget{code: code, storageType: stType}
			wipeTarget = &t
			s.saveSnapshotLocked()
		}
		s.mu.Unlock()
		if wipeTarget != nil {
			s.wipeSingleTarget(*wipeTarget)
		}
		if cur.Burned {
			return ItemView{}, nil, ErrBurned
		}
		return ItemView{}, nil, ErrNotFound
	}

	cur.DownloadCount++
	burnedNow := cur.MaxDownloads > 0 && cur.DownloadCount >= cur.MaxDownloads
	view := cur.ToView(nowDone, true, burnedNow)
	if burnedNow {
		cur.Burned = true
		cur.LeaseExpiresAt = time.Time{}
		if cur.activeStreams <= 0 {
			delete(s.items, code)
			t := itemWipeTarget{code: code, storageType: stType}
			wipeTarget = &t
		}
	}
	s.saveSnapshotLocked()
	s.mu.Unlock()

	if wipeTarget != nil {
		s.wipeSingleTarget(*wipeTarget)
	}
	return view, raw, nil
}

func (s *Store) readAllObject(ctx context.Context, stType storage.BackendType, objectKey string) ([]byte, error) {
	rc, err := s.openObject(ctx, stType, objectKey)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (s *Store) openObject(ctx context.Context, stType storage.BackendType, objectKey string) (io.ReadCloser, error) {
	if stType == "" {
		stType = storage.BackendLocal
	}
	drv, err := s.resolveDriver(stType)
	if err != nil {
		return nil, err
	}
	rc, err := drv.Open(ctx, objectKey)
	if err != nil && stType == storage.BackendLocal && drv != s.defaultLocalDriver && s.defaultLocalDriver != nil && errors.Is(err, os.ErrNotExist) {
		return s.defaultLocalDriver.Open(ctx, objectKey)
	}
	return rc, err
}

// ExtractImages verifies access to an image gallery, increments extraction count once per viewer session,
// and issues a short-lived ViewerToken when burn-after-reading triggers so thumbnails can render before wipe.
func (s *Store) ExtractImages(code, password, token string) (ItemView, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	it, err := s.getActiveLocked(code, now, token)
	if err != nil {
		return ItemView{}, "", err
	}
	if it.Kind != KindImg {
		return ItemView{}, "", ErrInvalidInput
	}

	// If already holding an active viewer lease token, return without re-incrementing.
	if token != "" && it.ViewerToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(it.ViewerToken)) == 1 && now.Before(it.LeaseExpiresAt) {
		return it.ToView(now, true, it.Burned), it.ViewerToken, nil
	}

	if err := s.checkAndVerifyAccessLocked(it, password, token, now); err != nil {
		return ItemView{}, "", err
	}

	it.DownloadCount++
	burnedNow := it.MaxDownloads > 0 && it.DownloadCount >= it.MaxDownloads
	outToken := ""
	if burnedNow {
		it.Burned = true
		it.ViewerToken = randomHex(24)
		it.LeaseExpiresAt = now.Add(3 * time.Minute)
		outToken = it.ViewerToken
	} else if it.HasPassword {
		outToken = s.issueAccessToken(it)
	}
	s.saveSnapshotLocked()
	view := it.ToView(now, true, burnedNow)
	return view, outToken, nil
}

// OpenFileStream verifies access, opens a streaming io.ReadCloser for fileID from the item's storage backend,
// and returns a release closure that decrements in-flight streams and deletes burned/expired objects when done.
func (s *Store) OpenFileStream(ctx context.Context, code, fileID, password, token string, countDownload bool) (ItemView, FileEntryView, io.ReadCloser, func(), error) {
	if fileID == "" {
		return ItemView{}, FileEntryView{}, nil, nil, ErrInvalidInput
	}
	view, files, release, err := s.AcquireFiles(code, fileID, password, token, countDownload)
	if err != nil {
		return ItemView{}, FileEntryView{}, nil, nil, err
	}
	rf := files[0]
	rc, err := rf.Open(ctx)
	if err != nil {
		release()
		if errors.Is(err, os.ErrNotExist) {
			return ItemView{}, FileEntryView{}, nil, nil, ErrNotFound
		}
		return ItemView{}, FileEntryView{}, nil, nil, err
	}
	return view, rf.Entry, rc, release, nil
}

// AcquireFiles resolves one or all files for streaming (inline preview, single download, or ZIP bundle)
// across any configured storage backend. When countDownload is true, it increments DownloadCount and triggers
// automatic deletion once the stream finishes if MaxDownloads is reached.
func (s *Store) AcquireFiles(code, fileID, password, token string, countDownload bool) (ItemView, []ResolvedFile, func(), error) {
	s.mu.Lock()
	now := s.nowFn()
	it, err := s.getActiveLocked(code, now, token)
	if err != nil {
		s.mu.Unlock()
		return ItemView{}, nil, nil, err
	}
	if it.Kind != KindPan && it.Kind != KindImg {
		s.mu.Unlock()
		return ItemView{}, nil, nil, ErrInvalidInput
	}
	if err := s.checkAndVerifyAccessLocked(it, password, token, now); err != nil {
		s.mu.Unlock()
		return ItemView{}, nil, nil, err
	}

	stType := it.StorageType
	if stType == "" {
		stType = storage.BackendLocal
	}
	localBase := s.localBaseDir()

	var resolved []ResolvedFile
	for _, f := range it.Files {
		if fileID == "" || f.ID == fileID {
			objKey := it.Code + "/" + f.DiskName
			var diskPath string
			if stType == storage.BackendLocal {
				diskPath = filepath.Join(localBase, it.Code, f.DiskName)
			}
			keyCopy := objKey
			typeCopy := stType
			resolved = append(resolved, ResolvedFile{
				Entry: FileEntryView{
					ID:       f.ID,
					Name:     f.Name,
					MimeType: f.MimeType,
					Size:     f.Size,
					SHA256:   f.SHA256,
				},
				DiskPath:    diskPath,
				ObjectKey:   keyCopy,
				StorageType: typeCopy,
				Open: func(ctx context.Context) (io.ReadCloser, error) {
					return s.openObject(ctx, typeCopy, keyCopy)
				},
			})
		}
	}
	if len(resolved) == 0 {
		s.mu.Unlock()
		return ItemView{}, nil, nil, ErrNotFound
	}

	burnedNow := it.Burned
	if countDownload && !it.Burned {
		it.DownloadCount++
		if it.MaxDownloads > 0 && it.DownloadCount >= it.MaxDownloads {
			it.Burned = true
			burnedNow = true
			// For multi-file pan where user downloaded just 1 individual file, keep a 90s grace lease;
			// for ZIP or single-file batch, wipe immediately on stream end!
			if fileID != "" && len(it.Files) > 1 {
				if it.ViewerToken == "" {
					it.ViewerToken = s.issueAccessToken(it)
				}
				it.LeaseExpiresAt = now.Add(90 * time.Second)
			}
		}
		s.saveSnapshotLocked()
	}

	it.activeStreams++
	view := it.ToView(now, true, burnedNow)
	itemCode := it.Code
	s.mu.Unlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			var wipeTarget *itemWipeTarget
			s.mu.Lock()
			cur, ok := s.items[itemCode]
			if ok {
				cur.activeStreams--
				nowDone := s.nowFn()
				expired := !nowDone.Before(cur.ExpiresAt)
				leaseDone := cur.Burned && (cur.LeaseExpiresAt.IsZero() || !nowDone.Before(cur.LeaseExpiresAt))
				if cur.activeStreams <= 0 && (expired || leaseDone) {
					delete(s.items, itemCode)
					t := itemWipeTarget{code: itemCode, storageType: cur.StorageType}
					wipeTarget = &t
					s.saveSnapshotLocked()
				}
			}
			s.mu.Unlock()
			if wipeTarget != nil {
				s.wipeSingleTarget(*wipeTarget)
			}
		})
	}

	return view, resolved, release, nil
}

// Destroy immediately deletes an item from its storage backend.
// Password-protected items require a valid password, access token, viewer token, or manage token.
func (s *Store) Destroy(code, password, token string) error {
	var wipeTarget *itemWipeTarget

	s.mu.Lock()
	now := s.nowFn()
	it, ok := s.items[code]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if !now.Before(it.ExpiresAt) {
		if it.activeStreams == 0 {
			delete(s.items, code)
			t := itemWipeTarget{code: code, storageType: it.StorageType}
			wipeTarget = &t
			s.saveSnapshotLocked()
		}
		s.mu.Unlock()
		if wipeTarget != nil {
			s.wipeSingleTarget(*wipeTarget)
		}
		return ErrNotFound
	}

	if it.HasPassword {
		if err := s.checkAndVerifyAccessLocked(it, password, token, now); err != nil {
			s.mu.Unlock()
			return err
		}
	}

	if it.activeStreams == 0 {
		delete(s.items, code)
		t := itemWipeTarget{code: code, storageType: it.StorageType}
		wipeTarget = &t
	} else {
		// Mark immediately expired & burned so active stream release wipes it on completion.
		it.Burned = true
		it.LeaseExpiresAt = time.Time{}
		it.ExpiresAt = now.Add(-time.Second)
	}
	s.saveSnapshotLocked()
	s.mu.Unlock()

	if wipeTarget != nil {
		s.wipeSingleTarget(*wipeTarget)
	}
	return nil
}

func (s *Store) getActiveLocked(code string, now time.Time, token string) (*RelayItem, error) {
	it, ok := s.items[code]
	if !ok {
		return nil, ErrNotFound
	}
	if !now.Before(it.ExpiresAt) {
		return nil, ErrNotFound
	}
	if it.Burned {
		// Allow only holder of active ViewerToken (or valid lease token) before LeaseExpiresAt.
		if token != "" && it.ViewerToken != "" &&
			subtle.ConstantTimeCompare([]byte(token), []byte(it.ViewerToken)) == 1 &&
			now.Before(it.LeaseExpiresAt) {
			return it, nil
		}
		return nil, ErrBurned
	}
	return it, nil
}

func (s *Store) verifyTokenOnlyLocked(it *RelayItem, token string, now time.Time) bool {
	if token == "" {
		return false
	}
	if it.ManageToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(it.ManageToken)) == 1 {
		return true
	}
	if it.ViewerToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(it.ViewerToken)) == 1 &&
		(it.LeaseExpiresAt.IsZero() || now.Before(it.LeaseExpiresAt)) {
		return true
	}
	expected := s.issueAccessToken(it)
	return subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

func (s *Store) verifyAccessLocked(it *RelayItem, password, token string, now time.Time) bool {
	if s.verifyTokenOnlyLocked(it, token, now) {
		return true
	}
	if !it.HasPassword {
		return true
	}
	if password == "" {
		return false
	}
	if !it.pwdLockedUntil.IsZero() && now.Before(it.pwdLockedUntil) {
		return false
	}
	got := hashPassword(it.PasswordSalt, password)
	return subtle.ConstantTimeCompare([]byte(got), []byte(it.PasswordHash)) == 1
}

func (s *Store) checkAndVerifyAccessLocked(it *RelayItem, password, token string, now time.Time) error {
	// Valid creator manage_token, viewer lease token, or previously-issued access token always succeeds
	// even if password guessing on this item is temporarily rate-locked.
	if s.verifyTokenOnlyLocked(it, token, now) {
		return nil
	}
	if !it.HasPassword {
		return nil
	}
	if password == "" && token == "" {
		return ErrPasswordRequired
	}
	if !it.pwdLockedUntil.IsZero() && now.Before(it.pwdLockedUntil) {
		retrySec := int((it.pwdLockedUntil.Sub(now) + 999*time.Millisecond) / time.Second)
		if retrySec < 1 {
			retrySec = 1
		}
		return &RateLimitError{
			Reason:        RateLimitReasonItemPasswordLocked,
			ErrorCode:     "PASSWORD_ATTEMPTS_LOCKED",
			RetryAfterSec: retrySec,
			Limit:         itemMaxPasswordFailures,
			Message:       fmt.Sprintf("该提取码连续密码验证失败次数过多，已临时锁定密码尝试，请 %d 秒后再试", retrySec),
		}
	}
	if password != "" {
		got := hashPassword(it.PasswordSalt, password)
		if subtle.ConstantTimeCompare([]byte(got), []byte(it.PasswordHash)) == 1 {
			it.pwdFailures = 0
			it.pwdLockedUntil = time.Time{}
			it.pwdStrikes = 0
			return nil
		}
	}
	it.pwdFailures++
	if it.pwdFailures >= itemMaxPasswordFailures {
		it.pwdStrikes++
		if it.pwdStrikes > 4 {
			it.pwdStrikes = 4
		}
		cooldown := calcItemPasswordCooldown(it.pwdStrikes)
		it.pwdLockedUntil = now.Add(cooldown)
		it.pwdFailures = 0
		retrySec := int(cooldown / time.Second)
		return &RateLimitError{
			Reason:        RateLimitReasonItemPasswordLocked,
			ErrorCode:     "PASSWORD_ATTEMPTS_LOCKED",
			RetryAfterSec: retrySec,
			Limit:         itemMaxPasswordFailures,
			Message:       fmt.Sprintf("该提取码连续密码验证失败次数过多，已临时锁定密码尝试，请 %d 秒后再试", retrySec),
		}
	}
	return ErrInvalidPassword
}

func (s *Store) issueAccessToken(it *RelayItem) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(it.Code))
	mac.Write([]byte(":"))
	mac.Write([]byte(it.PasswordHash))
	mac.Write([]byte(":"))
	mac.Write([]byte(it.CreatedAt.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(mac.Sum(nil))
}

func hashPassword(saltHex, password string) string {
	h := sha256.New()
	h.Write([]byte(saltHex))
	h.Write([]byte(":"))
	h.Write([]byte(password))
	return hex.EncodeToString(h.Sum(nil))
}

func randomHex(byteLen int) string {
	b := make([]byte, byteLen)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sanitizeFilename(name string, idx int) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return fmt.Sprintf("file_%d", idx+1)
	}
	return name
}
