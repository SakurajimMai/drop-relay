package db

import "time"

// KV keys shared between packages.
const (
	KVTotalProcessed = "relay_total_processed"
)

// RelayItemRow is the database representation of a relay item (timestamps are Unix nanoseconds).
type RelayItemRow struct {
	Code           string
	Kind           string
	StorageType    string
	Title          string
	CreatedAt      int64
	ExpiresAt      int64
	TTLSeconds     int
	MaxDownloads   int
	DownloadCount  int
	BurnAfterRead  bool
	HasPassword    bool
	PasswordSalt   string
	PasswordHash   string
	ManageToken    string
	TotalSize      int64
	TextDiskName   string
	Burned         bool
	ViewerToken    string
	LeaseExpiresAt int64
	E2EE           bool
	E2EEMeta       string
	Files          []RelayFileRow
}

// RelayFileRow is the database representation of one file entry within a relay item.
type RelayFileRow struct {
	FileID    string
	Name      string
	MimeType  string
	Size      int64
	SHA256    string
	DiskName  string
	SortOrder int
}

// AuditLog is one persisted audit trail record.
type AuditLog struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Category  string    `json:"category"`
	Action    string    `json:"action"`
	Actor     string    `json:"actor"`
	IP        string    `json:"ip"`
	Target    string    `json:"target"`
	Status    string    `json:"status"`
	Detail    string    `json:"detail"`
}

// MCPToken represents a persisted MCP API access key (only SHA-256 hash & prefix are stored).
type MCPToken struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	TokenHash   string     `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	UseCount    int64      `json:"use_count"`
}

// AuditFilter narrows and paginates audit log queries.
type AuditFilter struct {
	Category string
	Action   string
	Actor    string
	Status   string
	Query    string
	Since    time.Time
	Page     int
	PageSize int
}

// Feedback categories and workflow statuses.
const (
	FeedbackCategoryFeature = "feature"
	FeedbackCategoryBug     = "bug"
	FeedbackCategoryUX      = "ux"
	FeedbackCategoryOther   = "other"

	FeedbackStatusPending = "pending"
	FeedbackStatusReplied = "replied"
	FeedbackStatusAdopted = "adopted"
	FeedbackStatusClosed  = "closed"
)

// FeedbackItem represents one persisted guest feedback or suggestion record (Admin full view).
type FeedbackItem struct {
	ID           string     `json:"id"`
	Category     string     `json:"category"`
	Nickname     string     `json:"nickname"`
	Contact      string     `json:"contact,omitempty"`
	Title        string     `json:"title"`
	Content      string     `json:"content"`
	Status       string     `json:"status"`
	IsPublic     bool       `json:"is_public"`
	AdminReply   string     `json:"admin_reply,omitempty"`
	RepliedAt    *time.Time `json:"replied_at,omitempty"`
	AdoptedAt    *time.Time `json:"adopted_at,omitempty"`
	ClientIP     string     `json:"client_ip,omitempty"`
	ReceiptToken string     `json:"-"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// PublicFeedbackView is the privacy-safe public representation of FeedbackItem (omits Contact, ClientIP, ReceiptToken).
type PublicFeedbackView struct {
	ID         string     `json:"id"`
	Category   string     `json:"category"`
	Nickname   string     `json:"nickname"`
	Title      string     `json:"title"`
	Content    string     `json:"content"`
	Status     string     `json:"status"`
	IsPublic   bool       `json:"is_public"`
	IsMine     bool       `json:"is_mine,omitempty"`
	AdminReply string     `json:"admin_reply,omitempty"`
	RepliedAt  *time.Time `json:"replied_at,omitempty"`
	AdoptedAt  *time.Time `json:"adopted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ToPublicView strips private fields (Contact, ClientIP, ReceiptToken) before returning to public clients.
func (f FeedbackItem) ToPublicView(isMine bool) PublicFeedbackView {
	return PublicFeedbackView{
		ID:         f.ID,
		Category:   f.Category,
		Nickname:   f.Nickname,
		Title:      f.Title,
		Content:    f.Content,
		Status:     f.Status,
		IsPublic:   f.IsPublic,
		IsMine:     isMine,
		AdminReply: f.AdminReply,
		RepliedAt:  f.RepliedAt,
		AdoptedAt:  f.AdoptedAt,
		CreatedAt:  f.CreatedAt,
	}
}

// FeedbackFilter narrows and paginates feedback queries.
type FeedbackFilter struct {
	Category   string
	Status     string
	Visibility string // "" (all), "public", "hidden"
	Query      string
	Page       int
	PageSize   int
}

// FeedbackStats summarizes feedback counts across statuses for badges and dashboards.
type FeedbackStats struct {
	Total   int64 `json:"total"`
	Public  int64 `json:"public"`
	Pending int64 `json:"pending"`
	Replied int64 `json:"replied"`
	Adopted int64 `json:"adopted"`
	Closed  int64 `json:"closed"`
	Hidden  int64 `json:"hidden"`
}

// PoolStats is a JSON-friendly snapshot of database/sql connection pool metrics.
type PoolStats struct {
	MaxOpenConnections int   `json:"max_open_connections"`
	OpenConnections    int   `json:"open_connections"`
	InUse              int   `json:"in_use"`
	Idle               int   `json:"idle"`
	WaitCount          int64 `json:"wait_count"`
	WaitDurationMs     int64 `json:"wait_duration_ms"`
}

// Status summarizes live database engine health and row counts for the admin API.
type Status struct {
	Driver     string           `json:"driver"`
	Healthy    bool             `json:"healthy"`
	LatencyMs  float64          `json:"latency_ms"`
	Version    string           `json:"version,omitempty"`
	Error      string           `json:"error,omitempty"`
	Tables     map[string]int64 `json:"tables,omitempty"`
	SQLitePath string           `json:"sqlite_path,omitempty"`
	Host       string           `json:"host,omitempty"`
	Port       int              `json:"port,omitempty"`
	Database   string           `json:"database,omitempty"`
	Pool       PoolStats        `json:"pool"`
}
