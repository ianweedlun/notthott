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
	cases := []struct {
		name    string
		checkID string
		wantN   int64
		rebuild bool
		mutate  []string
	}{
		{
			name: "min_level_gt_level", checkID: "domain_min_level_lte_level", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '20' WHERE guid = 'quest:5001:min_level:1'`},
		},
		{
			name: "negative_money", checkID: "domain_nonnegative_money", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '-300' WHERE guid = 'quest:5001:money:1'`},
		},
		{
			name: "inverted_npc_level", checkID: "domain_level_range_ordered", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '[51,50]' WHERE guid = 'npc:42:level:1'`},
		},
		{
			name: "blank_name", checkID: "domain_nonblank_names", wantN: 1, rebuild: true,
			mutate: []string{`UPDATE public.statements SET value_json = '"  "' WHERE guid = 'npc:42:name:1'`},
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
			name: "single_family_conflict", checkID: "conflict_view_single_family", wantN: 1, rebuild: false,
			mutate: []string{`INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, origin_key, snapshot_id, layer) VALUES ('npc', '42', 'health', '200', 'origin-b', 102, 'layer:b')`},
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
