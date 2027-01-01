package records_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestItemDiffPGSidecarLookupMatchesDirectSQL verifies LookupKindDiffs reads
// the PG pg_diff_* sidecars (origin_key 'artifact-diff-forever-vs-era') and
// matches direct SQL on real producer rows. Gated on
// RECORDS_ITEM_DIFF_TEST_PG_DSN so hermetic CI skips it.
func TestItemDiffPGSidecarLookupMatchesDirectSQL(t *testing.T) {
	dsn := os.Getenv("RECORDS_ITEM_DIFF_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("RECORDS_ITEM_DIFF_TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open RECORDS_ITEM_DIFF_TEST_PG_DSN pool: %v", err)
	}
	defer pool.Close()
	ctx := platform.WithPool(context.Background(), pool)

	dir := t.TempDir()
	t.Setenv("NOTTHOTT_DIFF_POLICY", "live_vs_era")
	t.Setenv("NOTTHOTT_RELEASE_INDEX", filepath.Join(dir, "no-release-index.json"))

	var liveBuild, liveKey string
	if err := pool.QueryRow(ctx, `SELECT meta_value FROM public.pg_diff_meta WHERE origin_key='artifact-diff-forever-vs-era' AND meta_key='live._meta.build_version'`).Scan(&liveBuild); err != nil {
		t.Fatalf("read live build: %v", err)
	}
	_ = pool.QueryRow(ctx, `SELECT COALESCE(meta_value,'') FROM public.pg_diff_meta WHERE origin_key='artifact-diff-forever-vs-era' AND meta_key='live._meta.build_key'`).Scan(&liveKey)

	mapVerdict := func(raw string) string {
		switch raw {
		case "only_live":
			return records.ItemVerdictNew
		case "changed":
			return records.ItemVerdictChanged
		case "unchanged", "only_era":
			return records.ItemVerdictUnchanged
		default:
			return records.ItemVerdictNoVerdict
		}
	}
	changedFields := func(raw string) []string {
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			return nil
		}
		names := make([]string, 0, len(obj))
		for k := range obj {
			names = append(names, k)
		}
		sort.Strings(names)
		return names
	}
	eq := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	checked := 0
	for _, kind := range []string{"item", "spell", "quest"} {
		rows, err := pool.Query(ctx, `SELECT entity_id, verdict, changed_fields_json FROM public.pg_diff_entity WHERE origin_key='artifact-diff-forever-vs-era' AND kind=$1 ORDER BY entity_id LIMIT 60`, kind)
		if err != nil {
			t.Fatalf("direct %s rows: %v", kind, err)
		}
		type ref struct{ verdict, fields string }
		refs := map[string]ref{}
		var ids []string
		for rows.Next() {
			var eid, verdict, fields string
			if err := rows.Scan(&eid, &verdict, &fields); err != nil {
				rows.Close()
				t.Fatalf("scan %s ref: %v", kind, err)
			}
			refs[eid] = ref{verdict, fields}
			ids = append(ids, eid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatalf("direct %s rows err: %v", kind, err)
		}
		if len(ids) == 0 {
			t.Fatalf("no real %s rows in pg_diff_entity", kind)
		}
		const bogusID = "999999999999"
		res := records.LookupKindDiffs(ctx, kind, liveBuild, liveKey, append(append([]string{}, ids...), bogusID))
		if res.Status != records.ItemDiffStatusOK {
			t.Fatalf("%s lookup status = %q, want ok (live %s)", kind, res.Status, liveBuild)
		}
		for _, id := range ids {
			r := refs[id]
			got := res.VerdictFor(id)
			if want := mapVerdict(r.verdict); got.Verdict != want {
				t.Errorf("%s %s verdict = %q, want %q (raw %q)", kind, id, got.Verdict, want, r.verdict)
			}
			if r.verdict == "changed" {
				if want := changedFields(r.fields); !eq(got.ChangedFields, want) {
					t.Errorf("%s %s changed_fields = %v, want %v", kind, id, got.ChangedFields, want)
				}
			}
			checked++
		}
		if got := res.VerdictFor(bogusID); got.Verdict != records.ItemVerdictNoVerdict {
			t.Errorf("%s bogus id verdict = %q, want no_verdict", kind, got.Verdict)
		}
	}
	if checked < 50 {
		t.Fatalf("checked only %d real entity IDs, want >= 50", checked)
	}

	// Negative control: rows under any other origin_key must not leak, and a
	// kind lookup must not return another kind's verdict for an id that
	// exists only in the other kind.
	var wrongOrigin int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.pg_diff_entity WHERE origin_key='artifact-diff-WRONG'`).Scan(&wrongOrigin); err != nil {
		t.Fatalf("wrong origin count: %v", err)
	}
	if wrongOrigin != 0 {
		t.Fatalf("unexpected rows under wrong origin_key: %d", wrongOrigin)
	}
	var itemOnlyID string
	err = pool.QueryRow(ctx, `SELECT e.entity_id FROM public.pg_diff_entity e WHERE e.origin_key='artifact-diff-forever-vs-era' AND e.kind='item' AND NOT EXISTS (SELECT 1 FROM public.pg_diff_entity s WHERE s.origin_key='artifact-diff-forever-vs-era' AND s.kind='spell' AND s.entity_id=e.entity_id) ORDER BY e.entity_id LIMIT 1`).Scan(&itemOnlyID)
	if err != nil {
		t.Fatalf("find item-only id: %v", err)
	}
	res := records.LookupKindDiffs(ctx, "spell", liveBuild, liveKey, []string{itemOnlyID})
	if res.Status != records.ItemDiffStatusOK {
		t.Fatalf("spell lookup of item-only id status = %q, want ok", res.Status)
	}
	if got := res.VerdictFor(itemOnlyID); got.Verdict != records.ItemVerdictNoVerdict {
		t.Errorf("spell lookup leaked item verdict for %s: %q, want no_verdict", itemOnlyID, got.Verdict)
	}
	// Unsupported kinds stay unavailable and never read the sidecar.
	if res := records.LookupKindDiffs(ctx, "npc", liveBuild, liveKey, []string{itemOnlyID}); res.Status != records.ItemDiffStatusUnavailable {
		t.Errorf("npc lookup status = %q, want diff_unavailable", res.Status)
	}
}
