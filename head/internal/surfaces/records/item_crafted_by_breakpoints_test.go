package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestItemCraftedBySectionSkillBreakpointsPerRecipe(t *testing.T) {
	craftBy := `{"recipes":[` +
		`{"recipe_spell_id":9001,"skill_line":164,"skill_line_name":"Synthetic Profession A","learnable_skill":230,"yellow_skill":240,"grey_skill":255,"skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","learnable_skill_source":"trainer_observed","trainer_npc_ids":[7],"recipe_item_ids":[300],"reagents":[{"item_id":100,"count":2}]},` +
		`{"recipe_spell_id":9002,"skill_line":171,"skill_line_name":"Synthetic Profession B","learnable_skill":100,"yellow_skill":110,"grey_skill":120,"skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","learnable_skill_source":"warcraft_wiki_forever","trainer_npc_ids":[],"recipe_item_ids":[],"reagents":[{"item_id":100,"count":4}]}` +
		`],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381","skill_line_name_source":"client SkillLine 1.60.1.71619"}`
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "6037", Property: "crafted_by", ValueJSON: craftBy,
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe", TargetBuild: "1.60.1.71542"},
	}
	q := fillStubQuerier{stmts: stmts}
	allNames := map[oracle2.EntityRef]string{
		{Kind: "spell", ID: "9001"}: "Synthetic Recipe Alpha",
		{Kind: "spell", ID: "9002"}: "Synthetic Recipe Beta",
		{Kind: "npc", ID: "7"}:      "Synthetic Trainer A",
		{Kind: "item", ID: "100"}:   "Synthetic Reagent A",
		{Kind: "item", ID: "300"}:   "Synthetic Recipe Book Item",
	}
	vm, err := buildItemCraftedBy(context.Background(), "6037", allNames, nil, q)
	if err != nil {
		t.Fatalf("buildItemCraftedBy: %v", err)
	}
	if vm == nil || vm.Total != 2 || len(vm.Recipes) != 2 {
		t.Fatalf("vm = %+v, want 2 recipes", vm)
	}
	for i, want := range []struct {
		yellow, grey int64
	}{
		{240, 255},
		{110, 120},
	} {
		r := vm.Recipes[i]
		if r.YellowSkill != want.yellow || r.GreySkill != want.grey {
			t.Errorf("recipe[%d] yellow/grey = %d/%d, want %d/%d", i, r.YellowSkill, r.GreySkill, want.yellow, want.grey)
		}
		if r.SkillThresholdSource != "client SkillLineAbility (1.60.1.71619)" {
			t.Errorf("recipe[%d] skill threshold source = %q", i, r.SkillThresholdSource)
		}
	}

	var buf bytes.Buffer
	if err := ItemCraftedBySection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ItemCraftedBySection: %v", err)
	}
	html := buf.String()
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("section must never mention wowhead")
	}
	if got := strings.Count(html, `data-craft-recipe="1"`); got != vm.Total {
		t.Errorf("HTML recipe blocks = %d, want vm.Total=%d", got, vm.Total)
	}
	if got := strings.Count(html, `data-craft-breakpoints="1"`); got != vm.Total {
		t.Errorf("HTML breakpoint lines = %d, want one per recipe=%d", got, vm.Total)
	}
	// Split on the per-recipe marker so each block's breakpoint numbers are
	// asserted inside that recipe's own block (no cross-block bleed).
	parts := strings.Split(html, `data-craft-recipe="1"`)
	if len(parts) != 3 {
		t.Fatalf("recipe block split = %d parts, want 3 (header + 2 recipes)", len(parts))
	}
	block0, block1 := parts[1], parts[2]
	for _, want := range []string{
		"Skill breakpoints:", "yellow 240", "grey 255",
		"client SkillLineAbility (1.60.1.71619)", "Synthetic Profession A",
	} {
		if !strings.Contains(block0, want) {
			t.Errorf("recipe[0] block missing %q: %s", want, block0)
		}
	}
	for _, want := range []string{
		"Skill breakpoints:", "yellow 110", "grey 120",
		"client SkillLineAbility (1.60.1.71619)", "Synthetic Profession B",
	} {
		if !strings.Contains(block1, want) {
			t.Errorf("recipe[1] block missing %q: %s", want, block1)
		}
	}
	for _, unexpected := range []string{"yellow 240", "grey 255"} {
		if strings.Contains(block1, unexpected) {
			t.Errorf("recipe[1] block unexpectedly contains recipe[0] breakpoint %q", unexpected)
		}
	}
}
