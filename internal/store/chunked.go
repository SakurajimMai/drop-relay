package store

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/storage"
)

const (
	// DefaultUploadChunkSize is the default slice size (8 MiB) negotiated with web clients.
	// Keeping each HTTP request <= 8 MiB ensures multi-GB uploads work reliably across weak networks
	// and behind CDNs / reverse proxies with strict per-request body limits (e.g. Cloudflare 100 MB).
	DefaultUploadChunkSize int64 = 8 * 1024 * 1024

	// MaxUploadChunkSize caps the maximum payload accepted by a single chunk request (32 MiB).
	MaxUploadChunkSize int64 = 32 * 1024 * 1024

	// UploadSessionIdleTTL is the sliding inactivity window before an unfinished session expires.
	UploadSessionIdleTTL = 2 * time.Hour

	// UploadSessionMaxLifetime bounds the maximum total age of an unfinished chunked session.
	UploadSessionMaxLifetime = 24 * time.Hour

	// CompletedUploadRetention retains the committed ItemView in memory so weak-network retries of
	// /complete remain idempotent and never lose the generated 4-digit PIN.
	CompletedUploadRetention = 10 * time.Minute

	// MaxConcurrentSessionsPerIP bounds open incomplete chunked sessions from a single client IP.
	MaxConcurrentSessionsPerIP = 6

	chunkStreamIOBufSize = 512 * 1024
)

var chunkIOBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, chunkStreamIOBufSize)
		return &b
	},
}

var (
	ErrUploadSessionNotFound  = errors.New("分片上传会话不存在、已过期或已清理")
	ErrUploadTokenInvalid     = errors.New("分片上传会话凭证无效或缺失")
	ErrUploadChunkTooLarge    = errors.New("分片大小超出允许范围或超过文件总长度")
	ErrUploadChecksumMismatch = errors.New("分片 SHA-256 校验不一致，数据在弱网传输中受损")
	ErrUploadIncomplete       = errors.New("尚有文件分片未传输完成，无法合并提交")
	ErrUploadUnsupportedMedia = errors.New("图片中转站仅允许上传图片格式文件")
)

// UploadOffsetMismatchError indicates the client's chunk offset differs from the server's saved byte cursor.
type UploadOffsetMismatchError struct {
	FileIndex      int
	ProvidedOffset int64
	ExpectedOffset int64
	FileSize       int64
}

func (e *UploadOffsetMismatchError) Error() string {
	return fmt.Sprintf("分片偏移量不匹配（文件 #%d 当前服务端断点为 %d 字节，收到偏移量 %d 字节）",
		e.FileIndex, e.ExpectedOffset, e.ProvidedOffset)
}

// UploadIncompleteError lists per-file byte progress when /complete is called prematurely.
type UploadIncompleteError struct {
	ReceivedBytes int64
	TotalBytes    int64
	Files         []ChunkedFileStatus
}

func (e *UploadIncompleteError) Error() string {
	return fmt.Sprintf("尚有分片未上传完成（已接收 %s / 共 %s）",
		formatBytesShort(e.ReceivedBytes), formatBytesShort(e.TotalBytes))
}

func (e *UploadIncompleteError) Unwrap() error {
	return ErrUploadIncomplete
}

// UploadMediaTypeError indicates a non-image payload was sent to an image gallery (KindImg) upload session.
type UploadMediaTypeError struct {
	Filename     string
	DetectedMime string
}

func (e *UploadMediaTypeError) Error() string {
	return fmt.Sprintf("图片中转站仅允许上传图片格式 (%s 识别为 %s)", e.Filename, e.DetectedMime)
}

func (e *UploadMediaTypeError) Unwrap() error {
	return ErrUploadUnsupportedMedia
}

// UploadInterruptedError reports a mid-chunk stream disconnect while returning the exact byte offset
// safely committed to staging disk so the client can resume monotonically without losing partial bytes.
type UploadInterruptedError struct {
	FileIndex     int
	ReceivedBytes int64
	Cause         error
}

func (e *UploadInterruptedError) Error() string {
	return fmt.Sprintf("分片传输中途断开，已安全保存断点至 %s", formatBytesShort(e.ReceivedBytes))
}

func (e *UploadInterruptedError) Unwrap() error {
	return e.Cause
}

// UploadLimitError describes file/batch count or byte size limit violations during session initialization.
type UploadLimitError struct {
	ErrorCode string
	Message   string
	Hint      string
	Details   map[string]any
}

func (e *UploadLimitError) Error() string {
	return e.Message
}

func (e *UploadLimitError) Unwrap() error {
	return ErrInvalidInput
}

// ChunkedFileDecl declares one file when initializing a resumable upload session.
type ChunkedFileDecl struct {
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	MimeType     string `json:"mime_type"`
	LastModified int64  `json:"last_modified,omitempty"`
}

// ChunkedFileStatus reports per-file byte progress within a resumable upload session.
type ChunkedFileStatus struct {
	Index         int    `json:"index"`
	Name          string `json:"name"`
	Size          int64  `json:"size"`
	ReceivedBytes int64  `json:"received_bytes"`
	Complete      bool   `json:"complete"`
	SHA256        string `json:"sha256,omitempty"`
}

// ChunkedSessionView is the public state of a resumable upload session returned to the uploader.
type ChunkedSessionView struct {
	UploadID      string              `json:"upload_id"`
	UploadToken   string              `json:"upload_token,omitempty"`
	Kind          Kind                `json:"kind"`
	ChunkSize     int64               `json:"chunk_size"`
	TotalSize     int64               `json:"total_size"`
	ReceivedBytes int64               `json:"received_bytes"`
	Complete      bool                `json:"complete"`
	Committed     bool                `json:"committed"`
	ExpiresAt     time.Time           `json:"expires_at"`
	Files         []ChunkedFileStatus `json:"files"`
}

type chunkedFileState struct {
	Index         int    `json:"index"`
	Name          string `json:"name"`
	DeclaredMime  string `json:"declared_mime"`
	DetectedMime  string `json:"detected_mime"`
	Size          int64  `json:"size"`
	ReceivedBytes int64  `json:"received_bytes"`
	HashState     []byte `json:"hash_state"`
	SHA256        string `json:"sha256,omitempty"`
	PartPath      string `json:"-"`
}

type persistedChunkSession struct {
	ID            string              `json:"id"`
	TokenHash     string              `json:"token_hash"`
	Kind          Kind                `json:"kind"`
	Title         string              `json:"title,omitempty"`
	TTLSeconds    int                 `json:"ttl_seconds"`
	MaxDownloads  int                 `json:"max_downloads"`
	BurnAfterRead bool                `json:"burn_after_read"`
	HasPassword   bool                `json:"has_password"`
	PasswordSalt  string              `json:"password_salt,omitempty"`
	PasswordHash  string              `json:"password_hash,omitempty"`
	E2EE          bool                `json:"e2ee,omitempty"`
	E2EEMeta      string              `json:"e2ee_meta,omitempty"`
	ClientIP      string              `json:"client_ip,omitempty"`
	ChunkSize     int64               `json:"chunk_size"`
	TotalSize     int64               `json:"total_size"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
	ExpiresAt     time.Time           `json:"expires_at"`
	Files         []*chunkedFileState `json:"files"`
}

// chunkedUploadSession coordinates per-session file writes and metadata persistence.
// Lock ordering invariant: ALWAYS acquire sess.ioMu BEFORE Store.mu (never Store.mu -> sess.ioMu).
type chunkedUploadSession struct {
	ioMu sync.Mutex

	// Fields below are immutable after initialization.
	id            string
	tokenHash     string
	dirPath       string
	kind          Kind
	title         string
	ttlSeconds    int
	maxDownloads  int
	burnAfterRead bool
	hasPassword   bool
	passwordSalt  string
	passwordHash  string
	e2ee          bool
	e2eeMeta      string
	clientIP      string
	chunkSize     int64
	totalSize     int64
	createdAt     time.Time

	// Summary lifecycle fields guarded by Store.mu for quota/janitor checks.
	expiresAt            time.Time
	committing           bool
	committed            bool
	aborted              bool
	completedView        *ItemView
	completedManageToken string

	// File byte progress & hash states guarded by sess.ioMu.
	updatedAt time.Time
	files     []*chunkedFileState
}

// DetectMime determines a safe MIME type using 512-byte content sniffing, file extension, and header hints.
func DetectMime(fileName, headerCT string, sniff []byte) string {
	sn := http.DetectContentType(sniff)
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext != "" {
		if ext == ".svg" && (strings.HasPrefix(sn, "text/") || strings.Contains(sn, "xml")) {
			return "image/svg+xml"
		}
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			cleanByExt := strings.Split(byExt, ";")[0]
			isRasterImgExt := strings.HasPrefix(cleanByExt, "image/") && ext != ".svg"
			if sn == "application/octet-stream" || (strings.HasPrefix(sn, "text/plain") && !isRasterImgExt) {
				return cleanByExt
			}
		}
	}
	if strings.HasPrefix(sn, "image/") {
		return sn
	}
	cleanHeader := strings.TrimSpace(strings.Split(headerCT, ";")[0])
	if cleanHeader != "" && cleanHeader != "application/octet-stream" && !strings.HasPrefix(cleanHeader, "image/") {
		return cleanHeader
	}
	return strings.Split(sn, ";")[0]
}

func sha256HexString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func isValidUploadID(id string) bool {
	if !strings.HasPrefix(id, "upl_") || len(id) != 36 {
		return false
	}
	for i := 4; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func newInitialSHA256State() ([]byte, error) {
	h := sha256.New()
	bm, ok := h.(encoding.BinaryMarshaler)
	if !ok {
		return nil, errors.New("sha256 hasher does not support BinaryMarshaler")
	}
	return bm.MarshalBinary()
}

func restoreSHA256Hasher(state []byte) (hash.Hash, error) {
	h := sha256.New()
	if len(state) == 0 {
		return h, nil
	}
	bu, ok := h.(encoding.BinaryUnmarshaler)
	if !ok {
		return nil, errors.New("sha256 hasher does not support BinaryUnmarshaler")
	}
	if err := bu.UnmarshalBinary(state); err != nil {
		return nil, err
	}
	return h, nil
}

func marshalSHA256Hasher(h hash.Hash) ([]byte, error) {
	bm, ok := h.(encoding.BinaryMarshaler)
	if !ok {
		return nil, errors.New("sha256 hasher does not support BinaryMarshaler")
	}
	return bm.MarshalBinary()
}

// InitChunkedUpload validates batch/file/IP/node quotas and allocates a persistent resumable upload session.
func (s *Store) InitChunkedUpload(opts CreateOptions, files []ChunkedFileDecl) (ChunkedSessionView, error) {
	if opts.Kind != KindPan && opts.Kind != KindImg {
		opts.Kind = KindPan
	}
	if len(files) == 0 {
		return ChunkedSessionView{}, &UploadLimitError{
			ErrorCode: "EMPTY_CONTENT",
			Message:   "请至少选择一个需要中转的文件",
			Hint:      "请在 files 列表中至少提供 1 个非空文件声明",
		}
	}
	if len(opts.Password) > 64 {
		return ChunkedSessionView{}, &UploadLimitError{
			ErrorCode: "PASSWORD_TOO_LONG",
			Message:   "访问密码长度不能超过 64 位",
			Hint:      "请设置 4~64 位以内的访问密码",
			Details:   map[string]any{"max_length": 64},
		}
	}
	if len(opts.E2EEMeta) > MaxE2EEMetaBytes {
		return ChunkedSessionView{}, &UploadLimitError{
			ErrorCode: "INVALID_PARAMETER",
			Message:   "端到端加密元数据体积超出上限",
			Hint:      "请减少单批文件数量或精简文件名长度",
		}
	}

	pol := s.Policy()
	maxFileSize := pol.MaxFileMB * 1024 * 1024
	maxBatchSize := pol.MaxBatchMB * 1024 * 1024
	maxImageSize := pol.MaxImageMB * 1024 * 1024

	maxCount := pol.MaxFilesPerBatch
	maxSingle := maxFileSize
	maxSingleMB := pol.MaxFileMB
	singleErrCode := "FILE_TOO_LARGE"
	if opts.Kind == KindImg {
		maxCount = pol.MaxImagesPerBatch
		maxSingle = maxImageSize
		maxSingleMB = pol.MaxImageMB
		singleErrCode = "IMAGE_TOO_LARGE"
	}
	maxSingleAllowed := maxSingle
	maxBatchAllowed := maxBatchSize
	if opts.E2EE {
		perFileOverhead := E2EECipherOverheadForFile(maxSingle)
		maxSingleAllowed += perFileOverhead
		maxBatchAllowed += perFileOverhead * int64(len(files))
	}

	if len(files) > maxCount {
		return ChunkedSessionView{}, &UploadLimitError{
			ErrorCode: "TOO_MANY_FILES",
			Message:   fmt.Sprintf("单次最多支持上传 %d 个文件", maxCount),
			Hint:      "请减少单批文件数量或先打包为单个 ZIP 文件后上传",
			Details:   map[string]any{"max_files": maxCount, "kind": string(opts.Kind)},
		}
	}

	initHashState, err := newInitialSHA256State()
	if err != nil {
		return ChunkedSessionView{}, err
	}

	var totalSize int64
	fileStates := make([]*chunkedFileState, 0, len(files))
	for idx, decl := range files {
		cleanName := sanitizeFilename(decl.Name, idx)
		if decl.Size <= 0 {
			return ChunkedSessionView{}, &UploadLimitError{
				ErrorCode: "EMPTY_FILE",
				Message:   fmt.Sprintf("不支持上传 0 字节的空文件 (%s)", cleanName),
				Hint:      "请移除 0 字节空文件后重新提交",
				Details:   map[string]any{"filename": cleanName},
			}
		}
		if decl.Size > maxSingleAllowed {
			return ChunkedSessionView{}, &UploadLimitError{
				ErrorCode: singleErrCode,
				Message:   fmt.Sprintf("单个文件不能超过 %d MB (%s)", maxSingleMB, cleanName),
				Hint:      "请压缩文件或改用 /p2p 局域网飞传直连传输",
				Details: map[string]any{
					"max_single_mb":    maxSingleMB,
					"max_single_bytes": maxSingle,
					"filename":         cleanName,
					"actual_bytes":     decl.Size,
				},
			}
		}
		if opts.Kind == KindImg && !opts.E2EE {
			declMime := strings.ToLower(strings.TrimSpace(strings.Split(decl.MimeType, ";")[0]))
			if declMime != "" && !strings.HasPrefix(declMime, "image/") && declMime != "application/octet-stream" {
				return ChunkedSessionView{}, &UploadMediaTypeError{Filename: cleanName, DetectedMime: declMime}
			}
		}
		totalSize += decl.Size
		if totalSize > maxBatchAllowed {
			return ChunkedSessionView{}, &UploadLimitError{
				ErrorCode: "BATCH_TOO_LARGE",
				Message:   fmt.Sprintf("单次上传总大小不能超过 %d MB", pol.MaxBatchMB),
				Hint:      "请拆分为多个批次分别上传",
				Details:   map[string]any{"max_batch_mb": pol.MaxBatchMB, "max_batch_bytes": maxBatchSize},
			}
		}

		stateCopy := append([]byte(nil), initHashState...)
		fileStates = append(fileStates, &chunkedFileState{
			Index:        idx,
			Name:         cleanName,
			DeclaredMime: strings.TrimSpace(decl.MimeType),
			Size:         decl.Size,
			HashState:    stateCopy,
		})
	}

	var saltHex, hashHex string
	hasPwd := strings.TrimSpace(opts.Password) != ""
	if hasPwd {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return ChunkedSessionView{}, err
		}
		saltHex = hex.EncodeToString(salt)
		hashHex = hashPassword(saltHex, opts.Password)
	}

	uploadID := "upl_" + randomHex(16)
	uploadToken := randomHex(24)
	tokenHash := sha256HexString(uploadToken)
	dirPath := filepath.Join(s.chunksDir, uploadID)
	for i := range fileStates {
		fileStates[i].PartPath = filepath.Join(dirPath, fmt.Sprintf("file_%d.part", i))
	}

	ttl := s.normalizeTTL(opts.TTLSeconds, pol)
	title := strings.TrimSpace(opts.Title)
	if len(title) > 120 {
		title = title[:120]
	}
	clientIP := normalizeClientIP(opts.ClientIP)

	s.mu.Lock()
	now := s.nowFn()

	// Bound concurrent open chunked sessions per IP so incomplete sessions cannot exhaust resources.
	if clientIP != "" {
		openForIP := 0
		for _, existing := range s.uploadSessions {
			if !existing.aborted && !existing.committed && now.Before(existing.expiresAt) && existing.clientIP == clientIP {
				openForIP++
			}
		}
		if openForIP >= MaxConcurrentSessionsPerIP {
			s.mu.Unlock()
			return ChunkedSessionView{}, &RateLimitError{
				Reason:        RateLimitReasonConcurrentSessions,
				ErrorCode:     "TOO_MANY_UPLOAD_SESSIONS",
				RetryAfterSec: 30,
				Limit:         MaxConcurrentSessionsPerIP,
				Message:       fmt.Sprintf("当前 IP 同时进行的未完成分片上传任务过多（上限 %d 个），请继续完成或取消旧任务后再试", MaxConcurrentSessionsPerIP),
			}
		}
	}

	if err := s.checkIPCreateWithExcludeLocked(clientIP, totalSize, now, pol, ""); err != nil {
		s.mu.Unlock()
		return ChunkedSessionView{}, err
	}

	panCount, imgCount, _, usedBytes := s.countKindAndBytesWithExcludeLocked(now, "")
	maxTotalBytes := pol.MaxTotalStorageMB * 1024 * 1024
	if usedBytes+totalSize > maxTotalBytes {
		s.mu.Unlock()
		return ChunkedSessionView{}, &QuotaError{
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
		return ChunkedSessionView{}, &QuotaError{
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
		return ChunkedSessionView{}, &QuotaError{
			Reason:    QuotaReasonPoolCapacity,
			ErrorCode: "POOL_CAPACITY_EXCEEDED",
			Kind:      KindImg,
			UsedItems: imgCount,
			MaxItems:  pol.MaxImgItems,
			Message:   fmt.Sprintf("图片中转池在存容量已满（%d / %d 批），请稍后再试", imgCount, pol.MaxImgItems),
		}
	}

	expiresAt := now.Add(UploadSessionIdleTTL)
	sess := &chunkedUploadSession{
		id:            uploadID,
		tokenHash:     tokenHash,
		dirPath:       dirPath,
		kind:          opts.Kind,
		title:         title,
		ttlSeconds:    ttl,
		maxDownloads:  opts.MaxDownloads,
		burnAfterRead: opts.BurnAfterRead,
		hasPassword:   hasPwd,
		passwordSalt:  saltHex,
		passwordHash:  hashHex,
		e2ee:          opts.E2EE,
		e2eeMeta:      strings.TrimSpace(opts.E2EEMeta),
		clientIP:      clientIP,
		chunkSize:     DefaultUploadChunkSize,
		totalSize:     totalSize,
		createdAt:     now,
		updatedAt:     now,
		expiresAt:     expiresAt,
		files:         fileStates,
	}
	s.uploadSessions[uploadID] = sess
	s.mu.Unlock()

	// Create session staging directory, empty .part files, and session.json on disk.
	sess.ioMu.Lock()
	initDiskErr := func() error {
		if err := os.MkdirAll(dirPath, 0o750); err != nil {
			return err
		}
		for _, fs := range sess.files {
			f, err := os.OpenFile(fs.PartPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			_ = f.Close()
		}
		return sess.saveMetadataLocked(expiresAt)
	}()
	view := sess.toViewLocked(expiresAt, false, uploadToken)
	sess.ioMu.Unlock()

	if initDiskErr != nil {
		s.mu.Lock()
		sess.aborted = true
		delete(s.uploadSessions, uploadID)
		s.mu.Unlock()
		_ = os.RemoveAll(dirPath)
		return ChunkedSessionView{}, fmt.Errorf("初始化分片暂存目录失败: %w", initDiskErr)
	}

	return view, nil
}

func (s *Store) lookupChunkedSession(uploadID, uploadToken string) (*chunkedUploadSession, time.Time, bool, error) {
	if !isValidUploadID(uploadID) {
		return nil, time.Time{}, false, ErrUploadSessionNotFound
	}
	tok := strings.TrimSpace(uploadToken)
	if tok == "" {
		return nil, time.Time{}, false, ErrUploadTokenInvalid
	}
	gotHash := sha256HexString(tok)

	var expiredToWipe []*chunkedUploadSession
	s.mu.Lock()
	now := s.nowFn()
	sess, ok := s.uploadSessions[uploadID]
	if !ok || sess.aborted {
		s.mu.Unlock()
		return nil, time.Time{}, false, ErrUploadSessionNotFound
	}
	if !now.Before(sess.expiresAt) {
		sess.aborted = true
		delete(s.uploadSessions, uploadID)
		expiredToWipe = append(expiredToWipe, sess)
		s.mu.Unlock()
		s.wipeChunkedSessions(expiredToWipe)
		return nil, time.Time{}, false, ErrUploadSessionNotFound
	}
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(sess.tokenHash)) != 1 {
		s.mu.Unlock()
		return nil, time.Time{}, false, ErrUploadTokenInvalid
	}
	exp := sess.expiresAt
	committed := sess.committed
	s.mu.Unlock()
	return sess, exp, committed, nil
}

// GetChunkedUploadStatus returns exact per-file byte offsets so disconnected or reloaded clients can resume.
func (s *Store) GetChunkedUploadStatus(uploadID, uploadToken string) (ChunkedSessionView, error) {
	sess, exp, committed, err := s.lookupChunkedSession(uploadID, uploadToken)
	if err != nil {
		return ChunkedSessionView{}, err
	}
	sess.ioMu.Lock()
	defer sess.ioMu.Unlock()

	s.mu.Lock()
	if sess.aborted {
		s.mu.Unlock()
		return ChunkedSessionView{}, ErrUploadSessionNotFound
	}
	exp = sess.expiresAt
	committed = sess.committed
	s.mu.Unlock()

	return sess.toViewLocked(exp, committed, ""), nil
}

// WriteUploadChunk appends bytes at the exact resume offset of fileIndex, updating the incremental SHA-256
// state on disk. If a stream disconnects mid-chunk without an explicit chunk checksum constraint, all bytes
// already flushed before the drop are preserved so retries advance monotonically without re-uploading them.
func (s *Store) WriteUploadChunk(
	ctx context.Context,
	uploadID string,
	uploadToken string,
	fileIndex int,
	offset int64,
	r io.Reader,
	expectedChunkSHA256 string,
) (ChunkedSessionView, error) {
	sess, _, _, err := s.lookupChunkedSession(uploadID, uploadToken)
	if err != nil {
		return ChunkedSessionView{}, err
	}

	sess.ioMu.Lock()
	defer sess.ioMu.Unlock()

	s.mu.Lock()
	now := s.nowFn()
	if sess.aborted || !now.Before(sess.expiresAt) {
		if !sess.aborted {
			sess.aborted = true
			delete(s.uploadSessions, uploadID)
		}
		s.mu.Unlock()
		s.wipeSingleChunkedSessionLocked(sess)
		return ChunkedSessionView{}, ErrUploadSessionNotFound
	}
	if sess.committed || sess.committing {
		exp := sess.expiresAt
		committed := sess.committed
		s.mu.Unlock()
		return sess.toViewLocked(exp, committed, ""), nil
	}
	s.mu.Unlock()

	if fileIndex < 0 || fileIndex >= len(sess.files) {
		return ChunkedSessionView{}, fmt.Errorf("%w: 文件索引超出范围 (%d)", ErrInvalidInput, fileIndex)
	}
	fs := sess.files[fileIndex]
	if offset < 0 || offset > fs.Size {
		return ChunkedSessionView{}, fmt.Errorf("%w: 分片偏移量非法 (%d)", ErrInvalidInput, offset)
	}
	if offset != fs.ReceivedBytes {
		return ChunkedSessionView{}, &UploadOffsetMismatchError{
			FileIndex:      fileIndex,
			ProvidedOffset: offset,
			ExpectedOffset: fs.ReceivedBytes,
			FileSize:       fs.Size,
		}
	}

	rem := fs.Size - offset
	if rem == 0 {
		// File already 100% received; ensure body carries no trailing bytes.
		var probe [1]byte
		n, _ := r.Read(probe[:])
		if n > 0 {
			return ChunkedSessionView{}, ErrUploadChunkTooLarge
		}
		s.mu.Lock()
		exp := sess.expiresAt
		s.mu.Unlock()
		return sess.toViewLocked(exp, false, ""), nil
	}

	maxChunk := MaxUploadChunkSize
	if rem < maxChunk {
		maxChunk = rem
	}

	fileHasher, err := restoreSHA256Hasher(fs.HashState)
	if err != nil {
		return ChunkedSessionView{}, fmt.Errorf("恢复分片校验状态失败: %w", err)
	}
	prevHashState := append([]byte(nil), fs.HashState...)

	expectedHex := strings.ToLower(strings.TrimSpace(expectedChunkSHA256))
	var chunkHasher hash.Hash
	if expectedHex != "" {
		chunkHasher = sha256.New()
	}

	partFile, err := os.OpenFile(fs.PartPath, os.O_RDWR, 0o600)
	if err != nil {
		return ChunkedSessionView{}, fmt.Errorf("打开分片暂存文件失败: %w", err)
	}
	defer partFile.Close()

	if _, err := partFile.Seek(offset, io.SeekStart); err != nil {
		return ChunkedSessionView{}, fmt.Errorf("定位分片写入偏移失败: %w", err)
	}

	bufPtr := chunkIOBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer chunkIOBufPool.Put(bufPtr)

	diskWriter := bufio.NewWriterSize(partFile, chunkStreamIOBufSize)
	rollbackToOffset := func() {
		diskWriter.Reset(io.Discard)
		_ = partFile.Truncate(offset)
		fs.HashState = prevHashState
		fs.ReceivedBytes = offset
	}

	var written int64
	var sniffBuf [512]byte
	sniffN := 0
	mimeChecked := offset > 0

	checkInitialMime := func() error {
		if mimeChecked {
			return nil
		}
		detected := DetectMime(fs.Name, fs.DeclaredMime, sniffBuf[:sniffN])
		if sess.e2ee {
			detected = "application/octet-stream"
		}
		fs.DetectedMime = detected
		mimeChecked = true
		if sess.kind == KindImg && !sess.e2ee && !strings.HasPrefix(detected, "image/") {
			return &UploadMediaTypeError{
				Filename:     fs.Name,
				DetectedMime: detected,
			}
		}
		return nil
	}

	var streamReadErr error
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			streamReadErr = ctxErr
			break
		}
		n, rErr := r.Read(buf)
		if n > 0 {
			if written+int64(n) > maxChunk {
				rollbackToOffset()
				return ChunkedSessionView{}, ErrUploadChunkTooLarge
			}
			if offset == 0 && sniffN < len(sniffBuf) {
				sniffN += copy(sniffBuf[sniffN:], buf[:n])
				if sniffN == len(sniffBuf) {
					if mErr := checkInitialMime(); mErr != nil {
						rollbackToOffset()
						return ChunkedSessionView{}, mErr
					}
				}
			}
			if _, wErr := diskWriter.Write(buf[:n]); wErr != nil {
				rollbackToOffset()
				return ChunkedSessionView{}, fmt.Errorf("写入分片暂存磁盘失败: %w", wErr)
			}
			fileHasher.Write(buf[:n])
			if chunkHasher != nil {
				chunkHasher.Write(buf[:n])
			}
			written += int64(n)
		}
		if errors.Is(rErr, io.EOF) {
			break
		}
		if rErr != nil {
			streamReadErr = rErr
			break
		}
	}

	// Ensure initial MIME sniffing ran even for small chunks/files < 512 bytes.
	if written > 0 && !mimeChecked {
		if mErr := checkInitialMime(); mErr != nil {
			rollbackToOffset()
			return ChunkedSessionView{}, mErr
		}
	}

	// Handle mid-chunk network drop:
	if streamReadErr != nil {
		if chunkHasher != nil || written == 0 {
			rollbackToOffset()
			return ChunkedSessionView{}, &UploadInterruptedError{
				FileIndex:     fileIndex,
				ReceivedBytes: fs.ReceivedBytes,
				Cause:         streamReadErr,
			}
		}
		if fErr := diskWriter.Flush(); fErr != nil {
			rollbackToOffset()
			return ChunkedSessionView{}, fmt.Errorf("刷写分片断点缓冲失败: %w", fErr)
		}
		// Preserve already-flushed partial bytes so weak-network retries never re-upload them!
		newOffset := offset + written
		if err := partFile.Truncate(newOffset); err != nil {
			rollbackToOffset()
			return ChunkedSessionView{}, fmt.Errorf("截断分片断点文件失败: %w", err)
		}
		newState, err := marshalSHA256Hasher(fileHasher)
		if err != nil {
			rollbackToOffset()
			return ChunkedSessionView{}, err
		}
		fs.ReceivedBytes = newOffset
		fs.HashState = newState
		if fs.ReceivedBytes == fs.Size {
			fs.SHA256 = hex.EncodeToString(fileHasher.Sum(nil))
		}
		newExp := sess.computeNextExpiry(s.nowFn())
		sess.updatedAt = s.nowFn()
		_ = sess.saveMetadataLocked(newExp)
		s.mu.Lock()
		if !sess.aborted {
			sess.expiresAt = newExp
		}
		s.mu.Unlock()
		return sess.toViewLocked(newExp, false, ""), &UploadInterruptedError{
			FileIndex:     fileIndex,
			ReceivedBytes: fs.ReceivedBytes,
			Cause:         streamReadErr,
		}
	}

	if written == 0 {
		return ChunkedSessionView{}, fmt.Errorf("%w: 分片内容不能为空", ErrInvalidInput)
	}

	if chunkHasher != nil {
		gotHex := hex.EncodeToString(chunkHasher.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(gotHex), []byte(expectedHex)) != 1 {
			rollbackToOffset()
			return ChunkedSessionView{}, ErrUploadChecksumMismatch
		}
	}

	if err := diskWriter.Flush(); err != nil {
		rollbackToOffset()
		return ChunkedSessionView{}, fmt.Errorf("刷写分片暂存磁盘失败: %w", err)
	}
	newOffset := offset + written
	if err := partFile.Truncate(newOffset); err != nil {
		rollbackToOffset()
		return ChunkedSessionView{}, fmt.Errorf("同步分片文件大小失败: %w", err)
	}
	newState, err := marshalSHA256Hasher(fileHasher)
	if err != nil {
		rollbackToOffset()
		return ChunkedSessionView{}, err
	}

	fs.ReceivedBytes = newOffset
	fs.HashState = newState
	if fs.ReceivedBytes == fs.Size {
		fs.SHA256 = hex.EncodeToString(fileHasher.Sum(nil))
	}

	nowDone := s.nowFn()
	newExp := sess.computeNextExpiry(nowDone)
	sess.updatedAt = nowDone
	if err := sess.saveMetadataLocked(newExp); err != nil {
		return ChunkedSessionView{}, fmt.Errorf("保存分片断点元数据失败: %w", err)
	}

	s.mu.Lock()
	if !sess.aborted {
		sess.expiresAt = newExp
	}
	s.mu.Unlock()

	return sess.toViewLocked(newExp, false, ""), nil
}

// CompleteChunkedUpload verifies all declared files are 100% received, commits them to the active
// 6-in-1 storage backend (using O(1) atomic rename for local storage), and returns the 4-digit PIN ItemView.
// Retrying CompleteChunkedUpload within CompletedUploadRetention returns the cached ItemView idempotently.
func (s *Store) CompleteChunkedUpload(ctx context.Context, uploadID, uploadToken string) (ItemView, string, error) {
	sess, _, _, err := s.lookupChunkedSession(uploadID, uploadToken)
	if err != nil {
		return ItemView{}, "", err
	}

	sess.ioMu.Lock()
	defer sess.ioMu.Unlock()

	s.mu.Lock()
	if sess.aborted {
		s.mu.Unlock()
		return ItemView{}, "", ErrUploadSessionNotFound
	}
	if sess.committed && sess.completedView != nil {
		viewCopy := *sess.completedView
		tokCopy := sess.completedManageToken
		s.mu.Unlock()
		return viewCopy, tokCopy, nil
	}
	s.mu.Unlock()

	var totalReceived int64
	allComplete := true
	statuses := make([]ChunkedFileStatus, len(sess.files))
	for i, fs := range sess.files {
		actualSize := fs.ReceivedBytes
		if info, statErr := os.Stat(fs.PartPath); statErr == nil {
			if info.Size() < actualSize {
				actualSize = info.Size()
				fs.ReceivedBytes = actualSize
			}
		} else {
			actualSize = 0
			fs.ReceivedBytes = 0
		}
		totalReceived += actualSize
		done := actualSize == fs.Size
		if !done {
			allComplete = false
		}
		statuses[i] = ChunkedFileStatus{
			Index:         i,
			Name:          fs.Name,
			Size:          fs.Size,
			ReceivedBytes: actualSize,
			Complete:      done,
			SHA256:        fs.SHA256,
		}
	}

	if !allComplete {
		return ItemView{}, "", &UploadIncompleteError{
			ReceivedBytes: totalReceived,
			TotalBytes:    sess.totalSize,
			Files:         statuses,
		}
	}

	staged := make([]IncomingFile, len(sess.files))
	for i, fs := range sess.files {
		mimeType := fs.DetectedMime
		if mimeType == "" {
			mimeType = fs.DeclaredMime
		}
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		if sess.e2ee {
			mimeType = "application/octet-stream"
		}
		if sess.kind == KindImg && !sess.e2ee && !strings.HasPrefix(mimeType, "image/") {
			return ItemView{}, "", &UploadMediaTypeError{
				Filename:     fs.Name,
				DetectedMime: mimeType,
			}
		}
		if fs.SHA256 == "" {
			h, err := restoreSHA256Hasher(fs.HashState)
			if err != nil {
				return ItemView{}, "", err
			}
			fs.SHA256 = hex.EncodeToString(h.Sum(nil))
		}
		staged[i] = IncomingFile{
			Name:     fs.Name,
			MimeType: mimeType,
			TempPath: fs.PartPath,
			Size:     fs.Size,
			SHA256:   fs.SHA256,
		}
	}

	opts := CreateOptions{
		Kind:          sess.kind,
		Title:         sess.title,
		TTLSeconds:    sess.ttlSeconds,
		MaxDownloads:  sess.maxDownloads,
		BurnAfterRead: sess.burnAfterRead,
		E2EE:          sess.e2ee,
		E2EEMeta:      sess.e2eeMeta,
		ClientIP:      sess.clientIP,
	}

	view, manageTok, err := s.createFilesItemInternal(
		ctx,
		opts,
		staged,
		sess.hasPassword,
		sess.passwordSalt,
		sess.passwordHash,
		sess.id,
		func() {
			sess.committing = true
		},
		func() {
			sess.committing = false
		},
	)
	if err != nil {
		return ItemView{}, "", err
	}

	s.mu.Lock()
	nowDone := s.nowFn()
	sess.committing = false
	sess.committed = true
	viewCopy := view
	sess.completedView = &viewCopy
	sess.completedManageToken = manageTok
	sess.expiresAt = nowDone.Add(CompletedUploadRetention)
	s.mu.Unlock()

	_ = os.RemoveAll(sess.dirPath)
	return view, manageTok, nil
}

// AbortChunkedUpload cancels an unfinished upload session, zero-wipes its partial files, and frees quota.
func (s *Store) AbortChunkedUpload(uploadID, uploadToken string) error {
	sess, _, _, err := s.lookupChunkedSession(uploadID, uploadToken)
	if err != nil {
		return err
	}

	sess.ioMu.Lock()
	defer sess.ioMu.Unlock()

	s.mu.Lock()
	sess.aborted = true
	delete(s.uploadSessions, uploadID)
	s.mu.Unlock()

	s.wipeSingleChunkedSessionLocked(sess)
	return nil
}

func (sess *chunkedUploadSession) computeNextExpiry(now time.Time) time.Time {
	next := now.Add(UploadSessionIdleTTL)
	maxExp := sess.createdAt.Add(UploadSessionMaxLifetime)
	if next.After(maxExp) {
		return maxExp
	}
	return next
}

func (sess *chunkedUploadSession) toViewLocked(expiresAt time.Time, committed bool, plainToken string) ChunkedSessionView {
	files := make([]ChunkedFileStatus, len(sess.files))
	var received int64
	allDone := len(sess.files) > 0
	for i, fs := range sess.files {
		rb := fs.ReceivedBytes
		if committed {
			rb = fs.Size
		}
		received += rb
		done := rb == fs.Size
		if !done {
			allDone = false
		}
		files[i] = ChunkedFileStatus{
			Index:         i,
			Name:          fs.Name,
			Size:          fs.Size,
			ReceivedBytes: rb,
			Complete:      done,
			SHA256:        fs.SHA256,
		}
	}
	return ChunkedSessionView{
		UploadID:      sess.id,
		UploadToken:   plainToken,
		Kind:          sess.kind,
		ChunkSize:     sess.chunkSize,
		TotalSize:     sess.totalSize,
		ReceivedBytes: received,
		Complete:      allDone,
		Committed:     committed,
		ExpiresAt:     expiresAt,
		Files:         files,
	}
}

func (sess *chunkedUploadSession) saveMetadataLocked(expiresAt time.Time) error {
	snap := persistedChunkSession{
		ID:            sess.id,
		TokenHash:     sess.tokenHash,
		Kind:          sess.kind,
		Title:         sess.title,
		TTLSeconds:    sess.ttlSeconds,
		MaxDownloads:  sess.maxDownloads,
		BurnAfterRead: sess.burnAfterRead,
		HasPassword:   sess.hasPassword,
		PasswordSalt:  sess.passwordSalt,
		PasswordHash:  sess.passwordHash,
		E2EE:          sess.e2ee,
		E2EEMeta:      sess.e2eeMeta,
		ClientIP:      sess.clientIP,
		ChunkSize:     sess.chunkSize,
		TotalSize:     sess.totalSize,
		CreatedAt:     sess.createdAt,
		UpdatedAt:     sess.updatedAt,
		ExpiresAt:     expiresAt,
		Files:         sess.files,
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	metaPath := filepath.Join(sess.dirPath, "session.json")
	tmpPath := metaPath + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, metaPath)
}

func (s *Store) collectExpiredChunkedSessionsLocked(now time.Time) []*chunkedUploadSession {
	var expired []*chunkedUploadSession
	for id, sess := range s.uploadSessions {
		if sess.committing {
			continue
		}
		if !now.Before(sess.expiresAt) {
			sess.aborted = true
			delete(s.uploadSessions, id)
			expired = append(expired, sess)
		}
	}
	return expired
}

func (s *Store) collectAllChunkedSessionsLocked() []*chunkedUploadSession {
	var all []*chunkedUploadSession
	for id, sess := range s.uploadSessions {
		if sess.committing {
			continue
		}
		sess.aborted = true
		delete(s.uploadSessions, id)
		all = append(all, sess)
	}
	return all
}

func (s *Store) wipeChunkedSessions(sessions []*chunkedUploadSession) {
	for _, sess := range sessions {
		sess.ioMu.Lock()
		s.wipeSingleChunkedSessionLocked(sess)
		sess.ioMu.Unlock()
	}
}

func (s *Store) wipeSingleChunkedSessionLocked(sess *chunkedUploadSession) {
	for _, fs := range sess.files {
		if fs.PartPath != "" {
			_ = storage.SecureWipeAndRemoveFile(fs.PartPath)
		}
	}
	if sess.dirPath != "" {
		_ = os.RemoveAll(sess.dirPath)
	}
}

func wipeChunkDirDirect(dirPath string) {
	entries, err := os.ReadDir(dirPath)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".part") {
				_ = storage.SecureWipeAndRemoveFile(filepath.Join(dirPath, e.Name()))
			}
		}
	}
	_ = os.RemoveAll(dirPath)
}

// loadChunkedSessions recovers unexpired resumable upload sessions from <DataDir>/tmp/chunks/*/session.json
// across server restarts and securely wipes any expired or orphaned staging directories.
func (s *Store) loadChunkedSessions() {
	entries, err := os.ReadDir(s.chunksDir)
	if err != nil {
		return
	}
	now := s.nowFn()

	for _, e := range entries {
		fullPath := filepath.Join(s.chunksDir, e.Name())
		if !e.IsDir() || !isValidUploadID(e.Name()) {
			wipeChunkDirDirect(fullPath)
			continue
		}

		raw, err := os.ReadFile(filepath.Join(fullPath, "session.json"))
		if err != nil {
			wipeChunkDirDirect(fullPath)
			continue
		}

		var snap persistedChunkSession
		if err := json.Unmarshal(raw, &snap); err != nil || snap.ID != e.Name() || len(snap.Files) == 0 || !now.Before(snap.ExpiresAt) {
			wipeChunkDirDirect(fullPath)
			continue
		}

		valid := true
		for i, fs := range snap.Files {
			if fs == nil || fs.Size <= 0 {
				valid = false
				break
			}
			fs.Index = i
			fs.PartPath = filepath.Join(fullPath, fmt.Sprintf("file_%d.part", i))
			info, statErr := os.Stat(fs.PartPath)
			if statErr != nil || !info.Mode().IsRegular() {
				valid = false
				break
			}

			diskSize := info.Size()
			hashOK := false
			if diskSize >= fs.ReceivedBytes && fs.ReceivedBytes >= 0 && fs.ReceivedBytes <= fs.Size && len(fs.HashState) > 0 {
				if diskSize > fs.ReceivedBytes {
					if tErr := os.Truncate(fs.PartPath, fs.ReceivedBytes); tErr != nil {
						valid = false
						break
					}
				}
				if h, hErr := restoreSHA256Hasher(fs.HashState); hErr == nil {
					hashOK = true
					if fs.ReceivedBytes == fs.Size && fs.SHA256 == "" {
						fs.SHA256 = hex.EncodeToString(h.Sum(nil))
					}
				}
			}

			// Rebuild SHA-256 state directly from disk bytes if crash left metadata ahead of disk size.
			if !hashOK {
				if diskSize > fs.Size {
					if tErr := os.Truncate(fs.PartPath, fs.Size); tErr != nil {
						valid = false
						break
					}
					diskSize = fs.Size
				}
				f, openErr := os.Open(fs.PartPath)
				if openErr != nil {
					valid = false
					break
				}
				h := sha256.New()
				var sniff [512]byte
				snN, _ := io.ReadFull(f, sniff[:])
				if snN > 0 {
					h.Write(sniff[:snN])
					if fs.DetectedMime == "" {
						if snap.E2EE {
							fs.DetectedMime = "application/octet-stream"
						} else {
							fs.DetectedMime = DetectMime(fs.Name, fs.DeclaredMime, sniff[:snN])
						}
					}
				}
				if diskSize > int64(snN) {
					if _, cErr := io.Copy(h, io.LimitReader(f, diskSize-int64(snN))); cErr != nil {
						_ = f.Close()
						valid = false
						break
					}
				}
				_ = f.Close()
				stBytes, mErr := marshalSHA256Hasher(h)
				if mErr != nil {
					valid = false
					break
				}
				fs.ReceivedBytes = diskSize
				fs.HashState = stBytes
				if diskSize == fs.Size {
					fs.SHA256 = hex.EncodeToString(h.Sum(nil))
				} else {
					fs.SHA256 = ""
				}
			}
		}

		if !valid {
			wipeChunkDirDirect(fullPath)
			continue
		}

		chunkSz := snap.ChunkSize
		if chunkSz <= 0 {
			chunkSz = DefaultUploadChunkSize
		}
		sess := &chunkedUploadSession{
			id:            snap.ID,
			tokenHash:     snap.TokenHash,
			dirPath:       fullPath,
			kind:          snap.Kind,
			title:         snap.Title,
			ttlSeconds:    snap.TTLSeconds,
			maxDownloads:  snap.MaxDownloads,
			burnAfterRead: snap.BurnAfterRead,
			hasPassword:   snap.HasPassword,
			passwordSalt:  snap.PasswordSalt,
			passwordHash:  snap.PasswordHash,
			e2ee:          snap.E2EE,
			e2eeMeta:      snap.E2EEMeta,
			clientIP:      snap.ClientIP,
			chunkSize:     chunkSz,
			totalSize:     snap.TotalSize,
			createdAt:     snap.CreatedAt,
			updatedAt:     snap.UpdatedAt,
			expiresAt:     snap.ExpiresAt,
			files:         snap.Files,
		}
		s.mu.Lock()
		s.uploadSessions[sess.id] = sess
		s.mu.Unlock()
	}
}
