package coverage_test

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
)

func TestCoverageGapsFromPG(t *testing.T) {
	dsn := os.Getenv("COVERAGE_GAPS_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("COVERAGE_GAPS_TEST_PG_DSN unset")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	prev := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() {
		platform.SetDefaultPool(prev)
		pool.Close()
	})

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_coverage_gaps WHERE origin_key='config-coverage-gaps'`).Scan(&count); err != nil {
		t.Fatalf("count pg_coverage_gaps: %v", err)
	}
	if count != 14 {
		t.Fatalf("pg_coverage_gaps count = %d, want 14", count)
	}

	rows, err := pool.Query(ctx, `SELECT gap_id FROM public.pg_coverage_gaps WHERE origin_key='config-coverage-gaps' ORDER BY sort_idx`)
	if err != nil {
		t.Fatalf("query gap ids: %v", err)
	}
	var wantIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatalf("scan gap id: %v", err)
		}
		wantIDs = append(wantIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("gap id rows: %v", err)
	}
	if len(wantIDs) != 14 {
		t.Fatalf("wantIDs len = %d, want 14", len(wantIDs))
	}

	facts, err := stubCoverageQuerier{}.QueryCoverageFacts(ctx)
	if err != nil {
		t.Fatalf("stub facts: %v", err)
	}
	rep := coverage.BuildReportWithPool(ctx, facts, pool)
	if len(rep.GapEntries) != 14 {
		t.Fatalf("len(rep.GapEntries) = %d, want 14", len(rep.GapEntries))
	}
	for i, want := range wantIDs {
		if rep.GapEntries[i].ID != want {
			t.Errorf("GapEntries[%d].ID = %q, want %q", i, rep.GapEntries[i].ID, want)
		}
	}

	var total, open, toolLimitation, accepted int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status='open'), count(*) FILTER (WHERE status='tool-limitation'), count(*) FILTER (WHERE status='accepted') FROM public.pg_coverage_gaps WHERE origin_key='config-coverage-gaps'`).Scan(&total, &open, &toolLimitation, &accepted); err != nil {
		t.Fatalf("status counts: %v", err)
	}
	wantCounts := map[string]string{
		"total":           strconv.Itoa(total),
		"open":            strconv.Itoa(open),
		"tool_limitation": strconv.Itoa(toolLimitation),
		"accepted":        strconv.Itoa(accepted),
	}
	if len(rep.GapCounterRows) != len(wantCounts) {
		t.Fatalf("len(GapCounterRows) = %d, want %d", len(rep.GapCounterRows), len(wantCounts))
	}
	for _, row := range rep.GapCounterRows {
		want, ok := wantCounts[row.Name]
		if !ok {
			t.Errorf("unexpected GapCounterRow %q", row.Name)
			continue
		}
		if row.Count != want {
			t.Errorf("GapCounterRow %q = %q, want %q", row.Name, row.Count, want)
		}
	}
}
