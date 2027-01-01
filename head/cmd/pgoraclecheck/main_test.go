package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pgoraclecheck"
)

func TestCLIFlagValidation(t *testing.T) {
	var out, errBuf bytes.Buffer
	if rc := run([]string{"--dsn="}, &out, &errBuf); rc != 2 {
		t.Fatalf("missing dsn rc = %d, want 2", rc)
	}
	if rc := run([]string{"--dsn=x", "--strict", "--baseline"}, &out, &errBuf); rc != 2 {
		t.Fatalf("mutually exclusive modes rc = %d, want 2", rc)
	}
	if rc := run([]string{"--dsn=postgres://invalid-host:1/db", "--statement-timeout=50ms"}, &out, &errBuf); rc == 0 {
		t.Fatalf("unreachable DB must exit non-zero in baseline mode")
	} else if len(out.Bytes()) == 0 {
		// If run fails early on unreachable DB it may return 1 before JSON; either way rc must be non-zero.
		t.Logf("run emitted stdout (%d bytes) with non-zero rc %d", out.Len(), rc)
	}
}

// TestCLIScratchEndToEnd exercises the real CLI run() against an isolated scratch
// DB (never NOTTHOTT_DSN; never prod): clean JSON on stdout, --out file, pin
// missing SKIP failing strict only, and defect failing strict only.
func TestCLIScratchEndToEnd(t *testing.T) {
	adminDSN := os.Getenv("PGORACLECHECK_TEST_ADMIN_DSN")
	if adminDSN == "" {
		t.Skip("PGORACLECHECK_TEST_ADMIN_DSN unset")
	}
	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer adminPool.Close()

	dbname := fmt.Sprintf("pgoc_cli_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbname); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = adminPool.Exec(ctx, `DROP DATABASE IF EXISTS `+dbname+` WITH (FORCE)`) }()

	cfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	scratchDSN := fmt.Sprintf("host='%s' port=%d user='%s' dbname='%s' sslmode=disable", cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.ConnConfig.User, dbname)
	if cfg.ConnConfig.Password != "" {
		scratchDSN += fmt.Sprintf(" password='%s'", cfg.ConnConfig.Password)
	}
	pool, err := pgxpool.New(ctx, scratchDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	readSQL := func(rel string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "internal", "oracle2", rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	licDDL := `CREATE TABLE IF NOT EXISTS public.source_license_evidence (
  origin_key TEXT NOT NULL, artifact_kind TEXT NOT NULL, artifact_label TEXT NOT NULL,
  source_file_path TEXT NOT NULL DEFAULT '', artifact_sha256 TEXT NOT NULL,
  repo_url TEXT NOT NULL DEFAULT '', git_commit TEXT NOT NULL DEFAULT '', build_pin TEXT NOT NULL DEFAULT '',
  excerpt TEXT NOT NULL DEFAULT '', full_text TEXT NOT NULL DEFAULT '',
  recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (origin_key, artifact_label, artifact_sha256))`
	for _, q := range []string{readSQL("schema.sql"), readSQL(filepath.Join("migrations", "003_source_vault.sql")), licDDL} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	seed := `
INSERT INTO public.entities (kind, id) VALUES ('npc', '1');
INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer) VALUES
  ('npc:1:name:1', 'npc', '1', 'name', '"Boar"', 'normal', 'client'),
  ('npc:1:money_test:1', 'npc', '1', 'unused', '1', 'normal', 'client');
INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
VALUES ('o1', 'f1', 'O1', 'MIT', 'a', 'https://example.test', 'community_measured', 'notes');
INSERT INTO public.source_license_evidence (origin_key, artifact_kind, artifact_label, artifact_sha256)
VALUES ('o1', 'license', 'LICENSE', '` + strings.Repeat("a", 64) + `');
INSERT INTO public.source_snapshots (snapshot_id, origin_key, file_path, file_sha256, row_count)
VALUES (1, 'o1', '/s/1', '` + strings.Repeat("1", 64) + `', 0);`
	if _, err := pool.Exec(ctx, seed); err != nil {
		t.Fatal(err)
	}

	rh, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	invPin := filepath.Join(t.TempDir(), "no-pin-file")
	outFile := filepath.Join(t.TempDir(), "report.json")

	// Missing pin file -> reprohash_pin SKIP -> baseline exit 0, strict non-zero.
	for _, tc := range []struct {
		extra     []string
		wantRC    int
		wantPinSt string
	}{
		{[]string{"--baseline"}, 0, "SKIP"},
		{[]string{"--strict"}, 1, "SKIP"},
		{[]string{"--strict", "--expect-reprohash", rh.ReproHash, "--out", outFile}, 0, "PASS"},
	} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"--dsn", scratchDSN, "--pin-file", invPin}, tc.extra...)
		rc := run(args, &stdout, &stderr)
		if rc != tc.wantRC {
			t.Fatalf("args %v rc = %d, want %d (stderr: %s)", tc.extra, rc, tc.wantRC, stderr.String())
		}
		var rep pgoraclecheck.Report
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
			t.Fatalf("stdout is not clean machine-readable JSON: %v\n%s", err, stdout.String())
		}
		for _, c := range rep.Checks {
			if c.ID == "reprohash_pin" && c.Status != tc.wantPinSt {
				t.Fatalf("reprohash_pin status = %s, want %s", c.Status, tc.wantPinSt)
			}
			if c.Status == "ERROR" {
				t.Fatalf("unexpected ERROR check %s: %s", c.ID, c.Error)
			}
		}
	}
	b, err := os.ReadFile(outFile)
	if err != nil || !json.Valid(b) {
		t.Fatalf("--out file missing or invalid JSON: %v", err)
	}
}
