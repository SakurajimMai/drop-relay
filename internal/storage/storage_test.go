package storage

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestValidBackendTypes(t *testing.T) {
	got := ValidBackendTypes()
	want := []BackendType{
		BackendLocal,
		BackendS3,
		BackendR2,
		BackendOSS,
		BackendCOS,
		BackendSFTP,
	}
	if len(got) != len(want) {
		t.Fatalf("ValidBackendTypes len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ValidBackendTypes[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSecretMaskingAndMerging(t *testing.T) {
	orig := StorageConfig{
		Type:            BackendS3,
		Endpoint:        "s3.example.com",
		Bucket:          "relay",
		AccessKeyID:     "AKIA123456",
		SecretAccessKey: "real-s3-secret",
		SFTPPassword:    "real-sftp-pass",
		SFTPPrivateKey:  "-----BEGIN OPENSSH PRIVATE KEY-----\nREAL\n-----END OPENSSH PRIVATE KEY-----",
	}

	masked := orig.Masked()
	if masked.SecretAccessKey != SecretMask {
		t.Fatalf("Masked SecretAccessKey = %q, want %q", masked.SecretAccessKey, SecretMask)
	}
	if masked.SFTPPassword != SecretMask {
		t.Fatalf("Masked SFTPPassword = %q, want %q", masked.SFTPPassword, SecretMask)
	}
	if masked.SFTPPrivateKey != SecretMask {
		t.Fatalf("Masked SFTPPrivateKey = %q, want %q", masked.SFTPPrivateKey, SecretMask)
	}
	if masked.AccessKeyID != orig.AccessKeyID {
		t.Fatalf("Masked AccessKeyID altered to %q", masked.AccessKeyID)
	}

	// Empty secrets should stay empty when masked.
	empty := StorageConfig{Type: BackendLocal}
	emptyMasked := empty.Masked()
	if emptyMasked.SecretAccessKey != "" || emptyMasked.SFTPPassword != "" || emptyMasked.SFTPPrivateKey != "" {
		t.Fatalf("empty secrets should remain empty after Masked(), got %+v", emptyMasked)
	}

	// Merging unchanged masked fields restores original secrets.
	restored := masked.MergeSecretsFrom(orig)
	if restored.SecretAccessKey != orig.SecretAccessKey {
		t.Fatalf("MergeSecretsFrom SecretAccessKey = %q, want %q", restored.SecretAccessKey, orig.SecretAccessKey)
	}
	if restored.SFTPPassword != orig.SFTPPassword {
		t.Fatalf("MergeSecretsFrom SFTPPassword = %q, want %q", restored.SFTPPassword, orig.SFTPPassword)
	}
	if restored.SFTPPrivateKey != orig.SFTPPrivateKey {
		t.Fatalf("MergeSecretsFrom SFTPPrivateKey = %q, want %q", restored.SFTPPrivateKey, orig.SFTPPrivateKey)
	}

	// Explicit new secret values override previous values.
	updated := masked
	updated.SecretAccessKey = "rotated-secret"
	mergedUpdated := updated.MergeSecretsFrom(orig)
	if mergedUpdated.SecretAccessKey != "rotated-secret" {
		t.Fatalf("updated SecretAccessKey = %q, want rotated-secret", mergedUpdated.SecretAccessKey)
	}
	if mergedUpdated.SFTPPassword != orig.SFTPPassword {
		t.Fatalf("unchanged SFTPPassword should still merge from orig, got %q", mergedUpdated.SFTPPassword)
	}
}

func TestConfigValidateAndS3Resolution(t *testing.T) {
	_, privKeyPEM := generateTestSSHKeyPair(t)

	invalidCases := []struct {
		name string
		cfg  StorageConfig
	}{
		{name: "empty_type", cfg: StorageConfig{}},
		{name: "unknown_type", cfg: StorageConfig{Type: "ftp"}},
		{name: "s3_missing_endpoint", cfg: StorageConfig{Type: BackendS3, Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "s3_missing_bucket", cfg: StorageConfig{Type: BackendS3, Endpoint: "s3.example.com", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "s3_masked_secret_unmerged", cfg: StorageConfig{Type: BackendS3, Endpoint: "s3.example.com", Bucket: "b", AccessKeyID: "ak", SecretAccessKey: SecretMask}},
		{name: "s3_traversal_key_prefix", cfg: StorageConfig{Type: BackendS3, Endpoint: "s3.example.com", Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk", KeyPrefix: "a/../b"}},
		{name: "s3_endpoint_with_subpath", cfg: StorageConfig{Type: BackendS3, Endpoint: "https://s3.example.com/subpath", Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "r2_missing_account_and_endpoint", cfg: StorageConfig{Type: BackendR2, Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "oss_missing_region_and_endpoint", cfg: StorageConfig{Type: BackendOSS, Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "cos_missing_region_and_endpoint", cfg: StorageConfig{Type: BackendCOS, Bucket: "b", AccessKeyID: "ak", SecretAccessKey: "sk"}},
		{name: "sftp_missing_host", cfg: StorageConfig{Type: BackendSFTP, SFTPUser: "root", SFTPPassword: "pwd"}},
		{name: "sftp_bad_port", cfg: StorageConfig{Type: BackendSFTP, SFTPHost: "127.0.0.1", SFTPPort: 70000, SFTPUser: "root", SFTPPassword: "pwd"}},
		{name: "sftp_missing_auth", cfg: StorageConfig{Type: BackendSFTP, SFTPHost: "127.0.0.1", SFTPUser: "root"}},
		{name: "sftp_invalid_pem", cfg: StorageConfig{Type: BackendSFTP, SFTPHost: "127.0.0.1", SFTPUser: "root", SFTPPrivateKey: "not-a-valid-pem"}},
	}

	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	validSFTP := StorageConfig{
		Type:           BackendSFTP,
		SFTPHost:       "127.0.0.1",
		SFTPUser:       "tester",
		SFTPPrivateKey: privKeyPEM,
	}
	if err := validSFTP.Validate(); err != nil {
		t.Fatalf("valid SFTP private key config rejected: %v", err)
	}

	// Test endpoint, SSL, region, and BucketLookup resolution across S3, R2, OSS, and COS.
	t.Run("s3_http_scheme_and_path_style", func(t *testing.T) {
		res, err := resolveS3Config(StorageConfig{
			Type:            BackendS3,
			Endpoint:        "http://127.0.0.1:9000/",
			Bucket:          "mybucket",
			AccessKeyID:     "ak",
			SecretAccessKey: "sk",
			KeyPrefix:       "/vitoolbox/prod/",
			UseSSL:          true, // http:// scheme must override UseSSL to false
			ForcePathStyle:  true,
		})
		if err != nil {
			t.Fatalf("resolveS3Config error: %v", err)
		}
		if res.Endpoint != "127.0.0.1:9000" || res.Secure {
			t.Fatalf("got endpoint=%q secure=%v, want 127.0.0.1:9000 secure=false", res.Endpoint, res.Secure)
		}
		if res.Region != "us-east-1" {
			t.Fatalf("got region=%q, want us-east-1", res.Region)
		}
		if res.KeyPrefix != "vitoolbox/prod" {
			t.Fatalf("got keyPrefix=%q, want vitoolbox/prod", res.KeyPrefix)
		}
		if res.BucketLookup != minio.BucketLookupPath {
			t.Fatalf("got BucketLookup=%v, want BucketLookupPath", res.BucketLookup)
		}
	})

	t.Run("r2_auto_derive", func(t *testing.T) {
		res, err := resolveS3Config(StorageConfig{
			Type:            BackendR2,
			AccountID:       "cf99887766",
			Bucket:          "r2-bucket",
			AccessKeyID:     "ak",
			SecretAccessKey: "sk",
			UseSSL:          false, // auto-derived R2 endpoint forces SSL=true and region="auto"
		})
		if err != nil {
			t.Fatalf("resolveS3Config R2 error: %v", err)
		}
		if res.Endpoint != "cf99887766.r2.cloudflarestorage.com" {
			t.Fatalf("got R2 endpoint=%q", res.Endpoint)
		}
		if !res.Secure {
			t.Fatalf("expected R2 auto-derived endpoint Secure=true")
		}
		if res.Region != "auto" {
			t.Fatalf("got R2 region=%q, want auto", res.Region)
		}
		if res.BucketLookup != minio.BucketLookupAuto {
			t.Fatalf("got R2 BucketLookup=%v, want BucketLookupAuto", res.BucketLookup)
		}
	})

	t.Run("oss_auto_derive_and_virtual_host", func(t *testing.T) {
		for _, reg := range []string{"cn-hangzhou", "oss-cn-hangzhou"} {
			res, err := resolveS3Config(StorageConfig{
				Type:            BackendOSS,
				Region:          reg,
				Bucket:          "oss-bucket",
				AccessKeyID:     "ak",
				SecretAccessKey: "sk",
				UseSSL:          true,
			})
			if err != nil {
				t.Fatalf("resolveS3Config OSS(%s) error: %v", reg, err)
			}
			if res.Endpoint != "oss-cn-hangzhou.aliyuncs.com" {
				t.Fatalf("OSS(%s) endpoint=%q, want oss-cn-hangzhou.aliyuncs.com", reg, res.Endpoint)
			}
			if !res.Secure {
				t.Fatalf("expected OSS Secure=true")
			}
			if res.BucketLookup != minio.BucketLookupDNS {
				t.Fatalf("expected OSS BucketLookupDNS, got %v", res.BucketLookup)
			}
		}

		// ForcePathStyle explicitly true overrides BucketLookupDNS to BucketLookupPath.
		resPath, err := resolveS3Config(StorageConfig{
			Type:            BackendOSS,
			Endpoint:        "https://oss-cn-beijing.aliyuncs.com",
			Bucket:          "oss-bucket",
			AccessKeyID:     "ak",
			SecretAccessKey: "sk",
			ForcePathStyle:  true,
		})
		if err != nil {
			t.Fatalf("resolveS3Config OSS path-style error: %v", err)
		}
		if resPath.Endpoint != "oss-cn-beijing.aliyuncs.com" || !resPath.Secure || resPath.BucketLookup != minio.BucketLookupPath {
			t.Fatalf("unexpected OSS path-style resolution: %+v", resPath)
		}
	})

	t.Run("cos_auto_derive_and_virtual_host", func(t *testing.T) {
		res, err := resolveS3Config(StorageConfig{
			Type:            BackendCOS,
			Region:          "ap-guangzhou",
			Bucket:          "relay-1250000000",
			AccessKeyID:     "ak",
			SecretAccessKey: "sk",
			UseSSL:          true,
		})
		if err != nil {
			t.Fatalf("resolveS3Config COS error: %v", err)
		}
		if res.Endpoint != "cos.ap-guangzhou.myqcloud.com" {
			t.Fatalf("got COS endpoint=%q, want cos.ap-guangzhou.myqcloud.com", res.Endpoint)
		}
		if res.BucketLookup != minio.BucketLookupDNS {
			t.Fatalf("expected COS BucketLookupDNS, got %v", res.BucketLookup)
		}
	})
}

func TestLocalDriverLifecycleTraversalAndZeroWipe(t *testing.T) {
	ctx := context.Background()
	rootDir := filepath.Join(t.TempDir(), "items")

	drv, err := NewDriver(StorageConfig{Type: BackendLocal}, rootDir)
	if err != nil {
		t.Fatalf("NewDriver(local) error: %v", err)
	}
	defer drv.Close()

	if drv.Type() != BackendLocal {
		t.Fatalf("Type() = %q, want %q", drv.Type(), BackendLocal)
	}

	if err := drv.TestConnection(ctx, false); err != nil {
		t.Fatalf("TestConnection(false) error: %v", err)
	}
	if err := drv.TestConnection(ctx, true); err != nil {
		t.Fatalf("TestConnection(true) error: %v", err)
	}
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		t.Fatalf("ReadDir error: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected probe file to be cleaned up, found %d entries", len(entries))
	}

	// Path traversal rejection tests.
	traversalKeys := []string{
		"",
		"   ",
		".",
		"..",
		"../outside.txt",
		"1234/../../outside.txt",
		"..\\outside.txt",
		"1234/sub/",
		"bad\x00key.txt",
	}
	for _, badKey := range traversalKeys {
		if err := drv.Put(ctx, badKey, strings.NewReader("evil"), 4, "text/plain"); err == nil {
			t.Fatalf("Put(%q) expected traversal error, got nil", badKey)
		}
		if _, err := drv.Open(ctx, badKey); err == nil {
			t.Fatalf("Open(%q) expected traversal error, got nil", badKey)
		}
		if err := drv.Delete(ctx, badKey); err == nil {
			t.Fatalf("Delete(%q) expected traversal error, got nil", badKey)
		}
	}
	for _, badPrefix := range []string{"", ".", "..", "../", "a/../../b"} {
		if err := drv.DeletePrefix(ctx, badPrefix); err == nil {
			t.Fatalf("DeletePrefix(%q) expected error, got nil", badPrefix)
		}
	}

	// Put / Open / DeletePrefix isolation check.
	mustPut := func(key, body string) {
		t.Helper()
		if err := drv.Put(ctx, key, strings.NewReader(body), int64(len(body)), "text/plain"); err != nil {
			t.Fatalf("Put(%q) error: %v", key, err)
		}
	}
	mustPut("1001/f_0.bin", "alpha-0")
	mustPut("1001/f_1.bin", "alpha-1")
	mustPut("10010/f_0.bin", "sibling-must-survive")

	rc, err := drv.Open(ctx, "1001/f_0.bin")
	if err != nil {
		t.Fatalf("Open(1001/f_0.bin) error: %v", err)
	}
	data, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(data) != "alpha-0" {
		t.Fatalf("Open read = %q (err=%v), want alpha-0", string(data), err)
	}

	// DeletePrefix with trailing slash "1001/" must NOT delete "10010/".
	if err := drv.DeletePrefix(ctx, "1001/"); err != nil {
		t.Fatalf("DeletePrefix(1001/) error: %v", err)
	}
	if _, err := drv.Open(ctx, "1001/f_0.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist after DeletePrefix, got %v", err)
	}
	rcSibling, err := drv.Open(ctx, "10010/f_0.bin")
	if err != nil {
		t.Fatalf("sibling 10010/f_0.bin should still exist: %v", err)
	}
	_ = rcSibling.Close()
	if err := drv.DeletePrefix(ctx, "10010"); err != nil {
		t.Fatalf("DeletePrefix(10010) error: %v", err)
	}

	// Verify zero-overwrite secure wipe before unlink using hard links to inspect the raw inode bytes!
	linkDir := t.TempDir()

	// Case 1: <= 4MB file (1 MiB filled with 0xA5) -> 100% overwritten with 0x00 before unlink.
	smallSize := 1024 * 1024
	smallPayload := bytes.Repeat([]byte{0xA5}, smallSize)
	if err := drv.Put(ctx, "2001/small.bin", bytes.NewReader(smallPayload), int64(smallSize), "application/octet-stream"); err != nil {
		t.Fatalf("Put small.bin error: %v", err)
	}
	smallObserver := filepath.Join(linkDir, "small_inode_observer.bin")
	if err := os.Link(filepath.Join(rootDir, "2001", "small.bin"), smallObserver); err != nil {
		t.Fatalf("os.Link small.bin error: %v", err)
	}
	if err := drv.Delete(ctx, "2001/small.bin"); err != nil {
		t.Fatalf("Delete small.bin error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "2001", "small.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("small.bin should be unlinked, stat err=%v", err)
	}
	wipedSmall, err := os.ReadFile(smallObserver)
	if err != nil {
		t.Fatalf("ReadFile smallObserver error: %v", err)
	}
	if len(wipedSmall) != smallSize {
		t.Fatalf("wipedSmall len = %d, want %d", len(wipedSmall), smallSize)
	}
	for i, b := range wipedSmall {
		if b != 0x00 {
			t.Fatalf("small file byte at offset %d = 0x%02x, expected full zero overwrite", i, b)
		}
	}

	// Case 2: > 4MB file (5 MiB filled with 0x5B) -> head 512KB and tail 512KB overwritten with 0x00, middle untouched.
	largeSize := 5 * 1024 * 1024
	largePayload := bytes.Repeat([]byte{0x5B}, largeSize)
	if err := drv.Put(ctx, "2002/large.bin", bytes.NewReader(largePayload), int64(largeSize), "application/octet-stream"); err != nil {
		t.Fatalf("Put large.bin error: %v", err)
	}
	largeObserver := filepath.Join(linkDir, "large_inode_observer.bin")
	if err := os.Link(filepath.Join(rootDir, "2002", "large.bin"), largeObserver); err != nil {
		t.Fatalf("os.Link large.bin error: %v", err)
	}
	if err := drv.Delete(ctx, "2002/large.bin"); err != nil {
		t.Fatalf("Delete large.bin error: %v", err)
	}
	wipedLarge, err := os.ReadFile(largeObserver)
	if err != nil {
		t.Fatalf("ReadFile largeObserver error: %v", err)
	}
	if len(wipedLarge) != largeSize {
		t.Fatalf("wipedLarge len = %d, want %d", len(wipedLarge), largeSize)
	}
	const edge = 512 * 1024
	for i := 0; i < edge; i++ {
		if wipedLarge[i] != 0x00 {
			t.Fatalf("large file head byte %d = 0x%02x, want 0x00", i, wipedLarge[i])
		}
	}
	if wipedLarge[edge] != 0x5B || wipedLarge[largeSize-edge-1] != 0x5B {
		t.Fatalf("expected middle region of >4MB file not to be rewritten, got head+1=0x%02x tail-1=0x%02x",
			wipedLarge[edge], wipedLarge[largeSize-edge-1])
	}
	for i := largeSize - edge; i < largeSize; i++ {
		if wipedLarge[i] != 0x00 {
			t.Fatalf("large file tail byte %d = 0x%02x, want 0x00", i, wipedLarge[i])
		}
	}
}

// mockS3Object stores in-memory object bytes and metadata for the mock S3 HTTP server.
type mockS3Object struct {
	data        []byte
	contentType string
	modTime     time.Time
}

type mockS3Server struct {
	mu          sync.RWMutex
	buckets     map[string]map[string]mockS3Object
	seenHosts   []string
	baseHost    string
	virtualHost bool
}

func newMockS3Server(buckets ...string) (*mockS3Server, *httptest.Server) {
	m := &mockS3Server{
		buckets: make(map[string]map[string]mockS3Object),
	}
	for _, b := range buckets {
		m.buckets[b] = make(map[string]mockS3Object)
	}
	srv := httptest.NewServer(http.HandlerFunc(m.serveHTTP))
	m.baseHost = strings.TrimPrefix(srv.URL, "http://")
	return m, srv
}

func (m *mockS3Server) extractBucketAndKey(r *http.Request) (bucket, key string) {
	m.mu.Lock()
	m.seenHosts = append(m.seenHosts, r.Host)
	m.mu.Unlock()

	trimmedPath := strings.TrimPrefix(r.URL.Path, "/")
	if m.baseHost != "" && strings.HasSuffix(r.Host, "."+m.baseHost) {
		bucket = strings.TrimSuffix(r.Host, "."+m.baseHost)
		key = trimmedPath
		return bucket, key
	}

	if trimmedPath == "" {
		return "", ""
	}
	parts := strings.SplitN(trimmedPath, "/", 2)
	bucket = parts[0]
	if len(parts) > 1 {
		key = parts[1]
	}
	return bucket, key
}

func (m *mockS3Server) writeS3Error(w http.ResponseWriter, status int, code, bucket, key string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message><BucketName>%s</BucketName><Key>%s</Key></Error>`,
		code, code, bucket, key)
}

func (m *mockS3Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	bucket, key := m.extractBucketAndKey(r)

	m.mu.RLock()
	objs, bucketExists := m.buckets[bucket]
	m.mu.RUnlock()

	if !bucketExists {
		m.writeS3Error(w, http.StatusNotFound, "NoSuchBucket", bucket, key)
		return
	}

	// Bucket-level operations (key == "")
	if key == "" {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
			return
		case http.MethodGet:
			if _, ok := r.URL.Query()["location"]; ok {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><LocationConstraint>us-east-1</LocationConstraint>`)
				return
			}
			prefix := r.URL.Query().Get("prefix")
			type contentsEntry struct {
				Key          string `xml:"Key"`
				LastModified string `xml:"LastModified"`
				ETag         string `xml:"ETag"`
				Size         int64  `xml:"Size"`
			}
			type listBucketResult struct {
				XMLName     xml.Name        `xml:"ListBucketResult"`
				Name        string          `xml:"Name"`
				Prefix      string          `xml:"Prefix"`
				IsTruncated bool            `xml:"IsTruncated"`
				Contents    []contentsEntry `xml:"Contents"`
			}

			m.mu.RLock()
			keys := make([]string, 0, len(objs))
			for k := range objs {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			res := listBucketResult{
				Name:        bucket,
				Prefix:      prefix,
				IsTruncated: false,
			}
			for _, k := range keys {
				o := objs[k]
				res.Contents = append(res.Contents, contentsEntry{
					Key:          k,
					LastModified: o.modTime.UTC().Format(time.RFC3339),
					ETag:         `"mock-etag"`,
					Size:         int64(len(o.data)),
				})
			}
			m.mu.RUnlock()

			w.Header().Set("Content-Type", "application/xml")
			_ = xml.NewEncoder(w).Encode(res)
			return
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
	}

	// Object-level operations
	switch r.Method {
	case http.MethodPut:
		body, err := readMockS3RequestBody(r)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		ct := r.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/octet-stream"
		}
		m.mu.Lock()
		m.buckets[bucket][key] = mockS3Object{
			data:        body,
			contentType: ct,
			modTime:     time.Now().UTC(),
		}
		m.mu.Unlock()
		w.Header().Set("ETag", `"mock-etag-123"`)
		w.WriteHeader(http.StatusOK)

	case http.MethodHead:
		m.mu.RLock()
		obj, ok := objs[key]
		m.mu.RUnlock()
		if !ok {
			m.writeS3Error(w, http.StatusNotFound, "NoSuchKey", bucket, key)
			return
		}
		w.Header().Set("Content-Type", obj.contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(obj.data)))
		w.Header().Set("ETag", `"mock-etag-123"`)
		w.Header().Set("Last-Modified", obj.modTime.UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)

	case http.MethodGet:
		m.mu.RLock()
		obj, ok := objs[key]
		m.mu.RUnlock()
		if !ok {
			m.writeS3Error(w, http.StatusNotFound, "NoSuchKey", bucket, key)
			return
		}
		w.Header().Set("Content-Type", obj.contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(obj.data)))
		w.Header().Set("ETag", `"mock-etag-123"`)
		w.Header().Set("Last-Modified", obj.modTime.UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(obj.data)

	case http.MethodDelete:
		m.mu.Lock()
		delete(m.buckets[bucket], key)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func readMockS3RequestBody(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	shaHeader := r.Header.Get("x-amz-content-sha256")
	if !strings.HasPrefix(shaHeader, "STREAMING-") {
		return raw, nil
	}
	// Decode AWS Signature V4 aws-chunked payload framing:
	// "<hex-size>;chunk-signature=...\r\n<data>\r\n...0;chunk-signature=...\r\n\r\n"
	var out bytes.Buffer
	rem := raw
	for len(rem) > 0 {
		idx := bytes.Index(rem, []byte("\r\n"))
		if idx < 0 {
			return nil, errors.New("malformed aws-chunked header")
		}
		headerLine := string(rem[:idx])
		rem = rem[idx+2:]
		if semi := strings.IndexByte(headerLine, ';'); semi >= 0 {
			headerLine = headerLine[:semi]
		}
		chunkSize, err := strconv.ParseInt(strings.TrimSpace(headerLine), 16, 64)
		if err != nil {
			return nil, fmt.Errorf("parse chunk size %q: %w", headerLine, err)
		}
		if chunkSize == 0 {
			break
		}
		if int64(len(rem)) < chunkSize+2 {
			return nil, io.ErrUnexpectedEOF
		}
		out.Write(rem[:chunkSize])
		rem = rem[chunkSize+2:] // skip chunk data + trailing "\r\n"
	}
	return out.Bytes(), nil
}

func TestS3DriverWithMockHTTPServer(t *testing.T) {
	ctx := context.Background()
	mock, srv := newMockS3Server("relay-bucket")
	defer srv.Close()

	for _, backendType := range []BackendType{BackendS3, BackendR2, BackendOSS, BackendCOS} {
		t.Run(string(backendType), func(t *testing.T) {
			drv, err := NewDriver(StorageConfig{
				Type:            backendType,
				Endpoint:        srv.URL, // http://127.0.0.1:<port> -> strips scheme and sets Secure=false
				Region:          "auto",
				Bucket:          "relay-bucket",
				AccessKeyID:     "test-access-key",
				SecretAccessKey: "test-secret-key",
				KeyPrefix:       "/env/" + string(backendType) + "/",
				UseSSL:          true,
				ForcePathStyle:  true,
			}, "")
			if err != nil {
				t.Fatalf("NewDriver(%s) error: %v", backendType, err)
			}
			defer drv.Close()

			if drv.Type() != backendType {
				t.Fatalf("Type() = %q, want %q", drv.Type(), backendType)
			}

			// TestConnection without and with writeProbe.
			if err := drv.TestConnection(ctx, false); err != nil {
				t.Fatalf("TestConnection(false) error: %v", err)
			}
			if err := drv.TestConnection(ctx, true); err != nil {
				t.Fatalf("TestConnection(true) error: %v", err)
			}

			// Put + verify normalized KeyPrefix in mock bucket.
			payload := []byte("hello-cloud-object-" + string(backendType))
			if err := drv.Put(ctx, "8848/f_0.bin", bytes.NewReader(payload), int64(len(payload)), "application/octet-stream"); err != nil {
				t.Fatalf("Put error: %v", err)
			}
			if err := drv.Put(ctx, "8848/f_1.bin", strings.NewReader("second-file"), 11, "text/plain"); err != nil {
				t.Fatalf("Put second file error: %v", err)
			}
			if err := drv.Put(ctx, "9999/keep.bin", strings.NewReader("keep-me"), 7, "text/plain"); err != nil {
				t.Fatalf("Put keep.bin error: %v", err)
			}

			expectedRawKey := "env/" + string(backendType) + "/8848/f_0.bin"
			mock.mu.RLock()
			_, existsInMock := mock.buckets["relay-bucket"][expectedRawKey]
			mock.mu.RUnlock()
			if !existsInMock {
				t.Fatalf("expected object key %q in mock S3 bucket", expectedRawKey)
			}

			// Open & read back.
			rc, err := drv.Open(ctx, "8848/f_0.bin")
			if err != nil {
				t.Fatalf("Open error: %v", err)
			}
			got, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("Open payload mismatch: got=%q err=%v", string(got), err)
			}

			// Missing object must return error matching os.ErrNotExist immediately on Open().
			if _, err := drv.Open(ctx, "8848/missing.bin"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("Open(missing) err = %v, expected errors.Is(..., os.ErrNotExist)", err)
			}

			// Single Delete.
			if err := drv.Delete(ctx, "8848/f_0.bin"); err != nil {
				t.Fatalf("Delete error: %v", err)
			}
			if _, err := drv.Open(ctx, "8848/f_0.bin"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected deleted object to be gone, got err=%v", err)
			}

			// DeletePrefix("8848/") removes remaining 8848/* objects while leaving 9999/keep.bin intact.
			if err := drv.DeletePrefix(ctx, "8848/"); err != nil {
				t.Fatalf("DeletePrefix error: %v", err)
			}
			if _, err := drv.Open(ctx, "8848/f_1.bin"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected 8848/f_1.bin deleted by DeletePrefix, got err=%v", err)
			}
			keepRC, err := drv.Open(ctx, "9999/keep.bin")
			if err != nil {
				t.Fatalf("expected 9999/keep.bin to remain intact, got err=%v", err)
			}
			_ = keepRC.Close()
			_ = drv.Delete(ctx, "9999/keep.bin")
		})
	}

	// Verify missing bucket fails TestConnection cleanly.
	missingBucketDrv, err := NewDriver(StorageConfig{
		Type:            BackendS3,
		Endpoint:        srv.URL,
		Bucket:          "non-existent-bucket",
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		ForcePathStyle:  true,
	}, "")
	if err != nil {
		t.Fatalf("NewDriver missing bucket error: %v", err)
	}
	defer missingBucketDrv.Close()
	if err := missingBucketDrv.TestConnection(ctx, false); err == nil {
		t.Fatalf("expected TestConnection on non-existent bucket to fail")
	}
}

func generateTestSSHKeyPair(t *testing.T) (ssh.PublicKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519.GenerateKey: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("ssh.NewPublicKey: %v", err)
	}
	pemBlock, err := ssh.MarshalPrivateKey(priv, "vitoolbox-test")
	if err != nil {
		t.Fatalf("ssh.MarshalPrivateKey: %v", err)
	}
	return sshPub, string(pem.EncodeToMemory(pemBlock))
}

type inProcessSFTPServer struct {
	host       string
	port       int
	accepted   atomic.Int32
	listener   net.Listener
	mu         sync.Mutex
	activeConn []net.Conn
	wg         sync.WaitGroup
}

func startInProcessSFTPServer(t *testing.T, allowedUser, allowedPass string, allowedPubKey ssh.PublicKey) *inProcessSFTPServer {
	t.Helper()

	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatalf("ssh.NewSignerFromKey: %v", err)
	}

	serverCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == allowedUser && allowedPass != "" && string(pass) == allowedPass {
				return nil, nil
			}
			return nil, errors.New("password rejected")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, pubKey ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == allowedUser && allowedPubKey != nil && bytes.Equal(pubKey.Marshal(), allowedPubKey.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("public key rejected")
		},
	}
	serverCfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	tcpAddr := ln.Addr().(*net.TCPAddr)

	s := &inProcessSFTPServer{
		host:     "127.0.0.1",
		port:     tcpAddr.Port,
		listener: ln,
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			rawConn, err := ln.Accept()
			if err != nil {
				return
			}
			s.accepted.Add(1)
			s.mu.Lock()
			s.activeConn = append(s.activeConn, rawConn)
			s.mu.Unlock()

			s.wg.Add(1)
			go func(nc net.Conn) {
				defer s.wg.Done()
				defer nc.Close()

				sshConn, chans, reqs, err := ssh.NewServerConn(nc, serverCfg)
				if err != nil {
					return
				}
				defer sshConn.Close()
				go ssh.DiscardRequests(reqs)

				for newChannel := range chans {
					if newChannel.ChannelType() != "session" {
						_ = newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
						continue
					}
					channel, requests, err := newChannel.Accept()
					if err != nil {
						continue
					}
					go func(in <-chan *ssh.Request) {
						for req := range in {
							ok := req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp"
							_ = req.Reply(ok, nil)
						}
					}(requests)

					srv, err := sftp.NewServer(channel)
					if err != nil {
						_ = channel.Close()
						continue
					}
					go func() {
						defer channel.Close()
						if err := srv.Serve(); errors.Is(err, io.EOF) {
							_ = srv.Close()
						}
					}()
				}
			}(rawConn)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		s.dropActiveConnections()
		s.wg.Wait()
	})
	return s
}

func (s *inProcessSFTPServer) dropActiveConnections() {
	s.mu.Lock()
	conns := s.activeConn
	s.activeConn = nil
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

func TestSFTPDriverPasswordPrivateKeyLifecycleAndReconnect(t *testing.T) {
	ctx := context.Background()
	pubKey, privKeyPEM := generateTestSSHKeyPair(t)
	srv := startInProcessSFTPServer(t, "relayadmin", "sftp-secret-2026", pubKey)

	// 1. Verify wrong password fails cleanly without panic.
	badBase := t.TempDir()
	badDrv, err := NewDriver(StorageConfig{
		Type:         BackendSFTP,
		SFTPHost:     srv.host,
		SFTPPort:     srv.port,
		SFTPUser:     "relayadmin",
		SFTPPassword: "wrong-password",
		SFTPBaseDir:  badBase,
	}, "")
	if err != nil {
		t.Fatalf("NewDriver(bad password) init error: %v", err)
	}
	if err := badDrv.TestConnection(ctx, false); err == nil {
		t.Fatalf("expected TestConnection with wrong SFTP password to fail")
	}
	_ = badDrv.Close()

	// 2. Password authentication end-to-end test.
	pwdDir := filepath.Join(t.TempDir(), "pwd-root")
	if err := os.MkdirAll(pwdDir, 0o750); err != nil {
		t.Fatalf("MkdirAll pwdDir: %v", err)
	}
	pwdDrv, err := NewDriver(StorageConfig{
		Type:         BackendSFTP,
		SFTPHost:     srv.host,
		SFTPPort:     srv.port,
		SFTPUser:     "relayadmin",
		SFTPPassword: "sftp-secret-2026",
		SFTPBaseDir:  pwdDir,
	}, "")
	if err != nil {
		t.Fatalf("NewDriver(SFTP password) error: %v", err)
	}
	defer pwdDrv.Close()

	if pwdDrv.Type() != BackendSFTP {
		t.Fatalf("Type() = %q, want %q", pwdDrv.Type(), BackendSFTP)
	}
	if err := pwdDrv.TestConnection(ctx, false); err != nil {
		t.Fatalf("SFTP password TestConnection(false) error: %v", err)
	}
	if err := pwdDrv.TestConnection(ctx, true); err != nil {
		t.Fatalf("SFTP password TestConnection(true) error: %v", err)
	}

	// 3. PEM Private-key authentication + full Put/Open/Delete/DeletePrefix/Traversal/Reconnect!
	keyDir := filepath.Join(t.TempDir(), "key-root")
	if err := os.MkdirAll(keyDir, 0o750); err != nil {
		t.Fatalf("MkdirAll keyDir: %v", err)
	}
	keyDrv, err := NewDriver(StorageConfig{
		Type:           BackendSFTP,
		SFTPHost:       srv.host,
		SFTPPort:       srv.port,
		SFTPUser:       "relayadmin",
		SFTPPrivateKey: privKeyPEM,
		SFTPBaseDir:    keyDir,
	}, "")
	if err != nil {
		t.Fatalf("NewDriver(SFTP private key) error: %v", err)
	}
	defer keyDrv.Close()

	if err := keyDrv.TestConnection(ctx, true); err != nil {
		t.Fatalf("SFTP private key TestConnection(true) error: %v", err)
	}

	// Traversal rejection on SFTP.
	for _, bad := range []string{"../escape.bin", "1234/../../escape.bin", "..\\escape.bin", ""} {
		if err := keyDrv.Put(ctx, bad, strings.NewReader("x"), 1, "text/plain"); err == nil {
			t.Fatalf("SFTP Put(%q) expected traversal error", bad)
		}
	}

	connsBeforeBatch := srv.accepted.Load()

	// Nested directory auto-creation & streaming Put/Open.
	largePayload := bytes.Repeat([]byte("ViToolbox-SFTP-Stream-"), 4096)
	if err := keyDrv.Put(ctx, "4321/nested/f_0.bin", bytes.NewReader(largePayload), int64(len(largePayload)), "application/octet-stream"); err != nil {
		t.Fatalf("SFTP Put nested error: %v", err)
	}
	if err := keyDrv.Put(ctx, "4321/f_1.bin", strings.NewReader("note-2"), 6, "text/plain"); err != nil {
		t.Fatalf("SFTP Put f_1 error: %v", err)
	}
	if err := keyDrv.Put(ctx, "43219/other.bin", strings.NewReader("survivor"), 8, "text/plain"); err != nil {
		t.Fatalf("SFTP Put survivor error: %v", err)
	}

	// Confirm pooled connection reuse (zero extra TCP connections dialed across multiple operations).
	if got := srv.accepted.Load(); got != connsBeforeBatch {
		t.Fatalf("expected pooled SFTP connection reuse (accepted=%d, want %d)", got, connsBeforeBatch)
	}

	rc, err := keyDrv.Open(ctx, "4321/nested/f_0.bin")
	if err != nil {
		t.Fatalf("SFTP Open error: %v", err)
	}
	readBack, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(readBack, largePayload) {
		t.Fatalf("SFTP Open payload mismatch: len=%d err=%v", len(readBack), err)
	}

	if _, err := keyDrv.Open(ctx, "4321/missing.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SFTP Open(missing) = %v, want os.ErrNotExist", err)
	}

	// Single file Delete.
	if err := keyDrv.Delete(ctx, "4321/f_1.bin"); err != nil {
		t.Fatalf("SFTP Delete error: %v", err)
	}
	if _, err := keyDrv.Open(ctx, "4321/f_1.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected 4321/f_1.bin to be deleted, err=%v", err)
	}

	// DeletePrefix("4321/") removes nested tree without touching "43219/other.bin".
	if err := keyDrv.DeletePrefix(ctx, "4321/"); err != nil {
		t.Fatalf("SFTP DeletePrefix(4321/) error: %v", err)
	}
	if _, err := keyDrv.Open(ctx, "4321/nested/f_0.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected 4321/nested/f_0.bin to be deleted by DeletePrefix, err=%v", err)
	}
	survRC, err := keyDrv.Open(ctx, "43219/other.bin")
	if err != nil {
		t.Fatalf("expected 43219/other.bin to survive DeletePrefix(4321/): %v", err)
	}
	_ = survRC.Close()

	// Drop active server-side SSH connections and verify automatic transparent reconnect!
	srv.dropActiveConnections()

	if err := keyDrv.Put(ctx, "7777/reconnected.txt", strings.NewReader("after-drop"), 10, "text/plain"); err != nil {
		t.Fatalf("SFTP Put after dropped connection failed to auto-reconnect: %v", err)
	}
	recRC, err := keyDrv.Open(ctx, "7777/reconnected.txt")
	if err != nil {
		t.Fatalf("SFTP Open after reconnect failed: %v", err)
	}
	recBytes, err := io.ReadAll(recRC)
	_ = recRC.Close()
	if err != nil || string(recBytes) != "after-drop" {
		t.Fatalf("SFTP read after reconnect = %q (err=%v), want after-drop", string(recBytes), err)
	}

	// Concurrent SFTP read/write stress under -race.
	var cwg sync.WaitGroup
	for i := 0; i < 6; i++ {
		cwg.Add(1)
		go func(idx int) {
			defer cwg.Done()
			k := fmt.Sprintf("conc/%d/file.txt", idx)
			msg := fmt.Sprintf("payload-%d", idx)
			if err := keyDrv.Put(ctx, k, strings.NewReader(msg), int64(len(msg)), "text/plain"); err != nil {
				t.Errorf("concurrent Put(%s): %v", k, err)
				return
			}
			r, err := keyDrv.Open(ctx, k)
			if err != nil {
				t.Errorf("concurrent Open(%s): %v", k, err)
				return
			}
			b, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil || string(b) != msg {
				t.Errorf("concurrent read(%s) = %q, err=%v", k, string(b), err)
			}
		}(i)
	}
	cwg.Wait()

	if err := keyDrv.DeletePrefix(ctx, "conc/"); err != nil {
		t.Fatalf("DeletePrefix(conc/) error: %v", err)
	}
}
