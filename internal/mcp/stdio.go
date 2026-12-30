package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// StdioOptions configures the CLI -mcp-stdio local client proxy.
type StdioOptions struct {
	ServerURL  string
	Token      string
	HTTPClient *http.Client
}

// NormalizeEndpointURL converts a base URL (e.g. "http://127.0.0.1:8090") or full MCP endpoint
// into the canonical Streamable HTTP endpoint ("http://127.0.0.1:8090/mcp").
func NormalizeEndpointURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		u = "http://127.0.0.1:8090"
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	u = strings.TrimRight(u, "/")
	if strings.HasSuffix(u, "/mcp/sse") {
		return strings.TrimSuffix(u, "/sse")
	}
	if strings.HasSuffix(u, "/mcp") {
		return u
	}
	return u + "/mcp"
}

// RunStdioProxy runs an MCP stdio server over stdin/stdout, forwarding JSON-RPC calls to a running
// DropRelay HTTP instance so uploads receive live 4-digit codes & share links.
// All diagnostic logs go strictly to stderr; stdout only ever receives newline-delimited JSON-RPC frames.
func RunStdioProxy(ctx context.Context, opts StdioOptions, stdin io.Reader, stdout, stderr io.Writer) error {
	if stderr == nil {
		stderr = io.Discard
	}
	endpoint := NormalizeEndpointURL(opts.ServerURL)
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	token := strings.TrimSpace(opts.Token)

	var (
		sessionMu sync.Mutex
		sessionID string
		writeMu   sync.Mutex
	)

	writeFrame := func(payload any) error {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		// Ensure single-line JSON-RPC frame on stdout per MCP stdio specification.
		raw = bytes.ReplaceAll(raw, []byte("\n"), []byte(" "))
		raw = append(raw, '\n')
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = stdout.Write(raw)
		return err
	}

	defer func() {
		sessionMu.Lock()
		sid := sessionID
		sessionMu.Unlock()
		if sid == "" {
			return
		}
		delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(delCtx, http.MethodDelete, endpoint, nil)
		if err != nil {
			return
		}
		req.Header.Set(HeaderSessionID, sid)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if res, err := client.Do(req); err == nil {
			_ = res.Body.Close()
		}
	}()

	reader := bufio.NewReaderSize(stdin, 64*1024)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		line, readErr := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if err := handleStdioLine(ctx, client, endpoint, token, trimmed, &sessionMu, &sessionID, writeFrame, stderr); err != nil {
				_, _ = fmt.Fprintf(stderr, "[drop-relay-mcp-stdio] write error: %v\n", err)
				return err
			}
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			_, _ = fmt.Fprintf(stderr, "[drop-relay-mcp-stdio] stdin error: %v\n", readErr)
			return readErr
		}
	}
}

func handleStdioLine(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	token string,
	line []byte,
	sessionMu *sync.Mutex,
	sessionID *string,
	writeFrame func(any) error,
	stderr io.Writer,
) error {
	// Parse single request (or forward batch transparently).
	if line[0] != '[' {
		var req Request
		if err := json.Unmarshal(line, &req); err != nil {
			return writeFrame(newErrorResponse(nil, ErrCodeParseError, "无效的 JSON-RPC 消息: "+err.Error()))
		}

		// Local client-side transformation for relay_upload_file when local_path is provided.
		if req.Method == "tools/call" && !req.IsNotification() {
			transformedLine, earlyToolErr, err := maybeTransformLocalFileUpload(req, line)
			if err != nil {
				return writeFrame(newErrorResponse(req.ID, ErrCodeInvalidParams, err.Error()))
			}
			if earlyToolErr != nil {
				return writeFrame(newResultResponse(req.ID, earlyToolErr))
			}
			line = transformedLine
		}

		respBody, status, err := forwardToHTTPMCP(ctx, client, endpoint, token, line, sessionMu, sessionID)
		if err != nil {
			if req.IsNotification() {
				_, _ = fmt.Fprintf(stderr, "[drop-relay-mcp-stdio] upstream notification failed: %v\n", err)
				return nil
			}
			return writeFrame(newErrorResponse(req.ID, ErrCodeInternalError,
				fmt.Sprintf("连接 DropRelay MCP 服务端 (%s) 失败: %v", endpoint, err)))
		}

		if req.IsNotification() || status == http.StatusAccepted || len(bytes.TrimSpace(respBody)) == 0 {
			return nil
		}

		if status >= 400 {
			return writeFrame(httpFailureToRPCError(req.ID, status, respBody))
		}

		// Enrich tools/list in stdio mode so clients see local_path support on relay_upload_file.
		if req.Method == "tools/list" {
			var rpcResp Response
			if err := json.Unmarshal(respBody, &rpcResp); err == nil && rpcResp.Error == nil {
				return writeFrame(newResultResponse(req.ID, map[string]any{
					"tools": ToolsCatalog(true),
				}))
			}
		}

		var rawMsg json.RawMessage = bytes.TrimSpace(respBody)
		return writeFrame(rawMsg)
	}

	// Batch JSON-RPC forwarding.
	respBody, status, err := forwardToHTTPMCP(ctx, client, endpoint, token, line, sessionMu, sessionID)
	if err != nil {
		return writeFrame(newErrorResponse(nil, ErrCodeInternalError,
			fmt.Sprintf("连接 DropRelay MCP 服务端 (%s) 失败: %v", endpoint, err)))
	}
	if status == http.StatusAccepted || len(bytes.TrimSpace(respBody)) == 0 {
		return nil
	}
	if status >= 400 {
		return writeFrame(httpFailureToRPCError(nil, status, respBody))
	}
	var rawMsg json.RawMessage = bytes.TrimSpace(respBody)
	return writeFrame(rawMsg)
}

func forwardToHTTPMCP(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	token string,
	payload []byte,
	sessionMu *sync.Mutex,
	sessionID *string,
) ([]byte, int, error) {
	doOnce := func(sid string) ([]byte, int, string, error) {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, 0, "", err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+token)
		}
		if sid != "" {
			httpReq.Header.Set(HeaderSessionID, sid)
		}

		res, err := client.Do(httpReq)
		if err != nil {
			return nil, 0, "", err
		}
		defer res.Body.Close()
		body, readErr := io.ReadAll(res.Body)
		if readErr != nil {
			return nil, res.StatusCode, "", readErr
		}
		return body, res.StatusCode, strings.TrimSpace(res.Header.Get(HeaderSessionID)), nil
	}

	sessionMu.Lock()
	curSID := *sessionID
	sessionMu.Unlock()

	body, status, respSID, err := doOnce(curSID)
	if err != nil {
		return nil, 0, err
	}

	// If the remote server restarted and no longer recognizes curSID (404), clear curSID and retry statelessly once.
	if status == http.StatusNotFound && curSID != "" {
		sessionMu.Lock()
		if *sessionID == curSID {
			*sessionID = ""
		}
		sessionMu.Unlock()
		body, status, respSID, err = doOnce("")
		if err != nil {
			return nil, 0, err
		}
	}

	if respSID != "" {
		sessionMu.Lock()
		*sessionID = respSID
		sessionMu.Unlock()
	}
	return body, status, nil
}

func httpFailureToRPCError(id *json.RawMessage, status int, body []byte) Response {
	// If the body is already a JSON-RPC error response, return it with the matching ID.
	var rpcResp Response
	if err := json.Unmarshal(body, &rpcResp); err == nil && rpcResp.Error != nil {
		if id != nil && len(*id) > 0 {
			rpcResp.ID = *id
		}
		return rpcResp
	}

	var apiErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != "" {
		return newErrorResponse(id, ErrCodeInternalError, fmt.Sprintf("HTTP %d: %s", status, apiErr.Error))
	}
	return newErrorResponse(id, ErrCodeInternalError, fmt.Sprintf("MCP 服务端返回 HTTP %d", status))
}

func maybeTransformLocalFileUpload(req Request, originalLine []byte) ([]byte, *CallToolResult, error) {
	var callParams CallToolParams
	if err := json.Unmarshal(req.Params, &callParams); err != nil {
		return originalLine, nil, nil
	}
	if strings.TrimSpace(callParams.Name) != "relay_upload_file" || len(callParams.Arguments) == 0 {
		return originalLine, nil, nil
	}

	var argsMap map[string]any
	if err := json.Unmarshal(callParams.Arguments, &argsMap); err != nil {
		return originalLine, nil, nil
	}
	rawFiles, ok := argsMap["files"].([]any)
	if !ok || len(rawFiles) == 0 {
		return originalLine, nil, nil
	}

	changed := false
	for idx, entry := range rawFiles {
		fileObj, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		localPath := firstNonEmptyString(fileObj["local_path"], fileObj["file_path"], fileObj["path"])
		if localPath == "" {
			continue
		}

		info, err := os.Stat(localPath)
		if err != nil {
			return nil, toolErrorResult(fmt.Sprintf("读取本地文件失败 (%s): %v", localPath, err)), nil
		}
		if info.IsDir() {
			return nil, toolErrorResult(fmt.Sprintf("路径 %s 是目录而非文件，请指定具体文件路径", localPath)), nil
		}
		if info.Size() == 0 {
			return nil, toolErrorResult(fmt.Sprintf("不支持上传 0 字节的空文件 (%s)", localPath)), nil
		}

		rawBytes, err := os.ReadFile(localPath)
		if err != nil {
			return nil, toolErrorResult(fmt.Sprintf("读取本地文件内容失败 (%s): %v", localPath, err)), nil
		}

		filename, _ := fileObj["filename"].(string)
		if strings.TrimSpace(filename) == "" {
			filename = filepath.Base(localPath)
		}
		fileObj["filename"] = filename
		fileObj["content_base64"] = base64.StdEncoding.EncodeToString(rawBytes)
		delete(fileObj, "local_path")
		delete(fileObj, "file_path")
		delete(fileObj, "path")
		delete(fileObj, "text_content")
		rawFiles[idx] = fileObj
		changed = true
	}

	if !changed {
		return originalLine, nil, nil
	}

	argsMap["files"] = rawFiles
	newArgs, err := json.Marshal(argsMap)
	if err != nil {
		return nil, nil, err
	}
	callParams.Arguments = newArgs
	newParams, err := json.Marshal(callParams)
	if err != nil {
		return nil, nil, err
	}
	req.Params = newParams
	rebuilt, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	return rebuilt, nil, nil
}

func firstNonEmptyString(vals ...any) string {
	for _, v := range vals {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
