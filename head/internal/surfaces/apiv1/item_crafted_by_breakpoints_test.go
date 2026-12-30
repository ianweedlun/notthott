package apiv1

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newCraftBreakpointParityStore() *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	craftVal := `{"recipes":[` +
		`{"recipe_spell_id":9001,"skill_line":164,"skill_line_name":"Synthetic Profession A","learnable_skill":230,"yellow_skill":240,"grey_skill":255,"skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","learnable_skill_source":"trainer_observed","trainer_npc_ids":[7],"recipe_item_ids":[300],"reagents":[{"item_id":100,"count":2}]},` +
		`{"recipe_spell_id":9002,"skill_line":171,"skill_line_name":"Synthetic Profession B","learnable_skill":100,"yellow_skill":110,"grey_skill":120,"skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","learnable_skill_source":"warcraft_wiki_forever","trainer_npc_ids":[],"recipe_item_ids":[],"reagents":[{"item_id":100,"count":4}]}` +
		`],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381","skill_line_name_source":"client SkillLine 1.60.1.71619"}`
	s.rows["item/6037"] = []oracle2.FieldRow{
		secField("item", "6037", "name", `"Synthetic Breakpoint Item"`, "client"),
	}
	s.own["item/6037"] = []oracle2.StatementRow{
		fillStmt("item", "6037", "name", `"Synthetic Breakpoint Item"`, "client", "client", "1.60.1.71619"),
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
		fillStmt("spell", "9001", "name", `"Synthetic Recipe Alpha"`, "client", "client", "1.60.1.71619"),
		fillStmt("spell", "9002", "name", `"Synthetic Recipe Beta"`, "client", "client", "1.60.1.71619"),
		fillStmt("npc", "7", "name", `"Synthetic Trainer A"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "100", "name", `"Synthetic Reagent A"`, "client", "client", "1.60.1.71619"),
		fillStmt("item", "300", "name", `"Synthetic Recipe Book Item"`, "client", "client", "1.60.1.71619"),
	}
	return s
}

func TestItemAPIFieldsCraftedBySkillBreakpoints(t *testing.T) {
	s := newCraftBreakpointParityStore()
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/items/6037")
	requireStatus(t, code, 200, "/api/v1/items/6037")
	validateSchema(t, body, "ItemRecord")
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("response must never mention wowhead: %s", raw)
	}
	fields := body["fields"].(map[string]any)
	if got := fields["crafted_by_total"].(float64); got != 2 {
		t.Fatalf("crafted_by_total = %v, want unchanged 2", got)
	}
	rows, ok := fields["crafted_by"].([]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("crafted_by = %v, want 2 recipes", fields["crafted_by"])
	}
	want := []struct {
		spellID, learnable, yellow, grey int
	}{
		{9001, 230, 240, 255},
		{9002, 100, 110, 120},
	}
	for i, w := range want {
		r := rows[i].(map[string]any)
		if int(r["recipe_spell_id"].(float64)) != w.spellID {
			t.Errorf("recipe[%d] recipe_spell_id = %v, want %d", i, r["recipe_spell_id"], w.spellID)
		}
		if int(r["learnable_skill"].(float64)) != w.learnable {
			t.Errorf("recipe[%d] learnable_skill = %v, want unchanged %d", i, r["learnable_skill"], w.learnable)
		}
		if int(r["yellow_skill"].(float64)) != w.yellow {
			t.Errorf("recipe[%d] yellow_skill = %v, want %d", i, r["yellow_skill"], w.yellow)
		}
		if int(r["grey_skill"].(float64)) != w.grey {
			t.Errorf("recipe[%d] grey_skill = %v, want %d", i, r["grey_skill"], w.grey)
		}
		if got := r["skill_threshold_source"]; got != "client SkillLineAbility (1.60.1.71619)" {
			t.Errorf("recipe[%d] skill_threshold_source = %v, want exact client SkillLineAbility label", i, got)
		}
		if _, ok := r["learnable_skill_source"]; !ok {
			t.Errorf("recipe[%d] lost existing learnable_skill_source key", i)
		}
	}
	// Non-craftable item still omits crafted_by keys entirely.
	code2, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/7001")
	requireStatus(t, code2, 200, "/api/v1/items/7001")
	fields2 := body2["fields"].(map[string]any)
	if _, present := fields2["crafted_by"]; present {
		t.Errorf("non-craftable item unexpectedly exposes crafted_by: %v", fields2["crafted_by"])
	}
}
