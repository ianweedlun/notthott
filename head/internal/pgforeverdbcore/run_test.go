package pgforeverdbcore

import (
	"bytes"
	"encoding/json"
	"testing"
)

func recordsToVaultRows(t *testing.T, recs []EncodedRecord) []VaultRow {
	t.Helper()
	out := make([]VaultRow, 0, len(recs))
	for _, r := range recs {
		dec := json.NewDecoder(bytes.NewReader([]byte(r.Payload)))
		dec.UseNumber()
		m := map[string]any{}
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		out = append(out, VaultRow{OriginKey: OriginKey, RecordKind: r.RecordKind, RecordKey: r.RecordKey, Payload: m})
	}
	return out
}

func TestBuildAssertionsMappingAndEntityFilter(t *testing.T) {
	recs, _, err := buildVaultFromDoc(decodeSynthetic(t))
	if err != nil {
		t.Fatal(err)
	}
	rows := recordsToVaultRows(t, recs)
	entitySet := map[string]bool{
		"quest:421": true, "quest:422": true,
		"object:4": true, "object:5": true,
		// npc:3 and npc:19 intentionally absent -> tests missing-entity skips.
	}
	got, missing := BuildAssertions(rows, entitySet)
	// quest:421 -> title, level, min_level (3); object:4 -> name (1);
	// quest:422 has no valid values, object:5 has no valid values, npc absent.
	if len(got) != 4 {
		t.Fatalf("assertions = %d, want 4: %+v", len(got), got)
	}
	if missing["npc.name"] != 1 || missing["npc.level"] != 1 {
		t.Fatalf("missing-entity skips = %v, want npc.name=1 npc.level=1", missing)
	}
	wantVals := map[string]string{
		"quest:421:title":     `"Prove Your Worth"`,
		"quest:421:level":     `11`,
		"quest:421:min_level": `9`,
		"object:4:name":       `"Old Lion Statue"`,
	}
	for _, a := range got {
		key := a.Kind + ":" + a.EntityID + ":" + a.Property
		if wantVals[key] != string(a.ValueJSON) {
			t.Errorf("%s value_json = %s, want %s", key, a.ValueJSON, wantVals[key])
		}
		if a.Layer != "community:foreverdb" || a.OriginKey != OriginKey || a.Rank != "preferred" || a.TargetBuild != "1.60.1.71619" || a.SourceCommit != SourceCommit {
			t.Errorf("unexpected assertion metadata: %+v", a)
		}
	}
}

func TestBuildAssertionsNPCLegendaryRangeKeepsOrder(t *testing.T) {
	// Source order [min,max] is kept verbatim (not sorted).
	rows := []VaultRow{{
		OriginKey: OriginKey, RecordKind: RecordKindNPC, RecordKey: "77",
		Payload: map[string]any{"id": json.Number("77"), "name": "Warden", "level": []any{json.Number("30"), json.Number("18")}},
	}}
	got, _ := BuildAssertions(rows, map[string]bool{"npc:77": true})
	if len(got) != 2 {
		t.Fatalf("got %d assertions, want 2", len(got))
	}
	for _, a := range got {
		if a.Property == "level" && string(a.ValueJSON) != "[30,18]" {
			t.Fatalf("level value_json = %s, want [30,18]", a.ValueJSON)
		}
	}
}

func TestWriteInterlocks(t *testing.T) {
	for _, fn := range []func(string, bool, bool, string) error{AllowIngestWrite, AllowRunWrite} {
		if err := fn(ProdDBName, false, false, ""); err != nil {
			t.Fatalf("dry-run must never be blocked: %v", err)
		}
		if err := fn("scratch_db", true, false, ""); err != nil {
			t.Fatalf("non-prod apply must be allowed: %v", err)
		}
		if err := fn(ProdDBName, true, true, ""); err == nil {
			t.Fatal("prod apply without --confirm-db must fail")
		}
		if err := fn(ProdDBName, true, false, ProdDBName); err == nil {
			t.Fatal("prod apply without prod flag must fail")
		}
		if err := fn(ProdDBName, true, true, ProdDBName); err != nil {
			t.Fatalf("full prod interlock should pass: %v", err)
		}
	}
}

func TestCheckCanonicalUnchanged(t *testing.T) {
	a := CanonicalState{ReproHash: "abc", Statements: 10, Qualifiers: 2, Entities: 5, StatementsDigest: "s1", QualifiersDigest: "q1"}
	if err := CheckCanonicalUnchanged(a, a); err != nil {
		t.Fatalf("identical state rejected: %v", err)
	}
	b := a
	b.QualifiersDigest = "q2"
	if err := CheckCanonicalUnchanged(a, b); err == nil {
		t.Fatal("changed qualifier digest must fail")
	}
}
