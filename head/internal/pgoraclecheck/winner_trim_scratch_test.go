package pgoraclecheck

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestScratchNameOuterWhitespaceTrim proves 001 + Go mirror + strict gate lockstep
// on an isolated local scratch DB (never prod, never TEMPLATE prod).
func TestScratchNameOuterWhitespaceTrim(t *testing.T) {
	pool, _, dbname, _ := newScratchFixture(t)
	if dbname == "oracle_v3_gqfill_f882c777" || !strings.HasPrefix(dbname, "pgoc_test_") {
		t.Fatalf("refusing non-scratch database %q", dbname)
	}
	ctx := context.Background()

	seed := []string{
		`INSERT INTO public.entities (kind, id) VALUES ('item', '880001'), ('item', '880002')`,
		// Two name candidates: preferred rank wins by 001 rank rule (provenance layer/rank
		// must remain from the winning statement even after outer projection trim).
		`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, target_build) VALUES
		  ('item:880001:name:1', 'item', '880001', 'name', '"  Unpadded Normal  "', 'normal', 'client', 'test-src', '1.0'),
		  ('item:880001:name:z', 'item', '880001', 'name', '"  Padded Name  "', 'preferred', 'world:trimtest', 'test-src', '1.0'),
		  ('item:880001:title:1', 'item', '880001', 'title', '" has space "', 'normal', 'client', 'test-src', '1.0'),
		  ('item:880002:name:1', 'item', '880002', 'name', '123', 'normal', 'client', 'test-src', '1.0')`,
	}
	for _, q := range seed {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	rebuildMat(t, pool)

	pinBefore := scratchPin(t, pool)

	var nameText, nameLayer, nameRank, allStmts, titleText, numName string
	if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}', layer, rank, all_statements FROM public.field_provenance_mat WHERE kind='item' AND entity_id='880001' AND property='name'`).Scan(&nameText, &nameLayer, &nameRank, &allStmts); err != nil {
		t.Fatalf("query rebuilt name winner: %v", err)
	}
	if nameText != "Padded Name" {
		t.Fatalf("rebuilt name = %q, want %q", nameText, "Padded Name")
	}
	if nameLayer != "world:trimtest" || nameRank != "preferred" {
		t.Fatalf("winner provenance changed: layer=%q rank=%q, want world:trimtest preferred", nameLayer, nameRank)
	}
	if !strings.Contains(allStmts, `"  Padded Name  "`) {
		t.Fatalf("all_statements raw value provenance was altered: %s", allStmts)
	}
	if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.field_provenance_mat WHERE kind='item' AND entity_id='880001' AND property='title'`).Scan(&titleText); err != nil {
		t.Fatal(err)
	}
	if titleText != " has space " {
		t.Fatalf("non-name title was trimmed: %q, want %q", titleText, " has space ")
	}
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.field_provenance_mat WHERE kind='item' AND entity_id='880002' AND property='name'`).Scan(&numName); err != nil || numName != "123" {
		t.Fatalf("non-string name changed: %q err=%v", numName, err)
	}

	cleanOpts := Options{
		ExpectReproHash:  pinBefore,
		PinFile:          t.TempDir() + "/no-pin",
		StatementTimeout: 30 * time.Second,
		Sample:           100000,
		Strict:           true,
	}
	repClean := Run(ctx, pool, cleanOpts)
	if c := findCheck(t, repClean, "domain_name_outer_whitespace"); c.OffendingCount != 0 || c.Status != StatusPass || c.Severity != SeverityError || c.MaxAllowed != 0 || len(c.Samples) != 0 {
		t.Fatalf("domain_name_outer_whitespace after rebuild = %+v, want PASS 0 samples=0 max_allowed=0", c)
	}
	if c := findCheck(t, repClean, "mat_table_and_winner_sample_parity"); c.OffendingCount != 0 || c.Status != StatusPass {
		t.Fatalf("mat parity after rebuild failed: %+v", c.Samples)
	}
	if c := findCheck(t, repClean, "reprohash_pin"); c.Status != StatusPass {
		t.Fatalf("reprohash_pin after rebuild = %s, want PASS", c.Status)
	}
	if repClean.Summary.ExitCode != 0 || ExitCode(repClean.Checks, true) != 0 {
		t.Fatalf("strict must exit 0 on clean rebuilt mat, exit=%d", repClean.Summary.ExitCode)
	}

	// Negative control: manually re-pad one materialized name row in scratch mat.
	if _, err := pool.Exec(ctx, `UPDATE public.field_provenance_mat SET value_json = to_jsonb(' Padded Name '::text) WHERE kind='item' AND entity_id='880001' AND property='name'`); err != nil {
		t.Fatalf("manual re-pad: %v", err)
	}
	strictBad := runOpts(t, pool, pinBefore, true)
	cBad := findCheck(t, strictBad, "domain_name_outer_whitespace")
	if cBad.OffendingCount != 1 || cBad.Status != StatusDefect || len(cBad.Samples) != 1 {
		t.Fatalf("padded mat not flagged: %+v", cBad)
	}
	if cBad.Samples[0]["kind"] != "item" || cBad.Samples[0]["entity_id"] != "880001" {
		t.Fatalf("sample entity ids wrong: %+v", cBad.Samples[0])
	}
	if strictBad.Summary.ExitCode == 0 || ExitCode(strictBad.Checks, true) == 0 {
		t.Fatal("strict must return non-zero when name outer whitespace defect exists")
	}
	baseBad := runOpts(t, pool, pinBefore, false)
	if c := findCheck(t, baseBad, "domain_name_outer_whitespace"); c.OffendingCount != 1 {
		t.Fatalf("baseline must report offending_count=1, got %d", c.OffendingCount)
	}
	if baseBad.Summary.ExitCode != 0 || ExitCode(baseBad.Checks, false) != 0 {
		t.Fatal("baseline mode must exit 0 reporting DEFECT count")
	}

	// Rebuild again with new 001 body: pad is gone, parity + reprohash + strict all pass.
	rebuildMat(t, pool)
	var afterName string
	if err := pool.QueryRow(ctx, `SELECT value_json #>> '{}' FROM public.field_provenance_mat WHERE kind='item' AND entity_id='880001' AND property='name'`).Scan(&afterName); err != nil || afterName != "Padded Name" {
		t.Fatalf("after second rebuild name = %q err=%v", afterName, err)
	}
	repAfter := Run(ctx, pool, cleanOpts)
	if c := findCheck(t, repAfter, "domain_name_outer_whitespace"); c.OffendingCount != 0 || c.Status != StatusPass {
		t.Fatalf("domain_name_outer_whitespace after second rebuild = %+v", c)
	}
	if c := findCheck(t, repAfter, "mat_table_and_winner_sample_parity"); c.OffendingCount != 0 || c.Status != StatusPass {
		t.Fatalf("mat parity after second rebuild failed: %+v", c.Samples)
	}
	if scratchPin(t, pool) != pinBefore {
		t.Fatal("canonical reprohash changed across mat-only rebuild")
	}
	if repAfter.Summary.ExitCode != 0 || ExitCode(repAfter.Checks, true) != 0 {
		t.Fatalf("strict must exit 0 after second rebuild: %d", repAfter.Summary.ExitCode)
	}
}
