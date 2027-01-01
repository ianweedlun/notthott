package pgworldannvault

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PGWORLDANN_TEST_DSN")
	if dsn == "" {
		t.Skip("PGWORLDANN_TEST_DSN unset")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	for _, f := range []string{filepath.Join("..", "oracle2", "schema.sql"), filepath.Join("..", "oracle2", "migrations", "003_source_vault.sql"), filepath.Join("..", "oracle2", "migrations", "002_flight_durations.sql")} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.source_license_evidence (origin_key TEXT NOT NULL, artifact_kind TEXT NOT NULL, artifact_label TEXT NOT NULL, source_file_path TEXT NOT NULL DEFAULT '', artifact_sha256 TEXT NOT NULL, repo_url TEXT NOT NULL DEFAULT '', git_commit TEXT NOT NULL DEFAULT '', build_pin TEXT NOT NULL DEFAULT '', excerpt TEXT NOT NULL DEFAULT '', full_text TEXT NOT NULL DEFAULT '', recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (origin_key, artifact_label, artifact_sha256))`); err != nil {
		t.Fatalf("license evidence ddl: %v", err)
	}
	return pool
}

func encoded(t *testing.T, kind, key string, payload map[string]any) EncodedRecord {
	t.Helper()
	ps, sha, err := EncodePayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	return EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha}
}

func TestPGIngestAndRunSmallFixture(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if _, _, err := LatestSnapshots(ctx, pool); err == nil {
		t.Fatal("expected no-snapshot error")
	}
	for _, e := range []struct{ k, id string }{{"npc", "2"}, {"npc", "3"}, {"object", "5"}, {"quest", "7"}, {"quest", "20"}, {"item", "10"}, {"item", "11"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, e.k, e.id); err != nil {
			t.Fatal(err)
		}
	}
	eRecs := []EncodedRecord{
		encoded(t, "eglink:creature_details", "2", map[string]any{"creature_id": int64(2), "name": "Npc", "title": "Sub"}),
		encoded(t, "eglink:object_details", "5", map[string]any{"object_id": int64(5), "name": "Obj", "type": int64(2)}),
		encoded(t, "eglink:quests", "7", map[string]any{"quest_id": int64(7), "title": "Title ", "level": int64(5), "min_level": int64(1), "money": int64(123), "quest_type": int64(2), "race_mask": "ffffffffffffffff", "zone_area_id": int64(9), "description": "Hi$BThere", "objectives_text": "Obj"}),
	}
	fRecs := []EncodedRecord{
		encoded(t, "ffdb:vend", "10", map[string]any{"entity_key": "10", "value": []int64{3, 2}}),
		encoded(t, "ffdb:start", "10", map[string]any{"entity_key": "10", "value": int64(20)}),
		encoded(t, "ffdb:start", "11", map[string]any{"entity_key": "11", "value": int64(20)}),
		encoded(t, "ffdb:drop", "2", map[string]any{"entity_key": "2", "value": []int64{10, 0}}),
		encoded(t, "ffdb:drop", "3", map[string]any{"entity_key": "3", "value": []int64{10, 3000}}),
	}
	evidence := []LicenseEvidence{{OriginKey: "eglink-world", ArtifactKind: "source_snapshot", ArtifactLabel: "fixture.sqlite", SourceFilePath: "/tmp/fixture", ArtifactSHA256: "abc", RepoURL: "https://efficient.games", GitCommit: EGLinkCommit, BuildPin: EGLinkBuild, Excerpt: "x", FullText: ""}}
	origins := []OriginIngest{
		{OriginKey: "eglink-world", AbsPath: "/tmp/e.sqlite", FileSHA: "esha", SourceCommit: EGLinkCommit, TargetBuild: EGLinkBuild, Records: eRecs},
		{OriginKey: "foreverfraddons-db", AbsPath: "/tmp/f.sqlite", FileSHA: "fsha", SourceCommit: FFCommit, TargetBuild: FFBuild, Records: fRecs},
	}
	se, sf, eSkip, fSkip, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if eSkip || fSkip || se == 0 || sf == 0 || se == sf {
		t.Fatalf("first ingest se=%d sf=%d eSkip=%v fSkip=%v", se, sf, eSkip, fSkip)
	}
	se2, sf2, eSkip2, fSkip2, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if !eSkip2 || !fSkip2 || se2 != se || sf2 != sf {
		t.Fatalf("second ingest se=%d sf=%d eSkip=%v fSkip=%v want %d/%d/true/true", se2, sf2, eSkip2, fSkip2, se, sf)
	}
	rows, err := LoadVaultRowsBoth(ctx, pool, se, sf)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 {
		t.Fatalf("vault rows %d want 8", len(rows))
	}
	es, err := LoadEntitySet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	assertions, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	// EG creature2=2 object5=2 quest7=9 =>13; FF sold_by=1 starter=1 dropped=1 =>3; total 16.
	if len(assertions) != 16 {
		t.Fatalf("assertions %d want 16: %v", len(assertions), CountsByKey(assertions))
	}
	skipped, err := ApplyRunBoth(ctx, pool, se, sf, assertions)
	if err != nil {
		t.Fatalf("apply run: %v", err)
	}
	if skipped {
		t.Fatal("first run skipped")
	}
	var ids1 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ('eglink-world','foreverfraddons-db')`).Scan(&ids1); err != nil {
		t.Fatal(err)
	}
	skipped2, err := ApplyRunBoth(ctx, pool, se, sf, assertions)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !skipped2 {
		t.Fatal("second run should be skipped_identical")
	}
	var ids2 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ('eglink-world','foreverfraddons-db')`).Scan(&ids2); err != nil {
		t.Fatal(err)
	}
	if ids1 != ids2 {
		t.Errorf("assertion_ids changed %s vs %s", ids1, ids2)
	}
	var refs, quals int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa ON sa.assertion_id=ar.assertion_id WHERE sa.origin_key IN ('eglink-world','foreverfraddons-db')`).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	if refs != 16 {
		t.Errorf("refs %d want 16", refs)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_qualifiers aq JOIN public.statement_assertions sa ON sa.assertion_id=aq.assertion_id WHERE sa.origin_key IN ('eglink-world','foreverfraddons-db')`).Scan(&quals); err != nil {
		t.Fatal(err)
	}
	if quals != 0 {
		t.Errorf("quals %d want 0", quals)
	}
	var races string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.statement_assertions WHERE origin_key='eglink-world' AND kind='quest' AND property='races' AND entity_id='7'`).Scan(&races); err != nil {
		t.Fatal(err)
	}
	if races != `"18446744073709551615"` {
		t.Errorf("races %s", races)
	}
	var starter string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.statement_assertions WHERE origin_key='foreverfraddons-db' AND kind='quest' AND property='starter_items' AND entity_id='20'`).Scan(&starter); err != nil {
		t.Fatal(err)
	}
	if starter != `[{"id": 10, "kind": "item"}, {"id": 11, "kind": "item"}]` {
		t.Errorf("starter_items %s", starter)
	}
}
