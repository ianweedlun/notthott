package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgderivedprov"
)

// TestPGCLIIngestEndToEndZeroLedger runs against an isolated local PG pointed to
// by PGDERIVEDPROV_TEST_DSN (skips hermetically, refuses prod / port 5432).
func TestPGCLIIngestEndToEndZeroLedger(t *testing.T) {
	dsn := os.Getenv("PGDERIVEDPROV_TEST_DSN")
	if dsn == "" {
		t.Skip("PGDERIVEDPROV_TEST_DSN unset")
	}
	if _, err := os.Stat(pgderivedprov.DefaultClientSQLite); err != nil {
		t.Skip("pinned client sqlite absent")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var dbname string
	var port int
	if err := pool.QueryRow(ctx, `SELECT current_database(), current_setting('port')::int`).Scan(&dbname, &port); err != nil {
		t.Fatal(err)
	}
	if dbname == pgderivedprov.ProdDBName || port == 5432 {
		t.Fatalf("refusing CLI PG test on db=%s port=%d", dbname, port)
	}

	keys := pgderivedprov.OriginKeys()
	clean := func() {
		pool.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id IN (SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=ANY($1))`, keys)
		pool.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=ANY($1)`, keys)
		pool.Exec(ctx, `DELETE FROM public.source_license_evidence WHERE origin_key=ANY($1)`, keys)
		pool.Exec(ctx, `DELETE FROM public.source_registry WHERE origin_key=ANY($1)`, keys)
	}
	clean()
	defer clean()

	ledgerCount := func() int64 {
		var n int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	ourRows := func() int64 {
		var n int64
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM public.source_registry WHERE origin_key=ANY($1)) + (SELECT count(*) FROM public.source_snapshots WHERE origin_key=ANY($1)) + (SELECT count(*) FROM public.source_records r JOIN public.source_snapshots s USING(snapshot_id) WHERE s.origin_key=ANY($1)) + (SELECT count(*) FROM public.source_license_evidence WHERE origin_key=ANY($1))`, keys).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	l0 := ledgerCount()
	// Dry-run writes nothing and returns exact counts.
	rc, out, errOut := captureStdoutStderr(func() int {
		return runMain([]string{"ingest", "--dsn", dsn})
	})
	if rc != 0 {
		t.Fatalf("dry-run rc=%d stderr=%s", rc, errOut)
	}
	var dry map[string]any
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("dry-run JSON parse: %v (%s)", err, out)
	}
	if dry["command"] != "ingest" || dry["apply"] != false || dry["total_records"].(float64) != 3808 {
		t.Fatalf("dry-run JSON = %v", dry)
	}
	if ourRows() != 0 {
		t.Fatalf("dry-run wrote %d rows", ourRows())
	}
	if ledgerCount() != l0 {
		t.Fatalf("dry-run changed statement_assertions count")
	}

	// Corrupt copies of each pinned file: --apply must fail with 0 writes.
	mkCorrupt := func(real string) string {
		b, err := os.ReadFile(real)
		if err != nil {
			t.Fatal(err)
		}
		// Flip 1 byte in the middle (not just append) to prove true content corruption.
		cp := append([]byte(nil), b...)
		cp[len(cp)/2] ^= 0x01
		p := filepath.Join(t.TempDir(), filepath.Base(real))
		if err := os.WriteFile(p, cp, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	corruptFlags := map[string]string{
		"--anchors-json":     mkCorrupt(pgderivedprov.DefaultAnchorsJSON),
		"--client-sqlite":    mkCorrupt(pgderivedprov.DefaultClientSQLite),
		"--ffdb-sqlite":      mkCorrupt(pgderivedprov.DefaultFFDBSQLite),
		"--notthott-license": mkCorrupt(pgderivedprov.DefaultNotthottLicense),
	}
	for flagName, cp := range corruptFlags {
		rc, _, _ := captureStdoutStderr(func() int {
			return runMain([]string{"ingest", "--dsn", dsn, "--apply", flagName, cp})
		})
		if rc == 0 {
			t.Fatalf("corrupt %s accepted on --apply", flagName)
		}
		if n := ourRows(); n != 0 {
			t.Fatalf("corrupt %s wrote %d Vault rows before failing", flagName, n)
		}
		if ledgerCount() != l0 {
			t.Fatalf("corrupt %s changed statement_assertions", flagName)
		}
	}

	// Valid apply twice: second run skipped_identical with unchanged records.
	rc, out, errOut = captureStdoutStderr(func() int {
		return runMain([]string{"ingest", "--dsn", dsn, "--apply"})
	})
	if rc != 0 {
		t.Fatalf("apply 1 rc=%d err=%s", rc, errOut)
	}
	var app1 map[string]any
	if err := json.Unmarshal([]byte(out), &app1); err != nil {
		t.Fatal(err)
	}
	if app1["skipped_identical"] != false {
		t.Fatalf("first apply should not be skipped_identical: %v", app1)
	}
	var digest1 *string
	pool.QueryRow(ctx, `SELECT md5(string_agg(concat_ws(':', record_kind, record_key, sha256), '|' ORDER BY record_kind, record_key)) FROM public.source_records`).Scan(&digest1)
	lAfter1 := ledgerCount()

	rc, out, errOut = captureStdoutStderr(func() int {
		return runMain([]string{"ingest", "--dsn", dsn, "--apply"})
	})
	if rc != 0 {
		t.Fatalf("apply 2 rc=%d err=%s", rc, errOut)
	}
	var app2 map[string]any
	if err := json.Unmarshal([]byte(out), &app2); err != nil {
		t.Fatal(err)
	}
	if app2["skipped_identical"] != true {
		t.Fatalf("second apply skipped_identical = %v, want true (%v)", app2["skipped_identical"], app2)
	}
	var digest2 *string
	pool.QueryRow(ctx, `SELECT md5(string_agg(concat_ws(':', record_kind, record_key, sha256), '|' ORDER BY record_kind, record_key)) FROM public.source_records`).Scan(&digest2)
	if digest1 == nil || digest2 == nil || *digest1 != *digest2 {
		t.Fatalf("source_records digest changed across skipped_identical runs")
	}
	if ledgerCount() != lAfter1 || lAfter1 != l0 {
		t.Fatalf("statement_assertions changed during ingest")
	}
}
