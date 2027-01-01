package itemsets

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestClassicDiffPGSidecar verifies the PG-backed classic-diff reads against
// the pg_itemset_classic_diff / _meta sidecars. Gated on
// ITEMSETS_CLASSIC_DIFF_PG_DSN (never NOTTHOTT_DSN); skips when unset.
func TestClassicDiffPGSidecar(t *testing.T) {
	dsn := os.Getenv("ITEMSETS_CLASSIC_DIFF_PG_DSN")
	if dsn == "" {
		t.Skip("ITEMSETS_CLASSIC_DIFF_PG_DSN not set; skipping PG sidecar gate")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	restoreHook := SetClassicDiffTestDataForTest(nil)
	prev := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() {
		platform.SetDefaultPool(prev)
		restoreHook()
		pool.Close()
	})

	var totalRows, metaRows int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_itemset_classic_diff WHERE origin_key = 'diff-itemsets-classic-vs-live'`).Scan(&totalRows); err != nil {
		t.Fatalf("count diff rows: %v", err)
	}
	if totalRows != 545 {
		t.Fatalf("pg_itemset_classic_diff rows = %d, want 545", totalRows)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_itemset_classic_diff_meta WHERE origin_key = 'diff-itemsets-classic-vs-live'`).Scan(&metaRows); err != nil {
		t.Fatalf("count meta rows: %v", err)
	}
	if metaRows != 6 {
		t.Fatalf("pg_itemset_classic_diff_meta rows = %d, want 6", metaRows)
	}

	for _, id := range []int64{1968, 1, 241, 201} {
		var want SetDiffInfo
		if err := pool.QueryRow(ctx, `SELECT id, status, name_changed, members_changed, bonus_ids_changed FROM public.pg_itemset_classic_diff WHERE origin_key = 'diff-itemsets-classic-vs-live' AND id = $1`, id).Scan(
			&want.ID, &want.Status, &want.NameChanged, &want.MembersChanged, &want.BonusIDsChanged); err != nil {
			t.Fatalf("sql sample %d: %v", id, err)
		}
		got, ok := LookupSetClassicDiff(id)
		if !ok {
			t.Fatalf("LookupSetClassicDiff(%d) ok=false, want %+v", id, want)
		}
		if got.ID != want.ID || got.Status != want.Status || got.NameChanged != want.NameChanged || got.MembersChanged != want.MembersChanged || got.BonusIDsChanged != want.BonusIDsChanged {
			t.Errorf("LookupSetClassicDiff(%d) = %+v, want %+v", id, got, want)
		}
		if got.LiveBuild != "1.60.1.71619" || got.EraBuild != "1.15.9.71313" || len(got.LiveSQLiteSHA256) != 64 || len(got.EraSQLiteSHA256) != 64 {
			t.Errorf("LookupSetClassicDiff(%d) meta enrichment = %+v", id, got)
		}
	}
	if _, ok := LookupSetClassicDiff(999999999); ok {
		t.Error("unknown set ID should return ok=false")
	}

	var wantChanged int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_itemset_classic_diff WHERE origin_key = 'diff-itemsets-classic-vs-live' AND status = 'changed_vs_classic'`).Scan(&wantChanged); err != nil {
		t.Fatalf("count changed: %v", err)
	}
	ids, ok := SetClassicDiffIDs("changed_vs_classic")
	if !ok || int64(len(ids)) != wantChanged {
		t.Fatalf("SetClassicDiffIDs(changed_vs_classic) = %d ok=%v, want %d", len(ids), ok, wantChanged)
	}
	if !sort.SliceIsSorted(ids, func(i, j int) bool {
		a, _ := strconv.ParseInt(ids[i], 10, 64)
		b, _ := strconv.ParseInt(ids[j], 10, 64)
		return a < b
	}) {
		t.Errorf("SetClassicDiffIDs not ascending numeric: %v", ids[:min(5, len(ids))])
	}
	if _, ok := SetClassicDiffIDs("bogus"); ok {
		t.Error("invalid status should return ok=false")
	}

	summary := SetClassicDiffSummary()
	var countsRaw []byte
	if err := pool.QueryRow(ctx, `SELECT meta_value_json FROM public.pg_itemset_classic_diff_meta WHERE origin_key = 'diff-itemsets-classic-vs-live' AND meta_key = 'counts'`).Scan(&countsRaw); err != nil {
		t.Fatalf("counts meta: %v", err)
	}
	var counts setDiffCountsJSON
	if err := json.Unmarshal(countsRaw, &counts); err != nil {
		t.Fatalf("counts unmarshal: %v", err)
	}
	if summary.NewInForever != counts.NewInForever || summary.ChangedVsClassic != counts.ChangedVsClassic || summary.Unchanged != counts.Unchanged || summary.Total != counts.Total {
		t.Errorf("summary counts = %+v, want %+v", summary, counts)
	}
	if summary.LiveBuild != "1.60.1.71619" || summary.EraBuild != "1.15.9.71313" || len(summary.LiveSQLiteSHA256) != 64 || len(summary.EraSQLiteSHA256) != 64 {
		t.Errorf("summary meta = %+v", summary)
	}
	// schema_version meta_value_json is the JSON number 1 (meta_text NULL).
	var schemaVersion int
	rows := pool.QueryRow(ctx, `SELECT meta_value_json, meta_text FROM public.pg_itemset_classic_diff_meta WHERE origin_key = 'diff-itemsets-classic-vs-live' AND meta_key = 'schema_version'`)
	var svRaw []byte
	var svText *string
	if err := rows.Scan(&svRaw, &svText); err != nil {
		t.Fatalf("schema_version meta: %v", err)
	}
	if err := json.Unmarshal(svRaw, &schemaVersion); err != nil || schemaVersion != 1 {
		t.Errorf("schema_version meta_value_json = %s err=%v, want JSON number 1", svRaw, err)
	}
	if svText != nil {
		t.Errorf("schema_version meta_text = %q, want NULL", *svText)
	}
}
