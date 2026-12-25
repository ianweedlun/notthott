package apiv1

import (
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestSearchNULReturns400InvalidQuery(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/search?q=%00")
	requireStatus(t, code, 400, "/api/v1/search?q=%00")
	requireString(t, body, "error", "invalid_query")
}

func TestSearchInvalidUTF8Returns400InvalidQuery(t *testing.T) {
	store := newFixtureStore()
	code, body, _ := doRouter(t, store, Config{}, "/api/v1/search?q=%ff")
	requireStatus(t, code, 400, "/api/v1/search?q=%ff")
	requireString(t, body, "error", "invalid_query")
}

func TestDungeonProvenanceCoversNormalizedFields(t *testing.T) {
	// Mirrors dungeon 109: statements exist for these 12 properties, while
	// normalizeRecordFields adds max_players (null) and zone_name_source
	// (derived). Every returned field must carry a provenance entry.
	rows := []oracle2.FieldRow{
		{Kind: "dungeon", EntityID: "109", Property: "name", ValueJSON: `"Sunken Temple"`, Rank: "normal", Layer: "client", Source: "client:Map.MapName_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "instance_type", ValueJSON: `"dungeon"`, Rank: "normal", Layer: "client", Source: "client:Map.InstanceType", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "instance_type_id", ValueJSON: "1", Rank: "normal", Layer: "client", Source: "client:Map.InstanceType", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "zone_id", ValueJSON: "1477", Rank: "normal", Layer: "client", Source: "client:Map.AreaTableID", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "zone_name", ValueJSON: `"The Temple of Atal'Hakkar"`, Rank: "normal", Layer: "client", Source: "client:AreaTable.AreaName_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "encounters", ValueJSON: `[]`, Rank: "normal", Layer: "client", Source: "client:DungeonEncounter", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "encounter_count", ValueJSON: "24", Rank: "normal", Layer: "client", Source: "client:DungeonEncounter", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "group_finder_activities", ValueJSON: `[]`, Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "min_level", ValueJSON: "50", Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity.MinLevel", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "max_level_suggestion", ValueJSON: "60", Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity.MaxLevelSuggestion", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "entrance", ValueJSON: `{"x":0.7,"y":0.3,"ui_map":1435}`, Rank: "normal", Layer: "annot:cjber", Source: "cjber/tweaks-forever", TargetBuild: "1.60.1.71542", StatementCount: 1},
		{Kind: "dungeon", EntityID: "109", Property: "dungeon_zones", ValueJSON: `[1435]`, Rank: "normal", Layer: "annot:cjber", Source: "cjber/tweaks-forever", TargetBuild: "1.60.1.71542", StatementCount: 1},
	}
	info := BuildInfo{Version: "1.60.1.71619", Locale: "enUS"}
	rec := recordPayload("dungeon", 109, rows, info)
	fields := rec["fields"].(map[string]any)
	prov := rec["provenance"].(map[string]any)
	missing := rec["missing"].([]string)
	gaps := rec["gaps"].([]string)

	for key := range fields {
		if _, ok := prov[key]; !ok {
			t.Errorf("field %q has no provenance entry and no explicit gap", key)
		}
	}

	zns, ok := prov["zone_name_source"].(map[string]any)
	if !ok {
		t.Fatalf("zone_name_source provenance missing: %#v", prov["zone_name_source"])
	}
	if zns["layer"] != "derived" || zns["status"] != "available" {
		t.Errorf("zone_name_source provenance = %#v, want derived/available", zns)
	}

	mp, ok := prov["max_players"].(map[string]any)
	if !ok {
		t.Fatalf("max_players provenance missing: %#v", prov["max_players"])
	}
	if mp["status"] != "not_available" || mp["reason_code"] != "group_finder_not_recorded" {
		t.Errorf("max_players provenance = %#v, want not_available/group_finder_not_recorded", mp)
	}
	if !containsStr(missing, "max_players") {
		t.Errorf("missing = %v, want max_players", missing)
	}
	if !containsStr(gaps, "group_finder_not_recorded") {
		t.Errorf("gaps = %v, want group_finder_not_recorded", gaps)
	}
}

func containsStr(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
