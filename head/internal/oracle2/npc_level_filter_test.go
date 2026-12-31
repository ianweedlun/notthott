package oracle2

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestNPCLevelFilterPredicateSQL is a hermetic structural check: NPC level is
// stored as a 2-element JSON array [low, high] in field_provenance_mat, so the
// npc browse LevelMin/LevelMax predicates must use band overlap over the array
// elements (high >= min, low <= max) rather than the scalar #>> '{}' cast.
func TestNPCLevelFilterPredicateSQL(t *testing.T) {
	src, err := os.ReadFile("queries.go")
	if err != nil {
		t.Fatalf("read queries.go: %v", err)
	}
	text := string(src)
	// QueryBrowseOptions also has a `case "npc":` branch; pick the browse-records
	// branch by locating the npc case that references lv.value_json.
	var npcBranch string
	for i := 0; ; {
		rel := strings.Index(text[i:], "	case \"npc\":\n")
		if rel < 0 {
			break
		}
		start := i + rel
		rest := text[start:]
		end := strings.Index(rest, "	case \"object\":\n")
		if end < 0 {
			end = len(rest)
		}
		if strings.Contains(rest[:end], "lv.value_json") {
			npcBranch = rest[:end]
			break
		}
		i = start + 1
	}
	if npcBranch == "" {
		t.Fatal("queries.go: npc browse branch with lv.value_json not found")
	}
	want := []string{
		"jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>1) ~ '^-?[0-9]+$' AND (lv.value_json->>1)::int >= %s",
		"jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>0) ~ '^-?[0-9]+$' AND (lv.value_json->>0)::int <= %s",
	}
	for _, w := range want {
		if !strings.Contains(npcBranch, w) {
			t.Errorf("npc branch missing band-overlap predicate %q", w)
		}
	}
	if strings.Contains(npcBranch, "(lv.value_json #>> '{}')::int") {
		t.Error("npc branch still contains scalar #>> '{}' level cast predicate")
	}
}

// TestNPCLevelFilterBandOverlapLive exercises QueryBrowseRecords on kind "npc"
// against PostgreSQL. NPC level values are 2-element JSON arrays [low, high];
// a filter band [level_min, level_max] must match iff high >= level_min AND
// low <= level_max. Skips cleanly when NOTTHOTT_DSN is unset.
func TestNPCLevelFilterBandOverlapLive(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN unset; skipping live NPC level filter check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	intPtr := func(v int) *int { return &v }

	// Independent overlap count over the same entities/v_field_provenance join
	// query shape used by QueryBrowseRecords (pre-limit joins).
	expectedOverlap := func(min, max *int) int64 {
		t.Helper()
		sql := `SELECT COUNT(DISTINCT e.id)::bigint
FROM public.entities e
LEFT JOIN public.v_field_provenance lv ON lv.kind = e.kind AND lv.entity_id = e.id AND lv.property = 'level'
WHERE e.kind = 'npc'`
		var args []any
		if min != nil {
			args = append(args, *min)
			sql += " AND jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>1) ~ '^-?[0-9]+$' AND (lv.value_json->>1)::int >= " + argPH(len(args))
		}
		if max != nil {
			args = append(args, *max)
			sql += " AND jsonb_typeof(lv.value_json) = 'array' AND (lv.value_json->>0) ~ '^-?[0-9]+$' AND (lv.value_json->>0)::int <= " + argPH(len(args))
		}
		var n int64
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("independent overlap count SQL: %v", err)
		}
		return n
	}

	// verifyRowsOverlap checks every returned npc row's stored [low, high] band
	// against the filter bounds via a direct field_provenance_mat lookup.
	verifyRowsOverlap := func(rows []BrowseRow, min, max *int) {
		t.Helper()
		if len(rows) == 0 {
			return
		}
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		qrows, err := pool.Query(ctx, `SELECT f.entity_id, (f.value_json->>0)::int, (f.value_json->>1)::int
FROM public.field_provenance_mat f
WHERE f.kind = 'npc' AND f.property = 'level' AND f.entity_id = ANY($1::text[])`, ids)
		if err != nil {
			t.Fatalf("fetch returned row bands: %v", err)
		}
		defer qrows.Close()
		bands := map[string][2]int{}
		for qrows.Next() {
			var id string
			var lo, hi int
			if err := qrows.Scan(&id, &lo, &hi); err != nil {
				t.Fatalf("scan band: %v", err)
			}
			bands[id] = [2]int{lo, hi}
		}
		if err := qrows.Err(); err != nil {
			t.Fatalf("iterate bands: %v", err)
		}
		for _, id := range ids {
			b, ok := bands[id]
			if !ok {
				t.Errorf("filtered row %s has no npc level band in field_provenance_mat", id)
				continue
			}
			if min != nil && b[1] < *min {
				t.Errorf("row %s band [%d,%d] has high < level_min %d", id, b[0], b[1], *min)
			}
			if max != nil && b[0] > *max {
				t.Errorf("row %s band [%d,%d] has low > level_max %d", id, b[0], b[1], *max)
			}
		}
	}

	cases := []struct {
		name     string
		min, max *int
		minCheck int64 // Total must be >= this
	}{
		{"level_min=1", intPtr(1), nil, 1},
		{"level_min=20_level_max=30", intPtr(20), intPtr(30), 2000},
		{"level_max=1", nil, intPtr(1), 1127},
		{"level_min=55_level_max=60", intPtr(55), intPtr(60), 1},
		{"level_min=63_level_max=70", intPtr(63), intPtr(70), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := QueryBrowseRecords(ctx, pool, "npc", BrowseFilter{LevelMin: tc.min, LevelMax: tc.max, Page: 1, PageSize: 100})
			if err != nil {
				t.Fatalf("QueryBrowseRecords: %v", err)
			}
			exp := expectedOverlap(tc.min, tc.max)
			t.Logf("%s: Total=%d expectedOverlap=%d pageRows=%d", tc.name, res.Total, exp, len(res.Rows))
			if res.Total < tc.minCheck {
				t.Errorf("Total = %d, want >= %d", res.Total, tc.minCheck)
			}
			if res.Total != exp {
				t.Errorf("Total = %d, independent overlap count = %d", res.Total, exp)
			}
			if len(res.Rows) == 0 {
				t.Errorf("page rows empty for non-empty filter band")
			}
			verifyRowsOverlap(res.Rows, tc.min, tc.max)
		})
	}

	t.Run("unfiltered_unchanged", func(t *testing.T) {
		res, err := QueryBrowseRecords(ctx, pool, "npc", BrowseFilter{Page: 1, PageSize: 50})
		if err != nil {
			t.Fatalf("QueryBrowseRecords unfiltered: %v", err)
		}
		var entCount int64
		if err := pool.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM public.entities WHERE kind = 'npc'`).Scan(&entCount); err != nil {
			t.Fatalf("entities npc count: %v", err)
		}
		t.Logf("unfiltered npc: Total=%d entitiesNpc=%d pageRows=%d", res.Total, entCount, len(res.Rows))
		if res.Total != entCount {
			t.Errorf("unfiltered npc Total = %d, entities count = %d", res.Total, entCount)
		}
		if len(res.Rows) == 0 {
			t.Error("unfiltered npc page rows empty")
		}
	})

	t.Run("other_kinds_unaffected", func(t *testing.T) {
		qres, err := QueryBrowseRecords(ctx, pool, "quest", BrowseFilter{LevelMin: intPtr(20), Page: 1, PageSize: 50})
		if err != nil {
			t.Fatalf("quest QueryBrowseRecords: %v", err)
		}
		t.Logf("quest LevelMin=20: Total=%d pageRows=%d", qres.Total, len(qres.Rows))
		if qres.Total == 0 {
			t.Error("quest LevelMin=20 Total = 0")
		}
		ires, err := QueryBrowseRecords(ctx, pool, "item", BrowseFilter{LevelMin: intPtr(20), LevelMax: intPtr(30), Page: 1, PageSize: 50})
		if err != nil {
			t.Fatalf("item QueryBrowseRecords: %v", err)
		}
		t.Logf("item LevelMin=20 LevelMax=30: Total=%d pageRows=%d", ires.Total, len(ires.Rows))
		if ires.Total == 0 {
			t.Error("item LevelMin=20 LevelMax=30 Total = 0")
		}
	})
}

func argPH(n int) string {
	return fmt.Sprintf("$%d", n)
}
