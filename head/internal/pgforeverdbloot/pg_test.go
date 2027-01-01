package pgforeverdbloot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const licenseEvidenceTestDDL = `CREATE TABLE IF NOT EXISTS public.source_license_evidence (
  origin_key TEXT NOT NULL, artifact_kind TEXT NOT NULL, artifact_label TEXT NOT NULL,
  source_file_path TEXT NOT NULL DEFAULT '', artifact_sha256 TEXT NOT NULL,
  repo_url TEXT NOT NULL DEFAULT '', git_commit TEXT NOT NULL DEFAULT '', build_pin TEXT NOT NULL DEFAULT '',
  excerpt TEXT NOT NULL DEFAULT '', full_text TEXT NOT NULL DEFAULT '',
  recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (origin_key, artifact_label, artifact_sha256)
)`

func quoteKW(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return `'` + s + `'`
}

func dsnForDB(adminDSN, dbname string) (string, error) {
	cfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		return "", err
	}
	cc := cfg.ConnConfig
	parts := []string{
		"host=" + quoteKW(cc.Host),
		fmt.Sprintf("port=%d", cc.Port),
		"user=" + quoteKW(cc.User),
		"dbname=" + quoteKW(dbname),
	}
	if cc.Password != "" {
		parts = append(parts, "password="+quoteKW(cc.Password))
	}
	if cc.TLSConfig == nil {
		parts = append(parts, "sslmode=disable")
	} else {
		parts = append(parts, "sslmode=require")
	}
	return strings.Join(parts, " "), nil
}

// newScratchPool builds an isolated scratch DB from schema.sql + migrations/003.
// Never uses TEMPLATE prod; drops ONLY the scratch DB it created.
func newScratchPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminDSN := firstEnv("PGFOREVERDBLOOT_TEST_ADMIN_DSN", "PGFOREVERDBCORE_TEST_ADMIN_DSN")
	directDSN := firstEnv("PGFOREVERDBLOOT_TEST_DSN", "PGFOREVERDBCORE_TEST_DSN")
	if adminDSN == "" && directDSN == "" {
		t.Skip("PGFOREVERDBLOOT_TEST_ADMIN_DSN (or PGFOREVERDBLOOT_TEST_DSN) unset")
	}
	ctx := context.Background()

	if adminDSN != "" {
		maintDSN, err := dsnForDB(adminDSN, "postgres")
		if err != nil {
			t.Fatalf("maintenance dsn: %v", err)
		}
		adminPool, err := pgxpool.New(ctx, maintDSN)
		if err != nil {
			t.Fatalf("admin pool: %v", err)
		}
		t.Cleanup(func() { adminPool.Close() })

		dbname := fmt.Sprintf("pgfld_test_%d_%d", os.Getpid(), time.Now().UnixNano())
		if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbname); err != nil {
			t.Fatalf("CREATE DATABASE %s: %v", dbname, err)
		}
		t.Cleanup(func() {
			cctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if _, err := adminPool.Exec(cctx, `DROP DATABASE IF EXISTS `+dbname); err != nil {
				t.Errorf("drop scratch DB %s: %v", dbname, err)
			}
		})
		scratchDSN, err := dsnForDB(adminDSN, dbname)
		if err != nil {
			t.Fatalf("scratch dsn: %v", err)
		}
		pool, err := pgxpool.New(ctx, scratchDSN)
		if err != nil {
			t.Fatalf("scratch pool: %v", err)
		}
		t.Cleanup(pool.Close)
		setupAndCheckScratch(t, pool, dbname)
		return pool
	}

	cfg, err := pgxpool.ParseConfig(directDSN)
	if err != nil {
		t.Fatalf("parse direct test DSN: %v", err)
	}
	if cfg.ConnConfig.Database == ProdDBName {
		t.Fatalf("refusing direct test DSN pointing at prod DB %s", ProdDBName)
	}
	pool, err := pgxpool.New(ctx, directDSN)
	if err != nil {
		t.Fatalf("direct pool: %v", err)
	}
	t.Cleanup(pool.Close)
	setupAndCheckScratch(t, pool, cfg.ConnConfig.Database)
	return pool
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func setupAndCheckScratch(t *testing.T, pool *pgxpool.Pool, wantDB string) {
	t.Helper()
	ctx := context.Background()
	var gotDB string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&gotDB); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if gotDB != wantDB || gotDB == ProdDBName || strings.TrimSpace(gotDB) == "" {
		t.Fatalf("scratch DB guard failed: got %q want %q", gotDB, wantDB)
	}
	for _, rel := range []string{
		filepath.Join("..", "oracle2", "schema.sql"),
		filepath.Join("..", "oracle2", "migrations", "003_source_vault.sql"),
	} {
		b, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("apply %s: %v", rel, err)
		}
	}
	if _, err := pool.Exec(ctx, licenseEvidenceTestDDL); err != nil {
		t.Fatalf("license evidence DDL: %v", err)
	}
}

func canonicalSnapshot(t *testing.T, pool *pgxpool.Pool) CanonicalState {
	t.Helper()
	ctx := context.Background()
	rh, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		t.Fatalf("ComputeReproHash: %v", err)
	}
	var sDig, qDig string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(md5(string_agg(t::text, E'\n' ORDER BY t.guid)), '') FROM public.statements t`).Scan(&sDig); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(md5(string_agg(t::text, E'\n' ORDER BY t.guid, t.qualifier)), '') FROM public.qualifiers t`).Scan(&qDig); err != nil {
		t.Fatal(err)
	}
	return CanonicalState{
		ReproHash: rh.ReproHash, Statements: rh.Statements, Qualifiers: rh.Qualifiers, Entities: rh.Entities,
		StatementsDigest: sDig, QualifiersDigest: qDig,
	}
}

func TestPGScratchIngestRunIdempotencyAndCanonicalInvariance(t *testing.T) {
	pool := newScratchPool(t)
	ctx := context.Background()
	if err := AssertVaultTablesExist(ctx, pool); err != nil {
		t.Fatalf("AssertVaultTablesExist: %v", err)
	}

	// Pre-seed sibling origin foreverdb-core with snapshot 1 + 1 record to verify we never clobber it.
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier) VALUES ('foreverdb-core','foreverdb','core','GPL-3.0','attr','https://foreverdb.net','community_measured')`); err != nil {
		t.Fatal(err)
	}
	var coreSID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ('foreverdb-core',$1,$2,'/home/ian/notthott-external/forever.json.gz',$3,'foreverdb-core-vault-v1',1) RETURNING snapshot_id`, SourceCommit, ClientBuild, PinnedSHA256).Scan(&coreSID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256) VALUES ($1,'core:quest','1','{"title":"Core"}',$2)`, coreSID, SHA256Hex([]byte(`{"title":"Core"}`))); err != nil {
		t.Fatal(err)
	}

	// Seed canonical entities + statements + qualifier.
	for _, e := range [][2]string{
		{"item", "45"}, {"item", "10"}, {"item", "20"}, {"item", "30"}, {"item", "31"}, {"item", "19019"},
		{"npc", "5623"}, {"npc", "288"}, {"npc", "823"},
		{"quest", "7787"}, {"quest", "5"}, {"quest", "6"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO public.entities (kind,id) VALUES ($1,$2)`, e[0], e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build) VALUES ('quest:7787:item_rewards:1','quest','7787','item_rewards','[{"id":19019,"kind":"item","count":1}]'::jsonb,'normal','client','client',$1)`, ClientBuild); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.qualifiers (guid, qualifier, value_json) VALUES ('quest:7787:item_rewards:1','conflict_with_layer','"world:questie"'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	// Seed a canonical drop_rate statement on item_source (as prod has) to test overlap + entity convention.
	if _, err := pool.Exec(ctx, `INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build) VALUES ('item_source:45:drop_rate:1','item_source','45','drop_rate','[{"npc_id":9999,"chance_per_10000":5}]'::jsonb,'normal','client','client',$1)`, ClientBuild); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, target_build) VALUES ('item_source','45','drop_rate','{"npc_id":5623,"chance_per_10000":2}','normal','foreverdb-core',$1,'annot:whatitdrops','whatitdrops',$2)`, coreSID, ClientBuild); err != nil {
		// FK on origin_key snapshot_id references source_snapshots; coreSID snapshot belongs to foreverdb-core — valid.
		t.Fatal(err)
	}
	// Also seed a WhatItDrops origin + assertion so the sample query path runs with rows.
	if _, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier) VALUES ('whatitdrops-drop-tables','whatitdrops','wid','GPL-3.0','attr','https://example.invalid','community_measured')`); err != nil {
		t.Fatal(err)
	}
	var widSID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, file_path, file_sha256, parser_version, row_count) VALUES ('whatitdrops-drop-tables','wid.lua','abc','v1',1) RETURNING snapshot_id`).Scan(&widSID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, target_build) VALUES ('item_source','45','drop_rate','{"npc_id":5623,"chance_per_10000":2}','normal','whatitdrops-drop-tables',$1,'annot:whatitdrops','whatitdrops',$2)`, widSID, ClientBuild); err != nil {
		t.Fatal(err)
	}

	before := canonicalSnapshot(t, pool)

	fixturePath, fixtureSHA := writeSyntheticGz(t, syntheticLootDocJSON())
	recs, _, _, err := LoadVaultWithPin(fixturePath, fixtureSHA, false)
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := PrepareLicenseEvidence(fixturePath, fixtureSHA, false)
	if err != nil {
		t.Fatal(err)
	}
	absFixture, _ := filepath.Abs(fixturePath)
	origin := OriginIngest{AbsPath: absFixture, FileSHA: fixtureSHA, SourceCommit: SourceCommit, TargetBuild: ClientBuild, Records: recs}

	sid1, skip1, err := IngestOrigin(ctx, pool, origin, evidence)
	if err != nil || skip1 {
		t.Fatalf("first ingest sid=%d skip=%v err=%v", sid1, skip1, err)
	}
	sid2, skip2, err := IngestOrigin(ctx, pool, origin, evidence)
	if err != nil || !skip2 || sid2 != sid1 {
		t.Fatalf("second ingest not skipped_identical: sid=%d skip=%v err=%v", sid2, skip2, err)
	}

	// Sibling foreverdb-core snapshot 37-equivalent must be untouched.
	var coreRecs int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, coreSID).Scan(&coreRecs); err != nil || coreRecs != 1 {
		t.Fatalf("sibling foreverdb-core source_records affected: count=%d err=%v", coreRecs, err)
	}
	var ourRecords int64
	var rowCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, sid1).Scan(&ourRecords); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT row_count FROM public.source_snapshots WHERE snapshot_id=$1`, sid1).Scan(&rowCount); err != nil {
		t.Fatal(err)
	}
	if ourRecords != int64(len(recs)) || rowCount != ourRecords {
		t.Fatalf("row_count drift: row_count=%d count(*)=%d want %d", rowCount, ourRecords, len(recs))
	}
	var evidCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_license_evidence WHERE origin_key=$1`, OriginKey).Scan(&evidCount); err != nil || evidCount != 3 {
		t.Fatalf("evidence count=%d err=%v, want 3", evidCount, err)
	}

	latest, err := LatestSnapshot(ctx, pool)
	if err != nil || latest != sid1 {
		t.Fatalf("LatestSnapshot=%d err=%v want %d", latest, err, sid1)
	}
	rows, err := LoadVaultRows(ctx, pool, sid1)
	if err != nil || len(rows) != len(recs) {
		t.Fatalf("LoadVaultRows n=%d err=%v", len(rows), err)
	}
	entitySet, err := LoadEntitySet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	assertions, _ := BuildAssertions(rows, entitySet)
	// Planned from fixture with seeded entities:
	// drop_rate: 45->5623 ch2 (1; 117->478 skipped missing item/npc)
	// quest:7787 item_reward 19019 (1), xp 99500 (1)
	// quest:5 money 2000 (1), xp 1200 (1), item_reward 10,20,30,31 (4), giver 288 (1)
	// quest:6 giver 823 (1) -> total 11.
	if len(assertions) != 11 {
		t.Fatalf("assertions = %d, want 11: %+v", len(assertions), assertions)
	}
	sk1, err := ApplyRun(ctx, pool, sid1, assertions)
	if err != nil || sk1 {
		t.Fatalf("first ApplyRun skipped=%v err=%v", sk1, err)
	}
	var ids1, cnt1 int64
	if err := pool.QueryRow(ctx, `SELECT count(*), COALESCE(sum(assertion_id),0) FROM public.statement_assertions WHERE origin_key=$1`, OriginKey).Scan(&cnt1, &ids1); err != nil {
		t.Fatal(err)
	}
	if cnt1 != int64(len(assertions)) {
		t.Fatalf("inserted assertions count = %d, want %d", cnt1, len(assertions))
	}
	sk2, err := ApplyRun(ctx, pool, sid1, assertions)
	if err != nil || !sk2 {
		t.Fatalf("second ApplyRun should skip_identical: skipped=%v err=%v", sk2, err)
	}
	var ids2, cnt2 int64
	if err := pool.QueryRow(ctx, `SELECT count(*), COALESCE(sum(assertion_id),0) FROM public.statement_assertions WHERE origin_key=$1`, OriginKey).Scan(&cnt2, &ids2); err != nil {
		t.Fatal(err)
	}
	if cnt1 != cnt2 || ids1 != ids2 {
		t.Fatalf("rows changed across idempotent run: (%d,%d) vs (%d,%d)", cnt1, ids1, cnt2, ids2)
	}

	// Zero ch<=0 Ledger rows and canonical item_source.entity_id string convention.
	var badDrop int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND property='drop_rate' AND (kind<>'item_source' OR (value_json->>'chance_per_10000')::int <= 0)`, OriginKey).Scan(&badDrop); err != nil || badDrop != 0 {
		t.Fatalf("bad drop_rate rows=%d err=%v", badDrop, err)
	}
	var widCmpRuns int
	widRows, err := LoadWhatItDropsDropRates(ctx, pool, SampleItemIDs(assertions, 100))
	if err != nil || len(widRows) != 1 {
		t.Fatalf("LoadWhatItDropsDropRates n=%d err=%v", len(widRows), err)
	}
	_ = widCmpRuns
	canonRaw, err := LoadCanonicalItemRewards(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	ov := ComputeOverlap(assertions, CanonicalRewardIndex(canonRaw))
	if !ov.Thunderfury7787Included || ov.ItemRewardExisting != 1 {
		t.Fatalf("scratch overlap = %+v", ov)
	}
	widReport := CompareWhatItDrops(assertions, widRows, SampleItemIDs(assertions, 100))
	if widReport.CorroboratingPairs != 1 {
		t.Fatalf("scratch WhatItDrops corroboration = %+v", widReport)
	}

	// Sibling foreverdb-core assertions must also be untouched.
	var coreAsserts int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key='foreverdb-core'`).Scan(&coreAsserts); err != nil || coreAsserts != 1 {
		t.Fatalf("foreverdb-core assertions touched: %d err=%v", coreAsserts, err)
	}

	after := canonicalSnapshot(t, pool)
	if err := CheckCanonicalUnchanged(before, after); err != nil {
		t.Fatalf("canonical invariance violated: %v", err)
	}
}
