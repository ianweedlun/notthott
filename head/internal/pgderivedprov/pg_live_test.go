package pgderivedprov

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// livePool opens PGDERIVEDPROV_TEST_DSN for local isolated PG tests only.
// It refuses port 5432 and the prod DB name so it can never write prod.
func livePool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("PGDERIVEDPROV_TEST_DSN")
	if dsn == "" {
		t.Skip("PGDERIVEDPROV_TEST_DSN unset (local isolated PG tests skipped)")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	var dbname string
	var port int
	if err := pool.QueryRow(ctx, `SELECT current_database(), current_setting('port')::int`).Scan(&dbname, &port); err != nil {
		t.Fatalf("identity: %v", err)
	}
	if dbname == ProdDBName || port == 5432 {
		t.Fatalf("refusing PG test on unsafe target db=%s port=%d", dbname, port)
	}
	if err := AssertVaultTablesExist(ctx, pool); err != nil {
		t.Fatalf("vault tables missing (apply schema + 003 + evidence DDL first): %v", err)
	}
	return pool, ctx
}

func cleanOurOrigins(t *testing.T, pool *pgxpool.Pool, ctx context.Context) {
	t.Helper()
	keys := OriginKeys()
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id IN (SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=ANY($1))`, keys); err != nil {
		t.Fatalf("clean source_records: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=ANY($1)`, keys); err != nil {
		t.Fatalf("clean source_snapshots: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_license_evidence WHERE origin_key=ANY($1)`, keys); err != nil {
		t.Fatalf("clean source_license_evidence: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM public.source_registry WHERE origin_key=ANY($1)`, keys); err != nil {
		t.Fatalf("clean source_registry: %v", err)
	}
}

func ledgerCount(t *testing.T, pool *pgxpool.Pool, ctx context.Context) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions`).Scan(&n); err != nil {
		t.Fatalf("count assertions: %v", err)
	}
	return n
}

func vaultRecordsDigest(t *testing.T, pool *pgxpool.Pool, ctx context.Context) string {
	t.Helper()
	var s *string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(concat_ws(':', snapshot_id, record_kind, record_key, sha256, payload::text), '|' ORDER BY snapshot_id, record_kind, record_key)) FROM public.source_records`).Scan(&s); err != nil {
		t.Fatalf("records digest: %v", err)
	}
	if s == nil {
		return ""
	}
	return *s
}

func TestPGVaultIngestRealFilesIdempotentZeroLedger(t *testing.T) {
	pool, ctx := livePool(t)
	if !realPinnedFilesPresent() {
		t.Skip("pinned files absent")
	}
	cleanOurOrigins(t, pool, ctx)
	defer cleanOurOrigins(t, pool, ctx)
	ledger0 := ledgerCount(t, pool, ctx)

	origins, ev, err := LoadAll(DefaultPaths())
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	for pass := 0; pass < 2; pass++ {
		for _, od := range origins {
			skipped, sid, err := IngestOrigin(ctx, pool, od, ev)
			if err != nil {
				t.Fatalf("pass %d ingest %s: %v", pass, od.OriginKey, err)
			}
			if (pass == 0 && skipped) || (pass == 1 && !skipped) {
				t.Fatalf("pass %d origin %s skipped=%v", pass, od.OriginKey, skipped)
			}
			var cnt int64
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records r JOIN public.source_snapshots s USING(snapshot_id) WHERE s.origin_key=$1 AND s.parser_version=$2`, od.OriginKey, ParserVersion).Scan(&cnt); err != nil {
				t.Fatal(err)
			}
			if cnt != int64(len(od.Records)) {
				t.Fatalf("origin %s count=%d want %d", od.OriginKey, cnt, len(od.Records))
			}
			var rowCount, regCnt int64
			var parserVer, build string
			if err := pool.QueryRow(ctx, `SELECT s.row_count, s.parser_version, s.client_build, (SELECT count(*) FROM public.source_registry r WHERE r.origin_key=s.origin_key AND r.origin_family=$2 AND r.trust_tier=$3 AND r.license_spdx=$4) FROM public.source_snapshots s WHERE s.snapshot_id=$1`,
				sid, OriginFamily, TrustTier, LicenseSPDX).Scan(&rowCount, &parserVer, &build, &regCnt); err != nil {
				t.Fatal(err)
			}
			if rowCount != int64(len(od.Records)) || parserVer != ParserVersion || build != ClientBuild || regCnt != 1 {
				t.Fatalf("snapshot metadata mismatch sid=%d rowCount=%d parser=%s build=%s reg=%d", sid, rowCount, parserVer, build, regCnt)
			}
		}
	}
	var totalReg, totalEv, totalRecs int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_registry WHERE origin_key=ANY($1)`, OriginKeys()).Scan(&totalReg); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_license_evidence WHERE origin_key=ANY($1)`, OriginKeys()).Scan(&totalEv); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records r JOIN public.source_snapshots s USING(snapshot_id) WHERE s.origin_key=ANY($1)`, OriginKeys()).Scan(&totalRecs); err != nil {
		t.Fatal(err)
	}
	if totalReg != 3 || totalEv != 6 || totalRecs != 710+2390+708 {
		t.Fatalf("registry=%d evidence=%d records=%d, want 3/6/3808", totalReg, totalEv, totalRecs)
	}
	if after := ledgerCount(t, pool, ctx); after != ledger0 {
		t.Fatalf("statement_assertions count changed %d -> %d", ledger0, after)
	}
	var ourAssertions int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=ANY($1)`, OriginKeys()).Scan(&ourAssertions); err != nil {
		t.Fatal(err)
	}
	if ourAssertions != 0 {
		t.Fatalf("our origins have %d ledger assertions, want 0", ourAssertions)
	}
}

func TestPGIngestNeverUpdatesRegistryAndCleanupScopedToParser(t *testing.T) {
	pool, ctx := livePool(t)
	cleanOurOrigins(t, pool, ctx)
	defer cleanOurOrigins(t, pool, ctx)

	od := OriginData{
		OriginKey:   ZoneOriginKey,
		Name:        ZoneOriginName,
		Notes:       ZoneNotes,
		SnapshotAbs: "/tmp/pgderivedprov-synthetic.json",
		FileSHA:     PinnedAnchorsSHA256,
		Records: []EncodedRecord{
			mustRec(t, "zone:rule", "rule", map[string]any{"v": 1}),
			mustRec(t, "zone:anchors_meta", "meta", map[string]any{"n": 2}),
		},
	}
	// Pre-existing registry row with custom notes must never be updated.
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,'derived','Preexisting', $2, 'attr', $3, $4, 'PRE_EXISTING_NOTES_SENTINEL')`,
		ZoneOriginKey, LicenseSPDX, RepoURL, TrustTier); err != nil {
		t.Fatal(err)
	}
	if _, _, err := IngestOrigin(ctx, pool, od, nil); err != nil {
		t.Fatal(err)
	}
	var notes string
	if err := pool.QueryRow(ctx, `SELECT notes FROM public.source_registry WHERE origin_key=$1`, ZoneOriginKey).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != "PRE_EXISTING_NOTES_SENTINEL" {
		t.Fatalf("pre-existing registry notes overwritten: %q", notes)
	}

	// Decoy snapshot with a different parser_version on our origin must survive.
	var decoyID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, $2, '/tmp/decoy-other-parser', $3, 'other-parser', 1) RETURNING snapshot_id`,
		ZoneOriginKey, ClientBuild, PinnedAnchorsSHA256).Scan(&decoyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256) VALUES ($1, 'decoy', '1', '{"d":1}', 'abc')`, decoyID); err != nil {
		t.Fatal(err)
	}

	// Corrupt our parser_version snapshot's record sha so next ingest is NOT skipped.
	if _, err := pool.Exec(ctx, `UPDATE public.source_records SET sha256='corrupted-sha' WHERE snapshot_id IN (SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2)`, ZoneOriginKey, ParserVersion); err != nil {
		t.Fatal(err)
	}
	skipped, sid, err := IngestOrigin(ctx, pool, od, nil)
	if err != nil {
		t.Fatalf("re-ingest after corruption: %v", err)
	}
	if skipped {
		t.Fatal("corrupted existing snapshot should not be skipped")
	}
	var decoyCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, decoyID).Scan(&decoyCount); err != nil {
		t.Fatal(err)
	}
	if decoyCount != 1 {
		t.Fatalf("decoy snapshot records removed (count=%d)", decoyCount)
	}
	var ownSnaps int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2`, ZoneOriginKey, ParserVersion).Scan(&ownSnaps); err != nil {
		t.Fatal(err)
	}
	if ownSnaps != 1 {
		t.Fatalf("own parser_version snapshot count = %d, want 1 (stale cleaned)", ownSnaps)
	}
	var goodCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1 AND sha256 <> 'corrupted-sha'`, sid).Scan(&goodCount); err != nil {
		t.Fatal(err)
	}
	if goodCount != int64(len(od.Records)) {
		t.Fatalf("fresh snapshot has %d good records, want %d", goodCount, len(od.Records))
	}
}

func mustRec(t *testing.T, kind, key string, m map[string]any) EncodedRecord {
	t.Helper()
	p, s, err := EncodePayload(m)
	if err != nil {
		t.Fatal(err)
	}
	return EncodedRecord{RecordKind: kind, RecordKey: key, Payload: p, SHA256: s}
}
