package server

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/qr"
	"vitoolbox/internal/store"
)

const (
	errMaintenanceUploadDisabled = "系统当前处于维护模式，暂停新文件上传"
	relayStreamIOBufSize         = 512 * 1024
	ipQuotaCheckStrideBytes      = 512 * 1024
)

var relayIOBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, relayStreamIOBufSize)
		return &b
	},
}

var fastFlateWriterPool = sync.Pool{
	New: func() any {
		fw, _ := flate.NewWriter(io.Discard, flate.BestSpeed)
		return fw
	},
}

type pooledFlateWriter struct {
	fw *flate.Writer
}

func (p *pooledFlateWriter) Write(b []byte) (int, error) {
	return p.fw.Write(b)
}

func (p *pooledFlateWriter) Close() error {
	if p.fw == nil {
		return nil
	}
	err := p.fw.Close()
	p.fw.Reset(io.Discard)
	fastFlateWriterPool.Put(p.fw)
	p.fw = nil
	return err
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func extractToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get("X-Relay-Token")); tok != "" {
		return tok
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	clientIP := admin.ClientIP(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                         true,
		"stats":                      s.store.PublicLimits(),
		"ip_quota":                   s.store.IPQuota(clientIP),
		"site_title":                 pol.SiteTitle,
		"announcement":               pol.Announcement,
		"allow_upload":               pol.AllowUpload,
		"active_storage":             s.store.ActiveStorage(),
		"mcp_enabled":                pol.MCPEnabled,
		"mcp_require_token":          pol.MCPRequireToken,
		"ip_upload_limit_count":      pol.IPUploadLimitCount,
		"ip_upload_window_seconds":   pol.IPUploadWindowSeconds,
		"ip_max_active_items":        pol.IPMaxActiveItems,
		"ip_max_active_mb":           pol.IPMaxActiveMB,
		"ip_upload_max_mb":           pol.IPUploadMaxMB,
		"ip_extract_fail_limit":      pol.IPExtractFailLimit,
		"ip_extract_window_seconds":  pol.IPExtractWindowSeconds,
		"pin_code_mode":              pol.PinCodeMode,
		"feedback_enabled":           pol.FeedbackEnabled,
		"feedback_auto_public":       pol.FeedbackAutoPublic,
		"feedback_max_chars":         pol.FeedbackMaxChars,
		"feedback_ip_limit_count":    pol.FeedbackIPLimitCount,
		"feedback_ip_window_seconds": pol.FeedbackIPWindowSeconds,
	})
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	// Only external clients need this endpoint. The browser encodes locally
	// because a query may be recorded by a proxy before reaching this handler.
	w.Header().Set("Cache-Control", "no-store")
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" || len(text) > 1024 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeQRInvalidText, "二维码内容为空或过长（最多 1024 字节）",
			"请提供 1~1024 字节以内的文本或链接参数 text", map[string]any{"max_bytes": 1024})
		return
	}
	if _, fragment, ok := strings.Cut(text, "#"); ok {
		fragment = strings.TrimLeft(fragment, "/?#&")
		fields, _ := url.ParseQuery(fragment)
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(fragment, "="))
		if fields.Has("key") || fields.Has("k") || (err == nil && len(raw) == 32) {
			writeAPIError(w, http.StatusBadRequest, ErrCodeQRInvalidText, "含密钥的链接须在浏览器本地生成二维码", "", nil)
			return
		}
	}
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	svg, err := qr.EncodeSVG(text, size)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeQREncodeFailed, "生成二维码失败", "", nil)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, svg)
}

// handleUpload streams multipart file/image uploads to temporary staging files for MIME/size/SHA256
// verification, then commits them to the active storage backend without buffering large files in RAM.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.AllowUpload {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeMaintenanceMode, errMaintenanceUploadDisabled,
			"已有 4 位提取码仍可正常提取与下载", nil)
		return
	}

	clientIP := admin.ClientIP(r)
	if err := s.store.CheckIPCreateAllowed(clientIP); err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "upload", err)
		writeStoreErr(w, err)
		return
	}

	maxFileSize := pol.MaxFileMB * 1024 * 1024
	maxBatchSize := pol.MaxBatchMB * 1024 * 1024
	maxImageSize := pol.MaxImageMB * 1024 * 1024
	maxFilesPerBatch := pol.MaxFilesPerBatch
	maxImagesPerBatch := pol.MaxImagesPerBatch
	e2eeQuery := r.URL.Query().Get("e2ee") == "1" || strings.EqualFold(r.URL.Query().Get("e2ee"), "true")
	bodyMargin := int64(2 * 1024 * 1024)
	if e2eeQuery {
		bodyMargin += store.E2EECipherOverheadForFile(maxFileSize)*int64(maxFilesPerBatch) + store.MaxE2EEMetaBytes
	}

	// Fast Content-Length pre-check before reading multipart stream when header is known.
	if r.ContentLength > maxBatchSize+bodyMargin {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeBatchTooLarge,
			fmt.Sprintf("单次上传总大小超过上限 (%d MB)", pol.MaxBatchMB),
			"请拆分为多个批次上传，或使用 /p2p 局域网直连飞传",
			map[string]any{"max_batch_mb": pol.MaxBatchMB, "max_batch_bytes": maxBatchSize, "content_length": r.ContentLength})
		return
	}

	// Cap total body size to MaxBatchSize + multipart/E2EE framing overhead.
	r.Body = http.MaxBytesReader(w, r.Body, maxBatchSize+bodyMargin)

	mr, err := r.MultipartReader()
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidMultipart, "请使用 multipart/form-data 上传文件",
			"请确认请求头 Content-Type 为 multipart/form-data 并携带 boundary", nil)
		return
	}

	opts := store.CreateOptions{
		Kind:       store.KindPan,
		TTLSeconds: pol.DefaultTTLSeconds,
		E2EE:       e2eeQuery,
		ClientIP:   clientIP,
	}
	if qk := r.URL.Query().Get("kind"); qk == "img" {
		opts.Kind = store.KindImg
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
	var lastIPCheckedBytes int64
	bufPtr := relayIOBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer relayIOBufPool.Put(bufPtr)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeBatchTooLarge,
					fmt.Sprintf("上传总大小超过上限 (%d MB)", pol.MaxBatchMB),
					"请分批上传或移除超大文件后重试",
					map[string]any{"max_batch_mb": pol.MaxBatchMB, "max_batch_bytes": maxBatchSize})
				return
			}
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidMultipart, "解析上传数据流失败",
				"请检查网络连接或重新选择文件上传", nil)
			return
		}

		formName := part.FormName()
		fileName := part.FileName()

		// Regular form field
		if fileName == "" && formName != "file" && formName != "files" && formName != "images" && formName != "images[]" {
			limitBytes := int64(4096)
			if formName == "e2ee_meta" {
				limitBytes = store.MaxE2EEMetaBytes + 1024
			}
			valBytes, _ := io.ReadAll(io.LimitReader(part, limitBytes))
			_ = part.Close()
			val := strings.TrimSpace(string(valBytes))
			switch formName {
			case "kind":
				if val == "img" {
					opts.Kind = store.KindImg
				} else if val == "pan" {
					opts.Kind = store.KindPan
				}
			case "title":
				if len(val) > 120 {
					val = val[:120]
				}
				opts.Title = val
			case "ttl":
				if v, err := strconv.Atoi(val); err == nil {
					opts.TTLSeconds = v
				}
			case "max_downloads":
				if v, err := strconv.Atoi(val); err == nil {
					opts.MaxDownloads = v
				}
			case "burn":
				opts.BurnAfterRead = val == "1" || strings.EqualFold(val, "true") || val == "on"
			case "e2ee":
				opts.E2EE = val == "1" || strings.EqualFold(val, "true") || val == "on"
			case "e2ee_meta":
				if len(val) > store.MaxE2EEMetaBytes {
					writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "端到端加密元数据超出大小上限", "", nil)
					return
				}
				opts.E2EEMeta = val
			case "password":
				if len(val) > 64 {
					writeAPIError(w, http.StatusBadRequest, ErrCodePasswordTooLong, "访问密码长度不能超过 64 位",
						"请设置 4~64 位以内的访问密码", map[string]any{"max_length": 64})
					return
				}
				opts.Password = val
			}
			continue
		}

		// File part
		maxCount := maxFilesPerBatch
		maxSingle := maxFileSize
		maxSingleMB := pol.MaxFileMB
		singleErrCode := ErrCodeFileTooLarge
		if opts.Kind == store.KindImg {
			maxCount = maxImagesPerBatch
			maxSingle = maxImageSize
			maxSingleMB = pol.MaxImageMB
			singleErrCode = ErrCodeImageTooLarge
		}
		maxSingleAllowed := maxSingle
		maxBatchAllowed := maxBatchSize
		if opts.E2EE {
			ov := store.E2EECipherOverheadForFile(maxSingle)
			maxSingleAllowed += ov
			maxBatchAllowed += ov * int64(maxCount)
		}
		if len(staged) >= maxCount {
			_ = part.Close()
			writeAPIError(w, http.StatusBadRequest, ErrCodeTooManyFiles,
				fmt.Sprintf("单次最多支持上传 %d 个文件", maxCount),
				"请减少单批文件数量或先打包为单个 ZIP 文件后上传",
				map[string]any{"max_files": maxCount, "kind": string(opts.Kind)})
			return
		}

		tmpFile, err := s.store.NewTempFile()
		if err != nil {
			_ = part.Close()
			writeAPIError(w, http.StatusInternalServerError, ErrCodeStorageError, "创建服务端暂存区失败", "", nil)
			return
		}
		tmpPath := tmpFile.Name()
		tmpWriter := bufio.NewWriterSize(tmpFile, relayStreamIOBufSize)

		hasher := sha256.New()
		var fileSize int64
		var sniffBuf [512]byte
		sniffN := 0

		for {
			n, rErr := part.Read(buf)
			if n > 0 {
				if sniffN < len(sniffBuf) {
					copied := copy(sniffBuf[sniffN:], buf[:n])
					sniffN += copied
				}
				fileSize += int64(n)
				totalBytes += int64(n)

				if fileSize > maxSingleAllowed {
					_ = tmpFile.Close()
					_ = os.Remove(tmpPath)
					_ = part.Close()
					writeAPIError(w, http.StatusRequestEntityTooLarge, singleErrCode,
						fmt.Sprintf("单个文件不能超过 %d MB (%s)", maxSingleMB, fileName),
						"请压缩文件或改用 /p2p 局域网飞传直连传输",
						map[string]any{"max_single_mb": maxSingleMB, "max_single_bytes": maxSingle, "filename": fileName})
					return
				}
				if totalBytes > maxBatchAllowed {
					_ = tmpFile.Close()
					_ = os.Remove(tmpPath)
					_ = part.Close()
					writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeBatchTooLarge,
						fmt.Sprintf("单次上传总大小不能超过 %d MB", pol.MaxBatchMB),
						"请拆分为多个批次分别上传",
						map[string]any{"max_batch_mb": pol.MaxBatchMB, "max_batch_bytes": maxBatchSize})
					return
				}
				if lastIPCheckedBytes == 0 || totalBytes-lastIPCheckedBytes >= ipQuotaCheckStrideBytes {
					if ipErr := s.store.CheckIPCreateWithBytes(clientIP, totalBytes); ipErr != nil {
						_ = tmpFile.Close()
						_ = os.Remove(tmpPath)
						_ = part.Close()
						s.logRelayError(r, audit.ActionRelayCreate, "upload", ipErr)
						writeStoreErr(w, ipErr)
						return
					}
					lastIPCheckedBytes = totalBytes
				}

				if _, wErr := tmpWriter.Write(buf[:n]); wErr != nil {
					_ = tmpFile.Close()
					_ = os.Remove(tmpPath)
					_ = part.Close()
					writeAPIError(w, http.StatusInternalServerError, ErrCodeStorageError, "写入暂存区失败", "", nil)
					return
				}
				hasher.Write(buf[:n])
			}
			if errors.Is(rErr, io.EOF) {
				break
			}
			if rErr != nil {
				_ = tmpFile.Close()
				_ = os.Remove(tmpPath)
				_ = part.Close()
				var maxErr *http.MaxBytesError
				if errors.As(rErr, &maxErr) {
					writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeBatchTooLarge,
						fmt.Sprintf("上传总大小超过上限 (%d MB)", pol.MaxBatchMB),
						"请拆分为多个批次分别上传",
						map[string]any{"max_batch_mb": pol.MaxBatchMB, "max_batch_bytes": maxBatchSize})
					return
				}
				writeAPIError(w, http.StatusBadRequest, ErrCodeUploadInterrupted, "文件传输中断",
					"请检查网络稳定性后重新上传", nil)
				return
			}
		}
		if totalBytes > lastIPCheckedBytes {
			if ipErr := s.store.CheckIPCreateWithBytes(clientIP, totalBytes); ipErr != nil {
				_ = tmpFile.Close()
				_ = os.Remove(tmpPath)
				_ = part.Close()
				s.logRelayError(r, audit.ActionRelayCreate, "upload", ipErr)
				writeStoreErr(w, ipErr)
				return
			}
			lastIPCheckedBytes = totalBytes
		}
		if fErr := tmpWriter.Flush(); fErr != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			_ = part.Close()
			writeAPIError(w, http.StatusInternalServerError, ErrCodeStorageError, "写入暂存区失败", "", nil)
			return
		}
		_ = tmpFile.Close()
		_ = part.Close()

		if fileSize == 0 {
			_ = os.Remove(tmpPath)
			writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyFile, "不支持上传 0 字节的空文件",
				"请移除 0 字节空文件后重新提交", map[string]any{"filename": fileName})
			return
		}

		detectedMime := detectMime(fileName, part.Header.Get("Content-Type"), sniffBuf[:sniffN])
		if opts.E2EE {
			detectedMime = "application/octet-stream"
		}
		if opts.Kind == store.KindImg && !opts.E2EE && !strings.HasPrefix(detectedMime, "image/") {
			_ = os.Remove(tmpPath)
			writeAPIError(w, http.StatusBadRequest, ErrCodeUnsupportedMediaType,
				fmt.Sprintf("图片中转站仅允许上传图片格式 (%s 为 %s)", fileName, detectedMime),
				"非图片文件请切换至 /pan 小文件中转站上传",
				map[string]any{"filename": fileName, "detected_mime": detectedMime, "allowed_prefix": "image/"})
			return
		}

		staged = append(staged, store.IncomingFile{
			Name:     fileName,
			MimeType: detectedMime,
			TempPath: tmpPath,
			Size:     fileSize,
			SHA256:   hex.EncodeToString(hasher.Sum(nil)),
		})
	}

	// Re-validate image MIME types & limits if kind="img" field arrived AFTER file parts in multipart stream.
	if opts.Kind == store.KindImg {
		if len(staged) > maxImagesPerBatch {
			writeAPIError(w, http.StatusBadRequest, ErrCodeTooManyFiles,
				fmt.Sprintf("单次最多上传 %d 张图片", maxImagesPerBatch),
				"请减少单批图片张数后重试", map[string]any{"max_files": maxImagesPerBatch, "kind": "img"})
			return
		}
		maxImgAllowed := maxImageSize
		if opts.E2EE {
			maxImgAllowed += store.E2EECipherOverheadForFile(maxImageSize)
		}
		for i := range staged {
			if opts.E2EE {
				staged[i].MimeType = "application/octet-stream"
			}
			f := staged[i]
			if f.Size > maxImgAllowed {
				writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeImageTooLarge,
					fmt.Sprintf("单张图片不能超过 %d MB (%s)", pol.MaxImageMB, f.Name),
					"请压缩图片或改用 /pan 通用文件中转站上传",
					map[string]any{"max_single_mb": pol.MaxImageMB, "max_single_bytes": maxImageSize, "filename": f.Name, "actual_bytes": f.Size})
				return
			}
			if !opts.E2EE && !strings.HasPrefix(f.MimeType, "image/") {
				writeAPIError(w, http.StatusBadRequest, ErrCodeUnsupportedMediaType,
					fmt.Sprintf("图片中转站仅支持上传图片格式文件 (%s 为 %s)", f.Name, f.MimeType),
					"非图片文件请切换至 /pan 小文件中转站上传",
					map[string]any{"filename": f.Name, "detected_mime": f.MimeType})
				return
			}
		}
	}

	if len(staged) == 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "请至少选择一个需要中转的文件",
			"请在表单 files 字段中添加至少 1 个非空文件", nil)
		return
	}

	view, manageTok, err := s.store.CreateFilesItemWithContext(r.Context(), opts, staged)
	if err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "", err)
		writeStoreErr(w, err)
		return
	}

	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayCreate, audit.ActorPublic, view.Code, audit.StatusSuccess,
		fmt.Sprintf("kind=%s, files=%d, size=%d, ttl=%d, burn=%t, has_password=%t, e2ee=%t",
			string(view.Kind), view.FileCount, view.TotalSize, view.TTLSeconds, view.BurnAfterRead, view.HasPassword, view.E2EE))

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":           true,
		"item":         view,
		"manage_token": manageTok,
	})
}

type textCreateReq struct {
	Content      string `json:"content"`
	Title        string `json:"title"`
	TTL          int    `json:"ttl"`
	MaxDownloads int    `json:"max_downloads"`
	Burn         bool   `json:"burn"`
	Password     string `json:"password"`
	E2EE         bool   `json:"e2ee"`
	E2EEMeta     string `json:"e2ee_meta"`
}

func (s *Server) handleCreateText(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.AllowUpload {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeMaintenanceMode, errMaintenanceUploadDisabled,
			"已有 4 位提取码仍可正常提取与下载", nil)
		return
	}

	clientIP := admin.ClientIP(r)
	if err := s.store.CheckIPCreateAllowed(clientIP); err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "text", err)
		writeStoreErr(w, err)
		return
	}

	maxTextBytes := pol.MaxTextKB * 1024
	maxBodyBytes := (maxTextBytes*4)/3 + store.MaxE2EEMetaBytes + 64*1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var req textCreateReq
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeTextTooLarge,
					fmt.Sprintf("文本大小超过上限 (%d KB)", pol.MaxTextKB),
					"超长日志或大文本请保存为文件后通过 /pan 文件中转站上传",
					map[string]any{"max_text_kb": pol.MaxTextKB, "max_text_bytes": maxTextBytes})
				return
			}
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "JSON 格式解析失败",
				"请确认请求体为合法的 UTF-8 JSON 对象", nil)
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeTextTooLarge,
					fmt.Sprintf("文本大小超过上限 (%d KB)", pol.MaxTextKB),
					"超长日志或大文本请保存为文件后通过 /pan 文件中转站上传",
					map[string]any{"max_text_kb": pol.MaxTextKB, "max_text_bytes": maxTextBytes})
				return
			}
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidForm, "表单解析失败", "", nil)
			return
		}
		req.Content = r.FormValue("content")
		req.Title = r.FormValue("title")
		req.TTL, _ = strconv.Atoi(r.FormValue("ttl"))
		req.MaxDownloads, _ = strconv.Atoi(r.FormValue("max_downloads"))
		burnVal := r.FormValue("burn")
		req.Burn = burnVal == "1" || strings.EqualFold(burnVal, "true") || burnVal == "on"
		e2eeVal := r.FormValue("e2ee")
		req.E2EE = e2eeVal == "1" || strings.EqualFold(e2eeVal, "true") || e2eeVal == "on"
		req.E2EEMeta = r.FormValue("e2ee_meta")
		req.Password = r.FormValue("password")
	}

	if len(req.Content) == 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeEmptyContent, "文本内容不能为空",
			"请输入需要暂存的纯文本、代码或配置内容", nil)
		return
	}
	allowedTextBytes := maxTextBytes
	if req.E2EE {
		allowedTextBytes = (maxTextBytes*4)/3 + 1024
	}
	if int64(len(req.Content)) > allowedTextBytes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeTextTooLarge,
			fmt.Sprintf("文本长度不能超过 %d KB（当前 %.1f KB）", pol.MaxTextKB, float64(len(req.Content))/1024.0),
			"超长文本请保存为 .txt/.log 文件后通过 /pan 文件中转站上传",
			map[string]any{"max_text_kb": pol.MaxTextKB, "max_text_bytes": maxTextBytes, "actual_bytes": len(req.Content)})
		return
	}
	if len(req.E2EEMeta) > store.MaxE2EEMetaBytes {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "端到端加密元数据超出大小上限", "", nil)
		return
	}
	if len(req.Password) > 64 {
		writeAPIError(w, http.StatusBadRequest, ErrCodePasswordTooLong, "访问密码长度不能超过 64 位",
			"请设置 4~64 位以内的访问密码", map[string]any{"max_length": 64})
		return
	}

	view, manageTok, err := s.store.CreateTextItemWithContext(r.Context(), store.CreateOptions{
		Kind:          store.KindTxt,
		Title:         req.Title,
		TTLSeconds:    req.TTL,
		MaxDownloads:  req.MaxDownloads,
		BurnAfterRead: req.Burn,
		Password:      req.Password,
		E2EE:          req.E2EE,
		E2EEMeta:      req.E2EEMeta,
		ClientIP:      clientIP,
	}, []byte(req.Content))
	if err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "", err)
		writeStoreErr(w, err)
		return
	}

	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayCreate, audit.ActorPublic, view.Code, audit.StatusSuccess,
		fmt.Sprintf("kind=txt, size=%d, ttl=%d, burn=%t, has_password=%t, e2ee=%t",
			view.TotalSize, view.TTLSeconds, view.BurnAfterRead, view.HasPassword, view.E2EE))

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":           true,
		"item":         view,
		"manage_token": manageTok,
	})
}

func normalizeRequestPinCode(raw string) (string, bool) {
	return store.ValidatePinCode(raw)
}

func (s *Server) checkExtractAllowed(w http.ResponseWriter, r *http.Request, target, action string) (string, bool) {
	clientIP := admin.ClientIP(r)
	if err := s.store.CheckIPExtractAllowed(clientIP); err != nil {
		s.store.RecordIPExtractFailure(clientIP)
		s.logRelayError(r, action, target, err)
		writeStoreErr(w, err)
		return clientIP, false
	}
	return clientIP, true
}

func (s *Server) recordExtractFailureIfApplicable(clientIP string, err error) {
	if store.IsExtractBruteForceFailure(err) {
		s.store.RecordIPExtractFailure(clientIP)
	}
}

func (s *Server) handlePeek(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeRequestPinCode(r.PathValue("code"))
	if !ok {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）",
			"请核对提取码格式或直接粘贴完整分享链接", nil)
		return
	}
	clientIP, allowed := s.checkExtractAllowed(w, r, code, audit.ActionRelayExtract)
	if !allowed {
		return
	}
	view, err := s.store.Peek(code, extractToken(r))
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"item": view,
	})
}

type authBody struct {
	Password string `json:"password"`
	Token    string `json:"token"`
}

func readAuthBody(r *http.Request) authBody {
	var b authBody
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&b)
	}
	if b.Token == "" {
		b.Token = extractToken(r)
	}
	return b
}

func (s *Server) handleExtract(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeRequestPinCode(r.PathValue("code"))
	if !ok {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "请输入有效的提取码（4 位数字、6 位数字或 6 位字母数字）",
			"请核对提取码格式或直接粘贴完整分享链接", nil)
		return
	}
	clientIP, allowed := s.checkExtractAllowed(w, r, code, audit.ActionRelayExtract)
	if !allowed {
		return
	}
	auth := readAuthBody(r)
	kind, err := s.store.KindOf(code, auth.Token)
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayExtract, code, err)
		writeStoreErr(w, err)
		return
	}

	switch kind {
	case store.KindTxt:
		view, raw, err := s.store.ExtractTextWithContext(r.Context(), code, auth.Password, auth.Token)
		if err != nil {
			s.recordExtractFailureIfApplicable(clientIP, err)
			s.logRelayError(r, audit.ActionRelayExtract, code, err)
			writeStoreErr(w, err)
			return
		}
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayExtract, audit.ActorPublic, code, audit.StatusSuccess,
			fmt.Sprintf("kind=txt, download_count=%d, burned_now=%t", view.DownloadCount, view.BurnedNow))
		if view.BurnedNow {
			s.logAudit(r, audit.CategoryRelay, audit.ActionRelayBurn, audit.ActorPublic, code, audit.StatusSuccess, "kind=txt, reason=burn_after_read_or_max_downloads")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"item":    view,
			"content": string(raw),
		})
	case store.KindImg:
		view, tok, err := s.store.ExtractImages(code, auth.Password, auth.Token)
		if err != nil {
			s.recordExtractFailureIfApplicable(clientIP, err)
			s.logRelayError(r, audit.ActionRelayExtract, code, err)
			writeStoreErr(w, err)
			return
		}
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayExtract, audit.ActorPublic, code, audit.StatusSuccess,
			fmt.Sprintf("kind=img, download_count=%d, burned_now=%t", view.DownloadCount, view.BurnedNow))
		if view.BurnedNow {
			s.logAudit(r, audit.CategoryRelay, audit.ActionRelayBurn, audit.ActorPublic, code, audit.StatusSuccess, "kind=img, reason=burn_after_read_or_max_downloads")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"item":  view,
			"token": tok,
		})
	case store.KindPan:
		view, tok, err := s.store.InspectFiles(code, auth.Password, auth.Token)
		if err != nil {
			s.recordExtractFailureIfApplicable(clientIP, err)
			s.logRelayError(r, audit.ActionRelayExtract, code, err)
			writeStoreErr(w, err)
			return
		}
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayExtract, audit.ActorPublic, code, audit.StatusSuccess,
			fmt.Sprintf("kind=pan, files=%d, download_count=%d", view.FileCount, view.DownloadCount))
		if view.BurnedNow {
			s.logAudit(r, audit.CategoryRelay, audit.ActionRelayBurn, audit.ActorPublic, code, audit.StatusSuccess, "kind=pan, reason=burn_after_read_or_max_downloads")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"item":  view,
			"token": tok,
		})
	default:
		writeStoreErr(w, store.ErrNotFound)
	}
}

func (s *Server) handleDownloadSingle(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeRequestPinCode(r.PathValue("code"))
	fileID := r.PathValue("fileID")
	if !ok {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "请输入有效的提取码", "", nil)
		return
	}
	if fileID == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "缺少文件编号 fileID", "", nil)
		return
	}
	clientIP, allowed := s.checkExtractAllowed(w, r, code, audit.ActionRelayDownload)
	if !allowed {
		return
	}
	token := extractToken(r)
	password := r.URL.Query().Get("password")
	inline := r.URL.Query().Get("inline") == "1"

	kind, err := s.store.KindOf(code, token)
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayDownload, code, err)
		writeStoreErr(w, err)
		return
	}

	// For pan, downloading a file consumes 1 download count; for img, ExtractImages already counted gallery opening.
	countDL := kind == store.KindPan && !inline

	view, entry, rc, release, err := s.store.OpenFileStream(r.Context(), code, fileID, password, token, countDL)
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayDownload, code, err)
		writeStoreErr(w, err)
		return
	}
	defer release()
	defer rc.Close()

	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayDownload, audit.ActorPublic, code, audit.StatusSuccess,
		fmt.Sprintf("kind=%s, file_id=%s, size=%d, counted=%t", string(kind), fileID, entry.Size, countDL))
	if view.BurnedNow {
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayBurn, audit.ActorPublic, code, audit.StatusSuccess,
			fmt.Sprintf("kind=%s, file_id=%s, reason=burn_after_read_or_max_downloads", string(kind), fileID))
	}

	contentType := entry.MimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	dispType := "attachment"
	if inline && strings.HasPrefix(contentType, "image/") {
		dispType = "inline"
		if strings.Contains(contentType, "svg") {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		}
	}
	w.Header().Set("Content-Disposition", formatContentDisposition(dispType, entry.Name))

	if u, ok := rc.(interface{ OSFile() *os.File }); ok && u.OSFile() != nil {
		http.ServeContent(w, r, entry.Name, time.Now(), u.OSFile())
		return
	}
	if rs, ok := rc.(io.ReadSeeker); ok {
		http.ServeContent(w, r, entry.Name, time.Now(), rs)
		return
	}

	if entry.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(entry.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		bufPtr := relayIOBufPool.Get().(*[]byte)
		defer relayIOBufPool.Put(bufPtr)
		_, _ = io.CopyBuffer(w, rc, *bufPtr)
	}
}

func (s *Server) handleDownloadZIP(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeRequestPinCode(r.PathValue("code"))
	if !ok {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "提取码格式无效（支持 4 位或 6 位提取码）", "", nil)
		return
	}
	clientIP, allowed := s.checkExtractAllowed(w, r, code, audit.ActionRelayDownload)
	if !allowed {
		return
	}
	token := extractToken(r)
	password := r.URL.Query().Get("password")
	selectedParam := strings.TrimSpace(r.URL.Query().Get("files"))

	var wantSet map[string]bool
	if selectedParam != "" {
		wantSet = make(map[string]bool)
		for _, part := range strings.Split(selectedParam, ",") {
			id := strings.TrimSpace(part)
			if id != "" {
				wantSet[id] = true
			}
		}
		if len(wantSet) == 0 {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "请至少勾选 1 个需要打包下载的文件", "", nil)
			return
		}
		// Pre-verify file IDs without consuming burn/download quota on invalid IDs.
		inspected, _, err := s.store.InspectFiles(code, password, token)
		if err != nil {
			s.recordExtractFailureIfApplicable(clientIP, err)
			s.logRelayError(r, audit.ActionRelayDownload, code, err)
			writeStoreErr(w, err)
			return
		}
		matched := 0
		for _, f := range inspected.Files {
			if wantSet[f.ID] {
				matched++
			}
		}
		if matched == 0 {
			writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "未找到所勾选的文件编号", "", nil)
			return
		}
	}

	kind, err := s.store.KindOf(code, token)
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayDownload, code, err)
		writeStoreErr(w, err)
		return
	}
	countDL := kind == store.KindPan

	view, files, release, err := s.store.AcquireFiles(code, "", password, token, countDL)
	if err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayDownload, code, err)
		writeStoreErr(w, err)
		return
	}
	defer release()

	if len(wantSet) > 0 {
		filtered := make([]store.ResolvedFile, 0, len(wantSet))
		for _, rf := range files {
			if wantSet[rf.Entry.ID] {
				filtered = append(filtered, rf)
			}
		}
		files = filtered
	}

	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayDownload, audit.ActorPublic, code, audit.StatusSuccess,
		fmt.Sprintf("kind=%s, files=%d, zip=true, counted=%t", string(kind), len(files), countDL))
	if view.BurnedNow {
		s.logAudit(r, audit.CategoryRelay, audit.ActionRelayBurn, audit.ActorPublic, code, audit.StatusSuccess,
			fmt.Sprintf("kind=%s, zip=true, reason=burn_after_read_or_max_downloads", string(kind)))
	}

	zipName := fmt.Sprintf("DropRelay_%s.zip", code)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", formatContentDisposition("attachment", zipName))

	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		fw := fastFlateWriterPool.Get().(*flate.Writer)
		fw.Reset(out)
		return &pooledFlateWriter{fw: fw}, nil
	})
	defer zw.Close()

	bufPtr := relayIOBufPool.Get().(*[]byte)
	copyBuf := *bufPtr
	defer relayIOBufPool.Put(bufPtr)

	usedNames := make(map[string]int)
	for _, rf := range files {
		entryName := uniqueZipName(rf.Entry.Name, usedNames)
		method := zip.Deflate
		if view.E2EE || isAlreadyCompressed(entryName, rf.Entry.MimeType) {
			method = zip.Store
		}
		fh := &zip.FileHeader{
			Name:     entryName,
			Method:   method,
			Modified: time.Now(),
		}
		fw, err := zw.CreateHeader(fh)
		if err != nil {
			return
		}
		src, err := rf.Open(r.Context())
		if err != nil {
			continue
		}
		_, _ = io.CopyBuffer(fw, src, copyBuf)
		_ = src.Close()
	}
}

func (s *Server) handleDestroy(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeRequestPinCode(r.PathValue("code"))
	if !ok {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidPinCode, "请输入有效的提取码", "", nil)
		return
	}
	clientIP, allowed := s.checkExtractAllowed(w, r, code, audit.ActionRelayDestroy)
	if !allowed {
		return
	}
	auth := readAuthBody(r)
	if err := s.store.Destroy(code, auth.Password, auth.Token); err != nil {
		s.recordExtractFailureIfApplicable(clientIP, err)
		s.logRelayError(r, audit.ActionRelayDestroy, code, err)
		writeStoreErr(w, err)
		return
	}
	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayDestroy, audit.ActorPublic, code, audit.StatusSuccess, "manual_destroy=true")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "云端数据已完成零覆写并彻底物理销毁",
	})
}

func detectMime(fileName, headerCT string, sniff []byte) string {
	return store.DetectMime(fileName, headerCT, sniff)
}

func formatContentDisposition(dispType, filename string) string {
	escaped := url.PathEscape(filename)
	asciiFallback := strings.Map(func(r rune) rune {
		if r >= 32 && r <= 126 && r != '"' && r != '\\' {
			return r
		}
		return '_'
	}, filename)
	if asciiFallback == "" {
		asciiFallback = "download"
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, dispType, asciiFallback, escaped)
}

func uniqueZipName(name string, seen map[string]int) string {
	key := strings.ToLower(name)
	count := seen[key]
	seen[key] = count + 1
	if count == 0 {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return fmt.Sprintf("%s (%d)%s", base, count+1, ext)
}

func isAlreadyCompressed(name, mimeType string) bool {
	if strings.HasPrefix(mimeType, "image/") && !strings.Contains(mimeType, "bmp") && !strings.Contains(mimeType, "svg") {
		return true
	}
	if strings.HasPrefix(mimeType, "video/") || strings.HasPrefix(mimeType, "audio/") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".drvault", ".zip", ".gz", ".tgz", ".bz2", ".xz", ".zst", ".lz4", ".br", ".7z", ".rar",
		".apk", ".ipa", ".jar", ".whl", ".nupkg", ".deb", ".rpm", ".iso", ".dmg", ".img",
		".docx", ".xlsx", ".pptx", ".pdf", ".woff", ".woff2",
		".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".heic",
		".mp4", ".mkv", ".mov", ".avi", ".webm", ".ts", ".m4v",
		".mp3", ".flac", ".m4a", ".aac", ".ogg", ".opus":
		return true
	}
	return false
}
