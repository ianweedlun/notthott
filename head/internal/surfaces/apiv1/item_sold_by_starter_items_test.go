package apiv1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func fillStmt(kind, entityID, prop, valJSON, layer, source, build string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: entityID, Property: prop, ValueJSON: valJSON,
		Rank: "normal", Layer: layer, Source: source, TargetBuild: build,
	}
}

func newFillParityStore() *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	soldByVal := `{"npc_ids":[30,10,20],"count":3,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	starterVal := `[{"id":7777,"kind":"item"},{"id":6497,"kind":"item"}]`
	giversVal := `[{"id":100,"kind":"npc"}]`

	s.rows["item/10284"] = []oracle2.FieldRow{
		secField("item", "10284", "name", `"Synthetic Item"`, "client"),
		secField("item", "10284", "buy_price", `7500`, "client"),
	}
	s.own["item/10284"] = []oracle2.StatementRow{
		fillStmt("item", "10284", "name", `"Synthetic Item"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "10284", "buy_price", `7500`, "client", "client", "1.60.1.71619"),
	}
	s.rows["item/2589"] = []oracle2.FieldRow{
		secField("item", "2589", "name", `"No Vendor Item"`, "client"),
		secField("item", "2589", "buy_price", `10`, "client"),
	}
	s.own["item/2589"] = []oracle2.StatementRow{
		fillStmt("item", "2589", "name", `"No Vendor Item"`, "client", "client", "1.60.1.71619"),
	}

	stStarterField := secField("quest", "1", "starter_items", starterVal, "annot:foreverfraddons")
	stStarterField.TargetBuild = "1.60.1.71542"
	stStarterField.Source = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / start"
	s.rows["quest/1"] = []oracle2.FieldRow{
		secField("quest", "1", "title", `"Synthetic Quest"`, "client"),
		secField("quest", "1", "givers", giversVal, "world:questie"),
		stStarterField,
	}
	s.own["quest/1"] = []oracle2.StatementRow{
		fillStmt("quest", "1", "title", `"Synthetic Quest"`, "client", "client", "1.60.1.71619"),
		fillStmt("quest", "1", "givers", giversVal, "world:questie", "world:questie quest", "1.60.1.69893"),
		fillStmt("quest", "1", "starter_items", starterVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / start", "1.60.1.71542"),
	}
	s.sec = []oracle2.StatementRow{
		fillStmt("item_source", "10284", "sold_by", soldByVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"),
		fillStmt("item_source", "10284", "designed",
			`[{"chance":10,"source_id":40,"source_kind":"npc"}]`, "world:polestar",
			"world:polestar item_source", "1.60.1.71346"),
		fillStmt("item_source", "10284", "recorded",
			`[{"chance":5,"source_id":50,"source_kind":"npc"}]`, "world:eglink",
			"world:eglink loot", "1.60.1.71542"),
		fillStmt("npc", "10", "name", `"Synthetic Vendor A"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "20", "name", `"Synthetic Vendor B"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "30", "name", `"Synthetic Vendor C"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "6497", "name", `"Synthetic Starter"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "7777", "name", `"Synthetic Other"`, "client", "client", "1.60.1.71619"),
	}
	return s
}

func TestItemAPIFieldsSoldByAlongsideSourcesAndBuyPrice(t *testing.T) {
	s := newFillParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/10284")
	requireStatus(t, code, 200, "/api/v1/items/10284")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)

	// Existing sources block untouched: only designed + recorded (2 rows), never sold_by.
	sources, ok := fields["sources"].([]any)
	if !ok || len(sources) != 2 {
		t.Fatalf("sources = %v, want 2 (designed+recorded only)", fields["sources"])
	}
	if fields["sources_total"].(float64) != 2 {
		t.Fatalf("sources_total = %v, want 2", fields["sources_total"])
	}
	// Client BuyPrice is never overridden by the vendor fill.
	if got, ok := fields["buy_price"].(float64); !ok || int(got) != 7500 {
		t.Fatalf("buy_price = %v, want 7500", fields["buy_price"])
	}
	if fields["name"] != "Synthetic Item" {
		t.Fatalf("name = %v", fields["name"])
	}

	sold, ok := fields["sold_by"].([]any)
	if !ok || len(sold) != 3 {
		t.Fatalf("fields.sold_by = %v, want 3 rows", fields["sold_by"])
	}
	if fields["sold_by_total"].(float64) != 3 {
		t.Fatalf("sold_by_total = %v, want 3", fields["sold_by_total"])
	}
	wantIDs := []int{10, 20, 30}
	wantNames := []string{"Synthetic Vendor A", "Synthetic Vendor B", "Synthetic Vendor C"}
	for i, row := range sold {
		m := row.(map[string]any)
		if int(m["npc_id"].(float64)) != wantIDs[i] || m["name"] != wantNames[i] {
			t.Errorf("sold_by[%d] = %v, want npc_id %d name %q", i, m, wantIDs[i], wantNames[i])
		}
	}
	if fields["sold_by_layer"] != "annot:foreverfraddons" {
		t.Errorf("sold_by_layer = %v", fields["sold_by_layer"])
	}
	if fields["sold_by_build"] != "1.60.1.71542" {
		t.Errorf("sold_by_build = %v (must be slice build, never 71619)", fields["sold_by_build"])
	}
	if attr, _ := fields["sold_by_attribution"].(string); !strings.Contains(attr, "foreverfraddons/forever-db") {
		t.Errorf("sold_by_attribution = %v", fields["sold_by_attribution"])
	}
	if fields["sold_by_slice_build"] != "2026-12-29" {
		t.Errorf("sold_by_slice_build = %v", fields["sold_by_slice_build"])
	}
	if fields["sold_by_source_commit"] != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("sold_by_source_commit = %v", fields["sold_by_source_commit"])
	}

	// Item with no sold_by statement omits the keys (no fabricated empty list).
	code, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/2589")
	requireStatus(t, code, 200, "/api/v1/items/2589")
	fields2 := body2["fields"].(map[string]any)
	if _, present := fields2["sold_by"]; present {
		t.Errorf("item 2589 unexpectedly exposes sold_by: %v", fields2["sold_by"])
	}
}

func TestQuestAPIFieldsStarterItemsDistinctFromGivers(t *testing.T) {
	s := newFillParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/1?provenance=1")
	requireStatus(t, code, 200, "/api/v1/quests/1?provenance=1")
	validateSchema(t, body, "QuestRecord")
	fields := body["fields"].(map[string]any)

	items, ok := fields["starter_items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("fields.starter_items = %v, want 2 rows", fields["starter_items"])
	}
	if fields["starter_items_total"].(float64) != 2 {
		t.Fatalf("starter_items_total = %v, want 2", fields["starter_items_total"])
	}
	first := items[0].(map[string]any)
	second := items[1].(map[string]any)
	if int(first["item_id"].(float64)) != 6497 || first["name"] != "Synthetic Starter" {
		t.Errorf("starter_items[0] = %v, want 6497/Synthetic Starter", first)
	}
	if int(second["item_id"].(float64)) != 7777 || second["name"] != "Synthetic Other" {
		t.Errorf("starter_items[1] = %v, want 7777/Synthetic Other", second)
	}
	if fields["starter_items_layer"] != "annot:foreverfraddons" ||
		fields["starter_items_build"] != "1.60.1.71542" {
		t.Errorf("starter_items provenance keys = %v / %v", fields["starter_items_layer"], fields["starter_items_build"])
	}
	if attr, _ := fields["starter_items_attribution"].(string); !strings.Contains(attr, "foreverfraddons/forever-db") {
		t.Errorf("starter_items_attribution = %v", fields["starter_items_attribution"])
	}

	// Givers stay NPC-only — item starters never leak into givers.
	givers, ok := fields["givers"].([]any)
	if !ok || len(givers) != 1 {
		t.Fatalf("givers = %v, want unchanged 1 npc entry", fields["givers"])
	}
	g0, _ := json.Marshal(givers[0])
	if strings.Contains(string(g0), "6497") || !strings.Contains(string(g0), `"kind":"npc"`) {
		t.Errorf("givers mutated by starter items: %s", g0)
	}
	// Provenance entry for starter_items uses the annot:foreverfraddons layer.
	prov := body["provenance"].(map[string]any)
	p, ok := prov["starter_items"].(map[string]any)
	if !ok || p["layer"] != "annot:foreverfraddons" || p["build"] != "1.60.1.71542" {
		t.Errorf("provenance.starter_items = %v", prov["starter_items"])
	}
}
