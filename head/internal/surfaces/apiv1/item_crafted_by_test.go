package apiv1

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newCraftParityStore() *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	craftVal := `{"recipes":[` +
		`{"recipe_spell_id":9001,"skill_line":164,"skill_line_name":"Synthetic Profession A","learnable_skill":230,"yellow_skill":240,"grey_skill":255,"learnable_skill_source":"trainer_observed","trainer_npc_ids":[7,8],"recipe_item_ids":[300],"reagents":[{"item_id":100,"count":2},{"item_id":101,"count":0}]},` +
		`{"recipe_spell_id":9002,"skill_line":171,"skill_line_name":"Synthetic Profession B","learnable_skill":100,"yellow_skill":110,"grey_skill":120,"learnable_skill_source":"warcraft_wiki_forever","trainer_npc_ids":[],"recipe_item_ids":[],"reagents":[{"item_id":100,"count":4}]}` +
		`],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381","skill_line_name_source":"client SkillLine 1.60.1.71619"}`
	s.rows["item/6037"] = []oracle2.FieldRow{
		secField("item", "6037", "name", `"Synthetic Craft Item"`, "client"),
		secField("item", "6037", "buy_price", `500`, "client"),
	}
	s.own["item/6037"] = []oracle2.StatementRow{
		fillStmt("item", "6037", "name", `"Synthetic Craft Item"`, "client", "client", "1.60.1.71619"),
	}
	s.rows["item/7001"] = []oracle2.FieldRow{
		secField("item", "7001", "name", `"Synthetic Non Craft Item"`, "client"),
	}
	s.own["item/7001"] = []oracle2.StatementRow{
		fillStmt("item", "7001", "name", `"Synthetic Non Craft Item"`, "client", "client", "1.60.1.71619"),
	}
	s.sec = []oracle2.StatementRow{
		fillStmt("item_source", "6037", "crafted_by", craftVal, "annot:foreverfraddons",
			"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe", "1.60.1.71542"),
		fillStmt("item_source", "6037", "sold_by",
			`{"npc_ids":[7],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","target_build":"1.60.1.71542"}`,
			"annot:foreverfraddons", "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vend", "1.60.1.71542"),
		fillStmt("item_source", "6037", "designed",
			`[{"chance":10,"source_id":40,"source_kind":"npc"}]`, "world:polestar",
			"world:polestar item_source", "1.60.1.71346"),
		fillStmt("spell", "9001", "name", `"Synthetic Recipe Alpha"`, "client", "client", "1.60.1.71619"),
		fillStmt("spell", "9002", "name", `"Synthetic Recipe Beta"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "7", "name", `"Synthetic Trainer A"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "8", "name", `"Synthetic Trainer B"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "100", "name", `"Synthetic Reagent A"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "101", "name", `"Synthetic Reagent B"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "300", "name", `"Synthetic Recipe Book Item"`, "client", "client", "1.60.1.71619"),
	}
	return s
}

func TestItemAPIFieldsCraftedByMultiRecipe(t *testing.T) {
	s := newCraftParityStore()
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/items/6037")
	requireStatus(t, code, 200, "/api/v1/items/6037")
	validateSchema(t, body, "ItemRecord")
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("response must never mention wowhead: %s", raw)
	}
	fields := body["fields"].(map[string]any)
	if fields["crafted_by_total"].(float64) != 2 {
		t.Fatalf("crafted_by_total = %v, want 2", fields["crafted_by_total"])
	}
	rows, ok := fields["crafted_by"].([]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("crafted_by = %v, want 2 recipes", fields["crafted_by"])
	}
	r0 := rows[0].(map[string]any)
	if int(r0["recipe_spell_id"].(float64)) != 9001 || r0["recipe_spell_name"] != "Synthetic Recipe Alpha" ||
		r0["recipe_spell_href"] != "/spells/9001" {
		t.Errorf("recipe[0] spell = %v", r0)
	}
	if r0["skill_line_name"] != "Synthetic Profession A" || int(r0["learnable_skill"].(float64)) != 230 ||
		r0["learnable_skill_source"] != "trainer_observed" {
		t.Errorf("recipe[0] skill = %v", r0)
	}
	trainers := r0["trainer_npcs"].([]any)
	if len(trainers) != 2 || trainers[0].(map[string]any)["name"] != "Synthetic Trainer A" ||
		int(trainers[0].(map[string]any)["npc_id"].(float64)) != 7 {
		t.Errorf("recipe[0] trainer_npcs = %v", trainers)
	}
	recipeItems := r0["recipe_items"].([]any)
	if len(recipeItems) != 1 || recipeItems[0].(map[string]any)["name"] != "Synthetic Recipe Book Item" {
		t.Errorf("recipe[0] recipe_items = %v", recipeItems)
	}
	reagents := r0["reagents"].([]any)
	if len(reagents) != 2 {
		t.Fatalf("recipe[0] reagents = %v, want 2", reagents)
	}
	rg0 := reagents[0].(map[string]any)
	rg1 := reagents[1].(map[string]any)
	if int(rg0["item_id"].(float64)) != 100 || rg0["name"] != "Synthetic Reagent A" || int(rg0["count"].(float64)) != 2 {
		t.Errorf("reagent[0] = %v", rg0)
	}
	// Exact zero count must be preserved, never dropped or rounded.
	if int(rg1["item_id"].(float64)) != 101 || int(rg1["count"].(float64)) != 0 || rg1["name"] != "Synthetic Reagent B" {
		t.Errorf("reagent[1] = %v, want exact count 0 preserved", rg1)
	}
	r1 := rows[1].(map[string]any)
	if int(r1["recipe_spell_id"].(float64)) != 9002 || r1["learnable_skill_source"] != "warcraft_wiki_forever" {
		t.Errorf("recipe[1] = %v", r1)
	}
	if fields["crafted_by_layer"] != "annot:foreverfraddons" || fields["crafted_by_build"] != "1.60.1.71542" {
		t.Errorf("crafted_by provenance = %v / %v", fields["crafted_by_layer"], fields["crafted_by_build"])
	}
	if attr, _ := fields["crafted_by_attribution"].(string); !strings.Contains(attr, "foreverfraddons/forever-db") {
		t.Errorf("crafted_by_attribution = %v", fields["crafted_by_attribution"])
	}
	if fields["crafted_by_slice_build"] != "2026-12-29" ||
		fields["crafted_by_source_commit"] != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("crafted_by slice metadata = %v / %v", fields["crafted_by_slice_build"], fields["crafted_by_source_commit"])
	}
	// Existing fields remain untouched alongside crafted_by.
	if sources, ok := fields["sources"].([]any); !ok || len(sources) != 1 {
		t.Errorf("sources = %v, want unchanged 1 designed row", fields["sources"])
	}
	if fields["sold_by_total"].(float64) != 1 {
		t.Errorf("sold_by_total = %v, want unchanged 1", fields["sold_by_total"])
	}
	if got, _ := fields["buy_price"].(float64); int(got) != 500 {
		t.Errorf("buy_price = %v, want 500", fields["buy_price"])
	}

	// Non-craftable item omits crafted_by keys (no fabricated empty list).
	code2, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/7001")
	requireStatus(t, code2, 200, "/api/v1/items/7001")
	fields2 := body2["fields"].(map[string]any)
	if _, present := fields2["crafted_by"]; present {
		t.Errorf("non-craftable item unexpectedly exposes crafted_by: %v", fields2["crafted_by"])
	}
	if _, present := fields2["crafted_by_total"]; present {
		t.Errorf("non-craftable item unexpectedly exposes crafted_by_total: %v", fields2["crafted_by_total"])
	}
}
