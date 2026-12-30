package ask

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestCleanDisplayBodyNestedParenLayerAndMachineCopy(t *testing.T) {
	// Nested parens in a "(layer ...)" clause (attribution text inside) must
	// strip cleanly with no dangling ")" or truncated build number.
	got := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Intent: "spell.fact"},
		Main: "Frostbolt",
		Body: "26 recorded per-NPC trainer rows (layer annot:foreverfraddons, build 1.60.1.71542; Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)) + 2 corroborated by world:eglink observed rows (build 1.60.1.71542; world:eglink CC BY 4.0).",
	})
	if got != "26 recorded per-NPC trainer rows + 2 corroborated by world:eglink observed rows (build 1.60.1.71542; world:eglink CC BY 4.0)." {
		t.Fatalf("nested-paren layer strip = %q", got)
	}
	if strings.Contains(got, ") +") || strings.Contains(got, "annot:") || hasVersionDotFragment(got) {
		t.Fatalf("nested-paren strip left corrupt copy: %q", got)
	}

	// Miss body: the machine "Reason: ..." sentence moves to the drawer only.
	miss := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"},
		Main: "No match found",
		Body: `No map location matches "where is jaina" in this build. Reason: place_not_found.`,
	})
	if miss != `No map location matches "where is jaina" in this build.` {
		t.Fatalf("miss body = %q", miss)
	}
	if strings.Contains(miss, "place_not_found") || strings.Contains(miss, "Reason:") {
		t.Fatalf("miss body leaked reason: %q", miss)
	}

	// Craft body: provenance/recipe-data sentences drop, recipe facts stay.
	craft := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Intent: "item.sources"},
		Main: "Crafting recipe for Black Mageweave Robe: Tailoring, required skill 175",
		Body: "Recipe [Black Mageweave Robe] (#12050): Tailoring, required skill 175 (learnable skill source: warcraft_wiki_forever). Trainers: Georgio Bolero (#1346); Daryl Stack (#2399). Reagents: 3 × Bolt of Mageweave (#4339). Recipe/reagent data: annot:foreverfraddons (source: foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe; Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)). Skill-line names: client SkillLine 1.60.1.71619.",
	})
	for _, want := range []string{"required skill 175", "Trainers: Georgio Bolero (#1346)", "Reagents: 3 × Bolt of Mageweave (#4339)"} {
		if !strings.Contains(craft, want) {
			t.Errorf("craft body lost %q: %q", want, craft)
		}
	}
	for _, bad := range []string{"annot:", "foreverfraddons", "warcraft_wiki_forever", "Skill-line names", "Recipe/reagent data"} {
		if strings.Contains(craft, bad) {
			t.Errorf("craft body still leaks %q: %q", bad, craft)
		}
	}
	if hasVersionDotFragment(craft) {
		t.Fatalf("craft body has truncated build fragment: %q", craft)
	}

	// Bodies that only restate the typed rows view are suppressed on HTML.
	redundant := cleanDisplayBody(AskViewModel{
		Resp: askengine.Response{Intent: "trainers.taught_by", View: &askengine.ViewPayload{
			Kind: "trainers_taught_by",
			Rows: []map[string]any{{"npc_id": int64(198), "name": "Khelden Bremen", "href": "/npcs/198"}},
		}},
		Main: "1 recorded trainer teaches Frostbolt",
		Body: "Examples: Khelden Bremen (#198).",
	})
	if redundant != "" {
		t.Fatalf("redundant rows-view body should be suppressed, got %q", redundant)
	}
}

func TestFilterAskMachinePairsMovesHelperKeys(t *testing.T) {
	primary := []FieldPair{
		{Key: "eg_observed_count", Value: "2"},
		{Key: "recorded_count", Value: "26"},
		{Key: "recipe_book_items", Value: "[]"},
		{Key: "recipe_book_items_total", Value: "0"},
		{Key: "crafted_by_layer", Value: "annot:foreverfraddons"},
		{Key: "availability", Value: "empty"},
		{Key: "craft_focus", Value: "true"},
		{Key: "name", Value: "Black Mageweave Robe"},
		{Key: "total_rows", Value: "0"},
		{Key: "buy_price", Value: "200"},
		{Key: "min_level", Value: "1"},
	}
	detail := []FieldPair{{Key: "spell_attr", Value: "cast_time_ms"}}
	kept, det := filterAskMachinePairs(primary, detail)
	keptKeys := map[string]bool{}
	for _, fp := range kept {
		keptKeys[fp.Key] = true
	}
	for _, wantKeep := range []string{"buy_price", "min_level"} {
		if !keptKeys[wantKeep] {
			t.Errorf("player-facing pair %q moved out of primary: %v", wantKeep, kept)
		}
	}
	for _, wantMove := range []string{"eg_observed_count", "recorded_count", "recipe_book_items", "recipe_book_items_total", "crafted_by_layer", "availability", "craft_focus", "name", "total_rows"} {
		if keptKeys[wantMove] {
			t.Errorf("machine pair %q stayed in primary", wantMove)
		}
	}
	if len(kept)+len(det) != len(primary)+len(detail) {
		t.Fatalf("pairs lost: kept=%d detail=%d input=%d", len(kept), len(det), len(primary)+len(detail))
	}
	detKeys := map[string]bool{}
	for _, fp := range det {
		detKeys[fp.Key] = true
	}
	if !detKeys["eg_observed_count"] || !detKeys["recorded_count"] || !detKeys["spell_attr"] {
		t.Errorf("detail missing expected keys: %v", det)
	}
}

func trainerPresentationVM(n int) AskViewModel {
	rows := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		id := int64(198 + i)
		rows = append(rows, map[string]any{
			"npc_id":          id,
			"name":            fmt.Sprintf("Trainer %d", i+1),
			"href":            fmt.Sprintf("/npcs/%d", id),
			"zone_name":       "Elwynn Forest",
			"zone_href":       "/zones/12",
			"coords_text":     "49.7%, 39.4%",
			"source_layer":    "annot:foreverfraddons",
			"source_build":    "1.60.1.71542",
			"statement_layer": "oracle:synth-trainer",
			"statement_build": "1.60.1.71619",
			"derivation":      "per_npc_recorded",
			"eg_observed":     i == 0,
			"sources": []any{
				map[string]any{"layer": "annot:foreverfraddons", "build": "1.60.1.71542"},
				map[string]any{"layer": "world:eglink", "build": "1.60.1.71542"},
			},
		})
	}
	view := &askengine.ViewPayload{
		Kind:       "trainers_taught_by",
		Provenance: []string{"annot:foreverfraddons (1.60.1.71542)", "world:eglink (1.60.1.71542)"},
		Rows:       rows,
	}
	resp := askengine.Response{
		Status:     "answered",
		Intent:     "trainers.taught_by",
		Build:      "1.60.1.71619",
		Provenance: []string{"annot:foreverfraddons (1.60.1.71542)", "world:eglink (1.60.1.71542)"},
		Fields: map[string]any{
			"eg_observed_count":       int64(2),
			"recipe_book_items":       []any{},
			"recipe_book_items_total": int64(0),
			"recorded_count":          int64(n),
		},
		View: view,
	}
	vm := AskViewModel{
		HasResult: true,
		Resp:      resp,
		Main:      fmt.Sprintf("%d recorded trainers teach Frostbolt", n),
		Body:      "26 recorded per-NPC trainer rows (layer annot:foreverfraddons, build 1.60.1.71542; Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)) + 2 corroborated by world:eglink observed rows (build 1.60.1.71542; world:eglink CC BY 4.0). Examples: Trainer 1 (#198, Elwynn Forest).",
	}
	primary, detail := partitionFieldPairs(resp.Fields, nil)
	vm.FieldPairs, vm.DetailFieldPairs = primary, detail
	finalizeAskPresentation(&vm)
	return vm
}

func TestAskTrainerAnswerCleanOutsideDetails(t *testing.T) {
	vm := trainerPresentationVM(26)
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	visText := visDoc.Text()
	for _, bad := range []string{"foreverfraddons", "1.60.1", "per_npc_recorded", "annot:", "EG observed", "Examples:"} {
		if strings.Contains(visText, bad) {
			t.Errorf("visible answer text leaked %q", bad)
		}
	}
	for _, frag := range []string{`[{`, `{'`, `["`} {
		if strings.Contains(visText, frag) {
			t.Errorf("visible answer text leaked JSON fragment %q", frag)
		}
	}
	visDoc.Find("th, dt").Each(func(_ int, s *goquery.Selection) {
		txt := strings.TrimSpace(s.Text())
		if strings.Contains(txt, "_") {
			t.Errorf("snake_case label outside <details>: %q", txt)
		}
		if txt == "Eg observed count" || txt == "Recorded count" {
			t.Errorf("footer helper pair still visible outside <details>: %q", txt)
		}
	})
	row := visDoc.Find("tr[data-rows-view-row='1']")
	if row.Length() != 26 {
		t.Fatalf("visible trainer rows = %d, want 26", row.Length())
	}
	row.Each(func(i int, s *goquery.Selection) {
		txt := s.Text()
		if strings.Contains(txt, "annot:") || strings.Contains(txt, "1.60.1") || strings.Contains(txt, "per_npc_recorded") {
			t.Errorf("row %d carries per-row provenance: %q", i, txt)
		}
		if !strings.Contains(txt, "49.7%, 39.4%") || !strings.Contains(txt, "[Elwynn Forest]") {
			t.Errorf("row %d lost zone/coords: %q", i, txt)
		}
		a := s.Find("a[data-notthott^='npc:']")
		if a.Length() == 0 {
			t.Errorf("row %d missing npc data-notthott link", i)
		}
	})
	det := fullDoc.Find("details").Text()
	if !strings.Contains(det, "Where this came from") {
		t.Errorf("provenance drawer missing: %s", raw[:min(len(raw), 300)])
	}
	for _, want := range []string{
		"foreverfraddons",
		"Row source: annot:foreverfraddons · build 1.60.1.71542",
		"Row source: world:eglink · build 1.60.1.71542",
		"Row derivation: per_npc_recorded",
		"Row corroboration: EG observed",
		"Eg observed count", "eg_observed_count",
		"Recorded count", "recorded_count",
	} {
		if !strings.Contains(det, want) {
			t.Errorf("provenance drawer missing %q", want)
		}
	}
}

func TestAskPresentationMissAndAmbiguousCards(t *testing.T) {
	miss := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "not_found", Intent: "map_locate", Reason: "place_not_found", Build: "1.60.1.71619",
		},
		Main: "No match found",
		Body: `No map location matches "where is jaina" in this build. Reason: place_not_found.`,
	}
	finalizeAskPresentation(&miss)
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, miss)
	visText := visDoc.Text()
	if strings.Contains(visText, "place_not_found") || strings.Contains(visText, "Reason:") {
		t.Errorf("miss card leaked reason outside details: %q", visText)
	}
	if !strings.Contains(visText, "No map location matches") {
		t.Errorf("miss card lost human body: %q", visText)
	}
	det := fullDoc.Find("details").Text()
	if !strings.Contains(det, "place_not_found") || !strings.Contains(det, "map_locate") {
		t.Errorf("miss drawer missing reason/intent: %q det", det)
	}
	if !strings.Contains(raw, "<details") {
		t.Errorf("miss card missing provenance drawer")
	}

	amb := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "ambiguous", Intent: "spell.fact", Build: "1.60.1.71619",
			Candidates: []askengine.Candidate{{Kind: "spell", ID: 133, Name: "Fireball", Href: "/spells/133", Subtext: "Rank 1"}},
		},
		Main: "Fireball — 79 possible matches",
	}
	finalizeAskPresentation(&amb)
	_, ambFull, ambVis := renderAskResultForTemplateTest(t, amb)
	if strings.Contains(ambVis.Text(), "spell.fact") {
		t.Errorf("ambiguous card shows machine intent chip outside details: %q", ambVis.Text())
	}
	if !strings.Contains(ambVis.Text(), "Multiple matches") {
		t.Errorf("ambiguous card missing quiet human status label: %q", ambVis.Text())
	}
	if !strings.Contains(ambFull.Find("details").Text(), "spell.fact") {
		t.Errorf("ambiguous drawer missing intent code")
	}
}
