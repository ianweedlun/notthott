package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestItemCraftedBySectionAndRowParity(t *testing.T) {
	craftBy := `{"recipes":[` +
		`{"recipe_spell_id":9001,"skill_line":164,"skill_line_name":"Synthetic Profession A","learnable_skill":230,"yellow_skill":240,"grey_skill":255,"learnable_skill_source":"trainer_observed","trainer_npc_ids":[7,8],"recipe_item_ids":[300],"reagents":[{"item_id":100,"count":2},{"item_id":101,"count":0}]},` +
		`{"recipe_spell_id":9002,"skill_line":197,"skill_line_name":"","learnable_skill":100,"yellow_skill":110,"grey_skill":120,"learnable_skill_source":"server_derived","trainer_npc_ids":[],"recipe_item_ids":[],"reagents":[{"item_id":100,"count":4}]}` +
		`],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381","skill_line_name_source":"client SkillLine 1.60.1.71619"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "6037", Property: "crafted_by", ValueJSON: craftBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "6037", Property: "dropped_by",
			ValueJSON: `{"npcs":[{"npc_id":7,"chance_per_10000":100}],"count":1}`,
			Layer:     "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "6037", Property: "designed",
			ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`,
			Layer:     "world:polestar", Source: "world:polestar item_source", TargetBuild: "1.60.1.71346"},
	}
	q := fillStubQuerier{stmts: stmts}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "spell", ID: "9001"}: "Synthetic Recipe Alpha",
		{Kind: "spell", ID: "9002"}: "Synthetic Recipe Beta",
		{Kind: "npc", ID: "7"}:      "Synthetic Trainer A",
		{Kind: "npc", ID: "8"}:      "Synthetic Trainer B",
		{Kind: "item", ID: "100"}:   "Synthetic Reagent A",
		{Kind: "item", ID: "101"}:   "Synthetic Reagent B",
		{Kind: "item", ID: "300"}:   "Synthetic Recipe Book Item",
	}
	vm, err := buildItemCraftedBy(context.Background(), "6037", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemCraftedBy: %v", err)
	}
	if vm == nil {
		t.Fatal("buildItemCraftedBy returned nil")
	}
	if vm.Total != 2 || len(vm.Recipes) != 2 {
		t.Fatalf("crafted_by total=%d recipes=%d, want 2/2", vm.Total, len(vm.Recipes))
	}
	if vm.Layer != "annot:foreverfraddons" || vm.Build != "1.60.1.71542" ||
		!strings.Contains(vm.Attribution, "foreverfraddons/forever-db") {
		t.Errorf("provenance = layer %s build %s attr %s", vm.Layer, vm.Build, vm.Attribution)
	}
	r0 := vm.Recipes[0]
	if r0.RecipeSpell.Href != "/spells/9001" || r0.RecipeSpell.Name != "Synthetic Recipe Alpha" ||
		r0.SkillLineLabel != "Synthetic Profession A" || r0.LearnableSkill != 230 ||
		r0.LearnableSkillSource != "trainer_observed" {
		t.Errorf("recipe[0] = %+v", r0)
	}
	if len(r0.TrainerNPCs) != 2 || r0.TrainerNPCs[0].Href != "/npcs/7" || r0.TrainerNPCs[0].Name != "Synthetic Trainer A" {
		t.Errorf("recipe[0] trainers = %+v", r0.TrainerNPCs)
	}
	if len(r0.RecipeItems) != 1 || r0.RecipeItems[0].Href != "/items/300" {
		t.Errorf("recipe[0] recipe items = %+v", r0.RecipeItems)
	}
	if len(r0.Reagents) != 2 || r0.Reagents[0].Item.Name != "Synthetic Reagent A" || r0.Reagents[0].Count != 2 ||
		r0.Reagents[1].Count != 0 {
		t.Errorf("recipe[0] reagents = %+v (zero count must be preserved)", r0.Reagents)
	}
	r1 := vm.Recipes[1]
	if r1.SkillLineLabel != "SkillLine #197" {
		t.Errorf("absent skill_line_name label = %q, want SkillLine #197 fallback", r1.SkillLineLabel)
	}

	var buf bytes.Buffer
	if err := ItemCraftedBySection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ItemCraftedBySection: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-section="item-crafted-by"`, "Crafted by", "[Synthetic Recipe Alpha]", "[Synthetic Recipe Beta]",
		`href="/spells/9001"`, `href="/spells/9002"`, "Synthetic Profession A", "SkillLine #197",
		"Required skill: 230", "Required skill: 100", "trainer_observed", "server_derived",
		"[Synthetic Trainer A]", `href="/npcs/7"`, "[Synthetic Recipe Book Item]", `href="/items/300"`,
		"[Synthetic Reagent A]", "[Synthetic Reagent B]", "×2", "×0", "×4",
		"Showing 2 of 2 crafting recipes", "annot:foreverfraddons", "1.60.1.71542",
		"foreverfraddons/forever-db", "client SkillLine 1.60.1.71619", "Reagents",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ItemCraftedBySection missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("section must never mention wowhead")
	}
	if got := strings.Count(html, `data-craft-recipe="1"`); got != vm.Total {
		t.Errorf("HTML recipe blocks = %d, want vm.Total=%d", got, vm.Total)
	}
	if got := strings.Count(html, `data-craft-reagent="1"`); got != 3 {
		t.Errorf("HTML reagent rows = %d, want 3", got)
	}

	// Existing item sources remain unaffected (dropped_by/designed only).
	sources, err := buildItemSources(context.Background(), "6037", allNames, nil, q, "1.60.1.71619")
	if err != nil {
		t.Fatalf("buildItemSources: %v", err)
	}
	if sources.Total != 1 || len(sources.Rows) != 1 || sources.Rows[0].Basis != "designed" {
		t.Errorf("sources = %+v, want only the designed row (crafted_by excluded)", sources)
	}
}

func TestItemCraftedByOmittedWhenAbsent(t *testing.T) {
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "7001", Property: "designed",
			ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`,
			Layer:     "world:polestar", Source: "world:polestar item_source", TargetBuild: "1.60.1.71346"},
	}
	q := fillStubQuerier{stmts: stmts}
	vm, err := buildItemCraftedBy(context.Background(), "7001", map[oracle2.EntityRef]string{}, nil, q)
	if err != nil {
		t.Fatalf("buildItemCraftedBy: %v", err)
	}
	if vm != nil {
		t.Errorf("crafted_by VM for item without crafted_by = %+v, want nil", vm)
	}
}
