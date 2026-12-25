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

	layers := rec["layers"].(map[string]string)
	for _, prop := range []string{"entrance", "dungeon_zones"} {
		p, ok := prov[prop].(map[string]any)
		if !ok {
			t.Fatalf("%s provenance missing", prop)
		}
		if p["layer"] != "annot:cjber" {
			t.Errorf("%s provenance.layer = %v, want annot:cjber", prop, p["layer"])
		}
		if _, inLayers := layers[p["layer"].(string)]; !inLayers {
			t.Errorf("%s provenance.layer %q not in layers map %v", prop, p["layer"], layers)
		}
	}
}

func TestProvenanceLayerMatchesStatementAndOpenAPI(t *testing.T) {
	// RED-2 regression: provLayer must preserve the statement's actual layer
	// (annot:cjber, oracle:zone_levels, etc.) and match the OpenAPI Provenance
	// enum as well as the record's layers map.
	spec := loadSpecDoc()
	val, err := newSchemaValidator(spec)
	if err != nil {
		t.Fatalf("newSchemaValidator: %v", err)
	}
	provSchema := schemaFor("Provenance")

	zoneRows := []oracle2.FieldRow{
		{Kind: "zone", EntityID: "44", Property: "name", ValueJSON: `"Redridge Mountains"`, Rank: "normal", Layer: "client", Source: "client:AreaTable.AreaName_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "zone", EntityID: "44", Property: "level_range", ValueJSON: `{"min":15,"max":25,"method":"quest_levels"}`, Rank: "normal", Layer: "oracle:zone_levels", Source: "oracle:zone_levels.derived_quest_levels", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	info := BuildInfo{Version: "1.60.1.71619", Locale: "enUS"}
	rec := recordPayload("zone", 44, zoneRows, info)
	prov := rec["provenance"].(map[string]any)
	layers := rec["layers"].(map[string]string)

	lr, ok := prov["level_range"].(map[string]any)
	if !ok {
		t.Fatalf("zone level_range provenance missing")
	}
	if lr["layer"] != "oracle:zone_levels" {
		t.Errorf("zone level_range provenance.layer = %v, want oracle:zone_levels", lr["layer"])
	}
	if _, inLayers := layers[lr["layer"].(string)]; !inLayers {
		t.Errorf("zone level_range provenance.layer %q not in layers map %v", lr["layer"], layers)
	}
	for k, entry := range prov {
		if err := val.validate(entry, provSchema); err != nil {
			t.Errorf("provenance[%q] failed OpenAPI Provenance schema: %v", k, err)
		}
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
