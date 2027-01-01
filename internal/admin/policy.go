package admin

import (
	"errors"
	"strings"
	"unicode/utf8"

	"vitoolbox/internal/config"
)

// DefaultSiteTitle is the default title displayed in the UI and admin settings.
const DefaultSiteTitle = "DropRelay 临时中转站"

// PolicyConfig holds dynamic, hot-reloadable system limits, quotas, and maintenance flags.
type PolicyConfig struct {
	SiteTitle         string `json:"site_title"`
	Announcement      string `json:"announcement"`
	AllowUpload       bool   `json:"allow_upload"`
	MaxFileMB         int64  `json:"max_file_mb"`
	MaxBatchMB        int64  `json:"max_batch_mb"`
	MaxImageMB        int64  `json:"max_image_mb"`
	MaxTextKB         int64  `json:"max_text_kb"`
	MaxFilesPerBatch  int    `json:"max_files_per_batch"`
	MaxImagesPerBatch int    `json:"max_images_per_batch"`
	MaxPanItems       int    `json:"max_pan_items"`
	MaxImgItems       int    `json:"max_img_items"`
	MaxTxtItems       int    `json:"max_txt_items"`
	MaxTotalStorageMB int64  `json:"max_total_storage_mb"`
	DefaultTTLSeconds  int    `json:"default_ttl_seconds"`
	MaxTTLSeconds      int    `json:"max_ttl_seconds"`
	AuditRetentionDays    int    `json:"audit_retention_days"`
	AuditMaxEntries       int    `json:"audit_max_entries"`
	IPUploadLimitCount      int    `json:"ip_upload_limit_count"`
	IPUploadWindowSeconds   int    `json:"ip_upload_window_seconds"`
	IPMaxActiveItems        int    `json:"ip_max_active_items"`
	IPMaxActiveMB           int64  `json:"ip_max_active_mb"`
	IPUploadMaxMB           int64  `json:"ip_upload_max_mb"`
	IPExtractFailLimit      int    `json:"ip_extract_fail_limit"`
	IPExtractWindowSeconds  int    `json:"ip_extract_window_seconds"`
	PinCodeMode             string `json:"pin_code_mode"`
	FeedbackEnabled         bool   `json:"feedback_enabled"`
	FeedbackAutoPublic      bool   `json:"feedback_auto_public"`
	FeedbackMaxChars        int    `json:"feedback_max_chars"`
	FeedbackIPLimitCount    int    `json:"feedback_ip_limit_count"`
	FeedbackIPWindowSeconds int    `json:"feedback_ip_window_seconds"`
	MCPEnabled              bool   `json:"mcp_enabled"`
	MCPRequireToken         bool   `json:"mcp_require_token"`
}

// PolicyFromConfig builds the initial PolicyConfig from startup Config values.
func PolicyFromConfig(cfg config.Config) PolicyConfig {
	bytesToMB := func(b, fallback int64) int64 {
		if b <= 0 {
			return fallback
		}
		mb := b / (1024 * 1024)
		if mb < 1 {
			return 1
		}
		return mb
	}
	bytesToKB := func(b, fallback int64) int64 {
		if b <= 0 {
			return fallback
		}
		kb := b / 1024
		if kb < 1 {
			return 1
		}
		return kb
	}

	maxTTL := cfg.MaxTTLSeconds
	if maxTTL < 60 {
		maxTTL = 7 * 24 * 3600
	}
	defTTL := cfg.DefaultTTLSeconds
	if defTTL < 60 {
		defTTL = 1800
	}
	if defTTL > maxTTL {
		defTTL = maxTTL
	}

	maxFiles := cfg.MaxFilesPerBatch
	if maxFiles < 1 {
		maxFiles = 50
	}
	maxImages := cfg.MaxImagesPerBatch
	if maxImages < 1 {
		maxImages = 20
	}
	maxPan := cfg.MaxPanItems
	if maxPan < 1 {
		maxPan = 200
	}
	maxImg := cfg.MaxImgItems
	if maxImg < 1 {
		maxImg = 1000
	}
	maxTxt := cfg.MaxTxtItems
	if maxTxt < 1 {
		maxTxt = 2000
	}

	maxFileMB := bytesToMB(cfg.MaxFileSize, 2048)
	maxBatchMB := bytesToMB(cfg.MaxBatchSize, 6144)
	if maxBatchMB < maxFileMB {
		maxBatchMB = maxFileMB
	}

	ipWindowSec := cfg.IPUploadWindowSec
	if ipWindowSec < 10 {
		ipWindowSec = 60
	}
	ipLimitCount := cfg.IPUploadLimitCount
	if ipLimitCount < 0 {
		ipLimitCount = 20
	}
	ipMaxActive := cfg.IPMaxActiveItems
	if ipMaxActive < 0 {
		ipMaxActive = 30
	}
	ipMaxActiveMB := cfg.IPMaxActiveMB
	if ipMaxActiveMB < 0 {
		ipMaxActiveMB = 6144
	}
	ipUploadMaxMB := cfg.IPUploadMaxMB
	if ipUploadMaxMB < 0 {
		ipUploadMaxMB = 10240
	}
	ipExtractWindowSec := cfg.IPExtractWindowSec
	if ipExtractWindowSec < 10 {
		ipExtractWindowSec = 60
	}
	ipExtractFailLimit := cfg.IPExtractFailLimit
	if ipExtractFailLimit < 0 {
		ipExtractFailLimit = 15
	}
	pinMode, ok := config.NormalizePinCodeMode(cfg.PinCodeMode)
	if !ok {
		pinMode = "4d"
	}

	return PolicyConfig{
		SiteTitle:               DefaultSiteTitle,
		Announcement:            "",
		AllowUpload:             true,
		MaxFileMB:               maxFileMB,
		MaxBatchMB:              maxBatchMB,
		MaxImageMB:              bytesToMB(cfg.MaxImageSize, 25),
		MaxTextKB:               bytesToKB(cfg.MaxTextBytes, 512),
		MaxFilesPerBatch:        maxFiles,
		MaxImagesPerBatch:       maxImages,
		MaxPanItems:             maxPan,
		MaxImgItems:             maxImg,
		MaxTxtItems:             maxTxt,
		MaxTotalStorageMB:       bytesToMB(cfg.MaxTotalStorageBytes, 20480),
		DefaultTTLSeconds:       defTTL,
		MaxTTLSeconds:           maxTTL,
		AuditRetentionDays:      30,
		AuditMaxEntries:         10000,
		IPUploadLimitCount:      ipLimitCount,
		IPUploadWindowSeconds:   ipWindowSec,
		IPMaxActiveItems:        ipMaxActive,
		IPMaxActiveMB:           ipMaxActiveMB,
		IPUploadMaxMB:           ipUploadMaxMB,
		IPExtractFailLimit:      ipExtractFailLimit,
		IPExtractWindowSeconds:  ipExtractWindowSec,
		PinCodeMode:             pinMode,
		FeedbackEnabled:         true,
		FeedbackAutoPublic:      true,
		FeedbackMaxChars:        1000,
		FeedbackIPLimitCount:    5,
		FeedbackIPWindowSeconds: 600,
		MCPEnabled:              true,
		MCPRequireToken:         false,
	}
}

// ValidateAndNormalize checks policy bounds and normalizes strings.
func (p PolicyConfig) ValidateAndNormalize() (PolicyConfig, error) {
	p.SiteTitle = strings.TrimSpace(p.SiteTitle)
	if p.SiteTitle == "" || p.SiteTitle == "ViToolbox 文件中转站" {
		p.SiteTitle = DefaultSiteTitle
	}
	if utf8.RuneCountInString(p.SiteTitle) > 100 {
		return PolicyConfig{}, errors.New("站点名称不能超过 100 个字符")
	}

	p.Announcement = strings.TrimSpace(p.Announcement)
	if utf8.RuneCountInString(p.Announcement) > 1000 {
		return PolicyConfig{}, errors.New("全局公告长度不能超过 1000 个字符")
	}

	if p.MaxFileMB < 1 || p.MaxFileMB > 102400 {
		return PolicyConfig{}, errors.New("单文件上限需在 1 ~ 102400 MB 之间")
	}
	if p.MaxBatchMB < 1 || p.MaxBatchMB > 204800 {
		return PolicyConfig{}, errors.New("多文件批次上限需在 1 ~ 204800 MB 之间")
	}
	if p.MaxBatchMB < p.MaxFileMB {
		p.MaxBatchMB = p.MaxFileMB
	}
	if p.MaxImageMB < 1 || p.MaxImageMB > 10240 {
		return PolicyConfig{}, errors.New("单张图片上限需在 1 ~ 10240 MB 之间")
	}
	if p.MaxTextKB < 1 || p.MaxTextKB > 65536 {
		return PolicyConfig{}, errors.New("文本大小上限需在 1 ~ 65536 KB 之间")
	}
	if p.MaxFilesPerBatch < 1 || p.MaxFilesPerBatch > 500 {
		return PolicyConfig{}, errors.New("单批最大文件数需在 1 ~ 500 之间")
	}
	if p.MaxImagesPerBatch < 1 || p.MaxImagesPerBatch > 500 {
		return PolicyConfig{}, errors.New("单批最大图片数需在 1 ~ 500 之间")
	}
	if p.MaxPanItems < 1 || p.MaxPanItems > 100000 {
		return PolicyConfig{}, errors.New("文件中转池容量上限需在 1 ~ 100000 之间")
	}
	if p.MaxImgItems < 1 || p.MaxImgItems > 100000 {
		return PolicyConfig{}, errors.New("图片中转池容量上限需在 1 ~ 100000 之间")
	}
	if p.MaxTxtItems < 1 || p.MaxTxtItems > 200000 {
		return PolicyConfig{}, errors.New("文本中转池容量上限需在 1 ~ 200000 之间")
	}
	if p.MaxTotalStorageMB < 1 || p.MaxTotalStorageMB > 10485760 {
		return PolicyConfig{}, errors.New("总存储配额上限需在 1 ~ 10485760 MB 之间")
	}
	if p.MaxTTLSeconds < 60 || p.MaxTTLSeconds > 365*24*3600 {
		return PolicyConfig{}, errors.New("最大过期时间需在 60 秒 ~ 365 天之间")
	}
	if p.DefaultTTLSeconds < 60 {
		return PolicyConfig{}, errors.New("默认过期时间不能小于 60 秒")
	}
	if p.DefaultTTLSeconds > p.MaxTTLSeconds {
		return PolicyConfig{}, errors.New("默认过期时间不能大于最大过期时间")
	}

	if p.AuditRetentionDays == 0 {
		p.AuditRetentionDays = 30
	}
	if p.AuditRetentionDays < 1 || p.AuditRetentionDays > 3650 {
		return PolicyConfig{}, errors.New("审计日志保留天数需在 1 ~ 3650 天之间")
	}
	if p.AuditMaxEntries == 0 {
		p.AuditMaxEntries = 10000
	}
	if p.AuditMaxEntries < 100 || p.AuditMaxEntries > 1000000 {
		return PolicyConfig{}, errors.New("审计日志最大条数需在 100 ~ 1000000 条之间")
	}

	if p.IPUploadWindowSeconds == 0 {
		p.IPUploadWindowSeconds = 60
	}
	if p.IPUploadWindowSeconds < 10 || p.IPUploadWindowSeconds > 86400 {
		return PolicyConfig{}, errors.New("单 IP 限流统计窗口需在 10 ~ 86400 秒之间")
	}
	if p.IPUploadLimitCount < 0 || p.IPUploadLimitCount > 10000 {
		return PolicyConfig{}, errors.New("单 IP 窗口上传次数上限需在 0 ~ 10000 之间（0 表示不限制）")
	}
	if p.IPMaxActiveItems < 0 || p.IPMaxActiveItems > 100000 {
		return PolicyConfig{}, errors.New("单 IP 同时在存上限需在 0 ~ 100000 之间（0 表示不限制）")
	}
	if p.IPMaxActiveMB < 0 || p.IPMaxActiveMB > 1048576 {
		return PolicyConfig{}, errors.New("单 IP 同时在存空间上限需在 0 ~ 1048576 MB 之间（0 表示不限制）")
	}
	if p.IPUploadMaxMB < 0 || p.IPUploadMaxMB > 1048576 {
		return PolicyConfig{}, errors.New("单 IP 窗口累计上传流量上限需在 0 ~ 1048576 MB 之间（0 表示不限制）")
	}

	if p.IPExtractWindowSeconds == 0 {
		p.IPExtractWindowSeconds = 60
	}
	if p.IPExtractWindowSeconds < 10 || p.IPExtractWindowSeconds > 86400 {
		return PolicyConfig{}, errors.New("单 IP 提取防扫统计窗口需在 10 ~ 86400 秒之间")
	}
	if p.IPExtractFailLimit < 0 || p.IPExtractFailLimit > 10000 {
		return PolicyConfig{}, errors.New("单 IP 窗口提取失败封禁阈值需在 0 ~ 10000 次之间（0 表示不限制）")
	}

	normPinMode, ok := config.NormalizePinCodeMode(p.PinCodeMode)
	if !ok {
		return PolicyConfig{}, errors.New("提取码生成模式无效（仅支持 4d 四位数字、6d 六位数字或 6a 六位字母数字）")
	}
	p.PinCodeMode = normPinMode

	if p.FeedbackMaxChars == 0 {
		p.FeedbackMaxChars = 1000
	}
	if p.FeedbackMaxChars < 50 || p.FeedbackMaxChars > 5000 {
		return PolicyConfig{}, errors.New("单条反馈建议字数上限需在 50 ~ 5000 字符之间")
	}
	if p.FeedbackIPWindowSeconds == 0 {
		p.FeedbackIPWindowSeconds = 600
	}
	if p.FeedbackIPWindowSeconds < 10 || p.FeedbackIPWindowSeconds > 86400 {
		return PolicyConfig{}, errors.New("反馈提交限流统计窗口需在 10 ~ 86400 秒之间")
	}
	if p.FeedbackIPLimitCount < 0 || p.FeedbackIPLimitCount > 1000 {
		return PolicyConfig{}, errors.New("单 IP 窗口反馈提交次数上限需在 0 ~ 1000 之间（0 表示不限制）")
	}

	return p, nil
}
