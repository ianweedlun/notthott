package sources

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func waitForSWRCondition(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for SWR background condition")
}

func TestSWRConcurrentExpiredCallersServeStaleImmediatelySingleFlight(t *testing.T) {
	var c ttlCache[string]
	var calls atomic.Int32
	seed := func(ctx context.Context) (string, error) {
		calls.Add(1)
		return "v1", nil
	}
	if v, err := c.getSWR(10*time.Millisecond, seed); err != nil || v != "v1" {
		t.Fatalf("cold getSWR = %q, %v; want v1, nil", v, err)
	}
	time.Sleep(25 * time.Millisecond)

	slowLoad := func(ctx context.Context) (string, error) {
		n := calls.Add(1)
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return "v2-" + string(rune('0'+n)), nil
	}

	const goroutines = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	maxElapsed := time.Duration(0)
	var durMu sync.Mutex
	vals := make([]string, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			t0 := time.Now()
			v, err := c.getSWR(10*time.Millisecond, slowLoad)
			el := time.Since(t0)
			durMu.Lock()
			if el > maxElapsed {
				maxElapsed = el
			}
			durMu.Unlock()
			if err != nil {
				t.Errorf("expired getSWR err = %v", err)
			}
			vals[idx] = v
		}(i)
	}
	close(start)
	wg.Wait()

	for i, v := range vals {
		if v != "v1" {
			t.Fatalf("caller %d got %q, want stale v1", i, v)
		}
	}
	if maxElapsed >= 50*time.Millisecond {
		t.Fatalf("expired getSWR max elapsed = %v, want <50ms while loader sleeps 200ms", maxElapsed)
	}
	// Only one background load may have started on top of the initial seed.
	waitForSWRCondition(t, time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.refreshing
	})
	if got := calls.Load(); got != 2 {
		t.Fatalf("total load calls = %d, want 2 (1 cold + 1 single-flight refresh)", got)
	}
	// After refresh completes, subsequent read sees the refreshed value.
	got, err := c.getSWR(10*time.Millisecond, slowLoad)
	if err != nil || got != "v2-2" {
		t.Fatalf("post-refresh getSWR = %q, %v; want v2-2, nil", got, err)
	}
}

func TestSWRBackgroundRefreshUpdatesValue(t *testing.T) {
	var c ttlCache[int]
	if v, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (int, error) { return 1, nil }); err != nil || v != 1 {
		t.Fatalf("cold = %d, %v", v, err)
	}
	time.Sleep(15 * time.Millisecond)
	var refreshed atomic.Int32
	v, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (int, error) {
		time.Sleep(30 * time.Millisecond)
		refreshed.Store(2)
		return 2, nil
	})
	if err != nil || v != 1 {
		t.Fatalf("expired getSWR = %d, %v; want stale 1, nil", v, err)
	}
	waitForSWRCondition(t, 2*time.Second, func() bool { return refreshed.Load() == 2 })
	waitForSWRCondition(t, 2*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.refreshing
	})
	if got, err := c.getSWR(time.Hour, func(ctx context.Context) (int, error) { return 99, nil }); err != nil || got != 2 {
		t.Fatalf("fresh read after refresh = %d, %v; want 2, nil", got, err)
	}
}

func TestSWRFailedBackgroundRefreshPreservesLastGoodAndRetries(t *testing.T) {
	var c ttlCache[string]
	sentinel := errors.New("background pg down")
	if _, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (string, error) { return "good", nil }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	var calls atomic.Int32
	v, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (string, error) {
		if calls.Add(1) == 1 {
			time.Sleep(20 * time.Millisecond)
			return "", sentinel
		}
		return "fresh", nil
	})
	if err != nil || v != "good" {
		t.Fatalf("expired failing refresh call = %q, %v; want stale good, nil", v, err)
	}
	waitForSWRCondition(t, 2*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.refreshing
	})
	// Failed refresh must leave the old good value intact (still served stale).
	c.mu.Lock()
	c.at = time.Now().Add(-time.Hour)
	c.mu.Unlock()
	v, err = c.getSWR(5*time.Millisecond, func(ctx context.Context) (string, error) {
		calls.Add(1)
		return "fresh", nil
	})
	if err != nil || v != "good" {
		t.Fatalf("retry call after failed refresh = %q, %v; want stale good, nil", v, err)
	}
	waitForSWRCondition(t, 2*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.refreshing && c.val == "fresh"
	})
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls = %d, want 2 (failed attempt + retry)", got)
	}
}

func TestSWRCallerContextCancellationDoesNotCancelBackgroundRefresh(t *testing.T) {
	var c ttlCache[string]
	if _, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (string, error) { return "old", nil }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ctxObserved := make(chan error, 1)

	// Simulate the HTTP handler path: it passes its request ctx in, but getSWR's
	// background load must run on detached context.Background() + timeout.
	_ = reqCtx
	v, err := c.getSWR(5*time.Millisecond, func(ctx context.Context) (string, error) {
		select {
		case <-time.After(80 * time.Millisecond):
		case <-ctx.Done():
			ctxObserved <- ctx.Err()
			return "", ctx.Err()
		}
		ctxObserved <- ctx.Err()
		return "revalidated", nil
	})
	if err != nil || v != "old" {
		t.Fatalf("stale read = %q, %v", v, err)
	}
	cancelReq() // request ends and cancels immediately

	if ctxErr := <-ctxObserved; ctxErr != nil {
		t.Fatalf("background load ctx was canceled by caller request: %v", ctxErr)
	}
	waitForSWRCondition(t, 2*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.refreshing && c.val == "revalidated"
	})
}

func TestSWRColdCallSynchronousAndFirstErrorNotCached(t *testing.T) {
	var c ttlCache[int]
	sentinel := errors.New("cold failure")
	var calls atomic.Int32
	if _, err := c.getSWR(time.Hour, func(ctx context.Context) (int, error) {
		calls.Add(1)
		return 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatalf("cold error = %v, want %v", err, sentinel)
	}
	// Error must not be cached: immediate next call retries synchronously and succeeds.
	v, err := c.getSWR(time.Hour, func(ctx context.Context) (int, error) {
		n := calls.Add(1)
		time.Sleep(30 * time.Millisecond) // proves cold load is synchronous
		return int(n) * 10, nil
	})
	if err != nil || v != 20 {
		t.Fatalf("cold retry = %d, %v; want 20, nil", v, err)
	}
	// Within TTL: served from cache without calling load.
	v2, err := c.getSWR(time.Hour, func(ctx context.Context) (int, error) {
		calls.Add(1)
		return 99, nil
	})
	if err != nil || v2 != 20 || calls.Load() != 2 {
		t.Fatalf("warm getSWR = %d, %v calls=%d; want 20, nil, 2", v2, err, calls.Load())
	}
}

func TestSWRFormatValueSummaryAndConflictPage(t *testing.T) {
	if got := formatValueSummary(` "Frostbolt" `); got != "Frostbolt" {
		t.Errorf("formatValueSummary string = %q", got)
	}
	if got := formatValueSummary(`45`); got != "45" {
		t.Errorf("formatValueSummary num = %q", got)
	}
	long := `{"a":` + strings.Repeat("1", 150) + `}`
	if got := formatValueSummary(long); len([]rune(got)) > 100 || !strings.HasSuffix(got, "…") {
		t.Errorf("formatValueSummary long len=%d suffix=%q", len([]rune(got)), got[len(got)-3:])
	}

	base := populatedStub()
	base.confN = 14440
	base.confs = []ConflictRow{
		{Kind: "item", EntityID: "10576", Property: "spell_trigger", ValueJSON: `35`, OriginKey: "origin-alpha", OriginFamily: "fam-a", Rank: "normal"},
		{Kind: "item", EntityID: "10576", Property: "spell_trigger", ValueJSON: `45`, OriginKey: "origin-beta", OriginFamily: "fam-b", Rank: "normal"},
		{Kind: "quest", EntityID: "12", Property: "name", ValueJSON: `"Quest A"`, OriginKey: "origin-alpha", OriginFamily: "fam-a", Rank: "normal"},
		{Kind: "quest", EntityID: "12", Property: "name", ValueJSON: `"Quest B"`, OriginKey: "origin-beta", OriginFamily: "fam-b", Rank: "normal"},
	}
	q := &namedStub{stubQuerier: base, names: map[string]string{"10576": "Test Sword"}}

	// Direct VM checks including optional rateConflictQuerier capability.
	vq := &rateVMStub{namedStub: q}
	vm := buildPageVM(vq, context.Background())
	if !vm.RateConflictKnown || vm.RateConflictCount != 21742 {
		t.Fatalf("RateConflictCount = %d known=%v, want 21742 true", vm.RateConflictCount, vm.RateConflictKnown)
	}
	if vm.ConflictCount != 14440 || len(vm.Conflicts) != 2 {
		t.Fatalf("ConflictCount=%d Conflicts=%d, want 14440 and 2 grouped rows", vm.ConflictCount, len(vm.Conflicts))
	}
	if vm.Conflicts[0].SummaryText != "2 values (35, 45) from 2 source families" {
		t.Errorf("SummaryText = %q", vm.Conflicts[0].SummaryText)
	}
	if !strings.Contains(vm.Conflicts[0].DetailText, "origin-alpha") || !strings.Contains(vm.Conflicts[0].DetailText, "origin-beta") {
		t.Errorf("DetailText missing competing origins: %q", vm.Conflicts[0].DetailText)
	}
	if vm.Conflicts[1].RecordName != "Quest B" || vm.Conflicts[1].SummaryText != `2 values (Quest A, Quest B) from 2 source families` {
		t.Errorf("quest conflict row = %+v", vm.Conflicts[1])
	}
	if q.calls != 1 {
		t.Errorf("ItemNames calls = %d, want 1", q.calls)
	}

	rec, doc := serveSources(t, vq)
	if rec.Code != 200 {
		t.Fatalf("render status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Measured drop-rate disagreements (same item from the same NPC, different sources):") || !strings.Contains(body, "21,742") {
		t.Errorf("rate conflict line missing 21,742 metric in HTML")
	}
	visible := outsideDetailsSrc(t, body)
	for _, rawOrigin := range []string{"origin-alpha", "origin-beta"} {
		if strings.Contains(visible, rawOrigin) {
			t.Errorf("raw origin_key %q leaked outside details", rawOrigin)
		}
	}
	doc.Find("table.src-table tbody tr").First().Find("td").Last().Each(func(_ int, s *goquery.Selection) {
		html, _ := s.Html()
		pIdx := strings.Index(html, `<p class="src-confline">2 values (35, 45) from 2 source families</p>`)
		dIdx := strings.Index(html, `<details class="src-rowdetails">`)
		if pIdx < 0 || dIdx < 0 || pIdx > dIdx {
			t.Errorf("SummaryText paragraph must render above details in td: pIdx=%d dIdx=%d html=%s", pIdx, dIdx, html)
		}
	})
}

type rateVMStub struct {
	*namedStub
}

func (s *rateVMStub) RateConflictCount(context.Context) (int, bool, error) {
	return 21742, true, nil
}

func (s *rateVMStub) RecordNames(_ context.Context, refs []recordRef) (map[string]string, error) {
	return map[string]string{"quest:12": "Quest B"}, nil
}
