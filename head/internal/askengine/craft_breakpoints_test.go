package askengine

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func breakpointCraftedByCounts(rows []map[string]any) *heldDropCounts {
	return &heldDropCounts{
		Availability:                 "available",
		CraftedByRows:                rows,
		CraftedByLayer:               "annot:foreverfraddons",
		CraftedBySource:              "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe",
		CraftedByBuild:               "1.60.1.71542",
		CraftedByAttribution:         oracle2.ForeverFraddonsAttribution,
		CraftedBySkillLineNameSource: "client SkillLine 1.60.1.71619",
	}
}

func breakpointRecipeRow(spellID int64, spellName string, skillLine int64, skillName string, learnable, yellow, grey int64, source string) map[string]any {
	return map[string]any{
		"recipe_spell_id":        spellID,
		"recipe_spell_name":      spellName,
		"recipe_spell_href":      "/spells/9001",
		"skill_line":             skillLine,
		"skill_line_name":        skillName,
		"learnable_skill":        learnable,
		"yellow_skill":           yellow,
		"grey_skill":             grey,
		"skill_threshold_source": source,
		"learnable_skill_source": "trainer_observed",
		"trainer_npcs":           []map[string]any{},
		"recipe_items":           []map[string]any{},
		"reagents":               []map[string]any{},
	}
}

func TestAskCraftBreakpointsSingleRecipe(t *testing.T) {
	rows := []map[string]any{
		breakpointRecipeRow(9001, "Synthetic Recipe Alpha", 164, "Synthetic Profession A", 230, 240, 255, oracle2.ForeverSkillThresholdSource),
	}
	greyQueries := []string{
		"at what skill does item 6037 turn grey?",
		"At what skill does item 6037 turn GREY?",
		"at what skill does item 6037 turn gray?",
		"at what skill does item 6037 go grey?",
		"at what skill does item 6037 go gray?",
		"at what skill does 6037 turn grey?",
		"at what skill does Synthetic Craft Item turn grey?",
		"when does item 6037 turn grey?",
		"when does item 6037 turn gray?",
	}
	for _, q := range greyQueries {
		s := craftFakeStore(6037, "Synthetic Craft Item", breakpointCraftedByCounts(rows))
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != intentItemCraftBreakpoints {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/item.craft_breakpoints", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if resp.Entity == nil || resp.Entity.Kind != "item" || resp.Entity.ID != 6037 {
			t.Errorf("%q entity = %+v, want item 6037", q, resp.Entity)
		}
		if got := fieldInt64(resp.Fields, "grey_skill"); got != 255 {
			t.Errorf("%q fields.grey_skill = %d, want 255", q, got)
		}
		if got := fieldInt64(resp.Fields, "crafted_by_total"); got != 1 {
			t.Errorf("%q crafted_by_total = %d, want 1", q, got)
		}
		if got := exStr(resp.Fields["breakpoint_kind"]); got != "grey" {
			t.Errorf("%q breakpoint_kind = %q, want grey", q, got)
		}
		if got := exStr(resp.Fields["skill_threshold_source"]); got != "client SkillLineAbility (1.60.1.71619)" {
			t.Errorf("%q skill_threshold_source = %q", q, got)
		}
		bps := fieldRowList(resp.Fields["breakpoints"])
		if len(bps) != 1 || fieldInt64(bps[0], "value") != 255 ||
			fieldInt64(bps[0], "yellow_skill") != 240 || fieldInt64(bps[0], "grey_skill") != 255 {
			t.Errorf("%q breakpoints = %+v", q, bps)
		}
		main, body := Headline(resp)
		wantMain := "Grey skill for Synthetic Craft Item: 255 (client SkillLineAbility 1.60.1.71619)"
		if main != wantMain {
			t.Errorf("%q main = %q, want %q", q, main, wantMain)
		}
		for _, want := range []string{
			"Synthetic Profession A", "Synthetic Recipe Alpha", "#9001",
			"client SkillLineAbility (1.60.1.71619)", "yellow 240, grey 255",
			"annot:foreverfraddons",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%q body missing %q: %s", q, want, body)
			}
		}
		assertNoWowhead(t, q, resp)
	}

	s := craftFakeStore(6037, "Synthetic Craft Item", breakpointCraftedByCounts(rows))
	yellowResp := Ask(context.Background(), s, "at what skill does item 6037 turn yellow?", nil)
	if yellowResp.Status != "answered" || yellowResp.Intent != intentItemCraftBreakpoints {
		t.Fatalf("yellow query = %s/%s reason %s", yellowResp.Status, yellowResp.Intent, yellowResp.Reason)
	}
	if got := fieldInt64(yellowResp.Fields, "yellow_skill"); got != 240 {
		t.Errorf("fields.yellow_skill = %d, want 240", got)
	}
	if got := exStr(yellowResp.Fields["breakpoint_kind"]); got != "yellow" {
		t.Errorf("breakpoint_kind = %q, want yellow", got)
	}
	main, _ := Headline(yellowResp)
	if want := "Yellow skill for Synthetic Craft Item: 240 (client SkillLineAbility 1.60.1.71619)"; main != want {
		t.Errorf("yellow main = %q, want %q", main, want)
	}
	assertNoWowhead(t, "yellow breakpoints", yellowResp)
}

func TestAskCraftBreakpointsMultiRecipeDiffering(t *testing.T) {
	rows := []map[string]any{
		breakpointRecipeRow(9001, "Synthetic Recipe Alpha", 164, "Synthetic Profession A", 230, 240, 255, oracle2.ForeverSkillThresholdSource),
		breakpointRecipeRow(9002, "Synthetic Recipe Beta", 171, "Synthetic Profession B", 100, 110, 120, oracle2.ForeverSkillThresholdSource),
	}
	s := craftFakeStore(6037, "Synthetic Multi Item", breakpointCraftedByCounts(rows))
	resp := Ask(context.Background(), s, "at what skill does item 6037 turn grey?", nil)
	if resp.Status != "answered" || resp.Intent != intentItemCraftBreakpoints {
		t.Fatalf("multi grey query = %s/%s reason %s", resp.Status, resp.Intent, resp.Reason)
	}
	if _, hasSingle := resp.Fields["grey_skill"]; hasSingle {
		t.Errorf("differing multi-recipe must not collapse to a single grey_skill field: %v", resp.Fields["grey_skill"])
	}
	bps := fieldRowList(resp.Fields["breakpoints"])
	if len(bps) != 2 || fieldInt64(bps[0], "value") != 255 || fieldInt64(bps[1], "value") != 120 {
		t.Fatalf("breakpoints = %+v, want 255 then 120", bps)
	}
	main, body := Headline(resp)
	wantMain := "Grey skill for Synthetic Multi Item: 255 (recipe 1: Synthetic Profession A #9001); 120 (recipe 2: Synthetic Profession B #9002) (client SkillLineAbility 1.60.1.71619)"
	if main != wantMain {
		t.Errorf("multi main = %q, want %q", main, wantMain)
	}
	for _, want := range []string{
		"Recipe 1: [Synthetic Recipe Alpha] (#9001), profession Synthetic Profession A (#164): yellow 240, grey 255",
		"Recipe 2: [Synthetic Recipe Beta] (#9002), profession Synthetic Profession B (#171): yellow 110, grey 120",
		"client SkillLineAbility (1.60.1.71619)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("multi body missing %q: %s", want, body)
		}
	}
	assertNoWowhead(t, "multi breakpoints", resp)

	// Multi-recipe with identical breakpoint values collapses to a single headline value.
	same := []map[string]any{
		breakpointRecipeRow(9001, "Synthetic Recipe Alpha", 164, "Synthetic Profession A", 230, 100, 120, oracle2.ForeverSkillThresholdSource),
		breakpointRecipeRow(9002, "Synthetic Recipe Beta", 171, "Synthetic Profession B", 100, 100, 120, oracle2.ForeverSkillThresholdSource),
	}
	s2 := craftFakeStore(6037, "Synthetic Same Item", breakpointCraftedByCounts(same))
	resp2 := Ask(context.Background(), s2, "at what skill does item 6037 turn grey?", nil)
	if resp2.Status != "answered" || fieldInt64(resp2.Fields, "grey_skill") != 120 {
		t.Fatalf("same-value multi = %s fields.grey_skill=%d", resp2.Status, fieldInt64(resp2.Fields, "grey_skill"))
	}
	main2, _ := Headline(resp2)
	if want := "Grey skill for Synthetic Same Item: 120 (client SkillLineAbility 1.60.1.71619)"; main2 != want {
		t.Errorf("same-value multi main = %q, want %q", main2, want)
	}
	assertNoWowhead(t, "same-value multi breakpoints", resp2)
}

func TestAskCraftBreakpointsNonCraftablePartialAndFallthrough(t *testing.T) {
	counts := &heldDropCounts{
		Availability:  "empty",
		CraftedByRows: []map[string]any{},
		Designed:      []dropSource{{SourceKind: "npc", SourceID: 42, Layer: "world:polestar"}},
	}
	s := craftFakeStore(7001, "Synthetic Non Craft Item", counts)

	for _, q := range []string{
		"at what skill does item 7001 turn grey?",
		"at what skill does item 7001 turn gray?",
		"at what skill does item 7001 turn yellow?",
		"at what skill does item 7001 go grey?",
	} {
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "partial" || resp.Intent != intentItemCraftBreakpoints || resp.Reason != "no_crafting_recipe" {
			t.Errorf("%q -> %s/%s/%s, want partial/item.craft_breakpoints/no_crafting_recipe", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if got := fieldInt64(resp.Fields, "crafted_by_total"); got != 0 {
			t.Errorf("%q crafted_by_total = %d, want 0", q, got)
		}
		if got := exStr(resp.Fields["no_recipe_message"]); got != "No held crafting recipe for this item, so skill breakpoints are not recorded." {
			t.Errorf("%q no_recipe_message = %q", q, got)
		}
		main, body := Headline(resp)
		if !strings.Contains(main, "No held crafting recipe for Synthetic Non Craft Item") {
			t.Errorf("%q main = %q", q, main)
		}
		if !strings.Contains(body, "No held crafting recipe for this item, so skill breakpoints are not recorded.") {
			t.Errorf("%q body missing honest no-recipe message: %s", q, body)
		}
		assertNoWowhead(t, q, resp)
	}

	// "when does ..." only intercepts craftable items; non-craftable and
	// unresolved targets must fall through to the existing dispatch unchanged.
	for _, q := range []string{
		"when does item 7001 turn grey?",
		"when does Some Unknown Thing turn grey?",
		"at what skill does item 999999 turn grey?",
		"at what skill does Frostbolt turn grey?",
	} {
		resp := Ask(context.Background(), s, q, nil)
		if resp.Intent == intentItemCraftBreakpoints {
			t.Errorf("%q must fall through, got intent %s status %s", q, resp.Intent, resp.Status)
		}
	}
}

func TestCraftBreakpointNormalization(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"At what skill does item 6037 turn grey?", "At what skill does item 6037 turn grey"},
		{"  AT WHAT SKILL DOES ITEM 6037 TURN GREY!!!  ", "AT WHAT SKILL DOES ITEM 6037 TURN GREY"},
		{"at what skill does item 6037 turn grey.", "at what skill does item 6037 turn grey"},
		{"when does item 6037 turn gray?", "when does item 6037 turn gray"},
	}
	for _, c := range cases {
		if got := normalizeCraftBreakpointQuery(c.in); got != c.want {
			t.Errorf("normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
