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
