package askengine

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func synthCraftedByCounts(itemName string, multi bool) *heldDropCounts {
	rows := []map[string]any{
		{
			"recipe_spell_id":        int64(9001),
			"recipe_spell_name":      "Synthetic Recipe Alpha",
			"recipe_spell_href":      "/spells/9001",
			"skill_line":             int64(164),
			"skill_line_name":        "Synthetic Profession A",
			"learnable_skill":        int64(230),
			"yellow_skill":           int64(240),
			"grey_skill":             int64(255),
			"learnable_skill_source": "trainer_observed",
			"trainer_npcs": []map[string]any{
				{"npc_id": int64(7), "name": "Synthetic Trainer A", "href": "/npcs/7"},
			},
			"recipe_items": []map[string]any{
				{"item_id": int64(300), "name": "Synthetic Recipe Book Item", "href": "/items/300"},
			},
			"reagents": []map[string]any{
				{"item_id": int64(100), "name": "Synthetic Reagent A", "count": int64(2)},
				{"item_id": int64(101), "name": "Synthetic Reagent B", "count": int64(1)},
			},
		},
	}
	if multi {
		rows = append(rows, map[string]any{
			"recipe_spell_id":        int64(9002),
			"recipe_spell_name":      "Synthetic Recipe Beta",
			"recipe_spell_href":      "/spells/9002",
			"skill_line":             int64(171),
			"skill_line_name":        "Synthetic Profession B",
			"learnable_skill":        int64(100),
			"yellow_skill":           int64(110),
			"grey_skill":             int64(120),
			"learnable_skill_source": "warcraft_wiki_forever",
			"trainer_npcs":           []map[string]any{},
			"recipe_items":           []map[string]any{},
			"reagents": []map[string]any{
				{"item_id": int64(100), "name": "Synthetic Reagent A", "count": int64(4)},
			},
		})
	}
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

func craftFakeStore(itemID int64, itemName string, counts *heldDropCounts) *exFakeStore {
	s := newExFakeStore()
	s.records["item"][itemID] = &RecordData{
		Kind: "item", ID: itemID, Name: itemName, Build: "1.60.1.71619",
		Fields: map[string]any{"name": itemName},
	}
	s.itemSourceResp = itemSourcesResponse(&RecordData{Kind: "item", ID: itemID, Name: itemName}, counts)
	return s
}

func TestAskCraftQueriesRouteToRecipeAnswer(t *testing.T) {
	queries := []string{
		"how do I craft item 6037?",
		"how can I make item 6037?",
		"how to make item 6037?",
		"what recipe makes item 6037?",
		"recipe for item 6037?",
		"what are the reagents for item 6037?",
		"what makes item 6037?",
		"what reagents do I need to craft item 6037?",
		"what is item 6037 crafted by?",
	}
	for _, q := range queries {
		s := craftFakeStore(6037, "Synthetic Craft Item", synthCraftedByCounts("Synthetic Craft Item", true))
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != "item.sources" {
			t.Errorf("%q -> status/intent %s/%s reason %s, want answered/item.sources", q, resp.Status, resp.Intent, resp.Reason)
			continue
		}
		if got := fieldInt64(resp.Fields, "crafted_by_total"); got != 2 {
			t.Errorf("%q crafted_by_total = %d, want 2", q, got)
		}
		if resp.Fields["craft_focus"] != true {
			t.Errorf("%q missing craft_focus marker", q)
		}
		main, body := Headline(resp)
		if !strings.Contains(main, "Synthetic Craft Item") || !strings.Contains(main, "Synthetic Profession A") {
			t.Errorf("%q main = %q, want item + profession", q, main)
		}
		for _, want := range []string{
			"Synthetic Profession A", "required skill 230", "[Synthetic Recipe Alpha] (#9001)",
			"trainer_observed", "Synthetic Trainer A (#7)", "[Synthetic Recipe Book Item] (#300)",
			"2 × Synthetic Reagent A (#100)", "1 × Synthetic Reagent B (#101)",
			"4 × Synthetic Reagent A (#100)", "warcraft_wiki_forever",
			"annot:foreverfraddons", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
			"client SkillLine 1.60.1.71619",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%q body missing %q: %s", q, want, body)
			}
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskCraftNonCraftableItemHonestNoRecipe(t *testing.T) {
	counts := &heldDropCounts{
		Availability:  "empty",
		SoldByVendors: 2,
		DroppedBy:     []heldDropNPC{{NPCID: 42, Name: "Synthetic Dropper", ChancePer10000: 500}},
		Designed:      []dropSource{{SourceKind: "npc", SourceID: 42, Layer: "world:polestar"}},
		Recorded:      nil,
		CraftedByRows: []map[string]any{},
	}
	s := craftFakeStore(7001, "Synthetic Non Craft Item", counts)
	resp := Ask(context.Background(), s, "how do I craft item 7001?", nil)
	if resp.Status != "partial" || resp.Intent != "item.sources" || resp.Reason != "no_crafting_recipe" {
		t.Fatalf("non-craftable -> status/intent/reason = %s/%s/%s, want partial/item.sources/no_crafting_recipe",
			resp.Status, resp.Intent, resp.Reason)
	}
	if got := fieldInt64(resp.Fields, "crafted_by_total"); got != 0 {
		t.Errorf("crafted_by_total = %d, want 0", got)
	}
	if got, _ := resp.Fields["crafting_recipe_message"].(string); got != "no held crafting recipe" {
		t.Errorf("crafting_recipe_message = %q, want 'no held crafting recipe'", got)
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "No held crafting recipe") || !strings.Contains(main, "Synthetic Non Craft Item") {
		t.Errorf("main = %q, want honest no-recipe headline", main)
	}
	if !strings.Contains(body, "annot:foreverfraddons item_source.crafted_by") {
		t.Errorf("body must name the held recipe layer: %q", body)
	}
	if !strings.Contains(body, "2 vendor NPC") || !strings.Contains(body, "1 loot-drop NPC") {
		t.Errorf("body must still mention held vendors/drops: %q", body)
	}
	assertNoWowhead(t, "non-craftable craft answer", resp)
}

func TestAskGeneralItemSourcesMentionsCraftingAvailability(t *testing.T) {
	s := craftFakeStore(6037, "Synthetic Craft Item", synthCraftedByCounts("Synthetic Craft Item", true))
	resp := Ask(context.Background(), s, "where can I get item 6037?", nil)
	if resp.Intent != "item.sources" {
		t.Fatalf("general query intent = %q, want item.sources", resp.Intent)
	}
	if resp.Fields["craft_focus"] == true {
		t.Errorf("general item.sources query must not set craft_focus")
	}
	if got := fieldInt64(resp.Fields, "crafted_by_total"); got != 2 {
		t.Errorf("crafted_by_total = %d, want 2", got)
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "Synthetic Craft Item") {
		t.Errorf("main = %q", main)
	}
	if !strings.Contains(body, "Also craftable: 2 crafting recipe(s)") {
		t.Errorf("general item.sources body must mention crafting availability: %q", body)
	}
}
