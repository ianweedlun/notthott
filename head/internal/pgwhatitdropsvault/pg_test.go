package pgwhatitdropsvault

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const fixtureHead = "c57f44bf9a47983972a80bf13f4d543580f7940d"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("WHATITDROPS_VAULT_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("WHATITDROPS_VAULT_TEST_PG_DSN unset")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	// schema.sql does not drop the source-vault tables; drop them so each
	// test starts from an empty registry/snapshots set on a reused DB.
	if _, err := pool.Exec(context.Background(), `DROP TABLE IF EXISTS public.source_records, public.assertion_references, public.assertion_qualifiers, public.statement_assertions, public.source_snapshots, public.source_registry CASCADE`); err != nil {
		t.Fatalf("drop vault tables: %v", err)
	}
	// Reset to a fresh schema so each test is hermetic on its own DB.
	if _, err := pool.Exec(context.Background(), oracle2.SchemaSQL); err != nil {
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
		if _, err := pool.Exec(context.Background(), string(b)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	return pool
}

// seedSnapshots inserts registry + snapshot rows. digestOverride, when
// non-empty, replaces the computed digest (for mismatch tests).
func seedSnapshots(t *testing.T, pool *pgxpool.Pool, files map[string][]byte, digestOverride string, origins []string) map[string]int64 {
	t.Helper()
	ctx := context.Background()
	digest := ComputeFileDigest(files)
	if digestOverride != "" {
		digest = digestOverride
	}
	ids := map[string]int64{}
	for _, origin := range origins {
		if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry
			(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1,'whatitdrops',$1,'GPL-3.0','fixture','https://example.invalid','third_party','')`, origin); err != nil {
			t.Fatalf("registry %s: %v", origin, err)
		}
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots
			(origin_key, source_commit, file_path, file_sha256, row_count)
			VALUES ($1,$2,$3,$4,0) RETURNING snapshot_id`,
			origin, fixtureHead, JoinedFilePath(), digest).Scan(&id); err != nil {
			t.Fatalf("snapshot %s: %v", origin, err)
		}
		ids[origin] = id
	}
	return ids
}

func countRecords(t *testing.T, pool *pgxpool.Pool, snapshotID int64) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, snapshotID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestBackfillInsertsTargetsOnlyAndIdempotent(t *testing.T) {
	pool := testPool(t)
	files := syntheticFiles()
	ids := seedSnapshots(t, pool, files, "", AllOrigins)
	ctx := context.Background()
	stats, err := Backfill(ctx, pool, files, fixtureHead)
	if err != nil {
		t.Fatalf("backfill: %v", err)
	}
	for _, origin := range TargetOrigins {
		if stats.Inserted[origin] != 3 || stats.Total[origin] != 3 {
			t.Errorf("%s inserted=%d total=%d want 3/3", origin, stats.Inserted[origin], stats.Total[origin])
		}
		if countRecords(t, pool, ids[origin]) != 3 {
			t.Errorf("%s count != 3", origin)
		}
	}
	if n := countRecords(t, pool, ids[OriginCMaNGOS]); n != 0 {
		t.Errorf("cmangos snapshot must stay untouched, count=%d", n)
	}
	// Second run is idempotent.
	stats2, err := Backfill(ctx, pool, files, fixtureHead)
	if err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	for _, origin := range TargetOrigins {
		if stats2.Inserted[origin] != 0 || stats2.Existing[origin] != 3 {
			t.Errorf("%s second inserted=%d existing=%d want 0/3", origin, stats2.Inserted[origin], stats2.Existing[origin])
		}
	}
	plan, err := Plan(ctx, pool, files, fixtureHead)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	for _, origin := range TargetOrigins {
		if plan.WouldInsert[origin] != 0 {
			t.Errorf("%s plan would_insert=%d want 0", origin, plan.WouldInsert[origin])
		}
	}
}

func TestBackfillDigestMismatchRejected(t *testing.T) {
	pool := testPool(t)
	files := syntheticFiles()
	ids := seedSnapshots(t, pool, files, "0000000000000000000000000000000000000000000000000000000000000000", AllOrigins)
	if _, err := Backfill(context.Background(), pool, files, fixtureHead); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	for origin, id := range ids {
		_ = origin
		if n := countRecords(t, pool, id); n != 0 {
			t.Errorf("snapshot %d count=%d want 0 after rejection", id, n)
		}
	}
}

func TestBackfillConflictingExistingRejected(t *testing.T) {
	pool := testPool(t)
	files := syntheticFiles()
	ids := seedSnapshots(t, pool, files, "", AllOrigins)
	ctx := context.Background()
	recs, err := ParseRawDropRecords(files)
	if err != nil {
		t.Fatal(err)
	}
	// Pre-existing row with the same key but wrong payload/sha.
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256)
		VALUES ($1,$2,$3,'{"wrong":1}'::jsonb,'deadbeef')`,
		ids[OriginDropTables], recs[0].Kind, recs[0].Key); err != nil {
		t.Fatalf("seed conflict: %v", err)
	}
	if _, err := Backfill(ctx, pool, files, fixtureHead); err == nil {
		t.Fatal("conflicting existing row accepted")
	}
	// Rollback: the other target snapshot received nothing.
	if n := countRecords(t, pool, ids[OriginEarly]); n != 0 {
		t.Errorf("early snapshot count=%d want 0 (rollback)", n)
	}
	if n := countRecords(t, pool, ids[OriginDropTables]); n != 1 {
		t.Errorf("drop-tables count=%d want 1 (only pre-existing)", n)
	}
}

func TestBackfillMissingSnapshotRejected(t *testing.T) {
	pool := testPool(t)
	files := syntheticFiles()
	// Only two of the three origins present.
	seedSnapshots(t, pool, files, "", []string{OriginDropTables, OriginEarly})
	if _, err := Backfill(context.Background(), pool, files, fixtureHead); err == nil {
		t.Fatal("missing snapshot accepted")
	}
}
