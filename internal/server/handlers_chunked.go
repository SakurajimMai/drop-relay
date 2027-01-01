package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"vitoolbox/internal/admin"
	"vitoolbox/internal/audit"
	"vitoolbox/internal/store"
)

type chunkedInitReq struct {
	Kind         string                  `json:"kind"`
	Title        string                  `json:"title"`
	TTL          int                     `json:"ttl"`
	MaxDownloads int                     `json:"max_downloads"`
	Burn         bool                    `json:"burn"`
	Password     string                  `json:"password"`
	E2EE         bool                    `json:"e2ee"`
	E2EEMeta     string                  `json:"e2ee_meta"`
	Files        []store.ChunkedFileDecl `json:"files"`
}

func extractUploadToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get("X-Upload-Token")); tok != "" {
		return tok
	}
	return strings.TrimSpace(r.URL.Query().Get("upload_token"))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// POST /api/upload/init
// Initializes a chunked resumable upload session after pre-validating file sizes, counts, per-IP quotas,
// and node storage watermarks so multi-GB uploads fail fast before transferring bytes if over quota.
func (s *Server) handleChunkedUploadInit(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.AllowUpload {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeMaintenanceMode, errMaintenanceUploadDisabled,
			"已有 4 位提取码仍可正常提取与下载", nil)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 512*1024)
	var req chunkedInitReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, "解析分片上传初始化参数失败",
			"请确认请求体为合法 JSON 对象并包含 files 数组", nil)
		return
	}

	kind := store.KindPan
	if strings.EqualFold(strings.TrimSpace(req.Kind), "img") || strings.EqualFold(r.URL.Query().Get("kind"), "img") {
		kind = store.KindImg
	}

	clientIP := admin.ClientIP(r)
	opts := store.CreateOptions{
		Kind:          kind,
		Title:         strings.TrimSpace(req.Title),
		TTLSeconds:    req.TTL,
		MaxDownloads:  req.MaxDownloads,
		BurnAfterRead: req.Burn,
		Password:      strings.TrimSpace(req.Password),
		E2EE:          req.E2EE,
		E2EEMeta:      strings.TrimSpace(req.E2EEMeta),
		ClientIP:      clientIP,
	}

	view, err := s.store.InitChunkedUpload(opts, req.Files)
	if err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "chunked_init", err)
		writeStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":             true,
		"upload_id":      view.UploadID,
		"upload_token":   view.UploadToken,
		"chunk_size":     view.ChunkSize,
		"total_size":     view.TotalSize,
		"received_bytes": view.ReceivedBytes,
		"expires_at":     view.ExpiresAt,
		"files":          view.Files,
		"session":        view,
	})
}

// GET /api/upload/{uploadID}
// Queries exact per-file byte offsets saved on disk so weak-network retries or page reloads resume cleanly.
func (s *Server) handleChunkedUploadStatus(w http.ResponseWriter, r *http.Request) {
	uploadID := strings.TrimSpace(r.PathValue("uploadID"))
	tok := extractUploadToken(r)
	view, err := s.store.GetChunkedUploadStatus(uploadID, tok)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"upload_id":      view.UploadID,
		"chunk_size":     view.ChunkSize,
		"total_size":     view.TotalSize,
		"received_bytes": view.ReceivedBytes,
		"complete":       view.Complete,
		"committed":      view.Committed,
		"expires_at":     view.ExpiresAt,
		"files":          view.Files,
		"session":        view,
	})
}

// POST|PATCH /api/upload/{uploadID}/chunk?file={idx}&offset={bytes}
// Streams one binary chunk directly to staging disk and advances the file's incremental SHA-256 state.
func (s *Server) handleChunkedUploadChunk(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.AllowUpload {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeMaintenanceMode, errMaintenanceUploadDisabled,
			"已有 4 位提取码仍可正常提取与下载", nil)
		return
	}

	uploadID := strings.TrimSpace(r.PathValue("uploadID"))
	tok := extractUploadToken(r)

	fileRaw := firstNonEmpty(r.URL.Query().Get("file"), r.Header.Get("X-Upload-File-Index"), "0")
	fileIndex, err := strconv.Atoi(fileRaw)
	if err != nil || fileIndex < 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "分片文件索引参数 file 无效",
			"请传入非负整数文件索引 file (如 0, 1, ...)", nil)
		return
	}

	offsetRaw := firstNonEmpty(r.URL.Query().Get("offset"), r.Header.Get("X-Upload-Offset"))
	if offsetRaw == "" {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "缺少分片字节偏移参数 offset",
			"请在查询参数 offset 或请求头 X-Upload-Offset 中传入当前分片的起始字节偏移量", nil)
		return
	}
	offset, err := strconv.ParseInt(offsetRaw, 10, 64)
	if err != nil || offset < 0 {
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidParameter, "分片字节偏移参数 offset 无效",
			"offset 必须为大于等于 0 的整数字节数", nil)
		return
	}

	if r.ContentLength > store.MaxUploadChunkSize {
		writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeUploadChunkTooLarge,
			fmt.Sprintf("单个分片大小超过上限 (%d MB)", store.MaxUploadChunkSize/(1024*1024)),
			"请按服务端返回的 chunk_size (默认 8 MB) 切片上传",
			map[string]any{"max_chunk_bytes": store.MaxUploadChunkSize, "content_length": r.ContentLength})
		return
	}

	// Cap body to MaxUploadChunkSize + 1 KB so store.WriteUploadChunk detects oversized streams cleanly.
	r.Body = http.MaxBytesReader(w, r.Body, store.MaxUploadChunkSize+1024)
	chunkSHA256 := firstNonEmpty(r.Header.Get("X-Chunk-SHA256"), r.URL.Query().Get("sha256"))

	view, err := s.store.WriteUploadChunk(r.Context(), uploadID, tok, fileIndex, offset, r.Body, chunkSHA256)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, ErrCodeUploadChunkTooLarge,
				fmt.Sprintf("单个分片大小超过上限 (%d MB)", store.MaxUploadChunkSize/(1024*1024)),
				"请按服务端返回的 chunk_size (默认 8 MB) 切片上传",
				map[string]any{"max_chunk_bytes": store.MaxUploadChunkSize})
			return
		}
		writeStoreErr(w, err)
		return
	}

	var fileStatus store.ChunkedFileStatus
	if fileIndex >= 0 && fileIndex < len(view.Files) {
		fileStatus = view.Files[fileIndex]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                  true,
		"upload_id":           view.UploadID,
		"file_index":          fileIndex,
		"file_received_bytes": fileStatus.ReceivedBytes,
		"file_complete":       fileStatus.Complete,
		"received_bytes":      view.ReceivedBytes,
		"total_size":          view.TotalSize,
		"complete":            view.Complete,
		"expires_at":          view.ExpiresAt,
		"session":             view,
	})
}

// POST /api/upload/{uploadID}/complete
// Commits all verified files to the active storage backend and returns the 4-digit extraction PIN.
func (s *Server) handleChunkedUploadComplete(w http.ResponseWriter, r *http.Request) {
	pol := s.store.Policy()
	if !pol.AllowUpload {
		writeAPIError(w, http.StatusServiceUnavailable, ErrCodeMaintenanceMode, errMaintenanceUploadDisabled,
			"已有 4 位提取码仍可正常提取与下载", nil)
		return
	}

	uploadID := strings.TrimSpace(r.PathValue("uploadID"))
	tok := extractUploadToken(r)

	view, manageTok, err := s.store.CompleteChunkedUpload(r.Context(), uploadID, tok)
	if err != nil {
		s.logRelayError(r, audit.ActionRelayCreate, "chunked_complete:"+uploadID, err)
		writeStoreErr(w, err)
		return
	}

	s.logAudit(r, audit.CategoryRelay, audit.ActionRelayCreate, audit.ActorPublic, view.Code, audit.StatusSuccess,
		fmt.Sprintf("chunked=true, kind=%s, files=%d, size=%d, ttl=%d, burn=%t, has_password=%t, e2ee=%t",
			string(view.Kind), view.FileCount, view.TotalSize, view.TTLSeconds, view.BurnAfterRead, view.HasPassword, view.E2EE))

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":           true,
		"item":         view,
		"manage_token": manageTok,
	})
}

// DELETE /api/upload/{uploadID}
// Cancels an incomplete chunked upload session, zero-wipes temporary .part files, and frees quota immediately.
func (s *Server) handleChunkedUploadAbort(w http.ResponseWriter, r *http.Request) {
	uploadID := strings.TrimSpace(r.PathValue("uploadID"))
	tok := extractUploadToken(r)

	if err := s.store.AbortChunkedUpload(uploadID, tok); err != nil {
		writeStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "已取消分片上传并清理暂存数据",
	})
}
