package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"vitoolbox/internal/audit"
	"vitoolbox/internal/store"
)

const (
	errMaintenanceUploadDisabled = "系统当前处于维护模式（allow_upload=false），暂停新文件与文本上传，已有提取码仍可正常提取下载"
	maxInlineDownloadBytes       = 5 * 1024 * 1024 // 5 MB inline cap for text / image MCP content blocks
)

// CallContext carries per-request caller context for URL generation and audit logging.
type CallContext struct {
	BaseURL  string
	ClientIP string
	Actor    string
}

// ToolsCatalog returns the complete MCP tool definitions.
// When allowLocalPath is true (only in local CLI -mcp-stdio mode), relay_upload_file also advertises local_path.
func ToolsCatalog(allowLocalPath bool) []Tool {
	fileItemProps := map[string]any{
		"filename": map[string]any{
			"type":        "string",
			"description": "文件名（含扩展名，例如 config.yaml、screenshot.png）",
		},
		"text_content": map[string]any{
			"type":        "string",
			"description": "纯文本/代码内容（直接以 UTF-8 生成文件，与 content_base64 二选一）",
		},
		"content_base64": map[string]any{
			"type":        "string",
			"description": "二进制或图片文件的 Base64 编码内容（支持纯 Base64 或 data:*;base64, 前缀）",
		},
		"mime_type": map[string]any{
			"type":        "string",
			"description": "可选 MIME 类型（如 image/png、application/pdf；留空自动嗅探）",
		},
	}
	uploadDesc := "上传一个或多个文件/图片到 DropRelay 中转站，自动生成 4 位数字提取码、分享链接、ZIP 打包下载直链、二维码与 SHA-256 校验值。每项支持 filename + text_content（纯文本直接生成文件）或 filename + content_base64（二进制/图片）。注意：远程 HTTP 端点严禁读取服务器本地路径。"
	if allowLocalPath {
		fileItemProps["local_path"] = map[string]any{
			"type":        "string",
			"description": "客户端本地文件绝对或相对路径（仅在本地 -mcp-stdio 模式下支持，由本地进程读取后上传至中转站；可省略 filename）",
		}
		uploadDesc = "上传一个或多个文件/图片到 DropRelay 中转站，自动生成 4 位数字提取码、分享链接、ZIP 打包下载直链、二维码与 SHA-256 校验值。支持 filename + text_content、filename + content_base64，或在当前本地 stdio 模式下直接传入客户端 local_path。"
	}

	return []Tool{
		{
			Name:        "relay_create_text",
			Description: "创建临时文本、代码片段、配置或密钥便签，返回 4 位数字提取码、分享链接、二维码地址、过期时间与管理销毁令牌 (manage_token)。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": map[string]any{
						"type":        "string",
						"description": "必填，需要暂存的纯文本、代码或凭据内容（原始字节级保真存储）",
					},
					"title": map[string]any{
						"type":        "string",
						"description": "可选，便签标题或备注（最多 120 字符）",
					},
					"ttl_seconds": map[string]any{
						"type":        "integer",
						"description": "可选，自动销毁有效秒数（例如 300=5分钟，1800=30分钟，3600=1小时，86400=24小时；留空使用系统默认）",
					},
					"burn_after_read": map[string]any{
						"type":        "boolean",
						"description": "可选，是否开启阅后即焚（首次被提取后立即物理销毁）",
					},
					"max_downloads": map[string]any{
						"type":        "integer",
						"description": "可选，最大允许提取次数（0 表示有效期内不限次）",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，提取访问保护密码（最多 64 位）",
					},
				},
				"required": []string{"content"},
			},
		},
		{
			Name:        "relay_extract_text",
			Description: "按 4 位数字提取码提取文本中转内容（txt），返回原文、剩余有效期及是否已触发阅后即焚。注意：若该便签开启了阅后即焚，调用此工具将消耗提取次数并触发销毁。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "必填，4 位数字提取码（例如 \"1234\"）",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，当便签受密码保护时传入访问密码",
					},
					"token": map[string]any{
						"type":        "string",
						"description": "可选，创建者 manage_token 或已解锁访问令牌（可免密提取）",
					},
				},
				"required": []string{"code"},
			},
		},
		{
			Name:        "relay_upload_file",
			Description: uploadDesc,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind": map[string]any{
						"type":        "string",
						"enum":        []string{"pan", "img"},
						"description": "中转模块类型：pan（通用文件中转站，默认）或 img（图片画廊中转站，仅允许 image/* 格式）",
					},
					"files": map[string]any{
						"type":        "array",
						"description": "必填，待上传的文件数组（至少 1 个文件）",
						"minItems":    1,
						"items": map[string]any{
							"type":       "object",
							"properties": fileItemProps,
						},
					},
					"title": map[string]any{
						"type":        "string",
						"description": "可选，中转批次标题或说明（最多 120 字符）",
					},
					"ttl_seconds": map[string]any{
						"type":        "integer",
						"description": "可选，自动销毁有效秒数（留空使用系统默认 TTL）",
					},
					"burn_after_read": map[string]any{
						"type":        "boolean",
						"description": "可选，是否开启阅后即焚",
					},
					"max_downloads": map[string]any{
						"type":        "integer",
						"description": "可选，最大允许下载/提取次数（0 表示有效期内不限次）",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，访问保护密码（最多 64 位）",
					},
				},
				"required": []string{"files"},
			},
		},
		{
			Name:        "relay_inspect",
			Description: "不消耗下载次数或阅后即焚配额，安全查看 4 位提取码的类型、有效期、文件列表、SHA-256 与下载链接（受密码保护时可传入 password 或 token 解锁文件清单）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "必填，4 位数字提取码",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，访问密码（用于解锁受保护中转项的文件列表与下载直链）",
					},
					"token": map[string]any{
						"type":        "string",
						"description": "可选，manage_token 或访问令牌",
					},
				},
				"required": []string{"code"},
			},
		},
		{
			Name:        "relay_download_file",
			Description: "按 4 位提取码读取文件内容：文本类文件（≤5MB）直接返回 UTF-8 文本块，图片文件（≤5MB）直接返回 MCP image 内容块（base64 + mimeType），超大或二进制文件不误耗阅后即焚次数并返回元信息与直链/ZIP 下载地址。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "必填，4 位数字提取码",
					},
					"file_id": map[string]any{
						"type":        "string",
						"description": "可选，文件 ID（如 \"0\"、\"1\"）或文件名；不填默认读取第 1 个文件",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，访问保护密码",
					},
					"token": map[string]any{
						"type":        "string",
						"description": "可选，manage_token 或已解锁访问令牌",
					},
				},
				"required": []string{"code"},
			},
		},
		{
			Name:        "relay_destroy",
			Description: "按 4 位提取码提前手动物理销毁中转数据（受密码保护的中转项需提供 password 或创建时的 manage_token）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "必填，4 位数字提取码",
					},
					"password": map[string]any{
						"type":        "string",
						"description": "可选，访问保护密码",
					},
					"token": map[string]any{
						"type":        "string",
						"description": "可选，创建时返回的 manage_token 或访问令牌",
					},
				},
				"required": []string{"code"},
			},
		},
		{
			Name:        "relay_server_status",
			Description: "查询 DropRelay 中转站当前运行状态、上传开启状态、单文件/批次体积上限、总配额水位及当前生效存储后端。",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func jsonTextResult(payload any) *CallToolResult {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		raw = []byte(fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error()))
	}
	return &CallToolResult{
		Content: []ContentBlock{
			{Type: "text", Text: string(raw)},
		},
	}
}

func toolErrorResult(msg string) *CallToolResult {
	return toolErrorWithCode("BAD_REQUEST", msg, "", nil)
}

func toolErrorWithCode(code, msg, hint string, details map[string]any) *CallToolResult {
	if code == "" {
		code = "BAD_REQUEST"
	}
	payload := map[string]any{
		"ok":         false,
		"error":      msg,
		"error_code": code,
	}
	if hint != "" {
		payload["hint"] = hint
	}
	if len(details) > 0 {
		payload["details"] = details
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	return &CallToolResult{
		IsError: true,
		Content: []ContentBlock{
			{Type: "text", Text: string(raw)},
		},
	}
}

func toolStoreErrorResult(err error) *CallToolResult {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return toolErrorWithCode("NOT_FOUND", err.Error(), "请核对 4 位提取码是否正确或是否已过期销毁", nil)
	case errors.Is(err, store.ErrBurned):
		return toolErrorWithCode("BURNED", err.Error(), "阅后即焚数据已完成物理擦除，无法再次读取", nil)
	case errors.Is(err, store.ErrPasswordRequired):
		return toolErrorWithCode("PASSWORD_REQUIRED", err.Error(), "请传入 password 或 manage_token 解锁访问", nil)
	case errors.Is(err, store.ErrInvalidPassword):
		return toolErrorWithCode("INVALID_PASSWORD", err.Error(), "访问密码不正确，请核对后重试", nil)
	case errors.Is(err, store.ErrQuotaExceeded):
		code := "QUOTA_EXCEEDED"
		var details map[string]any
		var qErr *store.QuotaError
		if errors.As(err, &qErr) {
			if qErr.ErrorCode != "" {
				code = qErr.ErrorCode
			}
			details = map[string]any{"reason": qErr.Reason}
			if qErr.MaxItems > 0 {
				details["used_items"] = qErr.UsedItems
				details["max_items"] = qErr.MaxItems
			}
			if qErr.MaxBytes > 0 {
				details["used_bytes"] = qErr.UsedBytes
				details["max_bytes"] = qErr.MaxBytes
			}
		}
		return toolErrorWithCode(code, err.Error(), "服务器中转池或总存储配额已满，请稍后再试", details)
	case errors.Is(err, store.ErrRateLimited):
		code := "RATE_LIMITED"
		var details map[string]any
		var rlErr *store.RateLimitError
		if errors.As(err, &rlErr) {
			if rlErr.ErrorCode != "" {
				code = rlErr.ErrorCode
			}
			details = map[string]any{
				"reason":              rlErr.Reason,
				"retry_after_seconds": rlErr.RetryAfterSec,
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
		}
		return toolErrorWithCode(code, err.Error(), "请按 retry_after_seconds 等待或调用 relay_destroy 释放旧中转项配额", details)
	default:
		return toolErrorWithCode("BAD_REQUEST", err.Error(), "", nil)
	}
}

func validatePinCode(code string) (string, bool) {
	return store.ValidatePinCode(code)
}

func shareURLFor(baseURL string, kind store.Kind, code string) string {
	route := "/pan"
	switch kind {
	case store.KindImg:
		route = "/img"
	case store.KindTxt:
		route = "/txt"
	}
	return strings.TrimRight(baseURL, "/") + route + "?code=" + url.QueryEscape(code)
}

func qrURLFor(baseURL, shareURL string) string {
	return strings.TrimRight(baseURL, "/") + "/api/qr?size=240&text=" + url.QueryEscape(shareURL)
}

func fileDownloadURL(baseURL, code, fileID, accessToken string, inline bool) string {
	u := strings.TrimRight(baseURL, "/") + "/api/relay/" + url.PathEscape(code) + "/file/" + url.PathEscape(fileID)
	vals := url.Values{}
	if inline {
		vals.Set("inline", "1")
	}
	if accessToken != "" {
		vals.Set("token", accessToken)
	}
	if enc := vals.Encode(); enc != "" {
		return u + "?" + enc
	}
	return u
}

func zipDownloadURL(baseURL, code, accessToken string) string {
	u := strings.TrimRight(baseURL, "/") + "/api/relay/" + url.PathEscape(code) + "/zip"
	if accessToken != "" {
		return u + "?token=" + url.QueryEscape(accessToken)
	}
	return u
}

type fileLinkView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MimeType    string `json:"mime_type"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	PreviewURL  string `json:"preview_url,omitempty"`
}

func buildFileLinks(baseURL, code string, files []store.FileEntryView, accessToken string) []fileLinkView {
	out := make([]fileLinkView, 0, len(files))
	for _, f := range files {
		item := fileLinkView{
			ID:          f.ID,
			Name:        f.Name,
			MimeType:    f.MimeType,
			Size:        f.Size,
			SHA256:      f.SHA256,
			DownloadURL: fileDownloadURL(baseURL, code, f.ID, accessToken, false),
		}
		if strings.HasPrefix(f.MimeType, "image/") {
			item.PreviewURL = fileDownloadURL(baseURL, code, f.ID, accessToken, true)
		}
		out = append(out, item)
	}
	return out
}

func (s *Server) logAudit(callCtx CallContext, category, action, target, status, detail string) {
	if s == nil || s.store == nil || s.store.Audit() == nil {
		return
	}
	actor := strings.TrimSpace(callCtx.Actor)
	if actor == "" {
		actor = audit.ActorMCP
	}
	actor = clipRunes(actor, 32)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.store.Audit().LogSimple(ctx, category, action, actor, callCtx.ClientIP, clipRunes(target, 200), status, clipRunes(detail, 2000))
}

func (s *Server) logRelayStoreError(callCtx CallContext, action, target string, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, store.ErrInvalidPassword) {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayPasswordFailed, target, audit.StatusFailed, "via=mcp, reason=invalid_password")
		return
	}
	if errors.Is(err, store.ErrPasswordRequired) {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayPasswordFailed, target, audit.StatusFailed, "via=mcp, reason=password_required")
		return
	}
	if errors.Is(err, store.ErrRateLimited) {
		reason := "rate_limited"
		var rlErr *store.RateLimitError
		if errors.As(err, &rlErr) && rlErr.Reason != "" {
			reason = rlErr.Reason
		}
		var shouldLog bool
		var suppressed int
		if reason == store.RateLimitReasonExtractBruteForce || reason == store.RateLimitReasonItemPasswordLocked {
			shouldLog, suppressed = s.store.ShouldAuditExtractRateLimit(callCtx.ClientIP)
		} else {
			shouldLog, suppressed = s.store.ShouldAuditRateLimit(callCtx.ClientIP)
		}
		if shouldLog {
			detail := fmt.Sprintf("via=mcp, reason=%s, suppressed=%d", reason, suppressed)
			s.logAudit(callCtx, audit.CategorySecurity, audit.ActionRelayRateLimited, target, audit.StatusFailed, detail)
		}
		return
	}
	s.logAudit(callCtx, audit.CategoryRelay, action, target, audit.StatusFailed, "via=mcp, error="+err.Error())
}

func clipRunes(str string, max int) string {
	if max <= 0 || utf8.RuneCountInString(str) <= max {
		return str
	}
	r := []rune(str)
	return string(r[:max])
}

func (s *Server) executeTool(ctx context.Context, callCtx CallContext, name string, rawArgs json.RawMessage) (*CallToolResult, *RPCError) {
	if len(bytes.TrimSpace(rawArgs)) == 0 {
		rawArgs = json.RawMessage(`{}`)
	}

	switch name {
	case "relay_create_text":
		return s.toolCreateText(ctx, callCtx, rawArgs), nil
	case "relay_extract_text":
		return s.toolExtractText(ctx, callCtx, rawArgs), nil
	case "relay_upload_file":
		return s.toolUploadFile(ctx, callCtx, rawArgs), nil
	case "relay_inspect":
		return s.toolInspect(ctx, callCtx, rawArgs), nil
	case "relay_download_file":
		return s.toolDownloadFile(ctx, callCtx, rawArgs), nil
	case "relay_destroy":
		return s.toolDestroy(ctx, callCtx, rawArgs), nil
	case "relay_server_status":
		return s.toolServerStatus(), nil
	default:
		return nil, &RPCError{
			Code:    ErrCodeInvalidParams,
			Message: fmt.Sprintf("未知的 MCP 工具: %s", name),
		}
	}
}

func (s *Server) toolCreateText(ctx context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Content       string `json:"content"`
		Title         string `json:"title"`
		TTLSeconds    int    `json:"ttl_seconds"`
		BurnAfterRead bool   `json:"burn_after_read"`
		MaxDownloads  int    `json:"max_downloads"`
		Password      string `json:"password"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorWithCode("INVALID_JSON", "参数解析失败: "+err.Error(), "", nil)
	}

	pol := s.store.Policy()
	if !pol.AllowUpload {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayCreate, "", audit.StatusFailed, "via=mcp, kind=txt, reason=maintenance_mode")
		return toolErrorWithCode("MAINTENANCE_MODE", errMaintenanceUploadDisabled, "已有提取码仍可正常查询提取", nil)
	}
	if err := s.store.CheckIPCreateWithBytes(callCtx.ClientIP, int64(len(args.Content))); err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayCreate, "mcp_text", err)
		return toolStoreErrorResult(err)
	}

	if len(args.Content) == 0 {
		return toolErrorWithCode("EMPTY_CONTENT", "文本内容 (content) 不能为空", "", nil)
	}
	maxTextBytes := pol.MaxTextKB * 1024
	if int64(len(args.Content)) > maxTextBytes {
		return toolErrorWithCode("TEXT_TOO_LARGE", fmt.Sprintf("文本长度超过当前系统上限 (%d KB)", pol.MaxTextKB),
			"超长内容请改用 relay_upload_file 作为文件上传",
			map[string]any{"max_text_kb": pol.MaxTextKB, "max_text_bytes": maxTextBytes, "actual_bytes": len(args.Content)})
	}
	if len(args.Password) > 64 {
		return toolErrorWithCode("PASSWORD_TOO_LONG", "访问密码长度不能超过 64 位", "", nil)
	}
	title := strings.TrimSpace(args.Title)
	if len(title) > 120 {
		title = title[:120]
	}

	view, manageTok, err := s.store.CreateTextItemWithContext(ctx, store.CreateOptions{
		Kind:          store.KindTxt,
		Title:         title,
		TTLSeconds:    args.TTLSeconds,
		MaxDownloads:  args.MaxDownloads,
		BurnAfterRead: args.BurnAfterRead,
		Password:      args.Password,
		ClientIP:      callCtx.ClientIP,
	}, []byte(args.Content))
	if err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayCreate, "", err)
		return toolStoreErrorResult(err)
	}

	s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayCreate, view.Code, audit.StatusSuccess,
		fmt.Sprintf("via=mcp, kind=txt, size=%d, ttl=%d, burn=%t, has_password=%t",
			view.TotalSize, view.TTLSeconds, view.BurnAfterRead, view.HasPassword))

	shareURL := shareURLFor(callCtx.BaseURL, store.KindTxt, view.Code)
	return jsonTextResult(map[string]any{
		"ok":                true,
		"code":              view.Code,
		"kind":              view.Kind,
		"title":             view.Title,
		"share_url":         shareURL,
		"qr_url":            qrURLFor(callCtx.BaseURL, shareURL),
		"expires_at":        view.ExpiresAt,
		"remaining_seconds": view.RemainingSeconds,
		"ttl_seconds":       view.TTLSeconds,
		"burn_after_read":   view.BurnAfterRead,
		"max_downloads":     view.MaxDownloads,
		"has_password":      view.HasPassword,
		"total_size":        view.TotalSize,
		"manage_token":      manageTok,
	})
}

func (s *Server) toolExtractText(ctx context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Code     string `json:"code"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult("参数解析失败: " + err.Error())
	}
	code, ok := validatePinCode(args.Code)
	if !ok {
		return toolErrorWithCode("INVALID_PIN_CODE", "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）", "", nil)
	}
	if err := s.store.CheckIPExtractAllowed(callCtx.ClientIP); err != nil {
		s.store.RecordIPExtractFailure(callCtx.ClientIP)
		s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
		return toolStoreErrorResult(err)
	}

	peekView, err := s.store.Peek(code, args.Token)
	if err != nil {
		if store.IsExtractBruteForceFailure(err) {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
		}
		s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
		return toolStoreErrorResult(err)
	}
	if peekView.Kind != store.KindTxt {
		return toolErrorWithCode("MCP_KIND_MISMATCH",
			fmt.Sprintf("提取码 %s 属于 %s 类型而非文本便签，请改用 relay_inspect 查看清单或 relay_download_file 读取文件", code, peekView.Kind),
			"请调用 relay_download_file 读取该提取码下的文件", map[string]any{"code": code, "actual_kind": string(peekView.Kind)})
	}
	if peekView.E2EE {
		shareURL := shareURLFor(callCtx.BaseURL, store.KindTxt, code)
		return toolErrorWithCode("E2EE_CLIENT_DECRYPT_REQUIRED",
			"该便签启用了浏览器零知识端到端加密（E2EE），服务端不持有解密密钥，已阻止 MCP 直接读取以防误焚",
			"请将带 #key=... 的分享链接在浏览器中打开完成本地零知识解密",
			map[string]any{"code": code, "e2ee": true, "share_url": shareURL})
	}

	view, raw, err := s.store.ExtractTextWithContext(ctx, code, args.Password, args.Token)
	if err != nil {
		if store.IsExtractBruteForceFailure(err) {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
		}
		s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
		return toolStoreErrorResult(err)
	}

	s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayExtract, code, audit.StatusSuccess,
		fmt.Sprintf("via=mcp, kind=txt, download_count=%d, burned_now=%t", view.DownloadCount, view.BurnedNow))
	if view.BurnedNow {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayBurn, code, audit.StatusSuccess,
			"via=mcp, kind=txt, reason=burn_after_read_or_max_downloads")
	}

	return jsonTextResult(map[string]any{
		"ok":                  true,
		"code":                view.Code,
		"kind":                view.Kind,
		"title":               view.Title,
		"content":             string(raw),
		"total_size":          view.TotalSize,
		"expires_at":          view.ExpiresAt,
		"remaining_seconds":   view.RemainingSeconds,
		"download_count":      view.DownloadCount,
		"max_downloads":       view.MaxDownloads,
		"remaining_downloads": view.RemainingDownloads,
		"burn_after_read":     view.BurnAfterRead,
		"burned_now":          view.BurnedNow,
	})
}

type uploadFileInput struct {
	Filename      string  `json:"filename"`
	TextContent   *string `json:"text_content"`
	ContentBase64 *string `json:"content_base64"`
	MimeType      string  `json:"mime_type"`
	LocalPath     string  `json:"local_path"`
	FilePath      string  `json:"file_path"`
	Path          string  `json:"path"`
}

func stripBase64DataURI(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "data:") {
		if idx := strings.Index(s, ","); idx != -1 {
			header := s[5:idx]
			dataPart := s[idx+1:]
			if strings.Contains(strings.ToLower(header), ";base64") {
				mimePart := strings.Split(header, ";")[0]
				return strings.TrimSpace(dataPart), strings.TrimSpace(mimePart)
			}
		}
	}
	return s, ""
}

func decodeBase64Bytes(raw string) ([]byte, error) {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	if data, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
		return data, nil
	}
	if data, err := base64.RawStdEncoding.DecodeString(cleaned); err == nil {
		return data, nil
	}
	if data, err := base64.URLEncoding.DecodeString(cleaned); err == nil {
		return data, nil
	}
	return base64.RawURLEncoding.DecodeString(cleaned)
}

func detectFileMime(fileName, hintMime string, sniff []byte) string {
	sn := http.DetectContentType(sniff)
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			if sn == "application/octet-stream" || strings.HasPrefix(sn, "text/plain") {
				return strings.Split(byExt, ";")[0]
			}
			if ext == ".svg" {
				return "image/svg+xml"
			}
		}
	}
	if strings.HasPrefix(sn, "image/") {
		return sn
	}
	cleanHint := strings.TrimSpace(strings.Split(hintMime, ";")[0])
	if cleanHint != "" && cleanHint != "application/octet-stream" && !strings.HasPrefix(cleanHint, "image/") {
		return cleanHint
	}
	return strings.Split(sn, ";")[0]
}

func (s *Server) toolUploadFile(ctx context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Kind          string            `json:"kind"`
		Files         []uploadFileInput `json:"files"`
		Title         string            `json:"title"`
		TTLSeconds    int               `json:"ttl_seconds"`
		BurnAfterRead bool              `json:"burn_after_read"`
		MaxDownloads  int               `json:"max_downloads"`
		Password      string            `json:"password"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult("参数解析失败: " + err.Error())
	}

	// Hard security boundary: remote HTTP /mcp server MUST NEVER read server local filesystem paths.
	for _, f := range args.Files {
		if strings.TrimSpace(f.LocalPath) != "" || strings.TrimSpace(f.FilePath) != "" || strings.TrimSpace(f.Path) != "" {
			s.logAudit(callCtx, audit.CategorySecurity, audit.ActionRelayCreate, "mcp_upload", audit.StatusFailed,
				"via=mcp, reason=remote_local_path_forbidden")
			return toolErrorWithCode("MCP_LOCAL_PATH_FORBIDDEN",
				"安全限制：远程 HTTP MCP 服务端严禁直接读取服务器本地路径 (local_path)，请传入 text_content 或 content_base64，或使用本地 CLI `./drop-relay -mcp-stdio` 模式读取客户端本地文件上传",
				"", nil)
		}
	}

	pol := s.store.Policy()
	if !pol.AllowUpload {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayCreate, "", audit.StatusFailed, "via=mcp, reason=maintenance_mode")
		return toolErrorWithCode("MAINTENANCE_MODE", errMaintenanceUploadDisabled, "", nil)
	}
	if err := s.store.CheckIPCreateAllowed(callCtx.ClientIP); err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayCreate, "mcp_upload", err)
		return toolStoreErrorResult(err)
	}

	if len(args.Files) == 0 {
		return toolErrorWithCode("EMPTY_CONTENT", "files 数组不能为空，请至少提供 1 个文件", "", nil)
	}
	if len(args.Password) > 64 {
		return toolErrorWithCode("PASSWORD_TOO_LONG", "访问密码长度不能超过 64 位", "", nil)
	}

	kind := store.KindPan
	switch strings.ToLower(strings.TrimSpace(args.Kind)) {
	case "", "pan":
		kind = store.KindPan
	case "img":
		kind = store.KindImg
	default:
		return toolErrorWithCode("INVALID_PARAMETER", "kind 仅支持 \"pan\"（文件中转）或 \"img\"（图片中转）", "", nil)
	}

	maxCount := pol.MaxFilesPerBatch
	maxSingle := pol.MaxFileMB * 1024 * 1024
	maxSingleMB := pol.MaxFileMB
	singleCode := "FILE_TOO_LARGE"
	if kind == store.KindImg {
		maxCount = pol.MaxImagesPerBatch
		maxSingle = pol.MaxImageMB * 1024 * 1024
		maxSingleMB = pol.MaxImageMB
		singleCode = "IMAGE_TOO_LARGE"
	}
	maxBatch := pol.MaxBatchMB * 1024 * 1024

	if len(args.Files) > maxCount {
		return toolErrorWithCode("TOO_MANY_FILES", fmt.Sprintf("单次最多支持上传 %d 个文件", maxCount), "",
			map[string]any{"max_files": maxCount, "kind": string(kind)})
	}

	var staged []store.IncomingFile
	defer func() {
		for _, f := range staged {
			if f.TempPath != "" {
				_ = os.Remove(f.TempPath)
			}
		}
	}()

	var totalBytes int64
	for idx, f := range args.Files {
		fileName := strings.TrimSpace(f.Filename)
		if fileName == "" {
			fileName = fmt.Sprintf("file_%d", idx+1)
		}

		var rawBytes []byte
		hintMime := strings.TrimSpace(f.MimeType)

		switch {
		case f.ContentBase64 != nil && strings.TrimSpace(*f.ContentBase64) != "":
			b64Payload, uriMime := stripBase64DataURI(*f.ContentBase64)
			if hintMime == "" && uriMime != "" {
				hintMime = uriMime
			}
			decoded, err := decodeBase64Bytes(b64Payload)
			if err != nil {
				return toolErrorResult(fmt.Sprintf("文件 %s 的 content_base64 解码失败: %v", fileName, err))
			}
			rawBytes = decoded
		case f.TextContent != nil:
			rawBytes = []byte(*f.TextContent)
		default:
			return toolErrorResult(fmt.Sprintf("文件 %s 必须提供 text_content 或 content_base64", fileName))
		}

		fileSize := int64(len(rawBytes))
		if fileSize == 0 {
			return toolErrorWithCode("EMPTY_FILE", fmt.Sprintf("不支持上传 0 字节的空文件 (%s)", fileName), "", map[string]any{"filename": fileName})
		}
		if fileSize > maxSingle {
			return toolErrorWithCode(singleCode, fmt.Sprintf("单个文件不能超过 %d MB (%s)", maxSingleMB, fileName), "",
				map[string]any{"max_single_mb": maxSingleMB, "filename": fileName, "actual_bytes": fileSize})
		}
		totalBytes += fileSize
		if totalBytes > maxBatch {
			return toolErrorWithCode("BATCH_TOO_LARGE", fmt.Sprintf("单次上传总大小不能超过 %d MB", pol.MaxBatchMB), "",
				map[string]any{"max_batch_mb": pol.MaxBatchMB, "actual_bytes": totalBytes})
		}
		if ipErr := s.store.CheckIPCreateWithBytes(callCtx.ClientIP, totalBytes); ipErr != nil {
			s.logRelayStoreError(callCtx, audit.ActionRelayCreate, "mcp_upload", ipErr)
			return toolStoreErrorResult(ipErr)
		}

		sniffLen := len(rawBytes)
		if sniffLen > 512 {
			sniffLen = 512
		}
		detectedMime := detectFileMime(fileName, hintMime, rawBytes[:sniffLen])
		if kind == store.KindImg && !strings.HasPrefix(detectedMime, "image/") {
			return toolErrorWithCode("UNSUPPORTED_MEDIA_TYPE",
				fmt.Sprintf("图片中转站 (kind=img) 仅允许上传图片格式 (%s 检测为 %s)", fileName, detectedMime),
				"非图片文件请将 kind 设为 pan", map[string]any{"filename": fileName, "detected_mime": detectedMime})
		}

		tmpFile, err := s.store.NewTempFile()
		if err != nil {
			return toolErrorResult("创建服务端暂存文件失败")
		}
		tmpPath := tmpFile.Name()
		if _, err := tmpFile.Write(rawBytes); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			return toolErrorResult("写入暂存文件失败")
		}
		_ = tmpFile.Close()

		sum := sha256.Sum256(rawBytes)
		staged = append(staged, store.IncomingFile{
			Name:     fileName,
			MimeType: detectedMime,
			TempPath: tmpPath,
			Size:     fileSize,
			SHA256:   hex.EncodeToString(sum[:]),
		})
	}

	title := strings.TrimSpace(args.Title)
	if len(title) > 120 {
		title = title[:120]
	}

	view, manageTok, err := s.store.CreateFilesItemWithContext(ctx, store.CreateOptions{
		Kind:          kind,
		Title:         title,
		TTLSeconds:    args.TTLSeconds,
		MaxDownloads:  args.MaxDownloads,
		BurnAfterRead: args.BurnAfterRead,
		Password:      args.Password,
		ClientIP:      callCtx.ClientIP,
	}, staged)
	if err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayCreate, "", err)
		return toolStoreErrorResult(err)
	}

	s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayCreate, view.Code, audit.StatusSuccess,
		fmt.Sprintf("via=mcp, kind=%s, files=%d, size=%d, ttl=%d, burn=%t, has_password=%t",
			string(view.Kind), view.FileCount, view.TotalSize, view.TTLSeconds, view.BurnAfterRead, view.HasPassword))

	linkToken := ""
	if view.HasPassword {
		linkToken = manageTok
	}
	shareURL := shareURLFor(callCtx.BaseURL, view.Kind, view.Code)
	return jsonTextResult(map[string]any{
		"ok":                true,
		"code":              view.Code,
		"kind":              view.Kind,
		"title":             view.Title,
		"share_url":         shareURL,
		"zip_download_url":  zipDownloadURL(callCtx.BaseURL, view.Code, linkToken),
		"qr_url":            qrURLFor(callCtx.BaseURL, shareURL),
		"expires_at":        view.ExpiresAt,
		"remaining_seconds": view.RemainingSeconds,
		"ttl_seconds":       view.TTLSeconds,
		"burn_after_read":   view.BurnAfterRead,
		"max_downloads":     view.MaxDownloads,
		"has_password":      view.HasPassword,
		"total_size":        view.TotalSize,
		"file_count":        view.FileCount,
		"files":             buildFileLinks(callCtx.BaseURL, view.Code, view.Files, linkToken),
		"manage_token":      manageTok,
	})
}

func (s *Server) toolInspect(_ context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Code     string `json:"code"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult("参数解析失败: " + err.Error())
	}
	code, ok := validatePinCode(args.Code)
	if !ok {
		return toolErrorWithCode("INVALID_PIN_CODE", "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）", "", nil)
	}
	if err := s.store.CheckIPExtractAllowed(callCtx.ClientIP); err != nil {
		s.store.RecordIPExtractFailure(callCtx.ClientIP)
		s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
		return toolStoreErrorResult(err)
	}

	var (
		view        store.ItemView
		accessToken string
		unlocked    bool
		err         error
	)
	if strings.TrimSpace(args.Password) == "" && strings.TrimSpace(args.Token) == "" {
		view, err = s.store.Peek(code, "")
		if err != nil {
			if store.IsExtractBruteForceFailure(err) {
				s.store.RecordIPExtractFailure(callCtx.ClientIP)
			}
			return toolStoreErrorResult(err)
		}
		unlocked = !view.HasPassword
	} else {
		view, accessToken, err = s.store.InspectFiles(code, args.Password, args.Token)
		if err != nil {
			if store.IsExtractBruteForceFailure(err) {
				s.store.RecordIPExtractFailure(callCtx.ClientIP)
			}
			s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
			return toolStoreErrorResult(err)
		}
		unlocked = true
	}

	shareURL := shareURLFor(callCtx.BaseURL, view.Kind, view.Code)
	out := map[string]any{
		"ok":                  true,
		"code":                view.Code,
		"kind":                view.Kind,
		"title":               view.Title,
		"unlocked":            unlocked,
		"has_password":        view.HasPassword,
		"e2ee":                view.E2EE,
		"burn_after_read":     view.BurnAfterRead,
		"max_downloads":       view.MaxDownloads,
		"download_count":      view.DownloadCount,
		"remaining_downloads": view.RemainingDownloads,
		"total_size":          view.TotalSize,
		"file_count":          view.FileCount,
		"created_at":          view.CreatedAt,
		"expires_at":          view.ExpiresAt,
		"remaining_seconds":   view.RemainingSeconds,
		"share_url":           shareURL,
		"qr_url":              qrURLFor(callCtx.BaseURL, shareURL),
	}
	if !unlocked {
		out["locked_notice"] = "该中转项受访问密码保护，请传入 password 或 manage_token 解锁文件列表与下载链接"
	} else if view.Kind == store.KindPan || view.Kind == store.KindImg {
		out["zip_download_url"] = zipDownloadURL(callCtx.BaseURL, view.Code, accessToken)
		out["files"] = buildFileLinks(callCtx.BaseURL, view.Code, view.Files, accessToken)
	}
	return jsonTextResult(out)
}

func isUTF8TextSample(sample []byte) bool {
	if bytes.IndexByte(sample, 0) != -1 {
		return false
	}
	// Trim up to 3 trailing bytes in case the sample cut a multi-byte UTF-8 rune mid-sequence.
	check := sample
	for i := 0; i < 3 && len(check) > 0 && !utf8.Valid(check); i++ {
		check = check[:len(check)-1]
	}
	return utf8.Valid(check)
}

func (s *Server) toolDownloadFile(ctx context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Code     string `json:"code"`
		FileID   string `json:"file_id"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult("参数解析失败: " + err.Error())
	}
	code, ok := validatePinCode(args.Code)
	if !ok {
		return toolErrorWithCode("INVALID_PIN_CODE", "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）", "", nil)
	}
	if err := s.store.CheckIPExtractAllowed(callCtx.ClientIP); err != nil {
		s.store.RecordIPExtractFailure(callCtx.ClientIP)
		s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
		return toolStoreErrorResult(err)
	}

	peekView, err := s.store.Peek(code, args.Token)
	if err != nil {
		if store.IsExtractBruteForceFailure(err) {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
		}
		s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
		return toolStoreErrorResult(err)
	}
	if peekView.E2EE {
		shareURL := shareURLFor(callCtx.BaseURL, peekView.Kind, code)
		return toolErrorWithCode("E2EE_CLIENT_DECRYPT_REQUIRED",
			"该中转项启用了浏览器零知识端到端加密（E2EE），服务端不持有解密密钥，已阻止 MCP 直接读取以防误焚",
			"请在浏览器中打开带 #key=... 的分享链接完成本地零知识解密与下载",
			map[string]any{"code": code, "kind": string(peekView.Kind), "e2ee": true, "share_url": shareURL})
	}
	kind := peekView.Kind

	// Graceful support if caller passes a text relay code to relay_download_file.
	if kind == store.KindTxt {
		view, raw, err := s.store.ExtractTextWithContext(ctx, code, args.Password, args.Token)
		if err != nil {
			if store.IsExtractBruteForceFailure(err) {
				s.store.RecordIPExtractFailure(callCtx.ClientIP)
			}
			s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
			return toolStoreErrorResult(err)
		}
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayExtract, code, audit.StatusSuccess,
			fmt.Sprintf("via=mcp, kind=txt, download_count=%d, burned_now=%t", view.DownloadCount, view.BurnedNow))
		if view.BurnedNow {
			s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayBurn, code, audit.StatusSuccess,
				"via=mcp, kind=txt, reason=burn_after_read_or_max_downloads")
		}
		metaJSON, _ := json.MarshalIndent(map[string]any{
			"ok":                true,
			"code":              view.Code,
			"kind":              view.Kind,
			"title":             view.Title,
			"delivery_mode":     "text",
			"size":              view.TotalSize,
			"remaining_seconds": view.RemainingSeconds,
			"burned_now":        view.BurnedNow,
		}, "", "  ")
		return &CallToolResult{
			Content: []ContentBlock{
				{Type: "text", Text: string(metaJSON)},
				{Type: "text", Text: string(raw)},
			},
		}
	}

	// Inspect metadata & verify password/token first without consuming download quota.
	inspected, accessTok, err := s.store.InspectFiles(code, args.Password, args.Token)
	if err != nil {
		if store.IsExtractBruteForceFailure(err) {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
		}
		s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
		return toolStoreErrorResult(err)
	}
	if len(inspected.Files) == 0 {
		return toolErrorResult("该中转项中没有可读取的文件")
	}

	wanted := strings.TrimSpace(args.FileID)
	var target *store.FileEntryView
	if wanted == "" {
		target = &inspected.Files[0]
	} else {
		for i := range inspected.Files {
			if inspected.Files[i].ID == wanted {
				target = &inspected.Files[i]
				break
			}
		}
		if target == nil {
			for i := range inspected.Files {
				if strings.EqualFold(inspected.Files[i].Name, wanted) {
					target = &inspected.Files[i]
					break
				}
			}
		}
	}
	if target == nil {
		return toolErrorResult(fmt.Sprintf("未找到 file_id=%q 对应的文件，请先调用 relay_inspect 查看文件列表", wanted))
	}

	dlURL := fileDownloadURL(callCtx.BaseURL, code, target.ID, accessTok, false)
	zipURL := zipDownloadURL(callCtx.BaseURL, code, accessTok)
	shareURL := shareURLFor(callCtx.BaseURL, inspected.Kind, code)

	// 1. Oversized files (> 5MB): return metadata + direct download links without burning quota.
	if target.Size > maxInlineDownloadBytes {
		return jsonTextResult(map[string]any{
			"ok":               true,
			"code":             code,
			"kind":             inspected.Kind,
			"file_id":          target.ID,
			"filename":         target.Name,
			"mime_type":        target.MimeType,
			"size":             target.Size,
			"sha256":           target.SHA256,
			"delivery_mode":    "url_only",
			"notice":           "文件体积超过 5 MB 内联返回上限，未消耗提取次数，请通过 download_url 或 zip_download_url 直接下载",
			"download_url":     dlURL,
			"zip_download_url": zipURL,
			"share_url":        shareURL,
		})
	}

	// 2. Image files (<= 5MB): return metadata JSON + MCP image content block.
	if strings.HasPrefix(target.MimeType, "image/") {
		view, entry, rc, release, err := s.store.OpenFileStream(ctx, code, target.ID, args.Password, args.Token, true)
		if err != nil {
			s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
			return toolErrorResult(err.Error())
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, maxInlineDownloadBytes+1))
		_ = rc.Close()
		release()
		if readErr != nil {
			return toolErrorResult("读取图片内容失败: " + readErr.Error())
		}

		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayDownload, code, audit.StatusSuccess,
			fmt.Sprintf("via=mcp, kind=%s, file_id=%s, size=%d, mode=image", string(kind), entry.ID, entry.Size))
		if view.BurnedNow {
			s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayBurn, code, audit.StatusSuccess,
				fmt.Sprintf("via=mcp, kind=%s, file_id=%s, reason=burn_after_read_or_max_downloads", string(kind), entry.ID))
		}

		metaJSON, _ := json.MarshalIndent(map[string]any{
			"ok":               true,
			"code":             code,
			"kind":             view.Kind,
			"file_id":          entry.ID,
			"filename":         entry.Name,
			"mime_type":        entry.MimeType,
			"size":             entry.Size,
			"sha256":           entry.SHA256,
			"delivery_mode":    "image",
			"burned_now":       view.BurnedNow,
			"download_url":     dlURL,
			"zip_download_url": zipURL,
		}, "", "  ")

		return &CallToolResult{
			Content: []ContentBlock{
				{Type: "text", Text: string(metaJSON)},
				{
					Type:     "image",
					Data:     base64.StdEncoding.EncodeToString(raw),
					MimeType: entry.MimeType,
				},
			},
		}
	}

	// 3. Peek first 8 KB without counting download to distinguish UTF-8 text vs binary archive/executable.
	_, _, peekRC, peekRelease, err := s.store.OpenFileStream(ctx, code, target.ID, args.Password, args.Token, false)
	if err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
		return toolErrorResult(err.Error())
	}
	sample, sampleErr := io.ReadAll(io.LimitReader(peekRC, 8192))
	_ = peekRC.Close()
	peekRelease()
	if sampleErr != nil {
		return toolErrorResult("探测文件内容失败: " + sampleErr.Error())
	}

	if !isUTF8TextSample(sample) {
		return jsonTextResult(map[string]any{
			"ok":               true,
			"code":             code,
			"kind":             inspected.Kind,
			"file_id":          target.ID,
			"filename":         target.Name,
			"mime_type":        target.MimeType,
			"size":             target.Size,
			"sha256":           target.SHA256,
			"delivery_mode":    "url_only",
			"notice":           "该文件为二进制格式，无法作为纯文本内联展示，未消耗提取次数，请使用 download_url 或 zip_download_url 下载",
			"download_url":     dlURL,
			"zip_download_url": zipURL,
			"share_url":        shareURL,
		})
	}

	// Confirmed UTF-8 text file <= 5MB: open with countDownload=true and return text block.
	view, entry, rc, release, err := s.store.OpenFileStream(ctx, code, target.ID, args.Password, args.Token, true)
	if err != nil {
		s.logRelayStoreError(callCtx, audit.ActionRelayDownload, code, err)
		return toolErrorResult(err.Error())
	}
	raw, readErr := io.ReadAll(io.LimitReader(rc, maxInlineDownloadBytes+1))
	_ = rc.Close()
	release()
	if readErr != nil {
		return toolErrorResult("读取文件内容失败: " + readErr.Error())
	}

	s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayDownload, code, audit.StatusSuccess,
		fmt.Sprintf("via=mcp, kind=%s, file_id=%s, size=%d, mode=text", string(kind), entry.ID, entry.Size))
	if view.BurnedNow {
		s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayBurn, code, audit.StatusSuccess,
			fmt.Sprintf("via=mcp, kind=%s, file_id=%s, reason=burn_after_read_or_max_downloads", string(kind), entry.ID))
	}

	metaJSON, _ := json.MarshalIndent(map[string]any{
		"ok":               true,
		"code":             code,
		"kind":             view.Kind,
		"file_id":          entry.ID,
		"filename":         entry.Name,
		"mime_type":        entry.MimeType,
		"size":             entry.Size,
		"sha256":           entry.SHA256,
		"delivery_mode":    "text",
		"burned_now":       view.BurnedNow,
		"download_url":     dlURL,
		"zip_download_url": zipURL,
	}, "", "  ")

	return &CallToolResult{
		Content: []ContentBlock{
			{Type: "text", Text: string(metaJSON)},
			{Type: "text", Text: string(raw)},
		},
	}
}

func (s *Server) toolDestroy(_ context.Context, callCtx CallContext, rawArgs json.RawMessage) *CallToolResult {
	var args struct {
		Code     string `json:"code"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return toolErrorResult("参数解析失败: " + err.Error())
	}
	code, ok := validatePinCode(args.Code)
	if !ok {
		return toolErrorWithCode("INVALID_PIN_CODE", "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）", "", nil)
	}
	if err := s.store.CheckIPExtractAllowed(callCtx.ClientIP); err != nil {
		s.store.RecordIPExtractFailure(callCtx.ClientIP)
		s.logRelayStoreError(callCtx, audit.ActionRelayDestroy, code, err)
		return toolStoreErrorResult(err)
	}

	if err := s.store.Destroy(code, args.Password, args.Token); err != nil {
		if store.IsExtractBruteForceFailure(err) {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
		}
		s.logRelayStoreError(callCtx, audit.ActionRelayDestroy, code, err)
		return toolStoreErrorResult(err)
	}

	s.logAudit(callCtx, audit.CategoryRelay, audit.ActionRelayDestroy, code, audit.StatusSuccess,
		"via=mcp, manual_destroy=true")
	return jsonTextResult(map[string]any{
		"ok":        true,
		"code":      code,
		"destroyed": true,
		"message":   "中转数据已完成物理擦除并彻底销毁",
	})
}

func (s *Server) statusSnapshotMap() map[string]any {
	pol := s.store.Policy()
	st := s.store.Stats()
	p2pOnline := 0
	if s.p2pOnlineFn != nil {
		p2pOnline = s.p2pOnlineFn()
	}
	return map[string]any{
		"ok":                true,
		"site_title":        pol.SiteTitle,
		"announcement":      pol.Announcement,
		"allow_upload":      pol.AllowUpload,
		"maintenance_mode":  !pol.AllowUpload,
		"active_storage":    s.store.ActiveStorage(),
		"mcp_enabled":       pol.MCPEnabled,
		"mcp_require_token": pol.MCPRequireToken,
		"p2p_online":        p2pOnline,
		"limits": map[string]any{
			"max_file_mb":              pol.MaxFileMB,
			"max_batch_mb":             pol.MaxBatchMB,
			"max_image_mb":             pol.MaxImageMB,
			"max_text_kb":              pol.MaxTextKB,
			"max_files_per_batch":      pol.MaxFilesPerBatch,
			"max_images_per_batch":     pol.MaxImagesPerBatch,
			"max_total_storage_mb":     pol.MaxTotalStorageMB,
			"default_ttl_seconds":      pol.DefaultTTLSeconds,
			"max_ttl_seconds":          pol.MaxTTLSeconds,
			"ip_upload_limit_count":    pol.IPUploadLimitCount,
			"ip_upload_window_seconds": pol.IPUploadWindowSeconds,
			"ip_max_active_items":      pol.IPMaxActiveItems,
			"ip_max_active_mb":          pol.IPMaxActiveMB,
			"ip_upload_max_mb":          pol.IPUploadMaxMB,
			"ip_extract_fail_limit":     pol.IPExtractFailLimit,
			"ip_extract_window_seconds": pol.IPExtractWindowSeconds,
			"pin_code_mode":             pol.PinCodeMode,
			"feedback_enabled":          pol.FeedbackEnabled,
			"feedback_auto_public":     pol.FeedbackAutoPublic,
			"feedback_max_chars":       pol.FeedbackMaxChars,
		},
		"stats": st,
	}
}

func (s *Server) toolServerStatus() *CallToolResult {
	return jsonTextResult(s.statusSnapshotMap())
}

// ---------------- Resources & Prompts ----------------

func (s *Server) listResources() []Resource {
	return []Resource{
		{
			URI:         "drop-relay://status",
			Name:        "DropRelay 节点实时状态",
			Description: "当前中转站上传开关、活跃存储后端、单文件体积限制与各池实时容量水位 JSON",
			MimeType:    "application/json",
		},
	}
}

func (s *Server) listResourceTemplates() []ResourceTemplate {
	return []ResourceTemplate{
		{
			URITemplate: "drop-relay://relay/{code}",
			Name:        "按 4 位提取码读取公开中转项信息",
			Description: "不消耗阅后即焚配额，读取指定 4 位数字提取码的公开元数据与分享地址（如 drop-relay://relay/1234）",
			MimeType:    "application/json",
		},
	}
}

func (s *Server) readResource(callCtx CallContext, uri string) (*ReadResourceResult, *RPCError) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "drop-relay://status" || cleanURI == "vitoolbox://status" {
		raw, _ := json.MarshalIndent(s.statusSnapshotMap(), "", "  ")
		return &ReadResourceResult{
			Contents: []ResourceContents{
				{
					URI:      cleanURI,
					MimeType: "application/json",
					Text:     string(raw),
				},
			},
		}, nil
	}

	var rawCode string
	var isRelayURI bool
	switch {
	case strings.HasPrefix(cleanURI, "drop-relay://relay/"):
		rawCode = strings.Trim(strings.TrimPrefix(cleanURI, "drop-relay://relay/"), "/")
		isRelayURI = true
	case strings.HasPrefix(cleanURI, "vitoolbox://relay/"):
		rawCode = strings.Trim(strings.TrimPrefix(cleanURI, "vitoolbox://relay/"), "/")
		isRelayURI = true
	}
	if isRelayURI {
		code, ok := validatePinCode(rawCode)
		if !ok {
			return nil, &RPCError{
				Code:    ErrCodeInvalidParams,
				Message: "资源 URI 中的提取码格式无效（支持 4 位或 6 位提取码），例如 drop-relay://relay/1234",
			}
		}
		if err := s.store.CheckIPExtractAllowed(callCtx.ClientIP); err != nil {
			s.store.RecordIPExtractFailure(callCtx.ClientIP)
			s.logRelayStoreError(callCtx, audit.ActionRelayExtract, code, err)
			return nil, &RPCError{
				Code:    ErrCodeInvalidParams,
				Message: err.Error(),
			}
		}
		view, err := s.store.Peek(code, "")
		if err != nil {
			if store.IsExtractBruteForceFailure(err) {
				s.store.RecordIPExtractFailure(callCtx.ClientIP)
			}
			return nil, &RPCError{
				Code:    ErrCodeInvalidParams,
				Message: err.Error(),
			}
		}
		shareURL := shareURLFor(callCtx.BaseURL, view.Kind, view.Code)
		unlocked := !view.HasPassword
		payload := map[string]any{
			"code":              view.Code,
			"kind":              view.Kind,
			"title":             view.Title,
			"unlocked":          unlocked,
			"has_password":      view.HasPassword,
			"e2ee":              view.E2EE,
			"burn_after_read":   view.BurnAfterRead,
			"max_downloads":     view.MaxDownloads,
			"download_count":    view.DownloadCount,
			"total_size":        view.TotalSize,
			"file_count":        view.FileCount,
			"created_at":        view.CreatedAt,
			"expires_at":        view.ExpiresAt,
			"remaining_seconds": view.RemainingSeconds,
			"share_url":         shareURL,
			"qr_url":            qrURLFor(callCtx.BaseURL, shareURL),
		}
		if unlocked && (view.Kind == store.KindPan || view.Kind == store.KindImg) {
			payload["zip_download_url"] = zipDownloadURL(callCtx.BaseURL, view.Code, "")
			payload["files"] = buildFileLinks(callCtx.BaseURL, view.Code, view.Files, "")
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		return &ReadResourceResult{
			Contents: []ResourceContents{
				{
					URI:      cleanURI,
					MimeType: "application/json",
					Text:     string(raw),
				},
			},
		}, nil
	}

	return nil, &RPCError{
		Code:    ErrCodeInvalidParams,
		Message: fmt.Sprintf("未知的资源 URI: %s", cleanURI),
	}
}

func (s *Server) listPrompts() []Prompt {
	return []Prompt{
		{
			Name:        "share-code-or-text",
			Description: "将代码片段、配置或文本存入 DropRelay 中转站，生成 4 位提取码、分享链接与二维码",
			Arguments: []PromptArgument{
				{Name: "content", Description: "要分享的文本或代码内容", Required: true},
				{Name: "title", Description: "可选标题备注", Required: false},
				{Name: "burn_after_read", Description: "是否开启阅后即焚 (true/false)", Required: false},
				{Name: "password", Description: "可选提取保护密码", Required: false},
			},
		},
		{
			Name:        "extract-by-code",
			Description: "按 4 位数字提取码检视并提取 DropRelay 中转站中的文本、图片或文件",
			Arguments: []PromptArgument{
				{Name: "code", Description: "4 位数字提取码", Required: true},
				{Name: "password", Description: "可选访问保护密码", Required: false},
			},
		},
	}
}

func (s *Server) getPrompt(name string, args map[string]string) (*GetPromptResult, *RPCError) {
	switch name {
	case "share-code-or-text":
		content := args["content"]
		title := strings.TrimSpace(args["title"])
		burn := strings.TrimSpace(args["burn_after_read"])
		pwd := strings.TrimSpace(args["password"])

		var instruction strings.Builder
		instruction.WriteString("请调用 DropRelay MCP 工具 `relay_create_text` 将以下内容存入临时中转站，并向我展示生成的 4 位提取码、直达分享链接、二维码链接和到期时间。")
		if title != "" {
			instruction.WriteString(fmt.Sprintf("\n- 标题 (title): %s", title))
		}
		if strings.EqualFold(burn, "true") || burn == "1" {
			instruction.WriteString("\n- 请开启阅后即焚 (burn_after_read: true)")
		}
		if pwd != "" {
			instruction.WriteString(fmt.Sprintf("\n- 请设置访问密码 (password): %s", pwd))
		}
		instruction.WriteString("\n\n待存入内容：\n```\n")
		instruction.WriteString(content)
		instruction.WriteString("\n```")

		return &GetPromptResult{
			Description: "创建临时文本/代码中转便签并返回 4 位提取码",
			Messages: []PromptMessage{
				{
					Role:    "user",
					Content: ContentBlock{Type: "text", Text: instruction.String()},
				},
			},
		}, nil

	case "extract-by-code":
		code := strings.TrimSpace(args["code"])
		pwd := strings.TrimSpace(args["password"])
		var instruction strings.Builder
		instruction.WriteString(fmt.Sprintf("请帮我查看并提取 DropRelay 4 位提取码 `%s` 的内容：\n", code))
		instruction.WriteString("1. 先调用 `relay_inspect` 查看中转项类型（txt / pan / img）、是否开启阅后即焚及文件清单；\n")
		instruction.WriteString("2. 如果是 `txt` 文本便签，请调用 `relay_extract_text` 提取完整文本；如果是文件或图片，请调用 `relay_download_file` 读取内容或展示下载直链。")
		if pwd != "" {
			instruction.WriteString(fmt.Sprintf("\n访问密码为：`%s`。", pwd))
		}
		return &GetPromptResult{
			Description: "按 4 位数字提取码检视并提取中转内容",
			Messages: []PromptMessage{
				{
					Role:    "user",
					Content: ContentBlock{Type: "text", Text: instruction.String()},
				},
			},
		}, nil

	default:
		return nil, &RPCError{
			Code:    ErrCodeInvalidParams,
			Message: fmt.Sprintf("未知的提示词模板: %s", name),
		}
	}
}
