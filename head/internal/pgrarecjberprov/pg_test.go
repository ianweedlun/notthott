package pgrarecjberprov

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PGRCPROV_TEST_DSN")
	if dsn == "" {
		t.Skip("PGRCPROV_TEST_DSN unset")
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
	for _, e := range []struct{ k, id string }{{"npc_rare", "61"}, {"npc_rare", "62"}, {"dungeon", "33"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, e.k, e.id); err != nil {
			t.Fatal(err)
		}
	}
	rRecs := []EncodedRecord{
		encoded(t, "rare:rarenpc", "61", map[string]any{"id": int64(61), "r": int64(4), "lv": []int64{11, 11}}),
		encoded(t, "rare:meta", "meta", map[string]any{"hash": RareDataHash, "build": RareMetaBuild, "sbuild_build": RareArtifactBuild, "rarenpc_count": int64(1)}),
	}
	cRecs := []EncodedRecord{
		encoded(t, "cjber:dungeon_zones", "33:1421", map[string]any{"instance_map_id": int64(33), "zone_ui_map_id": int64(1421)}),
		encoded(t, "cjber:dungeon_entrances", "33", map[string]any{"instance_map_id": int64(33), "ui_map_id": int64(1440), "x": 0.165, "y": 0.11}),
	}
	evidence := []LicenseEvidence{{OriginKey: RareOriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "forever.json.gz", SourceFilePath: "/tmp/fixture", ArtifactSHA256: PinnedRareGzSHA256, RepoURL: RareRepoURL, GitCommit: RareSourceCommit, BuildPin: RareArtifactBuild, Excerpt: "GPL-3.0", FullText: ""}}
	origins := []OriginIngest{
		{OriginKey: RareOriginKey, AbsPath: "/tmp/rare.gz", FileSHA: PinnedRareGzSHA256, SourceCommit: RareSourceCommit, TargetBuild: RareLayerTargetBuild, Records: rRecs},
		{OriginKey: CJOriginKey, AbsPath: "/tmp/cj.sqlite", FileSHA: PinnedCJSHA256, SourceCommit: CJCommit, TargetBuild: CJBuild, Records: cRecs},
	}
	sr, sc, rSkip, cSkip, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if rSkip || cSkip || sr == 0 || sc == 0 || sr == sc {
		t.Fatalf("first ingest sr=%d sc=%d rSkip=%v cSkip=%v", sr, sc, rSkip, cSkip)
	}
	sr2, sc2, rSkip2, cSkip2, err := IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if !rSkip2 || !cSkip2 || sr2 != sr || sc2 != sc {
		t.Fatalf("second ingest sr=%d sc=%d rSkip=%v cSkip=%v", sr2, sc2, rSkip2, cSkip2)
	}
	rows, err := LoadVaultRowsBoth(ctx, pool, sr, sc)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("vault rows=%d want 4", len(rows))
	}
	entitySet, err := LoadEntitySet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	assertions, err := BuildAssertions(rows, entitySet)
	if err != nil {
		t.Fatal(err)
	}
	// rare entities 61,62 => listed+not_listed; dungeon 33 => zones+entrance = 4
	if len(assertions) != 4 {
		t.Fatalf("assertions=%d want 4 %+v", len(assertions), assertions)
	}
	skipped, err := ApplyRunBoth(ctx, pool, sr, sc, assertions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if skipped {
		t.Fatal("first run should not skip")
	}
	var idDigest1 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ($1,$2)`, RareOriginKey, CJOriginKey).Scan(&idDigest1); err != nil {
		t.Fatal(err)
	}
	skipped2, err := ApplyRunBoth(ctx, pool, sr, sc, assertions)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !skipped2 {
		t.Fatal("second run should skip identical")
	}
	var idDigest2 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key IN ($1,$2)`, RareOriginKey, CJOriginKey).Scan(&idDigest2); err != nil {
		t.Fatal(err)
	}
	if idDigest1 != idDigest2 {
		t.Fatalf("assertion ids changed %s vs %s", idDigest1, idDigest2)
	}
	var refs, quals int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa ON sa.assertion_id=ar.assertion_id WHERE sa.origin_key IN ($1,$2)`, RareOriginKey, CJOriginKey).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_qualifiers aq JOIN public.statement_assertions sa ON sa.assertion_id=aq.assertion_id WHERE sa.origin_key IN ($1,$2)`, RareOriginKey, CJOriginKey).Scan(&quals); err != nil {
		t.Fatal(err)
	}
	if refs != 4 || quals != 0 {
		t.Fatalf("refs=%d quals=%d want 4/0", refs, quals)
	}
}
