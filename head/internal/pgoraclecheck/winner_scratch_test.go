package pgoraclecheck

import (
	"context"
	"testing"
	"time"
)

// TestScratchWinnerSafetyAndUnnamedWarn exercises non-numeric / malformed
// npc.level rows through the real 001 CASE (never cast error), full-table Go
// winner parity against mat (Sample >> mat rows triggers the ORDER BY fallback),
// and the source_unnamed_entities_warn WARN semantics (never fails --strict).
func TestScratchWinnerSafetyAndUnnamedWarn(t *testing.T) {
	pool, _, _, _ := newScratchFixture(t)
	ctx := context.Background()

	stmts := []string{
		`INSERT INTO public.entities (kind, id) VALUES ('npc', '43'), ('npc', '89'), ('object', '99')`,
		// Malformed npc.level candidates alongside valid ranges: CASE must short-circuit
		// and never throw a numeric cast error.
		`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer) VALUES
		  ('npc:43:level:1', 'npc', '43', 'level', '["abc", 20]', 'normal', 'client'),
		  ('npc:43:level:2', 'npc', '43', 'level', '"55"', 'normal', 'world:questie'),
		  ('npc:43:level:3', 'npc', '43', 'level', '[40, 30]', 'normal', 'world:other'),
		  ('npc:43:level:4', 'npc', '43', 'level', '[22, 45]', 'normal', 'world:polestar')`,
		// NPC 89 prod case: inverted questie range loses to valid polestar range despite guid.
		`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer) VALUES
		  ('npc:89:level:1', 'npc', '89', 'level', '[51, 50]', 'normal', 'world:questie'),
		  ('npc:89:level:2', 'npc', '89', 'level', '[51, 60]', 'normal', 'world:polestar')`,
		// Genuinely source-unnamed blank name (no non-blank candidate anywhere).
		`INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer) VALUES
		  ('object:99:name:1', 'object', '99', 'name', '""', 'normal', 'client')`,
	}
	for _, q := range stmts {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	rebuildMat(t, pool)

	var lvl43, lvl89 string
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.field_provenance_mat WHERE kind='npc' AND entity_id='43' AND property='level'`).Scan(&lvl43); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT value_json::text FROM public.field_provenance_mat WHERE kind='npc' AND entity_id='89' AND property='level'`).Scan(&lvl89); err != nil {
		t.Fatal(err)
	}
	if lvl43 != "[22, 45]" {
		t.Errorf("npc 43 winner = %s, want valid [22, 45] to beat malformed/inverted candidates", lvl43)
	}
	if lvl89 != "[51, 60]" {
		t.Errorf("npc 89 winner = %s, want [51, 60] (NPC 89 prod case)", lvl89)
	}

	pin := scratchPin(t, pool)
	rep := Run(ctx, pool, Options{
		ExpectReproHash:  pin,
		StatementTimeout: 30 * time.Second,
		Sample:           100000,
		Strict:           true,
	})
	for _, c := range rep.Checks {
		if c.Status == StatusError {
			t.Fatalf("check %s ERROR: %s", c.ID, c.Error)
		}
	}
	pc := findCheck(t, rep, "mat_table_and_winner_sample_parity")
	if pc.OffendingCount != 0 {
		t.Fatalf("mat winner parity mismatches (Go comparator vs 001): %+v", pc.Samples)
	}

	wc := findCheck(t, rep, "source_unnamed_entities_warn")
	if wc.Status != StatusWarn || wc.OffendingCount != 1 {
		t.Fatalf("source_unnamed_entities_warn = status %s offending %d, want WARN 1", wc.Status, wc.OffendingCount)
	}
	if bl, ok := wc.Metrics["by_kind_layer"].(map[string]int64); !ok || bl["object/client"] != 1 {
		t.Fatalf("by_kind_layer metric = %#v, want object/client: 1", wc.Metrics["by_kind_layer"])
	}
	if bc := findCheck(t, rep, "domain_blank_name_preference"); bc.OffendingCount != 0 || bc.Status != StatusPass {
		t.Fatalf("domain_blank_name_preference should PASS on genuinely source-unnamed entity: %+v", bc)
	}
	if rep.Summary.ExitCode != 0 || ExitCode(rep.Checks, true) != 0 {
		t.Fatalf("WARN on source_unnamed_entities_warn must never fail --strict (exit=%d)", rep.Summary.ExitCode)
	}
}
