package pgdiffheld

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSpecsShape(t *testing.T) {
	if len(Specs) != 11 {
		t.Fatalf("specs=%d want 11", len(Specs))
	}
	wantCounts := map[string]int64{
		"pg_diff_entity": 77620, "pg_diff_meta": 37, "pg_diff_kind_summary": 20,
		"pg_diff_field_status": 38, "pg_diff_table": 1176, "pg_held_oracle_trainers": 423,
		"pg_held_oracle_trainer_services": 867, "pg_held_oracle_trainer_annotations": 2207,
		"pg_held_oracle_zone_levels": 826, "pg_held_oracle_npcs": 15829, "pg_held_oracle_meta": 18,
	}
	for _, s := range Specs {
		if wantCounts[s.Name] != s.ExpectedRows {
			t.Errorf("%s ExpectedRows=%d want %d", s.Name, s.ExpectedRows, wantCounts[s.Name])
		}
		if s.OriginKey != OriginDiffArtifact && s.OriginKey != OriginHeldOracle {
			t.Errorf("%s bad origin %q", s.Name, s.OriginKey)
		}
		if len(s.RecordKeyParts) == 0 {
			t.Errorf("%s has no record key parts", s.Name)
		}
	}
	// both -> both_rows rename is present on pg_diff_table.
	dt, _ := SpecByVaultKind("diff_table")
	found := false
	for _, c := range dt.Columns {
		if c.Name == "both_rows" && c.PayloadKey == "both" {
			found = true
		}
	}
	if !found || len(dt.Columns) != 16 {
		t.Fatalf("pg_diff_table columns=%v want 16 incl both_rows<-both", dt.Columns)
	}
}

func TestExtractRowRenamesAndNulls(t *testing.T) {
	spec, _ := SpecByVaultKind("diff_meta")
	row, err := ExtractRow(spec, map[string]any{"key": "live._meta.build_version", "value": "1.60.1.71619"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(row, []any{"live._meta.build_version", "1.60.1.71619"}) {
		t.Fatalf("meta row=%v", row)
	}
	np, _ := SpecByVaultKind("npcs")
	payload := map[string]any{
		"id": json.Number("42"), "name": nil, "name_src": nil, "level_min": nil, "level_max": nil,
		"level_src": nil, "zone": nil, "zone_src": nil, "subname": nil, "subname_src": nil,
		"spawns": nil, "spawn_count": json.Number("0"), "spawn_src": nil,
		"rare_status": "not_listed", "rare_src": "community:foreverdb", "rare_build": "1.60.1.71619",
		"present_in": "[]",
	}
	row, err = ExtractRow(np, payload)
	if err != nil {
		t.Fatal(err)
	}
	if row[0] != int64(42) || row[1] != nil || row[11] != int64(0) {
		t.Fatalf("npcs row=%v", row)
	}
	// skill text survives in the services spec.
	svc, _ := SpecByVaultKind("oracle_trainer_services")
	if svc.Columns[4].Name != "skill" || svc.Columns[4].Kind != ColText {
		t.Fatalf("skill column=%+v want TEXT", svc.Columns[4])
	}
}

func TestDigestDeterministic(t *testing.T) {
	rows := [][]any{{"a", int64(1)}, {"b", nil}}
	if ContentDigest(rows) != ContentDigest(rows) {
		t.Fatal("digest not deterministic")
	}
	if strings.Contains(ContentDigest(rows), "\n") {
		t.Fatal("digest contains newline")
	}
}
