package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

const storageCopyBufSize = 512 * 1024

var storageCopyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, storageCopyBufSize)
		return &b
	},
}

// BackendType identifies one of the supported storage backends.
type BackendType string

const (
	BackendLocal BackendType = "local"
	BackendS3    BackendType = "s3"
	BackendR2    BackendType = "r2"
	BackendOSS   BackendType = "oss"
	BackendCOS   BackendType = "cos"
	BackendSFTP  BackendType = "sftp"
	SecretMask               = "********"
)

// ErrInvalidObjectKey is returned when an object key or prefix is empty or attempts path traversal.
var ErrInvalidObjectKey = errors.New("非法存储对象路径")

// ValidBackendTypes returns all supported storage backend types in canonical order.
func ValidBackendTypes() []BackendType {
	return []BackendType{
		BackendLocal,
		BackendS3,
		BackendR2,
		BackendOSS,
		BackendCOS,
		BackendSFTP,
	}
}

// StorageConfig defines configuration parameters across all supported storage backends.
type StorageConfig struct {
	Type            BackendType `json:"type"`
	LocalDir        string      `json:"local_dir,omitempty"`
	Endpoint        string      `json:"endpoint,omitempty"`
	Region          string      `json:"region,omitempty"`
	AccountID       string      `json:"account_id,omitempty"`
	Bucket          string      `json:"bucket,omitempty"`
	AccessKeyID     string      `json:"access_key_id,omitempty"`
	SecretAccessKey string      `json:"secret_access_key,omitempty"`
	KeyPrefix       string      `json:"key_prefix,omitempty"`
	UseSSL          bool        `json:"use_ssl"`
	ForcePathStyle  bool        `json:"force_path_style"`
	PublicBaseURL   string      `json:"public_base_url,omitempty"`
	SFTPHost        string      `json:"sftp_host,omitempty"`
	SFTPPort        int         `json:"sftp_port,omitempty"`
	SFTPUser        string      `json:"sftp_user,omitempty"`
	SFTPPassword    string      `json:"sftp_password,omitempty"`
	SFTPPrivateKey  string      `json:"sftp_private_key,omitempty"`
	SFTPBaseDir     string      `json:"sftp_base_dir,omitempty"`
}

// Masked returns a copy with non-empty SecretAccessKey, SFTPPassword, SFTPPrivateKey replaced by SecretMask ("********").
func (c StorageConfig) Masked() StorageConfig {
	out := c
	if out.SecretAccessKey != "" {
		out.SecretAccessKey = SecretMask
	}
	if out.SFTPPassword != "" {
		out.SFTPPassword = SecretMask
	}
	if out.SFTPPrivateKey != "" {
		out.SFTPPrivateKey = SecretMask
	}
	return out
}

// MergeSecretsFrom replaces SecretMask ("********") values with the real values from prev.
func (c StorageConfig) MergeSecretsFrom(prev StorageConfig) StorageConfig {
	out := c
	if out.SecretAccessKey == SecretMask {
		out.SecretAccessKey = prev.SecretAccessKey
	}
	if out.SFTPPassword == SecretMask {
		out.SFTPPassword = prev.SFTPPassword
	}
	if out.SFTPPrivateKey == SecretMask || strings.TrimSpace(out.SFTPPrivateKey) == SecretMask {
		out.SFTPPrivateKey = prev.SFTPPrivateKey
	}
	return out
}

// Validate checks required fields for c.Type and returns a clear Chinese error message if invalid.
func (c StorageConfig) Validate() error {
	switch c.Type {
	case BackendLocal:
		if strings.ContainsRune(c.LocalDir, '\x00') {
			return errors.New("本地存储目录路径包含非法字符")
		}
		return nil

	case BackendS3:
		if strings.TrimSpace(c.Endpoint) == "" {
			return errors.New("S3 存储必须填写 Endpoint 节点地址")
		}
		return c.validateObjectStorageCommon("S3")

	case BackendR2:
		if strings.TrimSpace(c.Endpoint) == "" && strings.TrimSpace(c.AccountID) == "" {
			return errors.New("Cloudflare R2 存储必须填写 Account ID 或自定义 Endpoint")
		}
		return c.validateObjectStorageCommon("Cloudflare R2")

	case BackendOSS:
		if strings.TrimSpace(c.Endpoint) == "" && strings.TrimSpace(c.Region) == "" {
			return errors.New("阿里云 OSS 存储必须填写 Region（如 oss-cn-hangzhou）或自定义 Endpoint")
		}
		return c.validateObjectStorageCommon("阿里云 OSS")

	case BackendCOS:
		if strings.TrimSpace(c.Endpoint) == "" && strings.TrimSpace(c.Region) == "" {
			return errors.New("腾讯云 COS 存储必须填写 Region（如 ap-guangzhou）或自定义 Endpoint")
		}
		return c.validateObjectStorageCommon("腾讯云 COS")

	case BackendSFTP:
		if strings.TrimSpace(c.SFTPHost) == "" {
			return errors.New("SFTP 服务器主机地址不能为空")
		}
		if c.SFTPPort < 0 || c.SFTPPort > 65535 {
			return errors.New("SFTP 端口号必须在 1 到 65535 之间")
		}
		if strings.TrimSpace(c.SFTPUser) == "" {
			return errors.New("SFTP 登录用户名不能为空")
		}
		hasPwd := c.SFTPPassword != "" && c.SFTPPassword != SecretMask
		trimmedKey := strings.TrimSpace(c.SFTPPrivateKey)
		hasKey := trimmedKey != "" && trimmedKey != SecretMask
		if !hasPwd && !hasKey {
			return errors.New("SFTP 认证凭据不能为空，请填写密码或有效的 SSH PEM 私钥")
		}
		if hasKey {
			if _, err := parseSSHPrivateKey(trimmedKey, c.SFTPPassword); err != nil {
				return fmt.Errorf("SFTP SSH 私钥格式无效: %w", err)
			}
		}
		if strings.ContainsRune(c.SFTPBaseDir, '\x00') {
			return errors.New("SFTP 远程目录路径包含非法字符")
		}
		return nil

	default:
		if c.Type == "" {
			return errors.New("存储引擎类型不能为空")
		}
		return fmt.Errorf("不支持的存储引擎类型: %s", c.Type)
	}
}

func (c StorageConfig) validateObjectStorageCommon(label string) error {
	if strings.TrimSpace(c.Bucket) == "" {
		return fmt.Errorf("%s 存储桶名称（Bucket）不能为空", label)
	}
	if strings.TrimSpace(c.AccessKeyID) == "" {
		return fmt.Errorf("%s AccessKey ID 不能为空", label)
	}
	if strings.TrimSpace(c.SecretAccessKey) == "" || c.SecretAccessKey == SecretMask {
		return fmt.Errorf("%s SecretAccessKey 不能为空", label)
	}
	if _, err := normalizeKeyPrefix(c.KeyPrefix); err != nil {
		return fmt.Errorf("%s 对象前缀（KeyPrefix）非法: %w", label, err)
	}
	if ep := strings.TrimSpace(c.Endpoint); ep != "" {
		if _, _, err := parseEndpointAndScheme(ep, c.UseSSL); err != nil {
			return fmt.Errorf("%s Endpoint 格式错误: %w", label, err)
		}
	}
	return nil
}

// Driver is the pluggable storage engine interface used by the relay store.
type Driver interface {
	Type() BackendType
	Put(ctx context.Context, objectKey string, r io.Reader, size int64, contentType string) error
	Open(ctx context.Context, objectKey string) (io.ReadCloser, error)
	Delete(ctx context.Context, objectKey string) error
	DeletePrefix(ctx context.Context, prefix string) error
	TestConnection(ctx context.Context, writeProbe bool) error
	Close() error
}

// LocalFileMover is an optional fast-path interface implemented by local filesystem drivers
// so already-staged files on the same filesystem can be atomically renamed in O(1) without copying multi-GB payloads twice.
type LocalFileMover interface {
	MoveLocalFile(ctx context.Context, objectKey string, srcPath string) error
}

// NewDriver constructs and validates a Driver for cfg.
// When cfg.Type is BackendLocal and cfg.LocalDir is empty, fallbackLocalDir is used.
func NewDriver(cfg StorageConfig, fallbackLocalDir string) (Driver, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	switch cfg.Type {
	case BackendLocal:
		return newLocalDriver(cfg, fallbackLocalDir)
	case BackendS3, BackendR2, BackendOSS, BackendCOS:
		return newS3Driver(cfg)
	case BackendSFTP:
		return newSFTPDriver(cfg)
	default:
		return nil, fmt.Errorf("不支持的存储引擎类型: %s", cfg.Type)
	}
}

// normalizeObjectKey validates and cleans an object key, rejecting empty keys, NUL bytes,
// "." / ".." traversal segments, and directory-only trailing slashes.
func normalizeObjectKey(raw string) (string, error) {
	if strings.ContainsRune(raw, '\x00') {
		return "", fmt.Errorf("%w: 包含空字节", ErrInvalidObjectKey)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: 对象键不能为空", ErrInvalidObjectKey)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if strings.HasSuffix(s, "/") {
		return "", fmt.Errorf("%w: 对象键不能以斜杠结尾", ErrInvalidObjectKey)
	}

	rawParts := strings.Split(s, "/")
	cleanParts := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", fmt.Errorf("%w: 禁止路径穿越 (%q)", ErrInvalidObjectKey, raw)
		}
		cleanParts = append(cleanParts, p)
	}
	if len(cleanParts) == 0 {
		return "", fmt.Errorf("%w: 对象键不能为空", ErrInvalidObjectKey)
	}
	return strings.Join(cleanParts, "/"), nil
}

// normalizePrefix validates and cleans a deletion prefix, preserving whether a trailing "/"
// was present while rejecting empty prefixes, NUL bytes, and "." / ".." traversal segments.
func normalizePrefix(raw string) (clean string, trailingSlash bool, err error) {
	if strings.ContainsRune(raw, '\x00') {
		return "", false, fmt.Errorf("%w: 包含空字节", ErrInvalidObjectKey)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false, fmt.Errorf("%w: 前缀不能为空", ErrInvalidObjectKey)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	trailingSlash = strings.HasSuffix(s, "/")

	rawParts := strings.Split(s, "/")
	cleanParts := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", false, fmt.Errorf("%w: 禁止路径穿越 (%q)", ErrInvalidObjectKey, raw)
		}
		cleanParts = append(cleanParts, p)
	}
	if len(cleanParts) == 0 {
		return "", false, fmt.Errorf("%w: 前缀不能为空", ErrInvalidObjectKey)
	}
	return strings.Join(cleanParts, "/"), trailingSlash, nil
}

// normalizeKeyPrefix normalizes an optional bucket key prefix (returning "" if empty or "/").
func normalizeKeyPrefix(raw string) (string, error) {
	if strings.ContainsRune(raw, '\x00') {
		return "", fmt.Errorf("%w: 包含空字节", ErrInvalidObjectKey)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	s = strings.ReplaceAll(s, "\\", "/")
	rawParts := strings.Split(s, "/")
	cleanParts := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", fmt.Errorf("%w: 禁止路径穿越 (%q)", ErrInvalidObjectKey, raw)
		}
		cleanParts = append(cleanParts, p)
	}
	return strings.Join(cleanParts, "/"), nil
}

func parseSSHPrivateKey(pemStr, passphrase string) (ssh.Signer, error) {
	raw := []byte(strings.TrimSpace(pemStr))
	signer, err := ssh.ParsePrivateKey(raw)
	if err == nil {
		return signer, nil
	}
	var passErr *ssh.PassphraseMissingError
	if errors.As(err, &passErr) && passphrase != "" && passphrase != SecretMask {
		return ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
	}
	return nil, err
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if src == nil {
		return 0, nil
	}
	bufPtr := storageCopyBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer storageCopyBufPool.Put(bufPtr)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw < 0 || nr < nw {
				nw = 0
				if ew == nil {
					ew = errors.New("invalid write result")
				}
			}
			written += int64(nw)
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				break
			}
			return written, er
		}
	}
	return written, nil
}

func randomHexString(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// runWriteReadDeleteProbe executes the end-to-end write/read/delete probe for TestConnection(_, true).
func runWriteReadDeleteProbe(ctx context.Context, d Driver) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	token, err := randomHexString(8)
	if err != nil {
		return fmt.Errorf("生成探针随机标识失败: %w", err)
	}
	probeKey := "_vitoolbox_probe_" + token + ".txt"
	payload := []byte("vitoolbox-probe:" + token)

	if err := d.Put(ctx, probeKey, bytes.NewReader(payload), int64(len(payload)), "text/plain; charset=utf-8"); err != nil {
		return fmt.Errorf("写入探针对象失败: %w", err)
	}

	deleted := false
	defer func() {
		if !deleted {
			// Best-effort cleanup even if read verification failed.
			_ = d.Delete(context.Background(), probeKey)
		}
	}()

	rc, err := d.Open(ctx, probeKey)
	if err != nil {
		return fmt.Errorf("读取探针对象失败: %w", err)
	}
	got, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil {
		return fmt.Errorf("读取探针对象内容失败: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭探针对象流失败: %w", closeErr)
	}
	if !bytes.Equal(got, payload) {
		return errors.New("探针对象读写校验不一致")
	}

	if err := d.Delete(ctx, probeKey); err != nil {
		return fmt.Errorf("清理探针对象失败: %w", err)
	}
	deleted = true
	return nil
}
