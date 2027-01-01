package pgclientspellbase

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
	dsn := os.Getenv("PGCLIENTSPELLBASE_TEST_DSN")
	if dsn == "" {
		t.Skip("PGCLIENTSPELLBASE_TEST_DSN unset")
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
		t.Fatal(err)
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
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	return pool
}

func seedVault(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,'client-db2','Client DB2 Spell Base Facts','lic','attr','','client_verified','') ON CONFLICT (origin_key) DO NOTHING`, OriginKey); err != nil {
		t.Fatal(err)
	}
	var snap int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, file_path, file_sha256, parser_version, row_count) VALUES ($1,'','fixture','abc','spell-base-v1',0) RETURNING snapshot_id`, OriginKey).Scan(&snap); err != nil {
		t.Fatal(err)
	}
	for _, r := range fixtureRows() {
		payload := map[string]any(r.Payload)
		if _, err := pool.Exec(ctx, `INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256) VALUES ($1,$2,$3,$4::jsonb,$5)`, snap, r.RecordKind, r.RecordKey, mustJSON(payload), "x"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPGRunDryAndApplyIdempotent(t *testing.T) {
	pool := testPool(t)
	seedVault(t, pool)
	ctx := context.Background()

	if _, err := RunDryRun(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before != 0 {
		t.Fatalf("dry-run wrote assertions: %d", before)
	}
	res1, err := RunApply(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if res1.SkippedIdentical || res1.AssertionCount == 0 {
		t.Errorf("first apply: %+v", res1)
	}
	var after int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1`, OriginKey).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != int64(res1.AssertionCount) {
		t.Errorf("ledger count %d want %d", after, res1.AssertionCount)
	}
	var refs int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa USING (assertion_id) WHERE sa.origin_key=$1`, OriginKey).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	if refs != after {
		t.Errorf("refs %d want %d", refs, after)
	}
	res2, err := RunApply(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if !res2.SkippedIdentical {
		t.Errorf("second apply not skipped identical: %+v", res2)
	}
	if res2.AssertionDigest != res1.AssertionDigest {
		t.Error("digest changed between applies")
	}
}

func TestPGRunMissingSnapshot(t *testing.T) {
	pool := testPool(t)
	if _, err := RunDryRun(context.Background(), pool); err == nil {
		t.Fatal("missing snapshot accepted")
	}
}
