package oracle2

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestItemStatFilterLiveSQL exercises oracle2.QueryBrowseRecords against a real
// item_stats sidecar. Opt in with NOTTHOTT_ITEM_STATS_DSN (may carry a search_path
// override pointing at an isolated scratch schema holding only item_stats, e.g.
// ... options='-c search_path=scratch_schema,public'). Skips cleanly when unset
// or when item_stats is not loaded in that search_path.
func TestItemStatFilterLiveSQL(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_ITEM_STATS_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_ITEM_STATS_DSN not set; skipping live item_stats SQL check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	var hasTable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('item_stats') IS NOT NULL`).Scan(&hasTable); err != nil || !hasTable {
		t.Skipf("item_stats table not present in search_path (err=%v); skipping live SQL filter check", err)
	}

	cases := []struct {
		name  string
		token string
		id    int
		min   int
	}{
		{"stamina", "stamina", 7, 1},
		{"crit", "crit", 32, 1},
		{"intellect_min10", "intellect", 5, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := BrowseFilter{StatToken: tc.token, StatTypeID: tc.id, StatMin: tc.min, Page: 1, PageSize: 50}
			res, err := QueryBrowseRecords(ctx, pool, "item", f)
			if err != nil {
				t.Fatalf("QueryBrowseRecords: %v", err)
			}
			var sqlCount int64
			err = pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint FROM public.entities e
WHERE e.kind = 'item' AND EXISTS (
  SELECT 1 FROM item_stats s WHERE s.stat_type_id = $1 AND s.value_int >= $2 AND s.item_id::text = e.id
)`, tc.id, tc.min).Scan(&sqlCount)
			if err != nil {
				t.Fatalf("reference count SQL: %v", err)
			}
			if res.Total != sqlCount {
				t.Errorf("QueryBrowseRecords Total = %d, reference SQL count = %d", res.Total, sqlCount)
			}
			t.Logf("verified count %s = %d (page rows=%d)", tc.name, res.Total, len(res.Rows))

			// EXPLAIN (COSTS OFF) on the filter semi-join: sidecar must use
			// idx_item_stats_type_val and never Seq Scan item_stats.
			exRows, exErr := pool.Query(ctx, `EXPLAIN (COSTS OFF) SELECT e.id FROM public.entities e WHERE e.kind = 'item' AND EXISTS (SELECT 1 FROM item_stats s WHERE s.stat_type_id = $1 AND s.value_int >= $2 AND s.item_id::text = e.id)`, tc.id, tc.min)
			if exErr != nil {
				t.Fatalf("EXPLAIN: %v", exErr)
			}
			var planLines []string
			for exRows.Next() {
				var line string
				if err := exRows.Scan(&line); err != nil {
					t.Fatal(err)
				}
				planLines = append(planLines, line)
			}
			exRows.Close()
			plan := strings.Join(planLines, "\n")
			if strings.Contains(plan, "Seq Scan on item_stats") {
				t.Errorf("EXPLAIN has Seq Scan on sidecar:\n%s", plan)
			}
			if !strings.Contains(plan, "idx_item_stats_type_val") {
				t.Errorf("EXPLAIN does not use idx_item_stats_type_val:\n%s", plan)
			}

			// Warm p95 over 40 executions.
			var durs []time.Duration
			for i := 0; i < 40; i++ {
				start := time.Now()
				r, qerr := QueryBrowseRecords(ctx, pool, "item", BrowseFilter{StatTypeID: tc.id, StatMin: tc.min, Page: 1, PageSize: 50})
				durs = append(durs, time.Since(start))
				if qerr != nil || r.Total != sqlCount {
					t.Fatalf("warm run %d: total=%d err=%v", i, r.Total, qerr)
				}
			}
			sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
			p95 := float64(durs[int(0.95*float64(len(durs))-1)].Microseconds()) / 1000.0
			t.Logf("p95 (%s) = %.3f ms over 40 warm runs", tc.name, p95)
			if p95 >= 100 {
				t.Errorf("p95 %.3f ms >= 100 ms budget", p95)
			}
		})
	}
}

func TestItemStatSidecarAbsenceError(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_ITEM_STATS_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_ITEM_STATS_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Point search_path to a nonexistent schema first then public (public may or may
	// not hold item_stats — only run absence assertion when absent).
	var hasTable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('item_stats') IS NOT NULL`).Scan(&hasTable); err == nil && !hasTable {
		_, err = QueryBrowseRecords(ctx, pool, "item", BrowseFilter{StatTypeID: 7, StatMin: 1, Page: 1, PageSize: 50})
		if err != ErrItemStatsSidecarMissing {
			t.Fatalf("err = %v, want ErrItemStatsSidecarMissing", err)
		}
		if !strings.Contains(err.Error(), "item_stats sidecar not loaded") {
			t.Fatalf("unexpected error text: %v", err)
		}
	}
}
