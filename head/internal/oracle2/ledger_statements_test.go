package oracle2_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestQueryLedgerStatementsScratchPG exercises QueryLedgerStatements against an
// isolated scratch database (schema.sql + migrations/003_source_vault.sql).
// Set LEDGER_STATEMENTS_TEST_PG_DSN to a CREATE DATABASE-capable maintenance DSN.
func TestQueryLedgerStatementsScratchPG(t *testing.T) {
	adminDSN := os.Getenv("LEDGER_STATEMENTS_TEST_PG_DSN")
	if adminDSN == "" {
		t.Skip("LEDGER_STATEMENTS_TEST_PG_DSN not set; skipping scratch PG ledger query test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	adminCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatalf("parse admin DSN: %v", err)
	}
	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Fatalf("connect maintenance db: %v", err)
	}
	defer adminPool.Close()

	dbName := fmt.Sprintf("ledger_stmt_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		t.Fatalf("create scratch db: %v", err)
	}
	defer func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer dropCancel()
		_, _ = adminPool.Exec(dropCtx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
	}()

	fixCfg := adminCfg.Copy()
	fixCfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, fixCfg)
	if err != nil {
		t.Fatalf("connect scratch db: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, oracle2.SchemaSQL); err != nil {
		t.Fatalf("apply schema.sql on scratch db: %v", err)
	}
	if err := oracle2.ApplySourceVaultSchema(ctx, pool); err != nil {
		t.Fatalf("apply migrations/003 on scratch db: %v", err)
	}

	if _, err := pool.Exec(ctx, `
INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier)
VALUES
  ('foreverdb-core', 'foreverdb', 'ForeverDB', 'CC-BY-SA-4.0', 'ForeverDB core data', 'https://example.invalid/foreverdb', 'community_measured'),
  ('questiedb', 'questie', 'Questie', 'MIT', 'Questie data', 'https://example.invalid/questie', 'community_designed');
`); err != nil {
		t.Fatalf("insert source_registry: %v", err)
	}
	var snapForever, snapQuestie int64
	if err := pool.QueryRow(ctx, `
INSERT INTO public.source_snapshots (origin_key, file_path, file_sha256)
VALUES ('foreverdb-core', 'foreverdb-core.sql', repeat('a', 64)) RETURNING snapshot_id`).Scan(&snapForever); err != nil {
		t.Fatalf("insert foreverdb snapshot: %v", err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO public.source_snapshots (origin_key, file_path, file_sha256)
VALUES ('questiedb', 'questie.sql', repeat('b', 64)) RETURNING snapshot_id`).Scan(&snapQuestie); err != nil {
		t.Fatalf("insert questie snapshot: %v", err)
	}

	rows := []struct {
		kind, id, prop, val, rank, layer, origin, source, build string
		snap                                                    int64
	}{
		{"quest", "349", "level", `45`, "preferred", "community:foreverdb", "foreverdb-core", "community:foreverdb core", "1.60.1.71619", snapForever},
		{"quest", "349", "level", `45`, "preferred", "world:questie", "questiedb", "world:questie", "1.60.1.69893", snapQuestie},
		{"quest", "349", "level", `99`, "normal", "community:foreverdb", "foreverdb-core", "community:foreverdb core", "1.60.1.71619", snapForever},
		{"quest", "350", "level", `11`, "preferred", "community:foreverdb", "foreverdb-core", "community:foreverdb core", "1.60.1.71619", snapForever},
	}
	for _, r := range rows {
		if _, err := pool.Exec(ctx, `
INSERT INTO public.statement_assertions
  (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, target_build)
VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10)`,
			r.kind, r.id, r.prop, r.val, r.rank, r.origin, r.snap, r.layer, r.source, r.build); err != nil {
			t.Fatalf("insert assertion (%s): %v", r.origin, err)
		}
	}

	got, err := oracle2.QueryLedgerStatements(ctx, pool, "quest", "349")
	if err != nil {
		t.Fatalf("QueryLedgerStatements: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d ledger rows, want 2 (preferred only, entity filtered): %+v", len(got), got)
	}
	// Deterministic ORDER BY origin_key, assertion_id: foreverdb-core before questiedb.
	want0 := oracle2.StatementRow{
		Kind: "quest", EntityID: "349", Property: "level", ValueJSON: "45",
		Rank: "preferred", Layer: "community:foreverdb", Source: "foreverdb-core", TargetBuild: "1.60.1.71619",
	}
	if got[0].Kind != want0.Kind || got[0].EntityID != want0.EntityID || got[0].Property != want0.Property ||
		got[0].ValueJSON != want0.ValueJSON || got[0].Rank != want0.Rank || got[0].Layer != want0.Layer ||
		got[0].Source != want0.Source || got[0].TargetBuild != want0.TargetBuild || got[0].GUID == "" {
		t.Errorf("row 0 mismatch:\n got: %+v\nwant: %+v (plus non-empty GUID)", got[0], want0)
	}
	if got[1].Source != "questiedb" || got[1].Layer != "world:questie" {
		t.Errorf("row 1 origin/layer = %q/%q, want questiedb/world:questie", got[1].Source, got[1].Layer)
	}
}
