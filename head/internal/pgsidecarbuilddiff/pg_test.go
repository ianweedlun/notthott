package pgsidecarbuilddiff

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const vaultTestDDL = `
CREATE TABLE IF NOT EXISTS public.source_registry (
  origin_key TEXT PRIMARY KEY,
  origin_family TEXT NOT NULL,
  name TEXT NOT NULL,
  license_spdx TEXT NOT NULL,
  attribution_text TEXT NOT NULL,
  repo_url TEXT NOT NULL,
  trust_tier TEXT NOT NULL,
  notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS public.source_snapshots (
  snapshot_id BIGSERIAL PRIMARY KEY,
  origin_key TEXT NOT NULL REFERENCES public.source_registry(origin_key),
  source_commit TEXT NOT NULL DEFAULT '',
  client_build TEXT NOT NULL DEFAULT '1.60.1.71619',
  file_path TEXT NOT NULL,
  file_sha256 TEXT NOT NULL,
  parser_version TEXT NOT NULL DEFAULT 'v1',
  row_count BIGINT NOT NULL DEFAULT 0,
  loaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT source_snapshots_uniq UNIQUE (origin_key, file_path, file_sha256)
);
CREATE TABLE IF NOT EXISTS public.source_records (
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  record_kind TEXT NOT NULL,
  record_key TEXT NOT NULL,
  payload JSONB NOT NULL,
  sha256 TEXT NOT NULL,
  PRIMARY KEY (snapshot_id, record_kind, record_key)
);
`

func pgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PG_BUILDDIFF_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("PG_BUILDDIFF_TEST_PG_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, vaultTestDDL); err != nil {
		t.Fatalf("vault ddl: %v", err)
	}
	return pool
}

func cleanupOrigin(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	// Sidecar tables may not exist on a fresh DB.
	_, _ = pool.Exec(ctx, DDL)
	for _, tbl := range TableNames() {
		if _, err := pool.Exec(ctx, `DELETE FROM public.`+tbl+` WHERE origin_key=$1`, OriginKey); err != nil {
			t.Fatalf("cleanup %s: %v", tbl, err)
		}
	}
	if _, err := pool.Exec(ctx, `
DELETE FROM public.source_records WHERE snapshot_id IN (
  SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1)`, OriginKey); err != nil {
		t.Fatalf("cleanup records: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=$1`, OriginKey); err != nil {
		t.Fatalf("cleanup snapshots: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_registry WHERE origin_key=$1`, OriginKey); err != nil {
		t.Fatalf("cleanup registry: %v", err)
	}
}

func countSidecar(t *testing.T, pool *pgxpool.Pool, tbl string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM public.`+tbl+` WHERE origin_key=$1`, OriginKey).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", tbl, err)
	}
	return n
}

func TestPGIngestRunIdempotent(t *testing.T) {
	pool := pgPool(t)
	cleanupOrigin(t, pool)
	t.Cleanup(func() { cleanupOrigin(t, pool) })

	a, b := tinyPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Dry-run ingest writes nothing (records still absent).
	dry, err := Ingest(ctx, pool, IngestOptions{PathA: a, PathB: b, Apply: false})
	if err != nil {
		t.Fatal(err)
	}
	if dry.SnapshotBID != 0 {
		t.Fatalf("dry snapshot %d", dry.SnapshotBID)
	}
	var recCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records r JOIN public.source_snapshots s ON s.snapshot_id=r.snapshot_id WHERE s.origin_key=$1`, OriginKey).Scan(&recCount); err != nil {
		t.Fatal(err)
	}
	if recCount != 0 {
		t.Fatalf("dry-run wrote %d records", recCount)
	}

	ing, err := Ingest(ctx, pool, IngestOptions{PathA: a, PathB: b, Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if ing.SnapshotAID == 0 || ing.SnapshotBID == 0 {
		t.Fatalf("snapshots %+v", ing)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records r JOIN public.source_snapshots s ON s.snapshot_id=r.snapshot_id WHERE s.origin_key=$1`, OriginKey).Scan(&recCount); err != nil {
		t.Fatal(err)
	}
	// meta + 4 common tables (_meta, Item, SpellEffect, SpellName, NoPK = 5) => 6
	if recCount != 6 {
		t.Fatalf("records=%d want 6", recCount)
	}

	// Dry run projection writes nothing.
	dryRun, err := RunPGToPG(ctx, pool, false)
	if err != nil {
		t.Fatal(err)
	}
	if dryRun.Tables == 0 {
		t.Fatalf("dry run summary %+v", dryRun)
	}
	if n := countSidecar(t, pool, "pg_build_diff_tables"); n != 0 {
		t.Fatalf("dry projection wrote %d tables", n)
	}

	run1, err := RunPGToPG(ctx, pool, true)
	if err != nil {
		t.Fatal(err)
	}
	if run1.Meta != 1 || run1.Tables != 3 || run1.Skipped != 2 || run1.Added != 1 || run1.Removed != 1 || run1.Modified != 2 {
		t.Fatalf("run1 %+v", run1)
	}
	counts1 := map[string]int{}
	for _, tbl := range TableNames() {
		counts1[tbl] = countSidecar(t, pool, tbl)
	}
	if counts1["pg_build_diff_meta"] != 1 || counts1["pg_build_diff_tables"] != 3 || counts1["pg_build_diff_skipped"] != 2 {
		t.Fatalf("counts1 %+v", counts1)
	}
	// Second full cycle must be idempotent.
	if _, err := Ingest(ctx, pool, IngestOptions{PathA: a, PathB: b, Apply: true}); err != nil {
		t.Fatal(err)
	}
	run2, err := RunPGToPG(ctx, pool, true)
	if err != nil {
		t.Fatal(err)
	}
	if run2 != run1 {
		t.Fatalf("run2 %+v != run1 %+v", run2, run1)
	}
	for _, tbl := range TableNames() {
		if n := countSidecar(t, pool, tbl); n != counts1[tbl] {
			t.Fatalf("idempotent %s: %d != %d", tbl, n, counts1[tbl])
		}
	}
}

func TestPGRegistryCopiesClientDB2Map(t *testing.T) {
	pool := pgPool(t)
	cleanupOrigin(t, pool)
	t.Cleanup(func() { cleanupOrigin(t, pool) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Seed client-db2-map if absent; capture its row, verify unchanged after.
	const lic = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
	if _, err := pool.Exec(ctx, `
INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
VALUES ('client-db2-map','client-db2','Client DB2 map',$1,'attr','https://example.invalid/repo','client_verified','seed')
ON CONFLICT (origin_key) DO NOTHING`, lic); err != nil {
		t.Fatal(err)
	}
	var famBefore, licBefore, trustBefore string
	if err := pool.QueryRow(ctx, `SELECT origin_family, license_spdx, trust_tier FROM public.source_registry WHERE origin_key='client-db2-map'`).Scan(&famBefore, &licBefore, &trustBefore); err != nil {
		t.Fatal(err)
	}

	a, b := tinyPair(t)
	if _, err := Ingest(ctx, pool, IngestOptions{PathA: a, PathB: b, Apply: true}); err != nil {
		t.Fatal(err)
	}
	var fam, lic2, trust string
	if err := pool.QueryRow(ctx, `SELECT origin_family, license_spdx, trust_tier FROM public.source_registry WHERE origin_key=$1`, OriginKey).Scan(&fam, &lic2, &trust); err != nil {
		t.Fatal(err)
	}
	if lic2 != licBefore {
		t.Fatalf("copied license %q != seed %q", lic2, licBefore)
	}
	if fam != famBefore || trust != trustBefore {
		t.Fatalf("copied fam/trust %q/%q != %q/%q", fam, trust, famBefore, trustBefore)
	}
	var famAfter, licAfter, trustAfter string
	if err := pool.QueryRow(ctx, `SELECT origin_family, license_spdx, trust_tier FROM public.source_registry WHERE origin_key='client-db2-map'`).Scan(&famAfter, &licAfter, &trustAfter); err != nil {
		t.Fatal(err)
	}
	if famAfter != famBefore || licAfter != licBefore || trustAfter != trustBefore {
		t.Fatal("preexisting client-db2-map row changed")
	}
}
