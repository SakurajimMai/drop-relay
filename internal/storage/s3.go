package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type resolvedS3Config struct {
	Endpoint     string
	Region       string
	Bucket       string
	KeyPrefix    string
	Secure       bool
	BucketLookup minio.BucketLookupType
}

func parseEndpointAndScheme(raw string, defaultSSL bool) (host string, secure bool, err error) {
	ep := strings.TrimSpace(raw)
	if ep == "" {
		return "", defaultSSL, errors.New("Endpoint 不能为空")
	}

	lower := strings.ToLower(ep)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, parseErr := url.Parse(ep)
		if parseErr != nil || u.Host == "" {
			return "", false, errors.New("无法解析 Endpoint URL")
		}
		if strings.Trim(u.Path, "/") != "" {
			return "", false, errors.New("Endpoint 不应包含子路径（请使用 KeyPrefix 配置对象前缀）")
		}
		return u.Host, strings.EqualFold(u.Scheme, "https"), nil
	}

	if strings.Contains(ep, "://") {
		return "", false, errors.New("Endpoint 仅支持 http:// 或 https:// 协议")
	}
	ep = strings.TrimRight(ep, "/")
	if strings.Contains(ep, "/") {
		return "", false, errors.New("Endpoint 不应包含子路径（请使用 KeyPrefix 配置对象前缀）")
	}
	if ep == "" {
		return "", defaultSSL, errors.New("Endpoint 不能为空")
	}
	return ep, defaultSSL, nil
}

// resolveS3Config derives normalized endpoint, SSL mode, signing region, key prefix,
// and BucketLookupType for s3, r2, oss, and cos backends.
func resolveS3Config(cfg StorageConfig) (resolvedS3Config, error) {
	if err := cfg.Validate(); err != nil {
		return resolvedS3Config{}, err
	}

	keyPrefix, err := normalizeKeyPrefix(cfg.KeyPrefix)
	if err != nil {
		return resolvedS3Config{}, err
	}

	bucket := strings.TrimSpace(cfg.Bucket)
	region := strings.TrimSpace(cfg.Region)
	rawEndpoint := strings.TrimSpace(cfg.Endpoint)

	var (
		endpoint string
		secure   bool
	)

	if rawEndpoint != "" {
		endpoint, secure, err = parseEndpointAndScheme(rawEndpoint, cfg.UseSSL)
		if err != nil {
			return resolvedS3Config{}, err
		}
		// If a user pasted a bucket-prefixed OSS/COS domain (e.g. mybucket.oss-cn-hangzhou.aliyuncs.com),
		// strip the leading "<bucket>." when using virtual-hosted lookup so minio-go does not double-prefix it.
		if !cfg.ForcePathStyle && (cfg.Type == BackendOSS || cfg.Type == BackendCOS) && bucket != "" {
			lowerHost := strings.ToLower(endpoint)
			lowerPrefix := strings.ToLower(bucket) + "."
			if strings.HasPrefix(lowerHost, lowerPrefix) {
				rest := endpoint[len(lowerPrefix):]
				lowerRest := strings.ToLower(rest)
				if strings.HasSuffix(lowerRest, ".aliyuncs.com") || strings.HasSuffix(lowerRest, ".myqcloud.com") {
					endpoint = rest
				}
			}
		}
	} else {
		switch cfg.Type {
		case BackendR2:
			accountID := strings.TrimSpace(cfg.AccountID)
			endpoint = accountID + ".r2.cloudflarestorage.com"
			secure = true
		case BackendOSS:
			r := strings.TrimSuffix(region, ".aliyuncs.com")
			if strings.HasPrefix(strings.ToLower(r), "oss-") {
				endpoint = r + ".aliyuncs.com"
			} else {
				endpoint = "oss-" + r + ".aliyuncs.com"
			}
			secure = cfg.UseSSL
		case BackendCOS:
			r := strings.TrimSuffix(region, ".myqcloud.com")
			if strings.HasPrefix(strings.ToLower(r), "cos.") {
				endpoint = r + ".myqcloud.com"
			} else {
				endpoint = "cos." + r + ".myqcloud.com"
			}
			secure = cfg.UseSSL
		default:
			return resolvedS3Config{}, errors.New("Endpoint 不能为空")
		}
	}

	switch cfg.Type {
	case BackendR2:
		if region == "" {
			region = "auto"
		}
	default:
		if region == "" {
			region = "us-east-1"
		}
	}

	lookup := minio.BucketLookupAuto
	if cfg.ForcePathStyle {
		lookup = minio.BucketLookupPath
	} else if cfg.Type == BackendOSS || cfg.Type == BackendCOS {
		lookup = minio.BucketLookupDNS
	}

	return resolvedS3Config{
		Endpoint:     endpoint,
		Region:       region,
		Bucket:       bucket,
		KeyPrefix:    keyPrefix,
		Secure:       secure,
		BucketLookup: lookup,
	}, nil
}

type s3Driver struct {
	backendType BackendType
	resolved    resolvedS3Config
	client      *minio.Client
	transport   *http.Transport
}

func newS3Driver(cfg StorageConfig) (*s3Driver, error) {
	resolved, err := resolveS3Config(cfg)
	if err != nil {
		return nil, err
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   64,
		MaxConnsPerHost:       64,
		WriteBufferSize:       256 * 1024,
		ReadBufferSize:        256 * 1024,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	client, err := minio.New(resolved.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(strings.TrimSpace(cfg.AccessKeyID), cfg.SecretAccessKey, ""),
		Secure:       resolved.Secure,
		Region:       resolved.Region,
		BucketLookup: resolved.BucketLookup,
		Transport:    transport,
		MaxRetries:   2,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 %s 存储客户端失败: %w", cfg.Type, err)
	}

	return &s3Driver{
		backendType: cfg.Type,
		resolved:    resolved,
		client:      client,
		transport:   transport,
	}, nil
}

func (d *s3Driver) Type() BackendType {
	return d.backendType
}

func (d *s3Driver) objectKeyWithPrefix(objectKey string) (string, error) {
	cleanKey, err := normalizeObjectKey(objectKey)
	if err != nil {
		return "", err
	}
	if d.resolved.KeyPrefix == "" {
		return cleanKey, nil
	}
	return d.resolved.KeyPrefix + "/" + cleanKey, nil
}

func (d *s3Driver) listPrefix(prefix string) (string, error) {
	cleanPrefix, trailingSlash, err := normalizePrefix(prefix)
	if err != nil {
		return "", err
	}
	out := cleanPrefix
	if trailingSlash {
		out += "/"
	}
	if d.resolved.KeyPrefix == "" {
		return out, nil
	}
	return d.resolved.KeyPrefix + "/" + out, nil
}

func (d *s3Driver) Put(ctx context.Context, objectKey string, r io.Reader, size int64, contentType string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullKey, err := d.objectKeyWithPrefix(objectKey)
	if err != nil {
		return err
	}
	if r == nil {
		r = bytes.NewReader(nil)
		size = 0
	}
	if size < 0 {
		size = -1
	}
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	_, err = d.client.PutObject(ctx, d.resolved.Bucket, fullKey, r, size, minio.PutObjectOptions{
		ContentType: ct,
		NumThreads:  4,
	})
	if err != nil {
		return mapS3Error(err)
	}
	return nil
}

func (d *s3Driver) Open(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fullKey, err := d.objectKeyWithPrefix(objectKey)
	if err != nil {
		return nil, err
	}

	obj, err := d.client.GetObject(ctx, d.resolved.Bucket, fullKey, minio.GetObjectOptions{})
	if err != nil {
		return nil, mapS3Error(err)
	}
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		return nil, mapS3Error(err)
	}
	return obj, nil
}

func (d *s3Driver) Delete(ctx context.Context, objectKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullKey, err := d.objectKeyWithPrefix(objectKey)
	if err != nil {
		return err
	}

	err = d.client.RemoveObject(ctx, d.resolved.Bucket, fullKey, minio.RemoveObjectOptions{})
	if err != nil {
		errResp := minio.ToErrorResponse(err)
		if errResp.Code == "NoSuchKey" || errResp.StatusCode == http.StatusNotFound {
			return nil
		}
		return mapS3Error(err)
	}
	return nil
}

func (d *s3Driver) DeletePrefix(ctx context.Context, prefix string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullPrefix, err := d.listPrefix(prefix)
	if err != nil {
		return err
	}

	var keys []string
	for obj := range d.client.ListObjects(ctx, d.resolved.Bucket, minio.ListObjectsOptions{
		Prefix:    fullPrefix,
		Recursive: true,
	}) {
		if obj.Err != nil {
			return mapS3Error(obj.Err)
		}
		if obj.Key != "" {
			keys = append(keys, obj.Key)
		}
	}

	for _, k := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := d.client.RemoveObject(ctx, d.resolved.Bucket, k, minio.RemoveObjectOptions{}); err != nil {
			errResp := minio.ToErrorResponse(err)
			if errResp.Code == "NoSuchKey" || errResp.StatusCode == http.StatusNotFound {
				continue
			}
			return mapS3Error(err)
		}
	}
	return nil
}

func (d *s3Driver) TestConnection(ctx context.Context, writeProbe bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	exists, err := d.client.BucketExists(ctx, d.resolved.Bucket)
	if err != nil {
		return fmt.Errorf("%s 连接或鉴权失败: %w", d.backendType, err)
	}
	if !exists {
		return fmt.Errorf("%s 存储桶 %q 不存在", d.backendType, d.resolved.Bucket)
	}
	if !writeProbe {
		return nil
	}
	return runWriteReadDeleteProbe(ctx, d)
}

func (d *s3Driver) Close() error {
	if d.transport != nil {
		d.transport.CloseIdleConnections()
	}
	return nil
}

func mapS3Error(err error) error {
	if err == nil {
		return nil
	}
	errResp := minio.ToErrorResponse(err)
	if errResp.Code == "NoSuchKey" || errResp.Code == "NoSuchBucket" || errResp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %v", os.ErrNotExist, err)
	}
	return err
}
