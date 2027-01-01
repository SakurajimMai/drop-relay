package store

import (
	"context"
	"io"
	"time"

	"vitoolbox/internal/storage"
)

// Kind identifies which transfer station module created the item.
type Kind string

const (
	KindPan Kind = "pan" // 小文件临时中转站
	KindImg Kind = "img" // 临时图片中转站
	KindTxt Kind = "txt" // 文本临时中转站
)

// FileEntry describes a single stored file or image within a RelayItem.
type FileEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	DiskName string `json:"disk_name"`
}

// FileEntryView is the public metadata returned to clients.
type FileEntryView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// RelayItem represents an active temporary transfer package (files, images, or text).
type RelayItem struct {
	Code           string              `json:"code"`
	Kind           Kind                `json:"kind"`
	StorageType    storage.BackendType `json:"storage_type"`
	Title          string              `json:"title,omitempty"`
	CreatedAt      time.Time           `json:"created_at"`
	ExpiresAt      time.Time           `json:"expires_at"`
	TTLSeconds     int                 `json:"ttl_seconds"`
	MaxDownloads   int                 `json:"max_downloads"` // 0 = unlimited until expiry
	DownloadCount  int                 `json:"download_count"`
	BurnAfterRead  bool                `json:"burn_after_read"`
	HasPassword    bool                `json:"has_password"`
	PasswordSalt   string              `json:"password_salt,omitempty"`
	PasswordHash   string              `json:"password_hash,omitempty"`
	ManageToken    string              `json:"manage_token,omitempty"`
	TotalSize      int64               `json:"total_size"`
	Files          []FileEntry         `json:"files,omitempty"`
	TextDiskName   string              `json:"text_disk_name,omitempty"`
	Burned         bool                `json:"burned,omitempty"`
	ViewerToken    string              `json:"viewer_token,omitempty"`
	LeaseExpiresAt time.Time           `json:"lease_expires_at,omitempty"`
	E2EE           bool                `json:"e2ee,omitempty"`
	E2EEMeta       string              `json:"e2ee_meta,omitempty"`

	// Runtime-only count of in-flight file streams so janitor never deletes mid-download.
	activeStreams  int       `json:"-"`
	creatorIP      string    `json:"-"`
	pwdFailures    int       `json:"-"`
	pwdLockedUntil time.Time `json:"-"`
	pwdStrikes     int       `json:"-"`
}

// ItemView is the safe public representation of a RelayItem.
type ItemView struct {
	Code               string          `json:"code"`
	Kind               Kind            `json:"kind"`
	Title              string          `json:"title,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	ExpiresAt          time.Time       `json:"expires_at"`
	RemainingSeconds   int64           `json:"remaining_seconds"`
	TTLSeconds         int             `json:"ttl_seconds"`
	MaxDownloads       int             `json:"max_downloads"`
	DownloadCount      int             `json:"download_count"`
	RemainingDownloads int             `json:"remaining_downloads"` // -1 when unlimited
	BurnAfterRead      bool            `json:"burn_after_read"`
	HasPassword        bool            `json:"has_password"`
	E2EE               bool            `json:"e2ee,omitempty"`
	E2EEMeta           string          `json:"e2ee_meta,omitempty"`
	TotalSize          int64           `json:"total_size"`
	FileCount          int             `json:"file_count"`
	Files              []FileEntryView `json:"files,omitempty"`
	BurnedNow          bool            `json:"burned_now,omitempty"`
}

// AdminItemView is the full administrative representation of an active RelayItem.
type AdminItemView struct {
	Code               string              `json:"code"`
	Kind               Kind                `json:"kind"`
	StorageType        storage.BackendType `json:"storage_type"`
	Title              string              `json:"title,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
	ExpiresAt          time.Time           `json:"expires_at"`
	RemainingSeconds   int64               `json:"remaining_seconds"`
	TTLSeconds         int                 `json:"ttl_seconds"`
	MaxDownloads       int                 `json:"max_downloads"`
	DownloadCount      int                 `json:"download_count"`
	RemainingDownloads int                 `json:"remaining_downloads"`
	BurnAfterRead      bool                `json:"burn_after_read"`
	HasPassword        bool                `json:"has_password"`
	E2EE               bool                `json:"e2ee,omitempty"`
	Burned             bool                `json:"burned"`
	TotalSize          int64               `json:"total_size"`
	FileCount          int                 `json:"file_count"`
	Files              []FileEntryView     `json:"files"`
}

// ToView converts RelayItem to ItemView. If includeFiles is false (e.g. locked by password),
// individual filenames and hashes are omitted until unlocked.
func (it *RelayItem) ToView(now time.Time, includeFiles bool, burnedNow bool) ItemView {
	remSec := int64(it.ExpiresAt.Sub(now).Seconds())
	if remSec < 0 {
		remSec = 0
	}
	remDL := -1
	if it.MaxDownloads > 0 {
		remDL = it.MaxDownloads - it.DownloadCount
		if remDL < 0 {
			remDL = 0
		}
	}
	v := ItemView{
		Code:               it.Code,
		Kind:               it.Kind,
		Title:              it.Title,
		CreatedAt:          it.CreatedAt,
		ExpiresAt:          it.ExpiresAt,
		RemainingSeconds:   remSec,
		TTLSeconds:         it.TTLSeconds,
		MaxDownloads:       it.MaxDownloads,
		DownloadCount:      it.DownloadCount,
		RemainingDownloads: remDL,
		BurnAfterRead:      it.BurnAfterRead,
		HasPassword:        it.HasPassword,
		E2EE:               it.E2EE,
		TotalSize:          it.TotalSize,
		FileCount:          len(it.Files),
		BurnedNow:          burnedNow,
	}
	if includeFiles && it.E2EEMeta != "" {
		v.E2EEMeta = it.E2EEMeta
	}
	if it.Kind == KindTxt {
		v.FileCount = 1
	}
	if includeFiles && len(it.Files) > 0 {
		v.Files = make([]FileEntryView, len(it.Files))
		for i, f := range it.Files {
			v.Files[i] = FileEntryView{
				ID:       f.ID,
				Name:     f.Name,
				MimeType: f.MimeType,
				Size:     f.Size,
				SHA256:   f.SHA256,
			}
		}
	}
	return v
}

// ToAdminView converts RelayItem to AdminItemView, always including storage_type,
// burned state, and full file metadata even when password-protected.
func (it *RelayItem) ToAdminView(now time.Time) AdminItemView {
	remSec := int64(it.ExpiresAt.Sub(now).Seconds())
	if remSec < 0 {
		remSec = 0
	}
	remDL := -1
	if it.MaxDownloads > 0 {
		remDL = it.MaxDownloads - it.DownloadCount
		if remDL < 0 {
			remDL = 0
		}
	}
	stType := it.StorageType
	if stType == "" {
		stType = storage.BackendLocal
	}
	files := make([]FileEntryView, len(it.Files))
	for i, f := range it.Files {
		files[i] = FileEntryView{
			ID:       f.ID,
			Name:     f.Name,
			MimeType: f.MimeType,
			Size:     f.Size,
			SHA256:   f.SHA256,
		}
	}
	fileCount := len(it.Files)
	if it.Kind == KindTxt {
		fileCount = 1
	}
	return AdminItemView{
		Code:               it.Code,
		Kind:               it.Kind,
		StorageType:        stType,
		Title:              it.Title,
		CreatedAt:          it.CreatedAt,
		ExpiresAt:          it.ExpiresAt,
		RemainingSeconds:   remSec,
		TTLSeconds:         it.TTLSeconds,
		MaxDownloads:       it.MaxDownloads,
		DownloadCount:      it.DownloadCount,
		RemainingDownloads: remDL,
		BurnAfterRead:      it.BurnAfterRead,
		HasPassword:        it.HasPassword,
		E2EE:               it.E2EE,
		Burned:             it.Burned,
		TotalSize:          it.TotalSize,
		FileCount:          fileCount,
		Files:              files,
	}
}

// CreateOptions specifies shared options when creating a file, image, or text relay item.
type CreateOptions struct {
	Kind          Kind
	Title         string
	TTLSeconds    int
	MaxDownloads  int
	BurnAfterRead bool
	Password      string
	E2EE          bool
	E2EEMeta      string
	ClientIP      string
}

// IncomingFile represents a staged upload ready to be committed to the active storage driver.
type IncomingFile struct {
	Name     string
	MimeType string
	TempPath string
	Reader   io.Reader
	Size     int64
	SHA256   string
}

// ResolvedFile pairs a public FileEntryView with an opener against the item's storage backend.
type ResolvedFile struct {
	Entry       FileEntryView
	DiskPath    string
	ObjectKey   string
	StorageType storage.BackendType
	Open        func(ctx context.Context) (io.ReadCloser, error)
}

// Stats summarizes active node load and configured limits for Admin Console & MCP server status.
type Stats struct {
	PanUsed             int   `json:"pan_used"`
	PanMax              int   `json:"pan_max"`
	ImgBatchesUsed      int   `json:"img_batches_used"`
	ImgFilesUsed        int   `json:"img_files_used"`
	ImgBatchesMax       int   `json:"img_batches_max"`
	ImgFilesMax         int   `json:"img_files_max"`
	TxtUsed             int   `json:"txt_used"`
	TxtMax              int   `json:"txt_max"`
	TotalBytesUsed      int64 `json:"total_bytes_used"`
	TotalBytesMax       int64 `json:"total_bytes_max"`
	MaxFileSize         int64 `json:"max_file_size"`
	MaxBatchSize        int64 `json:"max_batch_size"`
	MaxImageSize        int64 `json:"max_image_size"`
	MaxTextBytes        int64 `json:"max_text_bytes"`
	MaxFilesPerBatch    int   `json:"max_files_per_batch"`
	MaxImagesPerBatch   int   `json:"max_images_per_batch"`
	DefaultTTLSeconds   int   `json:"default_ttl_seconds"`
	MaxTTLSeconds       int   `json:"max_ttl_seconds"`
	TotalProcessedCount int64 `json:"total_processed_count"`
}

// PublicLimits exposes configured per-item, batch, and TTL caps to public frontend clients
// without leaking node-wide item counts, P2P online device totals, or cumulative traffic figures.
type PublicLimits struct {
	MaxFileSize       int64 `json:"max_file_size"`
	MaxBatchSize      int64 `json:"max_batch_size"`
	MaxImageSize      int64 `json:"max_image_size"`
	MaxTextBytes      int64 `json:"max_text_bytes"`
	MaxFilesPerBatch  int   `json:"max_files_per_batch"`
	MaxImagesPerBatch int   `json:"max_images_per_batch"`
	DefaultTTLSeconds int   `json:"default_ttl_seconds"`
	MaxTTLSeconds     int   `json:"max_ttl_seconds"`
}

// IPQuotaStatus summarizes the calling client IP's live quota consumption and configured caps.
type IPQuotaStatus struct {
	ActiveItemsUsed int   `json:"active_items_used"`
	ActiveItemsMax  int   `json:"active_items_max"`
	ActiveBytesUsed int64 `json:"active_bytes_used"`
	ActiveBytesMax  int64 `json:"active_bytes_max"`
	WindowCountUsed int   `json:"window_count_used"`
	WindowCountMax  int   `json:"window_count_max"`
	WindowBytesUsed int64 `json:"window_bytes_used"`
	WindowBytesMax  int64 `json:"window_bytes_max"`
	WindowSeconds   int   `json:"window_seconds"`
}
