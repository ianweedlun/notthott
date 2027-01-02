package oracle2

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTaughtSpellsSQLContract(t *testing.T) {
	for _, want := range []string{
		"public.v_field_provenance",
		"v.kind = 'trainer_service' AND v.property = 'trainers'",
		"jsonb_array_elements(v.value_json)",
		"jsonb_typeof(e.elem->'npc_id') = 'number'",
		"e.elem->>'npc_id' = $1",
		"~ '^[0-9]{1,15}$'",
		"CASE WHEN",
	} {
		if !strings.Contains(taughtSpellsForNPCSQL, want) {
			t.Errorf("taughtSpellsForNPCSQL missing %q", want)
		}
	}
	// Performance & safety guard: no ::int cast in WHERE and no spell_id
	// predicate in WHERE (which would push regex across all 29,429 elements).
	whereIdx := strings.LastIndex(taughtSpellsForNPCSQL, "WHERE v.kind")
	if whereIdx < 0 {
		t.Fatal("WHERE clause not found")
	}
	wherePart := taughtSpellsForNPCSQL[whereIdx:]
	if strings.Contains(wherePart, "spell_id") {
		t.Errorf("WHERE part must not reference spell_id (planner pushdown blows up latency): %s", wherePart)
	}
	if strings.Contains(wherePart, "::int") || strings.Contains(wherePart, "::bigint") {
		t.Errorf("WHERE part must not cast npc_id to int/bigint (cast error risk): %s", wherePart)
	}
	for _, want := range []string{"kind = 'spell'", "property IN ('name', 'icon_id')", "entity_id = ANY($1::text[])"} {
		if !strings.Contains(taughtSpellsMetaSQL, want) {
			t.Errorf("taughtSpellsMetaSQL missing %q", want)
		}
	}
}

func TestDedupeAndSortTaughtSpellsTieBreaks(t *testing.T) {
	// Duplicate spell_id candidates across multiple simulated source rows.
	cands := []TaughtSpellEntry{
		// spell 201: non-blank name beats blank name even at higher level/cost.
		{SpellID: 201, Name: "", Level: 1, CostCopper: 10, SourceLayer: "z-layer"},
		{SpellID: 201, Name: "Named Bolt", Level: 40, CostCopper: 9000, SourceLayer: "a-layer"},
		// spell 202: positive level beats level 0; then smaller positive level.
		{SpellID: 202, Name: "Nova", Level: 0, CostCopper: 100},
		{SpellID: 202, Name: "Nova", Level: 30, CostCopper: 100},
		{SpellID: 202, Name: "Nova", Level: 12, CostCopper: 400},
		// spell 203: same level -> positive cost beats 0, smaller positive cost wins.
		{SpellID: 203, Name: "Ward", Level: 15, CostCopper: 0},
		{SpellID: 203, Name: "Ward", Level: 15, CostCopper: 50},
		{SpellID: 203, Name: "Ward", Level: 15, CostCopper: 500},
		// spell 204: full tie on name/level/cost -> deterministic SourceLayer tie-break.
		{SpellID: 204, Name: "Heal", Level: 8, CostCopper: 100, SourceLayer: "world:eglink", RankText: "Rank 2"},
		{SpellID: 204, Name: "Heal", Level: 8, CostCopper: 100, SourceLayer: "annot:foreverfraddons", RankText: "Rank 2"},
		// Invalid non-positive spell IDs are dropped.
		{SpellID: 0, Name: "Zero"},
		{SpellID: -9, Name: "Negative"},
		// Level 0 / unknown sort last ordered by spell_id ASC; equal positive levels by spell_id ASC.
		{SpellID: 305, Name: "NoLvlB", Level: 0, CostCopper: 0},
		{SpellID: 105, Name: "ZeroLvlA", Level: 0},
		{SpellID: 303, Name: "EqualLvlB", Level: 5},
		{SpellID: 103, Name: "EqualLvlA", Level: 5},
	}

	got := dedupeAndSortTaughtSpells(cands)
	var wantIDs []int64
	for _, e := range got {
		wantIDs = append(wantIDs, e.SpellID)
	}
	wantOrder := []int64{103, 303, 204, 202, 203, 201, 105, 305}
	if !reflect.DeepEqual(wantIDs, wantOrder) {
		t.Fatalf("sorted IDs = %v, want %v", wantIDs, wantOrder)
	}
	byID := map[int64]TaughtSpellEntry{}
	for _, e := range got {
		byID[e.SpellID] = e
	}
	if byID[201].Name != "Named Bolt" {
		t.Errorf("spell 201 winner = %+v, want non-blank name winner", byID[201])
	}
	if byID[202].Level != 12 {
		t.Errorf("spell 202 level = %d, want 12", byID[202].Level)
	}
	if byID[203].CostCopper != 50 {
		t.Errorf("spell 203 cost = %d, want 50", byID[203].CostCopper)
	}
	if byID[204].SourceLayer != "annot:foreverfraddons" {
		t.Errorf("spell 204 SourceLayer = %q, want deterministic annot:foreverfraddons", byID[204].SourceLayer)
	}

	// Permuting input order never changes winner or order.
	rev := make([]TaughtSpellEntry, len(cands))
	for i := range cands {
		rev[len(cands)-1-i] = cands[i]
	}
	if got2 := dedupeAndSortTaughtSpells(rev); !reflect.DeepEqual(got2, got) {
		t.Errorf("reverse input order produced different output:\n%+v\nvs\n%+v", got2, got)
	}

	if empty := dedupeAndSortTaughtSpells(nil); empty == nil || len(empty) != 0 {
		t.Errorf("nil candidates must return non-nil empty slice, got %#v", empty)
	}
}

func TestTaughtSpellsAPIRowAndProvenanceShape(t *testing.T) {
	e := TaughtSpellEntry{SpellID: 116, Name: "Frostbolt", Level: 4, CostCopper: 100, IconID: 135846, RankText: "Rank 1"}
	row := e.APIRow()
	if len(row) != 4 {
		t.Fatalf("APIRow key count = %d, want exact 4: %v", len(row), row)
	}
	if sid, ok := row["spell_id"].(int64); !ok || sid != 116 {
		t.Errorf("spell_id type/val = %T %v, want int64 116", row["spell_id"], row["spell_id"])
	}
	if nm, ok := row["name"].(string); !ok || nm != "Frostbolt" {
		t.Errorf("name = %T %v", row["name"], row["name"])
	}
	if lv, ok := row["level"].(int); !ok || lv != 4 {
		t.Errorf("level = %T %v, want int 4", row["level"], row["level"])
	}
	if cc, ok := row["cost_copper"].(int64); !ok || cc != 100 {
		t.Errorf("cost_copper = %T %v, want int64 100", row["cost_copper"], row["cost_copper"])
	}

	res := &TaughtSpellsForNPC{Rows: []TaughtSpellEntry{
		{SpellID: 1, Layer: "layer-b", TargetBuild: "build-2", Attribution: "Credit B", Source: "src-b", SourceLayer: "src-layer-b"},
		{SpellID: 2, Layer: "layer-a", TargetBuild: "build-1", Attribution: "Credit A", Source: "src-a", SourceLayer: "src-layer-a"},
	}}
	prov := res.ProvenanceMap()
	for _, k := range []string{"layer", "attribution", "target_build", "source"} {
		if _, ok := prov[k]; !ok {
			t.Errorf("ProvenanceMap missing key %q", k)
		}
	}
	if prov["attribution"] != "Credit A / Credit B" || prov["target_build"] != "build-1" || prov["layer"] != "layer-a + layer-b" {
		t.Errorf("ProvenanceMap = %v", prov)
	}
	// Never invent attribution defaults when PG rows carry none.
	emptyRes := &TaughtSpellsForNPC{Rows: []TaughtSpellEntry{{SpellID: 1}}}
	if emptyRes.AttributionText() != "" {
		t.Errorf("empty Attribution from PG rows must stay empty, got %q", emptyRes.AttributionText())
	}
}

func TestQueryTaughtSpellsForNPCHermetic(t *testing.T) {
	origCand := fetchTaughtSpellCandidates
	origMeta := fetchTaughtSpellMeta
	t.Cleanup(func() {
		fetchTaughtSpellCandidates = origCand
		fetchTaughtSpellMeta = origMeta
	})

	t.Run("dedup meta resolution and non-trainer empty", func(t *testing.T) {
		var metaIDs []string
		metaCalls := 0
		fetchTaughtSpellCandidates = func(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]TaughtSpellEntry, error) {
			if npcID != 328 {
				return nil, nil
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Error("QueryTaughtSpellsForNPC did not set a context deadline on query ctx")
			}
			return []TaughtSpellEntry{
				{SpellID: 20, Level: 10, CostCopper: 200, Layer: "layer-x", TargetBuild: "b1", Attribution: "Attr", Source: "src1"},
				{SpellID: 20, Level: 20, CostCopper: 100, Layer: "layer-x", TargetBuild: "b1", Attribution: "Attr", Source: "src1"},
				{SpellID: 10, Level: 10, CostCopper: 300, Layer: "layer-x", TargetBuild: "b1", Attribution: "Attr", Source: "src1"},
				{SpellID: 30, Level: 0, CostCopper: 0, Layer: "layer-x", TargetBuild: "b1"},
			}, nil
		}
		fetchTaughtSpellMeta = func(ctx context.Context, pool *pgxpool.Pool, spellIDs []string) (map[int64]string, map[int64]int64, error) {
			metaCalls++
			metaIDs = append([]string(nil), spellIDs...)
			return map[int64]string{10: "Bolt", 20: "Bolt Rank 2"}, map[int64]int64{10: 555, 20: 556}, nil
		}

		res, err := QueryTaughtSpellsForNPC(context.Background(), nil, 328)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if res.Total() != 3 || len(res.Rows) != 3 {
			t.Fatalf("Total = %d, want 3", res.Total())
		}
		if !reflect.DeepEqual(metaIDs, []string{"10", "20", "30"}) {
			t.Errorf("meta queried spell IDs = %v, want only matched unique IDs [10 20 30]", metaIDs)
		}
		if res.Rows[0].SpellID != 10 || res.Rows[0].Name != "Bolt" || res.Rows[0].IconID != 555 {
			t.Errorf("rows[0] = %+v", res.Rows[0])
		}
		if res.Rows[1].SpellID != 20 || res.Rows[1].Level != 10 || res.Rows[1].CostCopper != 200 || res.Rows[1].Name != "Bolt Rank 2" {
			t.Errorf("rows[1] (dedup winner) = %+v", res.Rows[1])
		}
		if res.Rows[2].SpellID != 30 || res.Rows[2].Name != "" || res.Rows[2].Level != 0 {
			t.Errorf("rows[2] (unnamed, level 0 last) = %+v", res.Rows[2])
		}

		// Non-trainer: len=0, non-nil slice, meta lookup never called, nil error.
		beforeMeta := metaCalls
		nt, err := QueryTaughtSpellsForNPC(context.Background(), nil, 999999)
		if err != nil || nt == nil || nt.Rows == nil || len(nt.Rows) != 0 || nt.Total() != 0 {
			t.Fatalf("non-trainer result = %+v, err = %v", nt, err)
		}
		if metaCalls != beforeMeta {
			t.Errorf("meta query called for non-trainer with 0 candidates (%d times)", metaCalls-beforeMeta)
		}

		// Non-positive npcID: empty, no seam call, no error.
		fetchTaughtSpellCandidates = func(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]TaughtSpellEntry, error) {
			t.Fatal("candidate seam must not run for npcID <= 0")
			return nil, nil
		}
		neg, err := QueryTaughtSpellsForNPC(context.Background(), nil, 0)
		if err != nil || neg == nil || neg.Total() != 0 {
			t.Errorf("npcID=0 result=%+v err=%v", neg, err)
		}
	})

	t.Run("errors and timeout fail closed at reader boundary", func(t *testing.T) {
		boom := errors.New("simulated pg boom")
		fetchTaughtSpellCandidates = func(context.Context, *pgxpool.Pool, int64) ([]TaughtSpellEntry, error) {
			return nil, boom
		}
		if _, err := QueryTaughtSpellsForNPC(context.Background(), nil, 328); !errors.Is(err, boom) {
			t.Errorf("candidate error must be propagated wrapped, got %v", err)
		}

		fetchTaughtSpellCandidates = func(context.Context, *pgxpool.Pool, int64) ([]TaughtSpellEntry, error) {
			return []TaughtSpellEntry{{SpellID: 10, Level: 1}}, nil
		}
		fetchTaughtSpellMeta = func(context.Context, *pgxpool.Pool, []string) (map[int64]string, map[int64]int64, error) {
			return nil, nil, boom
		}
		if _, err := QueryTaughtSpellsForNPC(context.Background(), nil, 328); !errors.Is(err, boom) {
			t.Errorf("meta error must be propagated wrapped, got %v", err)
		}

		// Simulated timeout inside candidate query (respects ctx cancellation).
		fetchTaughtSpellCandidates = func(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]TaughtSpellEntry, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := QueryTaughtSpellsForNPC(ctx, nil, 328)
		if err == nil || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("timeout query err = %v, want context.DeadlineExceeded", err)
		}
		if time.Since(start) > time.Second {
			t.Errorf("timeout query stalled for %v", time.Since(start))
		}
	})
}

func TestQueryTaughtSpellsForNPCNilPoolRealSeam(t *testing.T) {
	// Unswapped real SQL query function with nil pool returns error, never panics.
	res, err := QueryTaughtSpellsForNPC(context.Background(), nil, 328)
	if err == nil || res != nil {
		t.Fatalf("nil pool must return (nil, error), got res=%+v err=%v", res, err)
	}
}

// TestTaughtSpellsForNPCScratchPGIntegration runs the exact production SQL on an
// isolated scratch PostgreSQL seeded with synthetic trainer_service rows.
// Opt-in via ORACLE2_TAUGHT_SPELLS_PG_DSN (never NOTTHOTT_DSN); skips otherwise.
func TestTaughtSpellsForNPCScratchPGIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ORACLE2_TAUGHT_SPELLS_PG_DSN"))
	if dsn == "" {
		t.Skip("ORACLE2_TAUGHT_SPELLS_PG_DSN unset")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	ctx := context.Background()

	// Prod-safety interlocks before any write.
	var dbName string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		t.Fatal(err)
	}
	if dbName == "oracle_v3_gqfill_f882c777" {
		t.Fatal("refusing to run scratch fixture test on prod database")
	}
	var stmtReg *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.statements')::text`).Scan(&stmtReg); err != nil {
		t.Fatal(err)
	}
	if stmtReg != nil {
		var n int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 100000 {
			t.Fatalf("statements count %d > 100000: refusing non-scratch DB", n)
		}
	}
	var matCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.field_provenance_mat`).Scan(&matCount); err != nil {
		t.Fatalf("scratch DB needs field_provenance_mat from schema.sql: %v", err)
	}
	if matCount > 100000 {
		t.Fatalf("field_provenance_mat count %d > 100000: refusing non-scratch DB", matCount)
	}

	npcA := int64(88000123)
	npcOther := int64(88000456)
	npcNonTrainer := int64(88000999)

	// Seed directly into field_provenance_mat (v_field_provenance is a pass-through view).
	// Contains:
	//  - duplicate (npcA, spell 88001002) across two trainer_service rows with different levels,
	//  - string npc_id "88000123" (must be ignored: numeric JSON npc_id only),
	//  - malformed npc_id "abc", negative npc_id, oversized integer (never throw SQL cast error),
	//  - non-object elements inside value_json array,
	//  - inner sources[] attribution fallback when top-level attribution is absent,
	//  - other NPC's rows that must never leak into npcA.
	seedSQL := `
INSERT INTO public.field_provenance_mat (kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements)
VALUES
  ('trainer_service', '88001001', 'trainers', $1::jsonb, 'normal', 'test:synth-layer-a', 'test-source-a', 'test-build-1', 1, ''),
  ('trainer_service', '88001002', 'trainers', $2::jsonb, 'normal', 'test:synth-layer-a', 'test-source-a', 'test-build-1', 1, ''),
  ('trainer_service', '88001004', 'trainers', $3::jsonb, 'normal', 'test:synth-layer-b', 'test-source-b', 'test-build-2', 1, ''),
  ('spell', '88001001', 'name', '"Scratch Bolt"'::jsonb, 'normal', 'test:client', 'test', 'test-build-1', 1, ''),
  ('spell', '88001002', 'name', '"Scratch Nova"'::jsonb, 'normal', 'test:client', 'test', 'test-build-1', 1, ''),
  ('spell', '88001001', 'icon_id', '135846'::jsonb, 'normal', 'test:client', 'test', 'test-build-1', 1, ''),
  ('spell', '88001002', 'icon_id', '"not-an-int"'::jsonb, 'normal', 'test:client', 'test', 'test-build-1', 1, '')`
	arrA := fmt.Sprintf(`[
  {"npc_id":%d,"spell_id":88001001,"level":20,"cost_copper":2000,"attribution":"Scratch Credit GPL","source_layer":"annot:foreverfraddons","rank_text":"Rank 1"},
  {"npc_id":%d,"spell_id":88001002,"level":20,"cost_copper":1000,"attribution":"Scratch Credit GPL","source_layer":"annot:foreverfraddons"},
  {"npc_id":"%d","spell_id":88001009,"level":99,"cost_copper":99999},
  {"npc_id":"abc","spell_id":88001010},
  {"npc_id":-5,"spell_id":88001011},
  {"npc_id":99999999999999999999999999,"spell_id":88001012},
  "plain-string-element", 42, null
]`, npcA, npcA, npcA)
	arrB := fmt.Sprintf(`[
  {"npc_id":%d,"spell_id":88001002,"level":5,"cost_copper":500,"sources":[{"attribution":"Inner EG Credit CC BY"}],"source_layer":"world:eglink","source_build":"src-build-9","rank_text":""},
  {"npc_id":%d,"spell_id":88001003,"level":0,"cost_copper":0}
]`, npcA, npcA)
	arrC := fmt.Sprintf(`[{"npc_id":%d,"spell_id":88001004,"level":3,"cost_copper":100}]`, npcOther)
	if _, err := pool.Exec(ctx, seedSQL, arrA, arrB, arrC); err != nil {
		t.Fatalf("seed synthetic rows: %v", err)
	}

	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ct, err := pool.Exec(cctx, `DELETE FROM public.field_provenance_mat
WHERE (kind = 'trainer_service' AND property = 'trainers' AND entity_id IN ('88001001','88001002','88001004'))
   OR (kind = 'spell' AND property IN ('name', 'icon_id') AND entity_id IN ('88001001','88001002'))`)
		if err != nil {
			t.Errorf("cleanup delete failed: %v", err)
			return
		}
		if ct.RowsAffected() != 7 {
			t.Errorf("cleanup deleted %d rows, want 7", ct.RowsAffected())
		}
	}()

	// Non-trainer NPC: empty non-nil, len 0, nil error (run first to prove empty read path).
	nt, err := QueryTaughtSpellsForNPC(ctx, pool, npcNonTrainer)
	if err != nil || nt == nil || nt.Rows == nil || len(nt.Rows) != 0 {
		t.Fatalf("non-trainer NPC result = %+v err = %v, want len=0 no error", nt, err)
	}

	res, err := QueryTaughtSpellsForNPC(ctx, pool, npcA)
	if err != nil {
		t.Fatalf("QueryTaughtSpellsForNPC(%d): %v", npcA, err)
	}
	// Expected deduped spells: 88001001 (lvl 20), 88001002 (lvl 5 winner over lvl 20), 88001003 (lvl 0 last).
	if res.Total() != 3 {
		t.Fatalf("Total = %d (rows %+v), want 3", res.Total(), res.Rows)
	}
	r0, r1, r2 := res.Rows[0], res.Rows[1], res.Rows[2]
	if r0.SpellID != 88001002 || r0.Level != 5 || r0.CostCopper != 500 {
		t.Errorf("row0 = %+v, want spell 88001002 level 5 cost 500", r0)
	}
	if r0.Name != "Scratch Nova" || r0.IconID != 0 || r0.Attribution != "Inner EG Credit CC BY" {
		t.Errorf("row0 enrichment/attribution fallback = %+v", r0)
	}
	if r1.SpellID != 88001001 || r1.Name != "Scratch Bolt" || r1.IconID != 135846 || r1.CostCopper != 2000 || r1.RankText != "Rank 1" {
		t.Errorf("row1 = %+v", r1)
	}
	if r2.SpellID != 88001003 || r2.Level != 0 || r2.CostCopper != 0 || r2.Name != "" {
		t.Errorf("row2 = %+v, want unnamed level-0 entry last", r2)
	}
	prov := res.ProvenanceMap()
	if prov["layer"] != "test:synth-layer-a" || prov["target_build"] != "test-build-1" || prov["source"] != "test-source-a" {
		t.Errorf("provenance from PG statement rows = %v", prov)
	}
	if attr, _ := prov["attribution"].(string); !strings.Contains(attr, "Scratch Credit GPL") || !strings.Contains(attr, "Inner EG Credit CC BY") {
		t.Errorf("provenance attribution = %v", prov["attribution"])
	}

	// Other NPC only gets its own row (no cross-NPC leakage).
	other, err := QueryTaughtSpellsForNPC(ctx, pool, npcOther)
	if err != nil || other.Total() != 1 || other.Rows[0].SpellID != 88001004 {
		t.Errorf("other NPC result = %+v err=%v, want single spell 88001004", other, err)
	}
	if other.Total() == 1 && other.Rows[0].IconID != 0 {
		t.Errorf("other NPC row icon = %d, want 0 (no icon row)", other.Rows[0].IconID)
	}

	// Deterministic repeat read (identical order and content).
	res2, err := QueryTaughtSpellsForNPC(ctx, pool, npcA)
	if err != nil || !reflect.DeepEqual(res2.Rows, res.Rows) {
		t.Errorf("repeat read differed: %v / %+v vs %+v", err, res2.Rows, res.Rows)
	}

	// Real DB lock timeout: hold ACCESS EXCLUSIVE lock in an open tx, verify query
	// returns error quickly (callers fail-open) instead of hanging or returning rows.
	lockConn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lockConn.Release()
	lockTx, err := lockConn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockTx.Exec(ctx, `LOCK TABLE public.field_provenance_mat IN ACCESS EXCLUSIVE MODE`); err != nil {
		_ = lockTx.Rollback(ctx)
		t.Fatal(err)
	}
	tctx, tcancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	t0 := time.Now()
	lockedRes, lockedErr := QueryTaughtSpellsForNPC(tctx, pool, npcA)
	tcancel()
	elapsed := time.Since(t0)
	if err := lockTx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lockedErr == nil || lockedRes != nil {
		t.Errorf("locked timed-out query returned res=%+v err=%v, want error and nil result", lockedRes, lockedErr)
	}
	if elapsed > 3*time.Second {
		t.Errorf("lock timeout query took %v, want bounded < 3s", elapsed)
	}

	// After lock release the exact same query succeeds again (no stale error cache).
	after, err := QueryTaughtSpellsForNPC(ctx, pool, npcA)
	if err != nil || after.Total() != 3 {
		t.Errorf("post-timeout retry failed: total=%d err=%v", after.Total(), err)
	}
}
