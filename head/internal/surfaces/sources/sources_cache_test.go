package sources

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTTLCacheFreshWithinTTLAndExpiry(t *testing.T) {
	var calls atomic.Int32
	var c ttlCache[int]
	load := func() (int, error) {
		n := int(calls.Add(1))
		return n, nil
	}
	v1, err := c.get(time.Second, load)
	if err != nil || v1 != 1 {
		t.Fatalf("first get = %d, %v; want 1, nil", v1, err)
	}
	v2, err := c.get(time.Second, load)
	if err != nil || v2 != 1 {
		t.Fatalf("second get = %d, %v; want cached 1, nil", v2, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("load calls within TTL = %d, want 1", got)
	}

	var expCalls atomic.Int32
	var exp ttlCache[int]
	expLoad := func() (int, error) {
		n := int(expCalls.Add(1))
		return n, nil
	}
	if v, err := exp.get(10*time.Millisecond, expLoad); err != nil || v != 1 {
		t.Fatalf("expiry first get = %d, %v; want 1, nil", v, err)
	}
	time.Sleep(25 * time.Millisecond)
	if v, err := exp.get(10*time.Millisecond, expLoad); err != nil || v != 2 {
		t.Fatalf("expiry second get = %d, %v; want reloaded 2, nil", v, err)
	}
	if got := expCalls.Load(); got != 2 {
		t.Fatalf("expiry load calls = %d, want 2", got)
	}
}

func TestTTLCacheErrorNotCached(t *testing.T) {
	sentinel := errors.New("load failed")
	var calls atomic.Int32
	var c ttlCache[int]
	failing := func() (int, error) {
		calls.Add(1)
		return 0, sentinel
	}
	if _, err := c.get(time.Second, failing); !errors.Is(err, sentinel) {
		t.Fatalf("error get err = %v, want %v", err, sentinel)
	}
	// Next call must retry load, not serve a cached/stale value.
	ok := func() (int, error) {
		calls.Add(1)
		return 7, nil
	}
	v, err := c.get(time.Second, ok)
	if err != nil || v != 7 {
		t.Fatalf("retry get = %d, %v; want 7, nil", v, err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("load calls after error+retry = %d, want 2", got)
	}
	// Success is now cached.
	if v, err := c.get(time.Second, failing); err != nil || v != 7 {
		t.Fatalf("cached get = %d, %v; want 7, nil", v, err)
	}

	// Expire a warm cache, then fail: error must surface (no stale value),
	// and the following call must retry load.
	var c2 ttlCache[string]
	if v, err := c2.get(10*time.Millisecond, func() (string, error) { return "warm", nil }); err != nil || v != "warm" {
		t.Fatalf("warm get = %q, %v; want warm, nil", v, err)
	}
	time.Sleep(25 * time.Millisecond)
	if v, err := c2.get(10*time.Millisecond, func() (string, error) { return "", sentinel }); !errors.Is(err, sentinel) || v != "" {
		t.Fatalf("expired+error get = %q, %v; want empty, %v (no stale serve)", v, err, sentinel)
	}
	if v, err := c2.get(10*time.Millisecond, func() (string, error) { return "fresh", nil }); err != nil || v != "fresh" {
		t.Fatalf("post-error retry = %q, %v; want fresh, nil", v, err)
	}
}

func TestTTLCacheSingleFlightConcurrent(t *testing.T) {
	var calls atomic.Int32
	var c ttlCache[int]
	load := func() (int, error) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		return 42, nil
	}
	const goroutines = 32
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]int, goroutines)
	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			v, err := c.get(time.Second, load)
			results[idx] = v
			errs[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()
	for i := range results {
		if errs[i] != nil || results[i] != 42 {
			t.Fatalf("goroutine %d = %d, %v; want 42, nil", i, results[i], errs[i])
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("single-flight load calls = %d, want 1", got)
	}
}

func TestPoolConflictCacheSliceCopyIsolation(t *testing.T) {
	t.Cleanup(resetPoolConflictCachesForTest)
	seed := []ConflictRow{
		{Kind: "item", EntityID: "117", Property: "drop_rate", ValueJSON: `1`, OriginKey: "origin-a", Rank: "normal"},
		{Kind: "item", EntityID: "117", Property: "drop_rate", ValueJSON: `2`, OriginKey: "origin-b", Rank: "normal"},
	}
	var c ttlCache[[]ConflictRow]
	cached, err := c.get(time.Second, func() ([]ConflictRow, error) {
		return copyConflictRows(seed), nil
	})
	if err != nil {
		t.Fatalf("load cached: %v", err)
	}
	first := copyConflictRows(cached)
	first[0].Kind = "mutated"
	first[1].ValueJSON = "mutated"
	cached2, err := c.get(time.Second, func() ([]ConflictRow, error) {
		t.Fatal("load must not run within TTL")
		return nil, nil
	})
	if err != nil {
		t.Fatalf("cached read: %v", err)
	}
	second := copyConflictRows(cached2)
	if !reflect.DeepEqual(second, seed) {
		t.Fatalf("cached rows after mutation = %+v, want %+v", second, seed)
	}
	if cached[0].Kind != "item" || cached[1].ValueJSON != "2" {
		t.Fatalf("underlying cached slice mutated: %+v", cached)
	}
	// nil stays nil, matching uncached ConflictDetails absent/empty behaviour.
	if got := copyConflictRows(nil); got != nil {
		t.Fatalf("copyConflictRows(nil) = %v, want nil", got)
	}
}

func TestPoolConflictCachesKeyedByPoolPointer(t *testing.T) {
	t.Cleanup(resetPoolConflictCachesForTest)
	resetPoolConflictCachesForTest()
	p1 := &pgxpool.Pool{}
	p2 := &pgxpool.Pool{}
	c1 := cachesForPool(p1)
	c2 := cachesForPool(p2)
	if c1 == c2 {
		t.Fatal("distinct pools share a cache entry")
	}
	if again := cachesForPool(p1); again != c1 {
		t.Fatal("same pool pointer must return the same cache entry")
	}
	if _, err := c1.count.get(time.Second, func() (conflictCountVal, error) {
		return conflictCountVal{count: 5, present: true}, nil
	}); err != nil {
		t.Fatalf("seed c1: %v", err)
	}
	var c2Loads atomic.Int32
	v, err := c2.count.get(time.Second, func() (conflictCountVal, error) {
		c2Loads.Add(1)
		return conflictCountVal{count: 9, present: true}, nil
	})
	if err != nil || v.count != 9 || c2Loads.Load() != 1 {
		t.Fatalf("c2 isolated get = %+v, %v loads=%d; want count 9, nil, 1", v, err, c2Loads.Load())
	}
	resetPoolConflictCachesForTest()
	if fresh := cachesForPool(p1); fresh == c1 {
		t.Fatal("reset must clear pool cache entries")
	}
	if conflictCacheTTL != 15*time.Second {
		t.Fatalf("conflictCacheTTL = %v, want 15s", conflictCacheTTL)
	}
}

func TestWithQuerierBypassesPoolConflictCache(t *testing.T) {
	t.Cleanup(resetPoolConflictCachesForTest)
	resetPoolConflictCachesForTest()
	a := populatedStub()
	a.confN = 3
	recA, _ := serveSources(t, a)
	if recA.Code != 200 || !strings.Contains(recA.Body.String(), "Showing first 2 of 3 differences") {
		t.Fatalf("stub A status=%d, want 200 with count 3", recA.Code)
	}
	b := populatedStub()
	b.confN = 9999
	recB, _ := serveSources(t, b)
	if recB.Code != 200 || !strings.Contains(recB.Body.String(), "Showing first 2 of 9,999 differences") {
		t.Fatalf("stub B status=%d body missing own count 9,999 (served from pool cache?)", recB.Code)
	}
	c := populatedStub()
	c.confN = 3
	recC, _ := serveSources(t, c)
	if !strings.Contains(recC.Body.String(), "Showing first 2 of 3 differences") || strings.Contains(recC.Body.String(), "9,999") {
		t.Fatal("stub C must reflect its own values, never a previous stub's")
	}
}

func TestPoolConflictCachePGIntegration(t *testing.T) {
	dsn := os.Getenv("SOURCES_CACHE_TEST_DSN")
	if dsn == "" {
		t.Skip("SOURCES_CACHE_TEST_DSN unset; opt-in PG cache test skipped")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	t.Cleanup(resetPoolConflictCachesForTest)
	resetPoolConflictCachesForTest()

	entity1 := "999999991"
	entity2 := "999999992"
	origins := []string{"sources-cache-test-a", "sources-cache-test-b"}
	snapshotIDs := map[string]int64{}
	for i, origin := range origins {
		if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1, $1, $1, 'MIT', 'cache test', 'https://example.invalid/cache-test', 'third_party', '')
			ON CONFLICT (origin_key) DO NOTHING`, origin); err != nil {
			t.Fatalf("insert registry %s: %v", origin, err)
		}
		var sid int64
		err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots
			(origin_key, source_commit, client_build, file_path, file_sha256, row_count)
			VALUES ($1, 'cache-test', '1.60.1.71619', $2, $3, 1)
			ON CONFLICT (origin_key, file_path, file_sha256) DO NOTHING
			RETURNING snapshot_id`, origin, "cache-test/"+origin+".txt", "sha-"+origin).Scan(&sid)
		if err != nil {
			// Row already existed from a prior run: read its id back.
			if qerr := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots
				WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3`, origin, "cache-test/"+origin+".txt", "sha-"+origin).Scan(&sid); qerr != nil {
				t.Fatalf("insert/read snapshot %s: %v (fallback %v)", origin, err, qerr)
			}
		}
		snapshotIDs[origin] = sid
		_ = i
	}
	defer func() {
		cctx := context.Background()
		_, _ = pool.Exec(cctx, `DELETE FROM public.statement_assertions WHERE entity_id IN ($1,$2)`, entity1, entity2)
		_, _ = pool.Exec(cctx, `DELETE FROM public.source_snapshots WHERE origin_key = ANY($1)`, origins)
		_, _ = pool.Exec(cctx, `DELETE FROM public.source_registry WHERE origin_key = ANY($1)`, origins)
	}()

	insertConflict := func(entity string) {
		t.Helper()
		for i, origin := range origins {
			val := `{"cache_test":1}`
			if i == 1 {
				val = `{"cache_test":2}`
			}
			if _, err := pool.Exec(ctx, `INSERT INTO public.statement_assertions
				(kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer)
				VALUES ('item', $1, 'drop_rate', $2::jsonb, 'normal', $3, $4, 'cache-test')
				ON CONFLICT DO NOTHING`, entity, val, origin, snapshotIDs[origin]); err != nil {
				t.Fatalf("insert assertion %s/%s: %v", entity, origin, err)
			}
		}
	}
	insertConflict(entity1)

	var directCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.v_fact_conflicts`).Scan(&directCount); err != nil {
		t.Fatalf("direct conflict count: %v", err)
	}

	q := poolQuerier{pool: pool}
	coldStart := time.Now()
	count1, present1, err := q.ConflictCount(ctx)
	if err != nil {
		t.Fatalf("cold ConflictCount: %v", err)
	}
	details1, err := q.ConflictDetails(ctx)
	if err != nil {
		t.Fatalf("cold ConflictDetails: %v", err)
	}
	coldElapsed := time.Since(coldStart)
	if !present1 || count1 != directCount {
		t.Fatalf("cold ConflictCount = %d present=%v, want exact DB %d true", count1, present1, directCount)
	}
	if len(details1) == 0 {
		t.Fatal("cold ConflictDetails empty, want preview rows")
	}

	// A brand-new conflict must be invisible while the cache is fresh.
	insertConflict(entity2)
	var directAfter int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.v_fact_conflicts`).Scan(&directAfter); err != nil {
		t.Fatalf("direct count after insert: %v", err)
	}
	if directAfter != count1+1 {
		t.Fatalf("direct count after insert = %d, want cold %d + 1", directAfter, count1)
	}
	warmStart := time.Now()
	count2, present2, err := q.ConflictCount(ctx)
	if err != nil {
		t.Fatalf("cached ConflictCount: %v", err)
	}
	details2, err := q.ConflictDetails(ctx)
	if err != nil {
		t.Fatalf("cached ConflictDetails: %v", err)
	}
	warmElapsed := time.Since(warmStart)
	t.Logf("cold ConflictCount+ConflictDetails=%v cached=%v cold_ms=%d warm_ms=%d",
		coldElapsed, warmElapsed, coldElapsed.Milliseconds(), warmElapsed.Milliseconds())
	if !present2 || count2 != count1 {
		t.Fatalf("cached ConflictCount = %d present=%v, want pre-insert %d true (cache must serve)", count2, present2, count1)
	}
	if !reflect.DeepEqual(details2, details1) {
		t.Fatalf("cached ConflictDetails changed within TTL:\ncold=%+v\ncached=%+v", details1, details2)
	}

	resetPoolConflictCachesForTest()
	count3, present3, err := q.ConflictCount(ctx)
	if err != nil {
		t.Fatalf("post-reset ConflictCount: %v", err)
	}
	if !present3 || count3 != directAfter {
		t.Fatalf("post-reset ConflictCount = %d present=%v, want %d true", count3, present3, directAfter)
	}
}
