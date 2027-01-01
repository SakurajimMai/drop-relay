package server

import (
	"errors"
	"net/http"
	"strconv"

	"vitoolbox/internal/store"
)

// Standardized machine-readable API error codes returned across DropRelay REST & Admin endpoints.
const (
	// Common & request format errors
	ErrCodeBadRequest        = "BAD_REQUEST"
	ErrCodeInvalidJSON       = "INVALID_JSON"
	ErrCodeInvalidForm       = "INVALID_FORM"
	ErrCodeInvalidMultipart  = "INVALID_MULTIPART"
	ErrCodeInvalidParameter        = "INVALID_PARAMETER"
	ErrCodeUploadInterrupted       = "UPLOAD_INTERRUPTED"
	ErrCodeUploadSessionNotFound   = "UPLOAD_SESSION_NOT_FOUND"
	ErrCodeUploadTokenInvalid      = "UPLOAD_TOKEN_INVALID"
	ErrCodeUploadOffsetMismatch    = "UPLOAD_OFFSET_MISMATCH"
	ErrCodeUploadChunkTooLarge     = "UPLOAD_CHUNK_TOO_LARGE"
	ErrCodeUploadChecksumMismatch  = "UPLOAD_CHECKSUM_MISMATCH"
	ErrCodeUploadIncomplete        = "UPLOAD_INCOMPLETE"
	ErrCodeTooManyUploadSessions   = "TOO_MANY_UPLOAD_SESSIONS"
	ErrCodeInternalError           = "INTERNAL_ERROR"

	// Relay extraction & lifecycle errors
	ErrCodeInvalidPinCode         = "INVALID_PIN_CODE"
	ErrCodeNotFound               = "NOT_FOUND"
	ErrCodeBurned                 = "BURNED"
	ErrCodePasswordRequired       = "PASSWORD_REQUIRED"
	ErrCodeInvalidPassword        = "INVALID_PASSWORD"
	ErrCodePasswordTooLong        = "PASSWORD_TOO_LONG"
	ErrCodeExtractRateLimited     = "EXTRACT_RATE_LIMITED"
	ErrCodePasswordAttemptsLocked = "PASSWORD_ATTEMPTS_LOCKED"
	ErrCodeE2EEClientDecrypt      = "E2EE_CLIENT_DECRYPT_REQUIRED"

	// Payload size, count & media type limits
	ErrCodeEmptyFile            = "EMPTY_FILE"
	ErrCodeEmptyContent         = "EMPTY_CONTENT"
	ErrCodeFileTooLarge         = "FILE_TOO_LARGE"
	ErrCodeImageTooLarge        = "IMAGE_TOO_LARGE"
	ErrCodeBatchTooLarge        = "BATCH_TOO_LARGE"
	ErrCodeTextTooLarge         = "TEXT_TOO_LARGE"
	ErrCodeTooManyFiles         = "TOO_MANY_FILES"
	ErrCodeUnsupportedMediaType = "UNSUPPORTED_MEDIA_TYPE"

	// Per-IP fair-use rate & storage limits
	ErrCodeRateLimited             = "RATE_LIMITED"
	ErrCodeIPUploadTrafficExceeded = "IP_UPLOAD_TRAFFIC_EXCEEDED"
	ErrCodeIPActiveItemsExceeded   = "IP_ACTIVE_ITEMS_EXCEEDED"
	ErrCodeIPActiveStorageExceeded = "IP_ACTIVE_STORAGE_EXCEEDED"

	// Node-wide quotas, storage backend & maintenance
	ErrCodeMaintenanceMode      = "MAINTENANCE_MODE"
	ErrCodeQuotaExceeded        = "QUOTA_EXCEEDED"
	ErrCodePoolCapacityExceeded = "POOL_CAPACITY_EXCEEDED"
	ErrCodeTotalStorageExceeded = "TOTAL_STORAGE_EXCEEDED"
	ErrCodeCodePoolExhausted    = "CODE_POOL_EXHAUSTED"
	ErrCodeStorageError         = "STORAGE_BACKEND_ERROR"

	// QR helper errors
	ErrCodeQRInvalidText  = "QR_INVALID_TEXT"
	ErrCodeQREncodeFailed = "QR_ENCODE_FAILED"

	// Guest feedback board errors
	ErrCodeFeedbackDisabled    = "FEEDBACK_DISABLED"
	ErrCodeFeedbackTooLong     = "FEEDBACK_TOO_LONG"
	ErrCodeFeedbackRateLimited = "FEEDBACK_RATE_LIMITED"
	ErrCodeFeedbackNotFound    = "FEEDBACK_NOT_FOUND"

	// Admin auth, configuration & security errors
	ErrCodeUnauthorized         = "UNAUTHORIZED"
	ErrCodeInvalidCredentials   = "INVALID_CREDENTIALS"
	ErrCodeInvalidAdminPath     = "INVALID_ADMIN_PATH"
	ErrCodeConfirmationRequired = "CONFIRMATION_REQUIRED"
	ErrCodeValidationFailed     = "VALIDATION_FAILED"
	ErrCodeDBError              = "DATABASE_ERROR"
)

// apiError is the unified error envelope returned by all DropRelay JSON APIs.
type apiError struct {
	OK            bool           `json:"ok"`
	Error         string         `json:"error"`
	ErrorCode     string         `json:"error_code"`
	Hint          string         `json:"hint,omitempty"`
	RetryAfterSec int            `json:"retry_after_seconds,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
}

// ErrorCodeSpec documents one standardized error code in GET /api/error-codes.
type ErrorCodeSpec struct {
	Code       string `json:"code"`
	HTTPStatus int    `json:"http_status"`
	Category   string `json:"category"`
	Summary    string `json:"summary"`
	Hint       string `json:"hint"`
}

// ErrorCodeCatalog returns the authoritative error code specification list.
func ErrorCodeCatalog() []ErrorCodeSpec {
	return []ErrorCodeSpec{
		{Code: ErrCodeFileTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "size_limit", Summary: "单个文件体积超过单文件上限 (max_file_mb)", Hint: "请压缩文件、分卷打包或改用 /p2p 局域网直连传输"},
		{Code: ErrCodeImageTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "size_limit", Summary: "单张图片体积超过图片上限 (max_image_mb)", Hint: "请压缩图片或切换至 /pan 通用文件中转站上传原文件"},
		{Code: ErrCodeBatchTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "size_limit", Summary: "单次上传总体积超过批次总上限 (max_batch_mb)", Hint: "请拆分为多个批次分别上传"},
		{Code: ErrCodeTextTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "size_limit", Summary: "文本字节数超过文本上限 (max_text_kb)", Hint: "长日志或大文本请保存为文件后通过 /pan 文件中转站上传"},
		{Code: ErrCodeTooManyFiles, HTTPStatus: http.StatusBadRequest, Category: "size_limit", Summary: "单批上传文件或图片数量超过上限", Hint: "请减少单批文件数量或先打包为单个压缩包再上传"},
		{Code: ErrCodeEmptyFile, HTTPStatus: http.StatusBadRequest, Category: "size_limit", Summary: "不支持上传 0 字节空文件", Hint: "请移除空文件后重新上传"},
		{Code: ErrCodeEmptyContent, HTTPStatus: http.StatusBadRequest, Category: "validation", Summary: "提交的文本或必填字段为空", Hint: "请填写有效内容后再提交"},
		{Code: ErrCodeUnsupportedMediaType, HTTPStatus: http.StatusBadRequest, Category: "validation", Summary: "图片中转站仅支持 image/* 格式", Hint: "非图片文件请切换至 /pan 小文件中转站上传"},
		{Code: ErrCodeUploadInterrupted, HTTPStatus: http.StatusBadRequest, Category: "chunked_upload", Summary: "文件或分片传输中途断开（已接收字节已自动保存断点）", Hint: "网络恢复后可凭 upload_id 从服务端已保存的断点字节继续续传"},
		{Code: ErrCodeUploadSessionNotFound, HTTPStatus: http.StatusNotFound, Category: "chunked_upload", Summary: "分片上传会话不存在、已空闲超时或已取消", Hint: "请重新发起分片上传初始化 (/api/upload/init)"},
		{Code: ErrCodeUploadTokenInvalid, HTTPStatus: http.StatusForbidden, Category: "chunked_upload", Summary: "分片上传会话凭证 (X-Upload-Token) 缺失或无效", Hint: "请携带创建上传会话时返回的 upload_token"},
		{Code: ErrCodeUploadOffsetMismatch, HTTPStatus: http.StatusConflict, Category: "chunked_upload", Summary: "分片偏移量与服务端当前保存断点不一致", Hint: "请读取 details.expected_offset 并从该精确字节偏移处继续上传分片"},
		{Code: ErrCodeUploadChunkTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "chunked_upload", Summary: "单个分片体积超过上限 (32 MB) 或超出文件总大小", Hint: "请按服务端返回的 chunk_size (默认 8 MB) 切片上传"},
		{Code: ErrCodeUploadChecksumMismatch, HTTPStatus: http.StatusBadRequest, Category: "chunked_upload", Summary: "分片 SHA-256 摘要校验失败", Hint: "弱网传输导致该分片字节受损，请重传当前分片"},
		{Code: ErrCodeUploadIncomplete, HTTPStatus: http.StatusBadRequest, Category: "chunked_upload", Summary: "尚有文件分片未上传完成，暂不可合并提交", Hint: "请先完成所有剩余分片上传后再调用 /complete"},
		{Code: ErrCodeTooManyUploadSessions, HTTPStatus: http.StatusTooManyRequests, Category: "ip_quota", Summary: "单 IP 同时进行的未完成分片上传任务数达到上限", Hint: "请继续完成或取消旧的未完成上传任务后再发起新任务"},
		{Code: ErrCodeRateLimited, HTTPStatus: http.StatusTooManyRequests, Category: "ip_quota", Summary: "单 IP 在时间窗口内上传/创建次数达到上限", Hint: "请按 Retry-After 秒数等待窗口恢复后再试"},
		{Code: ErrCodeIPUploadTrafficExceeded, HTTPStatus: http.StatusTooManyRequests, Category: "ip_quota", Summary: "单 IP 在时间窗口内累计上传流量 (MB) 达到上限", Hint: "请等待流量统计窗口滑过后再上传大文件"},
		{Code: ErrCodeIPActiveItemsExceeded, HTTPStatus: http.StatusTooManyRequests, Category: "ip_quota", Summary: "单 IP 同时在存中转项数量达到上限", Hint: "请手动销毁不再使用的旧提取码或等待其到期释放"},
		{Code: ErrCodeIPActiveStorageExceeded, HTTPStatus: http.StatusTooManyRequests, Category: "ip_quota", Summary: "单 IP 同时占用的在存总空间 (MB) 达到上限", Hint: "请先提前销毁旧的大文件中转项以立即释放配额"},
		{Code: ErrCodePoolCapacityExceeded, HTTPStatus: http.StatusInsufficientStorage, Category: "node_quota", Summary: "当前中转池（文件/图片/文本）在存总量已满", Hint: "请稍后等待存量中转项到期回收，或使用 /p2p 飞传"},
		{Code: ErrCodeTotalStorageExceeded, HTTPStatus: http.StatusInsufficientStorage, Category: "node_quota", Summary: "节点全局总存储空间配额已满", Hint: "请稍后重试或联系管理员扩容存储配额"},
		{Code: ErrCodeCodePoolExhausted, HTTPStatus: http.StatusInsufficientStorage, Category: "node_quota", Summary: "4 位数字提取码池已全部分配满载", Hint: "请等待旧提取码过期释放后再试"},
		{Code: ErrCodeMaintenanceMode, HTTPStatus: http.StatusServiceUnavailable, Category: "service", Summary: "系统处于维护模式，暂停新内容上传", Hint: "已有 4 位提取码仍可正常提取下载"},
		{Code: ErrCodeInvalidPinCode, HTTPStatus: http.StatusBadRequest, Category: "relay", Summary: "提取码格式无效（支持 4 位数字、6 位数字或 6 位字母数字提取码）", Hint: "请输入正确的 4 位或 6 位提取码，或直接粘贴完整分享链接"},
		{Code: ErrCodeNotFound, HTTPStatus: http.StatusNotFound, Category: "relay", Summary: "提取码不存在、已到期或已物理销毁", Hint: "请核对提取码是否输入正确，或请发送方重新分享"},
		{Code: ErrCodeBurned, HTTPStatus: http.StatusGone, Category: "relay", Summary: "该内容已触发阅后即焚或达到最大提取次数，已自动销毁", Hint: "阅后即焚数据已被零覆写物理擦除，无法再次恢复"},
		{Code: ErrCodePasswordRequired, HTTPStatus: http.StatusUnauthorized, Category: "relay", Summary: "该提取码受访问密码保护", Hint: "请输入发送方设置的访问密码解锁提取"},
		{Code: ErrCodeInvalidPassword, HTTPStatus: http.StatusForbidden, Category: "relay", Summary: "访问密码错误", Hint: "请确认密码大小写及首尾空格后重试"},
		{Code: ErrCodeExtractRateLimited, HTTPStatus: http.StatusTooManyRequests, Category: "security", Summary: "单 IP 提取码探测或密码尝试失败次数过多，已触发防扫指数退避封禁", Hint: "请按 Retry-After 秒数等待封禁解除，并核对提取码与访问密码后再试"},
		{Code: ErrCodePasswordAttemptsLocked, HTTPStatus: http.StatusTooManyRequests, Category: "security", Summary: "该提取码连续密码验证失败次数过多，已触发临时防爆破冷却锁定", Hint: "请按 Retry-After 秒数等待冷却结束后再输入正确密码（持有创建者凭证不受影响）"},
		{Code: ErrCodeE2EEClientDecrypt, HTTPStatus: http.StatusConflict, Category: "security", Summary: "该内容采用浏览器零知识端到端加密（E2EE），服务端不持有解密密钥", Hint: "请在浏览器中打开包含 #key=... 的分享链接完成本地零知识解密"},
		{Code: ErrCodePasswordTooLong, HTTPStatus: http.StatusBadRequest, Category: "validation", Summary: "访问密码长度超过 64 位上限", Hint: "请设置 4~64 位以内的访问密码"},
		{Code: ErrCodeFeedbackDisabled, HTTPStatus: http.StatusServiceUnavailable, Category: "feedback", Summary: "游客反馈建议栏目当前已关闭", Hint: "管理员已暂停接收新反馈"},
		{Code: ErrCodeFeedbackTooLong, HTTPStatus: http.StatusRequestEntityTooLarge, Category: "feedback", Summary: "反馈标题或正文超过字符数上限", Hint: "请精简反馈描述至允许字数范围内"},
		{Code: ErrCodeFeedbackRateLimited, HTTPStatus: http.StatusTooManyRequests, Category: "feedback", Summary: "当前 IP 提交反馈过于频繁", Hint: "请稍候片刻再提交新的反馈建议"},
		{Code: ErrCodeFeedbackNotFound, HTTPStatus: http.StatusNotFound, Category: "feedback", Summary: "指定的反馈记录不存在或已删除", Hint: "请刷新反馈列表查看最新状态"},
		{Code: ErrCodeUnauthorized, HTTPStatus: http.StatusUnauthorized, Category: "admin", Summary: "管理员未登录或会话已过期", Hint: "请重新输入管理员密码登录控制台"},
		{Code: ErrCodeInvalidCredentials, HTTPStatus: http.StatusUnauthorized, Category: "admin", Summary: "管理员登录密码错误", Hint: "连续失败将触发指数级 IP 临时封禁"},
	}
}

func writeAPIError(w http.ResponseWriter, status int, code, msg, hint string, details map[string]any) {
	if code == "" {
		code = ErrCodeBadRequest
	}
	writeJSON(w, status, apiError{
		OK:        false,
		Error:     msg,
		ErrorCode: code,
		Hint:      hint,
		Details:   details,
	})
}

func writeStoreErr(w http.ResponseWriter, err error) {
	var limitErr *store.UploadLimitError
	if errors.As(err, &limitErr) {
		status := http.StatusBadRequest
		switch limitErr.ErrorCode {
		case ErrCodeFileTooLarge, ErrCodeImageTooLarge, ErrCodeBatchTooLarge, ErrCodeTextTooLarge:
			status = http.StatusRequestEntityTooLarge
		}
		writeAPIError(w, status, limitErr.ErrorCode, limitErr.Message, limitErr.Hint, limitErr.Details)
		return
	}

	var offsetErr *store.UploadOffsetMismatchError
	if errors.As(err, &offsetErr) {
		writeAPIError(w, http.StatusConflict, ErrCodeUploadOffsetMismatch, offsetErr.Error(),
			"请按 details.expected_offset 调整客户端分片游标后继续续传",
			map[string]any{
				"file_index":      offsetErr.FileIndex,
				"provided_offset": offsetErr.ProvidedOffset,
				"expected_offset": offsetErr.ExpectedOffset,
				"received_bytes":  offsetErr.ExpectedOffset,
				"file_size":       offsetErr.FileSize,
			})
		return
	}

	var incErr *store.UploadIncompleteError
	if errors.As(err, &incErr) {
		writeAPIError(w, http.StatusBadRequest, ErrCodeUploadIncomplete, incErr.Error(),
			"请根据 files 列表中的 received_bytes 补传剩余分片后再调用 /complete",
			map[string]any{
				"received_bytes": incErr.ReceivedBytes,
				"total_bytes":    incErr.TotalBytes,
				"files":          incErr.Files,
			})
		return
	}

	var mediaErr *store.UploadMediaTypeError
	if errors.As(err, &mediaErr) {
		writeAPIError(w, http.StatusBadRequest, ErrCodeUnsupportedMediaType, mediaErr.Error(),
			"非图片文件请切换至 /pan 文件中转站上传",
			map[string]any{
				"filename":       mediaErr.Filename,
				"detected_mime":  mediaErr.DetectedMime,
				"allowed_prefix": "image/",
			})
		return
	}

	var intrErr *store.UploadInterruptedError
	if errors.As(err, &intrErr) {
		var maxErr *http.MaxBytesError
		if errors.As(intrErr.Cause, &maxErr) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeUploadChunkTooLarge,
				"单个分片大小超过上限 (32 MB)",
				"请按服务端建议的 chunk_size (默认 8 MB) 切片上传",
				map[string]any{"max_chunk_bytes": store.MaxUploadChunkSize})
			return
		}
		writeAPIError(w, http.StatusBadRequest, ErrCodeUploadInterrupted, intrErr.Error(),
			"已上传的字节已安全落盘，网络恢复后直接从 received_bytes 偏移处续传即可",
			map[string]any{
				"file_index":     intrErr.FileIndex,
				"received_bytes": intrErr.ReceivedBytes,
			})
		return
	}

	switch {
	case errors.Is(err, store.ErrUploadSessionNotFound):
		writeAPIError(w, http.StatusNotFound, ErrCodeUploadSessionNotFound, err.Error(),
			"分片会话可能已超时清理或已取消，请重新发起上传会话", nil)
		return

	case errors.Is(err, store.ErrUploadTokenInvalid):
		writeAPIError(w, http.StatusForbidden, ErrCodeUploadTokenInvalid, err.Error(),
			"请确认请求头 X-Upload-Token 与初始化上传时返回的 upload_token 一致", nil)
		return

	case errors.Is(err, store.ErrUploadChunkTooLarge):
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeUploadChunkTooLarge, err.Error(),
			"请确认分片大小不超过 32 MB 且 offset + chunk_len 不超过文件声明总大小",
			map[string]any{"max_chunk_bytes": store.MaxUploadChunkSize})
		return

	case errors.Is(err, store.ErrUploadChecksumMismatch):
		writeAPIError(w, http.StatusBadRequest, ErrCodeUploadChecksumMismatch, err.Error(),
			"当前分片在弱网传输中受损，服务端已回滚该分片，请重新发送当前分片", nil)
		return

	case errors.Is(err, store.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, ErrCodeNotFound, err.Error(),
			"请核对提取码是否正确，或联系发送方确认是否已过期销毁", nil)

	case errors.Is(err, store.ErrBurned):
		writeAPIError(w, http.StatusGone, ErrCodeBurned, err.Error(),
			"该中转项已按发送方策略完成物理销毁，如需获取请让发送方重新创建", nil)

	case errors.Is(err, store.ErrPasswordRequired):
		writeAPIError(w, http.StatusUnauthorized, ErrCodePasswordRequired, err.Error(),
			"请输入发送方设置的访问密码后再提取", nil)

	case errors.Is(err, store.ErrInvalidPassword):
		writeAPIError(w, http.StatusForbidden, ErrCodeInvalidPassword, err.Error(),
			"访问密码不正确，请检查大小写后重试", nil)

	case errors.Is(err, store.ErrQuotaExceeded):
		code := ErrCodeQuotaExceeded
		hint := "服务器当前中转容量已满，请稍后等待过期自动回收后再试"
		var details map[string]any
		var qErr *store.QuotaError
		if errors.As(err, &qErr) {
			if qErr.ErrorCode != "" {
				code = qErr.ErrorCode
			}
			details = map[string]any{"reason": qErr.Reason}
			if qErr.Kind != "" {
				details["kind"] = string(qErr.Kind)
			}
			if qErr.MaxItems > 0 {
				details["used_items"] = qErr.UsedItems
				details["max_items"] = qErr.MaxItems
			}
			if qErr.MaxBytes > 0 {
				details["used_bytes"] = qErr.UsedBytes
				details["max_bytes"] = qErr.MaxBytes
			}
			if qErr.IncomingBytes > 0 {
				details["incoming_bytes"] = qErr.IncomingBytes
			}
		}
		writeAPIError(w, http.StatusInsufficientStorage, code, err.Error(), hint, details)

	case errors.Is(err, store.ErrRateLimited):
		code := ErrCodeRateLimited
		hint := "请稍候重试，或手动销毁不再使用的旧中转项以释放单 IP 配额"
		retrySec := 0
		var details map[string]any
		var rlErr *store.RateLimitError
		if errors.As(err, &rlErr) {
			if rlErr.ErrorCode != "" {
				code = rlErr.ErrorCode
			}
			retrySec = rlErr.RetryAfterSec
			if retrySec > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(retrySec))
			}
			details = map[string]any{
				"reason": rlErr.Reason,
			}
			if rlErr.Limit > 0 {
				details["limit_count"] = rlErr.Limit
			}
			if rlErr.WindowSec > 0 {
				details["window_seconds"] = rlErr.WindowSec
			}
			if rlErr.LimitBytes > 0 {
				details["limit_bytes"] = rlErr.LimitBytes
				details["limit_mb"] = rlErr.LimitBytes / (1024 * 1024)
				details["used_bytes"] = rlErr.UsedBytes
			}
			if rlErr.IncomingBytes > 0 {
				details["incoming_bytes"] = rlErr.IncomingBytes
			}
			switch rlErr.Reason {
			case store.RateLimitReasonWindowTraffic:
				hint = "当前 IP 在统计时间窗口内的累计上传体积已达上限，请等待窗口恢复或分时上传"
			case store.RateLimitReasonActiveBytesCap:
				hint = "当前 IP 同时在存总空间已达上限，可在「最近上传」或「提取 / 销毁」中提前销毁旧文件立即释放空间"
			case store.RateLimitReasonActiveItemsCap:
				hint = "当前 IP 同时在存中转项数量已达上限，提前销毁旧提取码可立即释放名额"
			case store.RateLimitReasonConcurrentSessions:
				hint = "当前 IP 同时存在过多未完成的分片上传任务，请继续完成或取消旧任务后再试"
			case store.RateLimitReasonExtractBruteForce:
				hint = "检测到高频错误提取码或密码尝试，请等待封禁倒计时结束后核对提取码再试"
			case store.RateLimitReasonItemPasswordLocked:
				hint = "该提取码连续输错密码已进入防爆破冷却期，请稍候再输入正确访问密码"
			}
		}
		writeJSON(w, http.StatusTooManyRequests, apiError{
			OK:            false,
			Error:         err.Error(),
			ErrorCode:     code,
			Hint:          hint,
			RetryAfterSec: retrySec,
			Details:       details,
		})

	case errors.Is(err, store.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, err.Error(),
			"请检查请求参数格式与大小限制后重试", nil)

	default:
		writeAPIError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error(), "", nil)
	}
}

// GET /api/error-codes
func (s *Server) handleErrorCodes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"codes": ErrorCodeCatalog(),
	})
}
