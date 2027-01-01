package pgcanonpromote

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PGCANONPROMOTE_TEST_DSN")
	if dsn == "" {
		t.Skip("PGCANONPROMOTE_TEST_DSN unset")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DROP TABLE IF EXISTS public.pg_canon_promote_runs, public.source_records, public.assertion_references, public.assertion_qualifiers, public.statement_assertions, public.source_snapshots, public.source_registry CASCADE`); err != nil {
		t.Fatalf("drop vault tables: %v", err)
	}
	if _, err := pool.Exec(ctx, oracle2.SchemaSQL); err != nil {
		t.Fatalf("schema: %v", err)
	}
	migDir := filepath.Join("..", "oracle2", "migrations")
	entries, err := os.ReadDir(migDir)
	if err != nil {
		t.Fatalf("migrations dir: %v", err)
	}
	var names []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".sql" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(migDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	seed(t, pool)
	return pool
}

var testOrigins = []string{
	"client-db2-item-trigger",
	"cmangos-classic-db",
	"whatitdrops-drop-tables",
	"whatitdrops-early",
	"whatitdrops-cmangos",
	"foreverdb-quest-rates",
}

func seed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	snapshots := map[string]int64{}
	for _, origin := range testOrigins {
		if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1,'fixture',$1,'GPL-3.0','fixture','https://example.invalid','third_party','')`, origin); err != nil {
			t.Fatalf("registry %s: %v", origin, err)
		}
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots
			(origin_key, source_commit, file_path, file_sha256, row_count)
			VALUES ($1,'fixturecommit0000000000000000000000000000','fixture.sql','abc123',0) RETURNING snapshot_id`, origin).Scan(&id); err != nil {
			t.Fatalf("snapshot %s: %v", origin, err)
		}
		snapshots[origin] = id
	}
	entities := [][2]string{
		{"item", "100"}, {"item", "101"},
		{"spell", "200"},
		{"npc", "300"}, {"npc", "301"},
		{"npc_spawn", "300"},
		{"item_source", "100"}, {"item_source", "101"},
	}
	for _, e := range entities {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2)`, e[0], e[1]); err != nil {
			t.Fatalf("entity %v: %v", e, err)
		}
	}
	// Base non-lifted statement so field_provenance_mat is non-empty.
	if _, err := pool.Exec(ctx, `INSERT INTO public.statements (guid,kind,entity_id,property,value_json,rank,layer,source,source_commit,target_build,retrieved_at)
		VALUES ('item:100:name:0','item','100','name','"Thing"'::jsonb,'normal','oracle','','','1.60.1.71619',NULL)`); err != nil {
		t.Fatalf("base statement: %v", err)
	}
	type assertion struct {
		kind, entity, prop, value, rank, origin, layer, source, commit, build string
	}
	assertions := []assertion{
		{"item", "100", "spell_trigger", `{"spell_id":200,"trigger_type":1}`, "normal", "client-db2-item-trigger", "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect", "", "1.60.1.71619"},
		// Missing item entity 999: must be excluded by recipe EXISTS filters.
		{"item", "999", "spell_trigger", `{"spell_id":200,"trigger_type":1}`, "normal", "client-db2-item-trigger", "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect", "", "1.60.1.71619"},
		{"item", "100", "drop_rate", `{"npc_id":300,"chance_per_10000":5000}`, "normal", "whatitdrops-drop-tables", "annot:whatitdrops", "annot:whatitdrops Forever Vanilla", "whatcommit", "1.60.1.71619"},
		{"item", "100", "drop_rate", `{"npc_id":301,"chance_per_10000":null}`, "normal", "whatitdrops-early", "annot:whatitdrops", "annot:whatitdrops Forever Vanilla", "whatcommit", "1.60.1.71619"},
		{"item", "101", "drop_rate", `{"npc_id":300,"chance_per_10000":123}`, "normal", "foreverdb-quest-rates", "annot:dondata-quest-rates", "annot:dondata-quest-rates ForeverDB QuestRates", "doncommit", "1.60.1.71619"},
		{"npc", "300", "interior_point", `{"map_id":1,"x":1.5,"y":2.5}`, "normal", "cmangos-classic-db", "world:cmangos", "world:cmangos creature_1_12_1", "cmangoscommit", "1.60.1.71619"},
		{"npc", "300", "interior_point", `{"map_id":1,"x":3.5,"y":4.5}`, "normal", "cmangos-classic-db", "world:cmangos", "world:cmangos creature_1_12_1", "cmangoscommit", "1.60.1.71619"},
	}
	for _, a := range assertions {
		if _, err := pool.Exec(ctx, `INSERT INTO public.statement_assertions
			(kind,entity_id,property,value_json,rank,origin_key,snapshot_id,layer,source,source_commit,target_build)
			VALUES ($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10,$11)`,
			a.kind, a.entity, a.prop, a.value, a.rank, a.origin, snapshots[a.origin], a.layer, a.source, a.commit, a.build); err != nil {
			t.Fatalf("assertion %+v: %v", a, err)
		}
	}
}

func countAll(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", q, err)
	}
	return n
}

func TestPGDryRunApplyIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	layers := DefaultLayers()
	entitiesBefore := countAll(t, pool, `SELECT count(*) FROM public.entities`)

	// Reprohash helper must agree with oracle2.ComputeReproHash on a seeded DB.
	mine, err := ComputeReproHashTx(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	oracleRes, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if mine != oracleRes.ReproHash {
		t.Fatalf("reprohash helper %s != oracle2 %s", mine, oracleRes.ReproHash)
	}

	dry, err := DryRun(ctx, pool, layers)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layers {
		if dry.ProjectedCounts[l] != 1 {
			t.Errorf("projected[%s]=%d want 1", l, dry.ProjectedCounts[l])
		}
		if dry.CurrentCounts[l] != 0 {
			t.Errorf("current[%s]=%d want 0", l, dry.CurrentCounts[l])
		}
	}
	if dry.MissingGuids != 4 || dry.ExtraGuids != 0 || dry.ChangedRows != 0 || dry.MatchesCurrentCanonical {
		t.Errorf("dry=%+v want missing=4 extra=0 changed=0 matches=false", dry)
	}
	if dry.UnknownDropRateNullsMapped != 1 {
		t.Errorf("unknown_nulls=%d want 1", dry.UnknownDropRateNullsMapped)
	}
	// Entity containment filter: missing item 999 excluded, no entity added.
	if got := countAll(t, pool, `SELECT count(*) FROM public.entities WHERE id='999'`); got != 0 {
		t.Errorf("missing entity was added: %d", got)
	}

	res, err := Apply(ctx, pool, ApplyOptions{Layers: layers, CodeSHA: "test"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !res.Apply {
		t.Error("apply result Apply=false, want true")
	}
	if res.StatementCount != 4 || res.ReferencesCount != 4 {
		t.Errorf("apply counts stmt=%d refs=%d want 4/4", res.StatementCount, res.ReferencesCount)
	}
	if res.EntitiesBefore != entitiesBefore || res.EntitiesAfter != entitiesBefore {
		t.Errorf("entities before=%d after=%d want %d", res.EntitiesBefore, res.EntitiesAfter, entitiesBefore)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.statements WHERE layer = ANY($1::text[])`, layers); got != 4 {
		t.Errorf("lifted statements=%d want 4", got)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.references_ r JOIN public.statements s ON s.guid=r.guid WHERE s.layer = ANY($1::text[])`, layers); got != 4 {
		t.Errorf("lifted references=%d want 4", got)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.statements WHERE guid='lifted:item:999:spell_trigger:200:1'`); got != 0 {
		t.Errorf("missing-entity row projected: %d", got)
	}
	// Unknown rate mapped to 0 in canonical whatitdrops row.
	var val string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.statements WHERE guid='lifted:item_source:100:dropped_by:whatitdrops'`).Scan(&val); err != nil {
		t.Fatal(err)
	}
	if val == "" {
		t.Error("empty whatitdrops value")
	}
	matRows := countAll(t, pool, `SELECT count(*) FROM public.field_provenance_mat`)
	if matRows <= 0 {
		t.Errorf("field_provenance_mat rows=%d want >0", matRows)
	}
	runs := countAll(t, pool, `SELECT count(*) FROM public.pg_canon_promote_runs`)
	if runs != 1 {
		t.Errorf("audit runs=%d want 1", runs)
	}

	dry2, err := DryRun(ctx, pool, layers)
	if err != nil {
		t.Fatal(err)
	}
	if !dry2.MatchesCurrentCanonical || dry2.ChangedRows != 0 || dry2.MissingGuids != 0 || dry2.ExtraGuids != 0 {
		t.Errorf("dry2=%+v want matches true 0/0/0", dry2)
	}

	// Second apply is pin-preserving and idempotent.
	res2, err := Apply(ctx, pool, ApplyOptions{Layers: layers, CodeSHA: "test", ExpectReprohash: res.ReprohashAfter, ExpectReprohashUnchanged: true})
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if !res2.ReprohashUnchanged || res2.ReprohashAfter != res.ReprohashAfter {
		t.Errorf("second reprohash before=%s after=%s first=%s", res2.ReprohashBefore, res2.ReprohashAfter, res.ReprohashAfter)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.field_provenance_mat`); got != matRows {
		t.Errorf("mat rows after second=%d want %d", got, matRows)
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.pg_canon_promote_runs`); got != 2 {
		t.Errorf("audit runs after second=%d want 2", got)
	}
}

func TestPGExpectReprohashMismatchRollsBack(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	layers := DefaultLayers()
	wrong := "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := Apply(ctx, pool, ApplyOptions{Layers: layers, ExpectReprohash: wrong}); err == nil {
		t.Fatal("wrong expect-reprohash accepted")
	}
	if got := countAll(t, pool, `SELECT count(*) FROM public.statements WHERE layer = ANY($1::text[])`, layers); got != 0 {
		t.Errorf("statements after rollback=%d want 0", got)
	}
	// Audit table creation was inside the rolled-back tx.
	if got := countAll(t, pool, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name='pg_canon_promote_runs'`); got != 0 {
		t.Errorf("pg_canon_promote_runs exists after rollback: %d", got)
	}
}
