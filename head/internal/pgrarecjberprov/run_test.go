package pgrarecjberprov

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestRunGoPureImportsAST(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "run.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{
		"os": true, "database/sql": true, "compress/gzip": true, "io/ioutil": true,
		"os/exec": true, "github.com/jackc/pgx/v5": true, "github.com/jackc/pgx/v5/pgxpool": true,
		"modernc.org/sqlite": true,
	}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, "\"")
		if banned[p] {
			t.Fatalf("run.go imports banned %q", p)
		}
		if strings.HasPrefix(p, "github.com/ianweedlun/notthott/head/internal/") {
			t.Fatalf("run.go imports repo internal %q", p)
		}
	}
}

func TestBuildAssertionsPure(t *testing.T) {
	rows := []VaultRow{
		{OriginKey: RareOriginKey, RecordKind: "rare:rarenpc", RecordKey: "61", Payload: map[string]any{"id": json.Number("61"), "r": json.Number("4"), "lv": []any{json.Number("11")}}},
		{OriginKey: RareOriginKey, RecordKind: "rare:rarenpc", RecordKey: "999", Payload: map[string]any{"id": int64(999), "r": int64(2), "lv": []any{}}},
		{OriginKey: CJOriginKey, RecordKind: "cjber:dungeon_zones", RecordKey: "33:1422", Payload: map[string]any{"instance_map_id": json.Number("33"), "zone_ui_map_id": json.Number("1422")}},
		{OriginKey: CJOriginKey, RecordKind: "cjber:dungeon_zones", RecordKey: "33:1421", Payload: map[string]any{"instance_map_id": int64(33), "zone_ui_map_id": int64(1421)}},
		// duplicate zone must dedup
		{OriginKey: CJOriginKey, RecordKind: "cjber:dungeon_zones", RecordKey: "33:1421b", Payload: map[string]any{"instance_map_id": int64(33), "zone_ui_map_id": int64(1421)}},
		{OriginKey: CJOriginKey, RecordKind: "cjber:dungeon_zones", RecordKey: "99:1", Payload: map[string]any{"instance_map_id": int64(99), "zone_ui_map_id": int64(1)}},
		{OriginKey: CJOriginKey, RecordKind: "cjber:dungeon_entrances", RecordKey: "33", Payload: map[string]any{"instance_map_id": json.Number("33"), "ui_map_id": json.Number("1440"), "x": json.Number("0.165"), "y": json.Number("0.11")}},
	}
	entitySet := map[string]bool{"npc_rare:61": true, "npc_rare:62": true, "dungeon:33": true}
	out, err := BuildAssertions(rows, entitySet)
	if err != nil {
		t.Fatal(err)
	}
	// rare: listed 61, not_listed 62, 999 NOT emitted (not in set)
	// cjber: zones 1, entrance 1 => total 4
	if len(out) != 4 {
		t.Fatalf("len=%d want 4: %+v", len(out), out)
	}
	byKey := map[string]AssertionOut{}
	for _, a := range out {
		byKey[a.OriginKey+"|"+a.Kind+"|"+a.Property+"|"+a.EntityID] = a
	}
	if got := string(byKey[RareOriginKey+"|npc_rare|status|61"].ValueJSON); got != `"listed"` {
		t.Fatalf("61 value=%s want listed", got)
	}
	if got := string(byKey[RareOriginKey+"|npc_rare|status|62"].ValueJSON); got != `"not_listed"` {
		t.Fatalf("62 value=%s want not_listed", got)
	}
	if _, ok := byKey[RareOriginKey+"|npc_rare|status|999"]; ok {
		t.Fatal("999 should not be emitted")
	}
	za := byKey[CJOriginKey+"|dungeon|dungeon_zones|33"]
	var zones []int64
	if err := json.Unmarshal(za.ValueJSON, &zones); err != nil {
		t.Fatal(err)
	}
	if len(zones) != 2 || zones[0] != 1421 || zones[1] != 1422 {
		t.Fatalf("zones=%v want [1421 1422]", zones)
	}
	ea := byKey[CJOriginKey+"|dungeon|entrance|33"]
	var m map[string]any
	if err := json.Unmarshal(ea.ValueJSON, &m); err != nil {
		t.Fatal(err)
	}
	if m["ui_map"] != float64(1440) || m["x"] != 0.165 || m["y"] != 0.11 {
		t.Fatalf("entrance=%v want ui_map 1440 x 0.165 y 0.11", m)
	}
	// metadata spot checks
	if za.Layer != "annot:cjber" || za.SourceCommit != CJCommit || za.TargetBuild != "1.60.1.71542" || za.Rank != "preferred" {
		t.Fatalf("zone meta %+v", za)
	}
	ra := byKey[RareOriginKey+"|npc_rare|status|61"]
	if ra.Layer != "community:foreverdb" || ra.SourceCommit != RareSourceCommit || ra.TargetBuild != "1.60.1.71619" {
		t.Fatalf("rare meta %+v", ra)
	}
}
