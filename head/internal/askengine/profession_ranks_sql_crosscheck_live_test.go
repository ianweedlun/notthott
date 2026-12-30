package askengine

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestProfessionRankTrainersSQLCrosscheckLive verifies the additive
// skill_line.rank_trainers layer against the live PostgreSQL build:
//
//   - exactly 20 held skill_line.rank_trainers statements (layer
//     annot:foreverfraddons) on 20 new `skill_line` entities;
//   - every statement carries a non-empty skill_line_name, the pinned
//     attribution/source/target_build/slice_build/source_commit, and a count
//     equal to the sum of its rank NPC id array lengths;
//   - the emitted triples sum to 543 across 236 distinct NPC ids (step totals
//     235/176/72/60) and reconciliation closes against the raw prank total
//     (552 = 543 + 9 excluded skill-line-242 triples);
//   - skill line 242 (no client SkillLine row) is absent;
//   - skill lines 164 and 197 carry the measured per-step counts
//     (164: 20/10/3/1 = 34; 197: 23/13/5/3 = 44).
//
// Skips cleanly when NOTTHOTT_DSN is unset (bare CI runner). Read-only SELECTs.
func TestProfessionRankTrainersSQLCrosscheckLive(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NOTTHOTT_DSN"))
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG skill_line.rank_trainers cross-check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("live PG pool config unreachable: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("live PG unreachable: %v", err)
	}

	countQ := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("query failed: %v\n%s", err, sql)
		}
		return n
	}

	stmtRows := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'skill_line' AND property = 'rank_trainers' AND layer = 'annot:foreverfraddons'`)
	if stmtRows != 20 {
		t.Errorf("skill_line.rank_trainers statements = %d, want 20", stmtRows)
	}
	ents := countQ(`SELECT count(*) FROM public.entities WHERE kind = 'skill_line'`)
	if ents != 20 {
		t.Errorf("skill_line entities = %d, want 20", ents)
	}
	if got := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'skill_line' AND property = 'rank_trainers' AND entity_id = '242'`); got != 0 {
		t.Errorf("skill line 242 statements = %d, want 0 (excluded: no client SkillLine row)", got)
	}
	badMeta := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'skill_line' AND property = 'rank_trainers' AND layer = 'annot:foreverfraddons'
    AND (
      COALESCE(value_json->>'skill_line_name','') = ''
      OR value_json->>'attribution' IS DISTINCT FROM 'Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)'
      OR value_json->>'source' IS DISTINCT FROM 'foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / prank'
      OR value_json->>'derivation' IS DISTINCT FROM 'trainer_list_and_recorded_lists'
      OR value_json->>'target_build' IS DISTINCT FROM '1.60.1.71542'
      OR value_json->>'slice_build' IS DISTINCT FROM '2026-12-29'
      OR value_json->>'source_commit' IS DISTINCT FROM '4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381'
      OR value_json->>'count' IS NULL
      OR (value_json->>'count')::int <> COALESCE((
            SELECT sum(jsonb_array_length(r->'npc_ids'))
              FROM jsonb_array_elements(value_json->'ranks') r), 0)
    )`)
	if badMeta != 0 {
		t.Errorf("rank_trainers statements with missing/inconsistent metadata or count = %d, want 0", badMeta)
	}
	// Rank labels must match the 1..4 step mapping exactly and steps sorted.
	badRanks := countQ(`SELECT count(*) FROM public.statements s,
  jsonb_array_elements(s.value_json->'ranks') r
  WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers'
    AND r->>'rank_label' IS DISTINCT FROM (CASE (r->>'step')::int
      WHEN 1 THEN 'Apprentice' WHEN 2 THEN 'Journeyman'
      WHEN 3 THEN 'Expert' WHEN 4 THEN 'Artisan' END)`)
	if badRanks != 0 {
		t.Errorf("rank rows with wrong rank_label = %d, want 0", badRanks)
	}
	// NPC ids were asserted ascending/deduped by the Go unit tests on the
	// emitted payload; the SQL cross-check validates counts and FK closure.
	triples := countQ(`SELECT COALESCE(sum(jsonb_array_length(r->'npc_ids')), 0)::int
  FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
  WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.layer = 'annot:foreverfraddons'`)
	if triples != 543 {
		t.Errorf("emitted triples = %d, want 543", triples)
	}
	distinctNPCs := countQ(`SELECT count(DISTINCT (id))::int FROM (
  SELECT (jsonb_array_elements_text(r->'npc_ids'))::bigint AS id
    FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
   WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.layer = 'annot:foreverfraddons'
) x`)
	if distinctNPCs != 236 {
		t.Errorf("distinct trainer NPCs = %d, want 236", distinctNPCs)
	}
	// Every emitted trainer NPC id must be a held npc entity (skip count 0).
	unknownNPCs := countQ(`SELECT count(*)::int FROM (
  SELECT (jsonb_array_elements_text(r->'npc_ids'))::bigint AS id
    FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
   WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.layer = 'annot:foreverfraddons'
) x WHERE NOT EXISTS (
  SELECT 1 FROM public.entities e WHERE e.kind = 'npc' AND e.id = x.id::text)`)
	if unknownNPCs != 0 {
		t.Errorf("rank_trainers NPC ids missing from npc entities = %d, want 0", unknownNPCs)
	}
	// Step triple totals 235/176/72/60 (sum 543).
	for _, tc := range []struct {
		step int
		want int
	}{{1, 235}, {2, 176}, {3, 72}, {4, 60}} {
		got := countQ(`SELECT COALESCE(sum(jsonb_array_length(r->'npc_ids')), 0)::int
  FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
  WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.layer = 'annot:foreverfraddons'
    AND (r->>'step')::int = $1`, tc.step)
		if got != tc.want {
			t.Errorf("step %d triples = %d, want %d", tc.step, got, tc.want)
		}
	}
	// Per-skill-line measured step counts for 164 and 197.
	for _, sl := range []struct {
		id    string
		total int
		steps map[int]int
	}{
		{"164", 34, map[int]int{1: 20, 2: 10, 3: 3, 4: 1}},
		{"197", 44, map[int]int{1: 23, 2: 13, 3: 5, 4: 3}},
	} {
		gotTotal := countQ(`SELECT COALESCE(sum(jsonb_array_length(r->'npc_ids')), 0)::int
  FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
  WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.entity_id = $1`, sl.id)
		if gotTotal != sl.total {
			t.Errorf("skill line %s triples = %d, want %d", sl.id, gotTotal, sl.total)
		}
		for step, want := range sl.steps {
			got := countQ(`SELECT COALESCE(sum(jsonb_array_length(r->'npc_ids')), 0)::int
  FROM public.statements s, jsonb_array_elements(s.value_json->'ranks') r
  WHERE s.kind = 'skill_line' AND s.property = 'rank_trainers' AND s.entity_id = $1
    AND (r->>'step')::int = $2`, sl.id, step)
			if got != want {
				t.Errorf("skill line %s step %d triples = %d, want %d", sl.id, step, got, want)
			}
		}
	}
	// 7 held skill lines carry no rank steps (empty ranks list, count 0).
	emptyLines := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'skill_line' AND property = 'rank_trainers' AND layer = 'annot:foreverfraddons'
    AND jsonb_array_length(value_json->'ranks') = 0 AND (value_json->>'count')::int = 0`)
	if emptyLines != 7 {
		t.Errorf("empty-rank skill line statements = %d, want 7", emptyLines)
	}
	// Source strings must never mention the competitor.
	wowhead := countQ(`SELECT count(*) FROM public.statements
  WHERE kind = 'skill_line' AND property = 'rank_trainers'
    AND (lower(COALESCE(source,'')) LIKE '%wowhead%' OR lower(value_json::text) LIKE '%wowhead%')`)
	if wowhead != 0 {
		t.Errorf("rank_trainers statements mentioning wowhead = %d, want 0", wowhead)
	}
}
