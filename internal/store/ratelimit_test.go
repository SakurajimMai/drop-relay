package store

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vitoolbox/internal/config"
)

func TestPerIPRateLimit_WindowFrequencyActiveCapConcurrencyAndDebounce(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.CleanupInterval = time.Hour
	cfg.IPUploadLimitCount = 3
	cfg.IPUploadWindowSec = 60
	cfg.IPMaxActiveItems = 10

	st, err := New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)

	now := time.Now()
	var clockMu sync.Mutex
	st.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	ipA := "203.0.113.10"
	ipB := "198.51.100.88"

	// 1. Sliding window frequency limit: 3 creations from ipA succeed, 4th fails with RateLimitReasonWindowFrequency
	for i := 0; i < 3; i++ {
		if _, _, err := st.CreateTextItem(CreateOptions{
			Kind:       KindTxt,
			TTLSeconds: 600,
			ClientIP:   ipA,
		}, []byte(fmt.Sprintf("note-%d", i))); err != nil {
			t.Fatalf("create #%d for ipA failed: %v", i+1, err)
		}
	}
	_, _, err = st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ipA}, []byte("blocked"))
	var rlErr *RateLimitError
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rlErr) || rlErr.Reason != RateLimitReasonWindowFrequency || rlErr.RetryAfterSec <= 0 {
		t.Fatalf("expected RateLimitReasonWindowFrequency for ipA 4th item, got %v (%+v)", err, rlErr)
	}

	// Other public user ipB is completely unaffected
	if _, _, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ipB}, []byte("other-user")); err != nil {
		t.Fatalf("expected ipB unaffected by ipA rate limit, got %v", err)
	}

	// Advance past 60s window -> ipA frequency window resets!
	advanceClock(61 * time.Second)
	if err := st.CheckIPCreateAllowed(ipA); err != nil {
		t.Fatalf("expected ipA allowed after 61s window elapsed, got %v", err)
	}

	// 2. Concurrent active items cap per IP + immediate release upon burn/destroy
	pol := st.Policy()
	pol.IPUploadLimitCount = 0 // disable frequency limit to test active cap in isolation
	pol.IPMaxActiveItems = 2
	if _, err := st.Admin().UpdatePolicy(pol); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}

	ipC := "192.0.2.55"
	v1, tok1, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, BurnAfterRead: true, ClientIP: ipC}, []byte("c1"))
	if err != nil {
		t.Fatalf("ipC item 1: %v", err)
	}
	_, _, err = st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ipC}, []byte("c2"))
	if err != nil {
		t.Fatalf("ipC item 2: %v", err)
	}
	// 3rd active item from ipC must be rejected with RateLimitReasonActiveItemsCap
	_, _, err = st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ipC}, []byte("c3"))
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rlErr) || rlErr.Reason != RateLimitReasonActiveItemsCap {
		t.Fatalf("expected RateLimitReasonActiveItemsCap on 3rd active item, got %v (%+v)", err, rlErr)
	}

	// Destroying item 1 immediately frees ipC's active slot!
	if err := st.Destroy(v1.Code, "", tok1); err != nil {
		t.Fatalf("Destroy v1: %v", err)
	}
	if _, _, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ipC}, []byte("c3-now-ok")); err != nil {
		t.Fatalf("expected ipC immediately unblocked after destroying item 1, got %v", err)
	}

	// 3. Parallel burst race test: 20 goroutines from ipD racing when IPMaxActiveItems = 3 -> strictly 3 succeed!
	pol.IPMaxActiveItems = 3
	_, _ = st.Admin().UpdatePolicy(pol)
	ipD := "198.51.100.200"

	var wg sync.WaitGroup
	var okCount int32
	var limitCount int32
	for g := 0; g < 20; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _, cErr := st.CreateTextItem(CreateOptions{
				Kind:       KindTxt,
				TTLSeconds: 600,
				ClientIP:   ipD,
			}, []byte(fmt.Sprintf("race-%d", idx)))
			if cErr == nil {
				atomic.AddInt32(&okCount, 1)
			} else if errors.Is(cErr, ErrRateLimited) {
				atomic.AddInt32(&limitCount, 1)
			}
		}(g)
	}
	wg.Wait()
	if okCount != 3 || limitCount != 17 {
		t.Fatalf("concurrent per-IP cap race failed: ok=%d limited=%d (want ok=3 limited=17)", okCount, limitCount)
	}

	// 4. Audit anti-amplification debounce verification
	ipFlood := "203.0.113.250"
	should1, sup1 := st.ShouldAuditRateLimit(ipFlood)
	if !should1 || sup1 != 0 {
		t.Fatalf("first rate-limit audit should log with suppressed=0, got should=%t sup=%d", should1, sup1)
	}
	for i := 0; i < 25; i++ {
		shouldN, _ := st.ShouldAuditRateLimit(ipFlood)
		if shouldN {
			t.Fatalf("expected debounced audit suppression within 10s window at iter %d", i)
		}
	}
	advanceClock(11 * time.Second)
	should2, sup2 := st.ShouldAuditRateLimit(ipFlood)
	if !should2 || sup2 != 25 {
		t.Fatalf("expected post-window audit log with suppressed=25, got should=%t sup=%d", should2, sup2)
	}
}

func TestPerIPDualSizeLimits_ActiveStorageAndWindowTraffic(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.CleanupInterval = time.Hour
	cfg.MaxTextBytes = 4 * 1024 * 1024 // allow 4 MB text items for testing MB quotas
	cfg.IPUploadLimitCount = 0
	cfg.IPMaxActiveItems = 0
	cfg.IPMaxActiveMB = 1   // 1 MB active storage cap per IP
	cfg.IPUploadMaxMB = 2   // 2 MB cumulative upload traffic per 60s window per IP
	cfg.IPUploadWindowSec = 60

	st, err := New(cfg)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(st.Close)

	now := time.Now()
	st.nowFn = func() time.Time { return now }

	ip := "198.51.100.77"
	otherIP := "203.0.113.99"
	chunk700KB := make([]byte, 700*1024)
	for i := range chunk700KB {
		chunk700KB[i] = 'a'
	}

	// 1. First 700 KB item succeeds (active = 700 KB <= 1 MB, traffic = 700 KB <= 2 MB)
	v1, tok1, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ip}, chunk700KB)
	if err != nil {
		t.Fatalf("1st 700KB create failed: %v", err)
	}

	// 2. Second 700 KB item exceeds IPMaxActiveMB (1.4 MB > 1 MB) -> IP_ACTIVE_STORAGE_EXCEEDED
	_, _, err = st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ip}, chunk700KB)
	var rlErr *RateLimitError
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rlErr) ||
		rlErr.Reason != RateLimitReasonActiveBytesCap || rlErr.ErrorCode != "IP_ACTIVE_STORAGE_EXCEEDED" {
		t.Fatalf("expected IP_ACTIVE_STORAGE_EXCEEDED, got err=%v rl=%+v", err, rlErr)
	}

	// Other IP is unaffected
	if _, _, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: otherIP}, chunk700KB); err != nil {
		t.Fatalf("expected otherIP unaffected, got %v", err)
	}

	// 3. Destroying v1 immediately frees active storage for ip, allowing 2nd and 3rd upload-then-destroy cycles
	if err := st.Destroy(v1.Code, "", tok1); err != nil {
		t.Fatalf("Destroy v1: %v", err)
	}
	v2, tok2, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ip}, chunk700KB)
	if err != nil {
		t.Fatalf("2nd 700KB create after destroy should succeed (cumulative traffic 1.4MB <= 2MB): %v", err)
	}
	_ = st.Destroy(v2.Code, "", tok2)

	// 4. Third 700 KB upload within the same 60s window pushes cumulative window traffic to 2.1 MB > 2 MB!
	// Even though active storage is 0 B, IPUploadMaxMB catches the upload-then-delete bandwidth flood!
	_, _, err = st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ip}, chunk700KB)
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rlErr) ||
		rlErr.Reason != RateLimitReasonWindowTraffic || rlErr.ErrorCode != "IP_UPLOAD_TRAFFIC_EXCEEDED" {
		t.Fatalf("expected IP_UPLOAD_TRAFFIC_EXCEEDED on 2.1MB window traffic, got err=%v rl=%+v", err, rlErr)
	}

	// 5. After 61s window slides past, traffic quota resets cleanly
	now = now.Add(61 * time.Second)
	if _, _, err := st.CreateTextItem(CreateOptions{Kind: KindTxt, TTLSeconds: 600, ClientIP: ip}, chunk700KB); err != nil {
		t.Fatalf("expected traffic quota reset after 61s, got %v", err)
	}
}
