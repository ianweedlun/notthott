package oracle2

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDecodeJSONString(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{`"Duskwoven Tunic"`, "Duskwoven Tunic", true},
		{`""`, "", true},
		{`55`, "55", true},
		{`null`, "", false},
		{``, "", false},
	}
	for _, tc := range cases {
		got, ok := DecodeJSONString(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("DecodeJSONString(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestLivePGWindowViewParity500(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_TEST_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_TEST_DSN not set; skipping live PG view parity test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	var viewDef string
	if err := pool.QueryRow(ctx, `SELECT pg_get_viewdef('public.v_field_provenance'::regclass, true)`).Scan(&viewDef); err != nil {
		t.Fatalf("query view definition: %v", err)
	}
	// D1: v_field_provenance is now backed by field_provenance_mat; verify parity of
	// the view output itself rather than pinning the legacy in-view window DDL.
	if strings.TrimSpace(viewDef) == "" {
		t.Fatalf("empty v_field_provenance definition")
	}

	var naiveCnt, winCnt, inNaiveOnly, inWinOnly int64
	err = pool.QueryRow(ctx, `
WITH sample AS (
  SELECT kind, id FROM public.entities
   WHERE kind IN ('item','quest','npc','object')
   ORDER BY kind, id
   LIMIT 500
),
naive AS (
  SELECT s.kind, s.entity_id, s.property, s.value_json, s.rank, s.layer, s.source, s.target_build,
         (SELECT count(*) FROM public.statements c
           WHERE c.kind=s.kind AND c.entity_id=s.entity_id AND c.property=s.property) AS statement_count,
         (SELECT string_agg(c2.rank || ':' || c2.layer || '=' || c2.value_json::text, ' | ')
            FROM public.statements c2
           WHERE c2.kind=s.kind AND c2.entity_id=s.entity_id AND c2.property=s.property) AS all_statements
    FROM public.statements s
    JOIN sample sm ON s.kind = sm.kind AND s.entity_id = sm.id
   WHERE s.rank = (SELECT max(c3.rank) FROM public.statements c3
                    WHERE c3.kind=s.kind AND c3.entity_id=s.entity_id AND c3.property=s.property)
     AND NOT EXISTS (SELECT 1 FROM public.statements b
                      WHERE b.kind=s.kind AND b.entity_id=s.entity_id AND b.property=s.property
                        AND b.rank=s.rank AND b.guid < s.guid)
),
win AS (
  SELECT v.* FROM public.v_field_provenance v
    JOIN sample sm ON v.kind = sm.kind AND v.entity_id = sm.id
)
SELECT (SELECT count(*) FROM naive),
       (SELECT count(*) FROM win),
       (SELECT count(*) FROM (SELECT * FROM naive EXCEPT SELECT * FROM win) d1),
       (SELECT count(*) FROM (SELECT * FROM win EXCEPT SELECT * FROM naive) d2)
`).Scan(&naiveCnt, &winCnt, &inNaiveOnly, &inWinOnly)
	if err != nil {
		t.Fatalf("parity query failed: %v", err)
	}
	if naiveCnt == 0 || naiveCnt != winCnt || inNaiveOnly != 0 || inWinOnly != 0 {
		t.Fatalf("view parity mismatch: naive=%d win=%d in_naive_only=%d in_win_only=%d",
			naiveCnt, winCnt, inNaiveOnly, inWinOnly)
	}
}
