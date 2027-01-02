package pgoraclecheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

func quoteLit(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return `'` + s + `'`
}

func dsnForRoleDB(adminDSN, role, password, dbname string) (string, error) {
	cfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		return "", err
	}
	cc := cfg.ConnConfig
	if role == "" {
		role = cc.User
	}
	pw := cc.Password
	if password != "" {
		pw = password
	}
	parts := []string{
		"host=" + quoteLit(cc.Host),
		fmt.Sprintf("port=%d", cc.Port),
		"user=" + quoteLit(role),
		"dbname=" + quoteLit(dbname),
	}
	if pw != "" {
		parts = append(parts, "password="+quoteLit(pw))
	}
	if cc.TLSConfig == nil {
		parts = append(parts, "sslmode=disable")
	} else {
		parts = append(parts, "sslmode=require")
	}
	return strings.Join(parts, " "), nil
}

func oracle2SQL(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "oracle2", rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func matBodySQL(t *testing.T) string {
	t.Helper()
	body := oracle2SQL(t, filepath.Join("migrations", "001_field_provenance_mat.sql"))
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(l)
		if trim == "BEGIN;" || trim == "COMMIT;" {
			continue
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

func rebuildMat(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), matBodySQL(t)); err != nil {
		t.Fatalf("rebuild field_provenance_mat: %v", err)
	}
}

// newScratchFixture creates an isolated scratch DB from schema.sql + 003 +
// source_license_evidence DDL (never TEMPLATE prod; never touches NOTTHOTT_DSN),
// seeds a clean fixture that passes every check under --strict, and drops ONLY
// the scratch DB it created in t.Cleanup.
func newScratchFixture(t *testing.T) (pool *pgxpool.Pool, adminPool *pgxpool.Pool, dbname, scratchDSN string) {
	t.Helper()
	adminDSN := os.Getenv("PGORACLECHECK_TEST_ADMIN_DSN")
	if adminDSN == "" {
		t.Skip("PGORACLECHECK_TEST_ADMIN_DSN unset (opt-in local scratch PostgreSQL test)")
	}
	ctx := context.Background()
	maintDSN, err := dsnForRoleDB(adminDSN, "", "", "postgres")
	if err != nil {
		t.Fatalf("maint dsn: %v", err)
	}
	adminPool, err = pgxpool.New(ctx, maintDSN)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	dbname = fmt.Sprintf("pgoc_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbname); err != nil {
		t.Fatalf("CREATE DATABASE %s: %v", dbname, err)
	}
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_, _ = adminPool.Exec(cctx, `DROP DATABASE IF EXISTS `+dbname+` WITH (FORCE)`)
	})

	scratchDSN, err = dsnForRoleDB(adminDSN, "", "", dbname)
	if err != nil {
		t.Fatalf("scratch dsn: %v", err)
	}
	pool, err = pgxpool.New(ctx, scratchDSN)
	if err != nil {
		t.Fatalf("scratch pool: %v", err)
	}
	t.Cleanup(pool.Close)

	var gotDB string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&gotDB); err != nil || gotDB != dbname || gotDB == "oracle_v3_gqfill_f882c777" {
		t.Fatalf("scratch DB guard failed: got %q want %q (err=%v)", gotDB, dbname, err)
	}

	for _, ddl := range []string{
		oracle2SQL(t, "schema.sql"),
		oracle2SQL(t, filepath.Join("migrations", "003_source_vault.sql")),
		licenseEvidenceTestDDL,
	} {
		if _, err := pool.Exec(ctx, ddl); err != nil {
			t.Fatalf("apply schema DDL: %v", err)
		}
	}
	seedCleanFixture(t, pool)
	rebuildMat(t, pool)
	return pool, adminPool, dbname, scratchDSN
}

func seedCleanFixture(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		// Shared numeric id '42' exists for npc and object but NOT item (proves kind-aware joins).
		`INSERT INTO public.entities (kind, id) VALUES
		  ('npc','42'), ('object','42'), ('item','77'), ('item','78'), ('quest','5001'), ('quest','5002'), ('item_source','77')`,
		// Clean two-layer statements exercising rank DESC, guid ASC winner rules.
		`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source) VALUES
		  ('npc:42:name:1', 'npc', '42', 'name', '"Boar"', 'normal', 'client', 'test'),
		  ('npc:42:level:1', 'npc', '42', 'level', '[10, 20]', 'normal', 'client', 'test'),
		  ('object:42:name:1', 'object', '42', 'name', '"Chest"', 'normal', 'client', 'test'),
		  ('item:77:name:1', 'item', '77', 'name', '"Sword"', 'normal', 'client', 'test'),
		  ('item:77:quality:1', 'item', '77', 'quality', '2', 'normal', 'client', 'test'),
		  ('item:77:quality:2', 'item', '77', 'quality', '5', 'normal', 'world:test', 'test'),
		  ('item:78:name:1', 'item', '78', 'name', '"Shield"', 'normal', 'client', 'test'),
		  ('item:78:quality:1', 'item', '78', 'quality', '2', 'normal', 'client', 'test'),
		  ('item:78:quality:z', 'item', '78', 'quality', '4', 'preferred', 'client', 'test'),
		  ('quest:5001:name:1', 'quest', '5001', 'name', '"Quest One"', 'normal', 'client', 'test'),
		  ('quest:5001:min_level:1', 'quest', '5001', 'min_level', '10', 'normal', 'client', 'test'),
		  ('quest:5001:level:1', 'quest', '5001', 'level', '12', 'normal', 'client', 'test'),
		  ('quest:5001:money:1', 'quest', '5001', 'money', '100', 'normal', 'client', 'test'),
		  ('quest:5001:givers:1', 'quest', '5001', 'givers', '[{"id":42,"kind":"npc"},{"id":42,"kind":"object"}]', 'normal', 'client', 'test'),
		  ('quest:5001:finishers:1', 'quest', '5001', 'finishers', '[{"id":42,"kind":"npc"}]', 'normal', 'client', 'test'),
		  ('quest:5001:item_rewards:1', 'quest', '5001', 'item_rewards', '[{"id":77,"kind":"item","count":1},{"id":78,"kind":"choice","count":1}]', 'normal', 'client', 'test'),
		  ('quest:5001:prereq:1', 'quest', '5001', 'prereq', '[{"mode":"any","quest":5002}]', 'normal', 'client', 'test'),
		  ('quest:5002:name:1', 'quest', '5002', 'name', '"Quest Two"', 'normal', 'client', 'test'),
		  ('item_source:77:dropped_by:1', 'item_source', '77', 'dropped_by', '{"npcs":[{"npc_id":42,"chance_per_10000":10}]}', 'normal', 'client', 'test')`,
		// Two origins in the SAME origin_family 'fam-a' (used by single-family conflict control).
		`INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES
		  ('origin-a', 'fam-a', 'Origin A', 'MIT', 'attr', 'https://example.test/a', 'community_measured', 'clean notes a'),
		  ('origin-b', 'fam-a', 'Origin B', 'MIT', 'attr', 'https://example.test/b', 'community_measured', 'clean notes b')`,
		`INSERT INTO public.source_license_evidence (origin_key, artifact_kind, artifact_label, artifact_sha256, full_text) VALUES
		  ('origin-a', 'license', 'LICENSE', repeat('a', 64), 'MIT License'),
		  ('origin-b', 'license', 'LICENSE', repeat('b', 64), 'MIT License')`,
		`INSERT INTO public.source_snapshots (snapshot_id, origin_key, file_path, file_sha256, row_count) VALUES
		  (101, 'origin-a', '/scratch/a.json', '` + strings.Repeat("1", 64) + `', 1),
		  (102, 'origin-b', '/scratch/b.json', '` + strings.Repeat("2", 64) + `', 1)`,
		`INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256) VALUES
		  (101, 'test', 'r1', '{"k":1}', repeat('3', 64)),
		  (102, 'test', 'r1', '{"k":1}', repeat('4', 64))`,
		`INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, origin_key, snapshot_id, layer) VALUES
		  ('npc', '42', 'health', '100', 'origin-a', 101, 'layer:a')`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("seed fixture SQL failed (%s): %v", s[:60], err)
		}
	}
}

func scratchPin(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	res, err := oracle2.ComputeReproHash(context.Background(), pool)
	if err != nil {
		t.Fatalf("oracle2.ComputeReproHash: %v", err)
	}
	return res.ReproHash
}

func findCheck(t *testing.T, rep Report, id string) CheckResult {
	t.Helper()
	for _, c := range rep.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("check %q not in report", id)
	return CheckResult{}
}

func runOpts(t *testing.T, pool *pgxpool.Pool, pin string, strict bool) Report {
	t.Helper()
	return Run(context.Background(), pool, Options{
		ExpectReproHash:  pin,
		PinFile:          filepath.Join(t.TempDir(), "nonexistent-pin"),
		StatementTimeout: 30 * time.Second,
		Sample:           200,
		Strict:           strict,
	})
}

func TestScratchCleanPassesStrictAndMatchesOracleReproHash(t *testing.T) {
	pool, _, _, _ := newScratchFixture(t)
	pin := scratchPin(t, pool)
	rep := runOpts(t, pool, pin, true)
	if ExitCode(rep.Checks, false) != 0 || rep.Summary.ExitCode != 0 {
		t.Fatalf("clean fixture failed strict: exit=%d", rep.Summary.ExitCode)
	}
	for _, c := range rep.Checks {
		if c.Status == StatusError {
			t.Fatalf("check %s errored on clean fixture: %s", c.ID, c.Error)
		}
		if c.Severity == SeverityError && c.Status != StatusPass {
			t.Errorf("clean error check %s = %s (offending=%d)", c.ID, c.Status, c.OffendingCount)
		}
	}
	// Verify our computeReproHashTx matches oracle2.ComputeReproHash byte-for-byte.
	var rh2 string
	var sN, qN, eN int64
	if err := withReadOnlyTx(context.Background(), pool, 30*time.Second, func(tx pgx.Tx) error {
		var err error
		rh2, sN, qN, eN, err = computeReproHashTx(context.Background(), tx)
		return err
	}); err != nil {
		t.Fatalf("computeReproHashTx: %v", err)
	}
	oracleRes, err := oracle2.ComputeReproHash(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	if rh2 != oracleRes.ReproHash || sN != oracleRes.Statements || qN != oracleRes.Qualifiers || eN != oracleRes.Entities {
		t.Fatalf("reprohash mismatch: ours (%s, %d, %d, %d) vs oracle2 (%s, %d, %d, %d)",
			rh2, sN, qN, eN, oracleRes.ReproHash, oracleRes.Statements, oracleRes.Qualifiers, oracleRes.Entities)
	}
}

// TestScratchDefectNegativeControls seeds each defect in isolation and proves
// baseline exits 0 reporting exact counts while --strict exits non-zero.
func TestScratchDefectNegativeControls(t *testing.T) {
	// Non-circularity notes:
	//   - domain checks read v_field_provenance (mat); materializer preference tests
	//     verify rebuild behavior separately from direct-row detector tests below.
	//   - negative money is filtered by the 001 materializer, so we verify BOTH that
	//     rebuild omits negative money AND that a direct bad mat row is still caught.
	//   - blank_name_preference seeds the blank winner ONLY in mat (rebuild=false)
	//     while public.statements retains the non-blank alternative, so the EXISTS
	//     detector is tested independently of 001's preference rule.
	cases := []struct {
		name    string
		checkID string
		wantN   int64
		rebuild bool
		mutate  []string
	}{
		{
			name: "level_out_of_bounds_300", checkID: "domain_quest_levels_bounds", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '300' WHERE guid = 'quest:5001:level:1'`},
		},
		{
			name: "level_out_of_bounds_negative", checkID: "domain_quest_levels_bounds", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '-1' WHERE guid = 'quest:5001:level:1'`},
		},
		{
			name: "min_level_out_of_bounds_999", checkID: "domain_quest_levels_bounds", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '999' WHERE guid = 'quest:5001:min_level:1'`},
		},
		{
			name: "level_non_numeric_string_abc", checkID: "domain_quest_levels_bounds", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '"abc"' WHERE guid = 'quest:5001:level:1'`},
		},
		{
			name: "min_level_non_numeric_array", checkID: "domain_quest_levels_bounds", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '[]' WHERE guid = 'quest:5001:min_level:1'`},
		},
		{
			name: "negative_money_direct_mat_row", checkID: "domain_nonnegative_money", wantN: 1, rebuild: false,
			mutate: []string{`UPDATE public.field_provenance_mat SET value_json = '-300' WHERE kind = 'quest' AND entity_id = '5001' AND property = 'money'`},
		},
		{
			// Residual invalid data: sole candidate is inverted, so materializer
			// yields [51,50] and the domain_level_range_ordered gate must fire.
			name: "inverted_npc_level", checkID: "domain_level_range_ordered", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '[51,50]' WHERE guid = 'npc:42:level:1'`},
		},
		{
			// Detector negative control: blank winner forced into mat directly;
			// non-blank '"Boar"' candidate remains in public.statements.
			name: "blank_name_preference_detector", checkID: "domain_blank_name_preference", wantN: 1, rebuild: false,
			mutate: []string{`UPDATE public.field_provenance_mat SET value_json = '"  "' WHERE kind = 'npc' AND entity_id = '42' AND property = 'name'`},
		},
		{
			name: "orphan_giver_npc", checkID: "ref_integrity_entity_links", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '[{"id":999999,"kind":"npc"}]' WHERE guid = 'quest:5001:givers:1'`},
		},
		{
			name: "missing_license_evidence", checkID: "vault_r1_missing_license_evidence", wantN: 1, rebuild: false,
			mutate: []string{`DELETE FROM public.source_license_evidence WHERE origin_key = 'origin-b'`},
		},
		{
			name: "snapshot_row_count_drift", checkID: "vault_r2_row_count_drift", wantN: 1, rebuild: false,
			mutate: []string{`UPDATE public.source_snapshots SET row_count = 99 WHERE snapshot_id = 101`},
		},
		{
			// Post-PG-B 003 view DDL has HAVING ... AND count(DISTINCT r.origin_family) > 1,
			// so an up-to-date view structurally emits 0 single-family rows. This
			// negative control recreates the pre-PG-B wide view (same column signature)
			// in this throwaway scratch DB to simulate stale/regressed view DDL and
			// prove the tripwire still fires with wantN=1.
			name: "single_family_conflict", checkID: "conflict_view_single_family", wantN: 1, rebuild: false,
			mutate: []string{
				`CREATE OR REPLACE VIEW public.v_fact_conflicts AS SELECT a.kind, a.entity_id, a.property, count(DISTINCT a.value_hash) AS distinct_values, count(DISTINCT r.origin_family) AS independent_families FROM public.statement_assertions a JOIN public.source_registry r ON r.origin_key = a.origin_key WHERE a.rank <> 'deprecated' AND a.property NOT IN ('drop_rate', 'chance') GROUP BY a.kind, a.entity_id, a.property HAVING count(DISTINCT a.value_hash) > 1`,
				`INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, origin_key, snapshot_id, layer) VALUES ('npc', '42', 'health', '200', 'origin-b', 102, 'layer:b')`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool, _, _, _ := newScratchFixture(t)
			for _, m := range tc.mutate {
				if _, err := pool.Exec(context.Background(), m); err != nil {
					t.Fatalf("mutate: %v", err)
				}
			}
			if tc.rebuild {
				rebuildMat(t, pool)
			}
			pin := scratchPin(t, pool)

			baseRep := runOpts(t, pool, pin, false)
			if got := ExitCode(baseRep.Checks, false); got != 0 || baseRep.Summary.ExitCode != 0 {
				t.Fatalf("baseline must exit 0 on DEFECTs, got %d (summary %d)", got, baseRep.Summary.ExitCode)
			}
			for _, c := range baseRep.Checks {
				if c.Status == StatusError {
					t.Fatalf("unexpected query ERROR on %s: %s", c.ID, c.Error)
				}
			}
			got := findCheck(t, baseRep, tc.checkID)
			if got.OffendingCount != tc.wantN || got.Status != StatusDefect {
				t.Fatalf("%s offending_count=%d status=%s, want %d DEFECT", tc.checkID, got.OffendingCount, got.Status, tc.wantN)
			}
			if len(got.Samples) == 0 {
				t.Errorf("%s expected non-empty samples", tc.checkID)
			}

			strictRep := runOpts(t, pool, pin, true)
			if ExitCode(strictRep.Checks, true) == 0 || strictRep.Summary.ExitCode == 0 {
				t.Fatalf("strict must exit non-zero when %s has defect", tc.checkID)
			}
		})
	}

	// Materializer negative control (a): negative quest.money is excluded from
	// mat winners on rebuild (quest 5001 then has NO money winner row).
	t.Run("negative_money_materializer_excludes_and_detector_catches_row", func(t *testing.T) {
		pool, _, _, _ := newScratchFixture(t)
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `UPDATE public.statements SET value_json = '-300' WHERE guid = 'quest:5001:money:1'`); err != nil {
			t.Fatal(err)
		}
		rebuildMat(t, pool)
		var matMoneyRows int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.field_provenance_mat WHERE kind = 'quest' AND entity_id = '5001' AND property = 'money'`).Scan(&matMoneyRows); err != nil {
			t.Fatal(err)
		}
		if matMoneyRows != 0 {
			t.Fatalf("materializer kept %d negative money winner rows, want 0", matMoneyRows)
		}
		pin := scratchPin(t, pool)
		repCleanMat := runOpts(t, pool, pin, true)
		if c := findCheck(t, repCleanMat, "domain_nonnegative_money"); c.OffendingCount != 0 || repCleanMat.Summary.ExitCode != 0 {
			t.Fatalf("rebuilt mat with negative money excluded failed: offending=%d exit=%d", c.OffendingCount, repCleanMat.Summary.ExitCode)
		}

		// (b) If a negative row IS present in v_field_provenance (mat), the check fires.
		if _, err := pool.Exec(ctx, `INSERT INTO public.field_provenance_mat (kind, entity_id, property, value_json, rank, layer, statement_count) VALUES ('quest', '5001', 'money', '-300', 'normal', 'world:eglink', 1)`); err != nil {
			t.Fatal(err)
		}
		baseRep := runOpts(t, pool, pin, false)
		if c := findCheck(t, baseRep, "domain_nonnegative_money"); c.OffendingCount < 1 || c.Status != StatusDefect {
			t.Fatalf("direct negative money mat row not detected: offending=%d status=%s", c.OffendingCount, c.Status)
		}
		if baseRep.Summary.ExitCode != 0 || ExitCode(baseRep.Checks, false) != 0 {
			t.Fatalf("baseline must exit 0 on negative money DEFECT, got %d", baseRep.Summary.ExitCode)
		}
		strictRep := runOpts(t, pool, pin, true)
		if strictRep.Summary.ExitCode == 0 || ExitCode(strictRep.Checks, true) == 0 {
			t.Fatal("strict must exit non-zero on direct negative money mat row")
		}
	})

	// Materializer preference negative control: non-blank name candidate with a
	// lexicographically LARGER guid wins over a blank string on rebuild, and the
	// blank-name-preference check then passes while strict still exits 0.
	t.Run("materializer_nonblank_beats_blank_guid_and_independent_levels_info", func(t *testing.T) {
		pool, _, _, _ := newScratchFixture(t)
		ctx := context.Background()
		stmts := []string{
			// Give npc 42 a blank winner candidate under the smallest guid and a
			// non-blank candidate under a lexicographically LARGER guid: only the
			// non-blank preference weight can make the non-blank candidate win.
			`UPDATE public.statements SET guid = 'npc:42:name:0-blank', value_json = '"   "' WHERE guid = 'npc:42:name:1'`,
			`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source) VALUES ('npc:42:name:zzzz-real', 'npc', '42', 'name', '"Real Boar"', 'normal', 'world:other', 'test')`,
			// Independent DB2 fields: min_level 20 > level 12 (both in 0..255) -> info only, never gated.
			`UPDATE public.statements SET value_json = '20' WHERE guid = 'quest:5001:min_level:1'`,
		}
		for _, q := range stmts {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		rebuildMat(t, pool)
		var winner string
		if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.field_provenance_mat WHERE kind = 'npc' AND entity_id = '42' AND property = 'name'`).Scan(&winner); err != nil {
			t.Fatal(err)
		}
		if winner != "Real Boar" {
			t.Fatalf("non-blank candidate did not beat blank guid on rebuild: winner=%q", winner)
		}
		rep := runOpts(t, pool, scratchPin(t, pool), true)
		if c := findCheck(t, rep, "domain_blank_name_preference"); c.OffendingCount != 0 {
			t.Fatalf("blank_name_preference offending=%d want 0 after non-blank winner", c.OffendingCount)
		}
		bc := findCheck(t, rep, "domain_quest_levels_bounds")
		if bc.OffendingCount != 0 || bc.Status != StatusPass {
			t.Fatalf("min_level 20 > level 12 must NOT fail bounds gate: %+v", bc)
		}
		if info, ok := bc.Metrics["min_level_gt_quest_level_info"].(int64); !ok || info != 1 {
			t.Fatalf("min_level_gt_quest_level_info = %v (%T), want int64(1)", bc.Metrics["min_level_gt_quest_level_info"], bc.Metrics["min_level_gt_quest_level_info"])
		}
		if rep.Summary.ExitCode != 0 {
			t.Fatalf("strict must exit 0 when only min_level > level info > 0: summary=%+v", rep.Summary)
		}
	})
}

// TestScratchKindAwareJoinNegativeControl: target id exists in public.entities
// under a DIFFERENT kind (object) but not the referenced kind (item/npc) -> orphan.
func TestScratchKindAwareJoinNegativeControl(t *testing.T) {
	pool, _, _, _ := newScratchFixture(t)
	ctx := context.Background()
	// 'object' 42 exists; 'npc' 42 exists too. Point giver to kind='item', id=42 (item 42 absent).
	if _, err := pool.Exec(ctx, `UPDATE public.statements SET value_json = '[{"id":42,"kind":"item"}]' WHERE guid = 'quest:5001:givers:1'`); err != nil {
		t.Fatal(err)
	}
	rebuildMat(t, pool)
	rep := runOpts(t, pool, scratchPin(t, pool), true)
	c := findCheck(t, rep, "ref_integrity_entity_links")
	if c.OffendingCount != 1 || c.Status != StatusDefect || rep.Summary.ExitCode == 0 {
		t.Fatalf("kind-aware join failed: offending=%d status=%s exit=%d", c.OffendingCount, c.Status, rep.Summary.ExitCode)
	}
}

func TestScratchFaultInjectionErrorsFailBothModes(t *testing.T) {
	pool, _, _, _ := newScratchFixture(t)
	// Drop a view our checks query so SQL fails deterministically (never 0 defects).
	if _, err := pool.Exec(context.Background(), `DROP VIEW public.v_fact_conflicts CASCADE`); err != nil {
		t.Fatalf("drop scratch view: %v", err)
	}
	pin := scratchPin(t, pool)
	for _, strict := range []bool{false, true} {
		rep := runOpts(t, pool, pin, strict)
		if rep.Summary.ExitCode == 0 || ExitCode(rep.Checks, strict) == 0 {
			t.Fatalf("strict=%v: query failure must exit non-zero", strict)
		}
		errCount := 0
		for _, c := range rep.Checks {
			if c.Status == StatusError {
				errCount++
				if c.Error == "" {
					t.Errorf("ERROR check %s missing error message", c.ID)
				}
			}
		}
		if errCount == 0 {
			t.Fatalf("strict=%v: expected at least one ERROR check", strict)
		}
	}
}

func TestScratchStatementTimeoutFaultInjection(t *testing.T) {
	pool, _, _, _ := newScratchFixture(t)
	// 1ms statement_timeout on reprohash streaming over a large enough table or forced sleep.
	// Deterministic check: withReadOnlyTx applies SET LOCAL statement_timeout and SELECT pg_sleep(0.2) times out.
	err := withReadOnlyTx(context.Background(), pool, 1*time.Millisecond, func(tx pgx.Tx) error {
		var n int
		return tx.QueryRow(context.Background(), `SELECT pg_sleep(0.2)`).Scan(&n)
	})
	if err == nil {
		t.Fatal("expected statement_timeout to abort pg_sleep(0.2)")
	}
	// Pool session must still be usable afterwards (no leaked aborted tx or stale GUC).
	var setting string
	if err := pool.QueryRow(context.Background(), `SHOW statement_timeout`).Scan(&setting); err != nil || setting == "1ms" {
		t.Fatalf("SET LOCAL leaked to pool session: setting=%q err=%v", setting, err)
	}
}

func TestScratchSelectOnlyRolePrivilegeProof(t *testing.T) {
	pool, adminPool, dbname, scratchDSN := newScratchFixture(t)
	ctx := context.Background()
	roleName := fmt.Sprintf("pgoc_ro_%d_%d", os.Getpid(), time.Now().UnixNano()%100000000)
	const rolePW = "pgoc_scratch_pw"
	if _, err := adminPool.Exec(ctx, fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD '%s' NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT`, roleName, rolePW)); err != nil {
		t.Fatalf("create role: %v", err)
	}
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Drop DB grants first (or drop DB directly; fixture DB-drop cleanup is IF EXISTS idempotent),
		// then drop the role so no orphan cluster role survives.
		_, _ = adminPool.Exec(cctx, `DROP DATABASE IF EXISTS `+dbname+` WITH (FORCE)`)
		if _, err := adminPool.Exec(cctx, `DROP ROLE IF EXISTS `+roleName); err != nil {
			t.Errorf("cleanup drop role %s: %v", roleName, err)
		}
	})

	for _, ddl := range []string{
		`ALTER ROLE ` + roleName + ` SET default_transaction_read_only = on`,
		`GRANT CONNECT ON DATABASE ` + dbname + ` TO ` + roleName,
		`GRANT USAGE ON SCHEMA public TO ` + roleName,
		`GRANT SELECT ON ALL TABLES IN SCHEMA public TO ` + roleName,
	} {
		q := ddl
		if strings.HasPrefix(ddl, "GRANT CONNECT") || strings.HasPrefix(ddl, "GRANT USAGE") || strings.HasPrefix(ddl, "GRANT SELECT ON ALL TABLES") {
			// Database-level and schema/table grants run on the scratch DB.
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("grant (%s): %v", q, err)
			}
			continue
		}
		if _, err := adminPool.Exec(ctx, q); err != nil {
			t.Fatalf("role ddl (%s): %v", q, err)
		}
	}

	type snapshot struct {
		classCount int64
		tempTables int64
		seqLast    map[string]int64
		rowCounts  map[string]int64
	}
	take := func() snapshot {
		var s snapshot
		s.seqLast = map[string]int64{}
		s.rowCounts = map[string]int64{}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class`).Scan(&s.classCount); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname LIKE 'pg_temp_%'`).Scan(&s.tempTables); err != nil {
			t.Fatal(err)
		}
		r, err := pool.Query(ctx, `SELECT sequencename, COALESCE(last_value, 0) FROM pg_sequences`)
		if err != nil {
			t.Fatal(err)
		}
		for r.Next() {
			var name string
			var v int64
			if err := r.Scan(&name, &v); err != nil {
				t.Fatal(err)
			}
			s.seqLast[name] = v
		}
		r.Close()
		for _, tbl := range []string{"statements", "entities", "field_provenance_mat", "source_records", "statement_assertions"} {
			var n int64
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.`+tbl).Scan(&n); err != nil {
				t.Fatal(err)
			}
			s.rowCounts[tbl] = n
		}
		return s
	}
	before := take()

	roDSN, err := dsnForRoleDB(scratchDSN, roleName, rolePW, dbname)
	if err != nil {
		t.Fatal(err)
	}
	roPool, err := pgxpool.New(ctx, roDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer roPool.Close()

	rep := Run(ctx, roPool, Options{
		ExpectReproHash:  scratchPin(t, pool),
		PinFile:          filepath.Join(t.TempDir(), "no-pin"),
		StatementTimeout: 30 * time.Second,
		Sample:           200,
		Strict:           true,
	})
	for _, c := range rep.Checks {
		if c.Status == StatusError {
			t.Fatalf("SELECT-only role hit check ERROR on %s: %s", c.ID, c.Error)
		}
	}
	if rep.Summary.ExitCode != 0 || ExitCode(rep.Checks, false) != 0 {
		t.Fatalf("SELECT-only role baseline/strict run did not exit 0: exit=%d", rep.Summary.ExitCode)
	}
	after := take()
	if after.classCount != before.classCount || after.tempTables != 0 || before.tempTables != 0 {
		t.Fatalf("pg_class/temp table counts changed: before=%+v after=%+v", before, after)
	}
	if fmt.Sprint(after.seqLast) != fmt.Sprint(before.seqLast) {
		t.Fatalf("pg_sequences last_value changed: before=%v after=%v", before.seqLast, after.seqLast)
	}
	if fmt.Sprint(after.rowCounts) != fmt.Sprint(before.rowCounts) {
		t.Fatalf("table row counts changed: before=%v after=%v", before.rowCounts, after.rowCounts)
	}
}
