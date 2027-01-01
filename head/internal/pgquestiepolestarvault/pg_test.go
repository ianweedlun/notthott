package pgquestiepolestarvault

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PGQP_TEST_DSN")
	if dsn == "" {
		t.Skip("PGQP_TEST_DSN unset")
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
	for _, e := range []struct{ k, id string }{{"item", "1"}, {"npc", "2"}, {"object", "5"}, {"quest", "7"}, {"item", "10"}, {"quest", "20"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, e.k, e.id); err != nil {
			t.Fatal(err)
		}
	}
	qRecs := []EncodedRecord{
		encoded(t, "questie:items", "1", map[string]any{"id": int64(1), "name": "Sword"}),
		encoded(t, "questie:npcs", "2", map[string]any{"id": int64(2), "name": "Npc", "zone": int64(7), "level": "24-25"}),
		encoded(t, "questie:objects", "5", map[string]any{"id": int64(5), "name": "Obj", "zone": int64(2), "quest_ids": []int64{}}),
		encoded(t, "questie:quests", "7", map[string]any{"id": int64(7), "title": "Title ", "level": int64(5), "zone": int64(9), "objective_text": nil, "description": nil}),
	}
	pRecs := []EncodedRecord{
		encoded(t, "polestar:item", "10", map[string]any{"id": int64(10), "name": "PItem"}),
		encoded(t, "polestar:quest", "20", map[string]any{"id": int64(20), "title": "PQ", "level": int64(10), "min_level": int64(8), "money_copper": int64(123), "side": int64(1), "type": int64(2), "zone_area": int64(44), "classes": int64(255), "races": int64(8589934770)}),
	}
	evidence := []LicenseEvidence{{OriginKey: "questiedb", ArtifactKind: "license", ArtifactLabel: "Fixture LICENSE", SourceFilePath: "/tmp/fixture", ArtifactSHA256: "abc", RepoURL: "", GitCommit: "5a68449a377a079b5266ded5ce8bcc132586de17", BuildPin: "1.60.1.69893", Excerpt: "x", FullText: "y"}}
	origins := []OriginIngest{
		{OriginKey: "questiedb", AbsPath: "/tmp/q.sqlite", FileSHA: "qsha", SourceCommit: "5a68449a377a079b5266ded5ce8bcc132586de17", TargetBuild: "1.60.1.69893", Records: qRecs},
		{OriginKey: "polestar", AbsPath: "/tmp/p.sqlite", FileSHA: "psha", SourceCommit: "ca47a79499df17026c035db02f5f7e173740856e", TargetBuild: "1.60.1.71346", Records: pRecs},
	}
	sq, sp, qSkip, pSkip, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if qSkip || pSkip || sq == 0 || sp == 0 || sq == sp {
		t.Fatalf("first ingest sq=%d sp=%d qSkip=%v pSkip=%v", sq, sp, qSkip, pSkip)
	}
	sq2, sp2, qSkip2, pSkip2, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if !qSkip2 || !pSkip2 || sq2 != sq || sp2 != sp {
		t.Fatalf("second ingest sq=%d sp=%d qSkip=%v pSkip=%v want %d/%d/true/true", sq2, sp2, qSkip2, pSkip2, sq, sp)
	}
	rows, err := LoadVaultRowsBoth(ctx, pool, sq, sp)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 {
		t.Fatalf("vault rows %d want 6", len(rows))
	}
	es, err := LoadEntitySet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	assertions, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	// questie item1=1, npc2=3, object5=3, quest7 title/zone/level=3 =>10 ; polestar item10=1, quest20=9 =>10 ; total 20
	if len(assertions) != 20 {
		t.Fatalf("assertions %d want 20: %v", len(assertions), CountsByKey(assertions))
	}
	skipped, err := ApplyRunBoth(ctx, pool, sq, sp, assertions)
	if err != nil {
		t.Fatalf("apply run: %v", err)
	}
	if skipped {
		t.Fatal("first run skipped")
	}
	var ids1 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ('questiedb','polestar')`).Scan(&ids1); err != nil {
		t.Fatal(err)
	}
	skipped2, err := ApplyRunBoth(ctx, pool, sq, sp, assertions)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !skipped2 {
		t.Fatal("second run should be skipped_identical")
	}
	var ids2 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ('questiedb','polestar')`).Scan(&ids2); err != nil {
		t.Fatal(err)
	}
	if ids1 != ids2 {
		t.Errorf("assertion_ids changed %s vs %s", ids1, ids2)
	}
	var refs, quals int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa ON sa.assertion_id=ar.assertion_id WHERE sa.origin_key IN ('questiedb','polestar')`).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	if refs != 20 {
		t.Errorf("refs %d want 20", refs)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_qualifiers aq JOIN public.statement_assertions sa ON sa.assertion_id=aq.assertion_id WHERE sa.origin_key IN ('questiedb','polestar')`).Scan(&quals); err != nil {
		t.Fatal(err)
	}
	if quals != 0 {
		t.Errorf("quals %d want 0", quals)
	}
	var races string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.statement_assertions WHERE origin_key='polestar' AND kind='quest' AND property='races' AND entity_id='20'`).Scan(&races); err != nil {
		t.Fatal(err)
	}
	if races != `"8589934770"` {
		t.Errorf("races %s", races)
	}
}
