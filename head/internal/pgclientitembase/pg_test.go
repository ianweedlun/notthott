package pgclientitembase

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PGCLIENTITEMBASE_TEST_DSN")
	if dsn == "" {
		t.Skip("PGCLIENTITEMBASE_TEST_DSN unset")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	// Fresh schema on the dedicated test DB.
	for _, f := range []string{filepath.Join("..", "oracle2", "schema.sql"), filepath.Join("..", "oracle2", "migrations", "003_source_vault.sql"), filepath.Join("..", "oracle2", "migrations", "002_flight_durations.sql")} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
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
	// No snapshot yet -> clean error.
	if _, err := LatestSnapshotID(ctx, pool); err == nil {
		t.Fatal("expected no-snapshot error")
	}
	for _, e := range []struct{ k, id string }{{"item", "1"}, {"item_detail", "1"}, {"item", "2"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2)`, e.k, e.id); err != nil {
			t.Fatal(err)
		}
	}
	recs := []EncodedRecord{
		encoded(t, "Item", "1", map[string]any{"ID": int64(1), "IconFileDataID": int64(99), "ClassID": int64(4), "SubclassID": int64(2)}),
		encoded(t, "Item", "2", map[string]any{"ID": int64(2), "IconFileDataID": int64(100), "ClassID": int64(0), "SubclassID": int64(0)}),
		encoded(t, "ItemSparse", "1", map[string]any{"ID": int64(1), "Display_lang": "Name ", "Description_lang": "Desc", "OverallQualityID": int64(2), "ItemLevel": int64(10), "RequiredLevel": int64(1), "InventoryType": int64(0), "SellPrice": int64(5), "BuyPrice": int64(7), "AllowableClass": int64(-1)}),
	}
	sid, skipped, err := IngestVault(ctx, pool, "/tmp/fixture.sqlite", "abc123", recs)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if skipped {
		t.Fatal("first ingest skipped")
	}
	sid2, skipped2, err := IngestVault(ctx, pool, "/tmp/fixture.sqlite", "abc123", recs)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if !skipped2 || sid2 != sid {
		t.Fatalf("second ingest sid=%d skipped=%v want %d/true", sid2, skipped2, sid)
	}
	rows, err := LoadVaultRows(ctx, pool, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("vault rows %d want 3", len(rows))
	}
	es, err := LoadEntitySet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	assertions, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	// item 1: name,icon,quality,item_level,required,inv,sell,buy,allowable =9 ; item2 icon=1 ; detail1 desc,class,subclass=3 =>13
	if len(assertions) != 13 {
		t.Fatalf("assertions %d want 13: %v", len(assertions), CountsByKey(assertions))
	}
	skippedRun, err := ApplyRun(ctx, pool, sid, assertions)
	if err != nil {
		t.Fatalf("apply run: %v", err)
	}
	if skippedRun {
		t.Fatal("first run skipped")
	}
	// Capture assertion_ids
	var ids1 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key=$1`, OriginKey).Scan(&ids1); err != nil {
		t.Fatal(err)
	}
	skippedRun2, err := ApplyRun(ctx, pool, sid, assertions)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !skippedRun2 {
		t.Fatal("second run should be skipped_identical")
	}
	var ids2 string
	if err := pool.QueryRow(ctx, `SELECT md5(string_agg(assertion_id::text, ',' ORDER BY assertion_id)) FROM public.statement_assertions WHERE origin_key=$1`, OriginKey).Scan(&ids2); err != nil {
		t.Fatal(err)
	}
	if ids1 != ids2 {
		t.Errorf("assertion_ids changed on skipped run %s vs %s", ids1, ids2)
	}
	var refs int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa ON sa.assertion_id=ar.assertion_id WHERE sa.origin_key=$1`, OriginKey).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	if refs != 13 {
		t.Errorf("refs %d want 13", refs)
	}
	var nullCommit int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND source_commit IS NULL`, OriginKey).Scan(&nullCommit); err != nil {
		t.Fatal(err)
	}
	if nullCommit != 13 {
		t.Errorf("null source_commit %d want 13", nullCommit)
	}
}
