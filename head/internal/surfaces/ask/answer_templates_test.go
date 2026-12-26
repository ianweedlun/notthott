package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func renderAskResultForTemplateTest(t *testing.T, vm AskViewModel) (string, *goquery.Document, *goquery.Document) {
	t.Helper()
	var buf strings.Builder
	if err := AskResult(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render AskResult: %v", err)
	}
	raw := buf.String()
	fullDoc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse full html: %v", err)
	}
	visDoc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse visible html: %v", err)
	}
	visDoc.Find("details").Remove()
	return raw, fullDoc, visDoc
}

func convertedHermeticVMs() []AskViewModel {
	baseFields := map[string]any{"name": "Frostbolt", "power_cost": int64(25), "spell_attr": "cast_time_ms"}
	spellFields := map[string]any{"name": "Ley Orb", "allowed_classes": []any{"Mage", "Priest"}, "class_mask_mode": "classes", "allowable_class": int64(4)}

	vms := []AskViewModel{
		{
			HasResult: true, Query: "rewards",
			Resp: askengine.Response{
				Status: "answered", Intent: "quest.rewards", Build: "1.60.1.69893", Provenance: []string{"world:questie"},
				Reason: "class_mask_ok",
				Entity: &askengine.Entity{Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Href: "/quests/5"},
				View: &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_rewards", Provenance: []string{"world:questie"}, Rows: []map[string]any{
					{"row_type": "item", "group": "received", "item_id": int64(22011), "name": "Beastmaster's Bindings", "count": int64(2), "icon_id": int64(132616), "href": "/items/22011"},
					{"row_type": "money", "money_text": "Reward: 10 silver", "money_kind": "reward"},
				}},
			},
			Main: "Rewards for Jitters' Growling Gut", Body: "1 fixed item reward(s), 0 reputation reward entr(y/ies).",
		},
		{
			HasResult: true, Query: "cost",
			Resp: askengine.Response{
				Status: "answered", Intent: "quest.money", Build: "1.60.1.69893", Provenance: []string{"world:questie"},
				Entity: &askengine.Entity{Kind: "quest", ID: 8906, Name: "An Earnest Proposition", Href: "/quests/8906"},
				View: &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_money", Provenance: []string{"world:questie"}, Rows: []map[string]any{
					{"row_type": "money", "money_text": "Turn-in cost: 20 gold (200,000 copper)", "money_kind": "cost"},
					{"row_type": "quest", "quest_id": int64(8906), "title": "An Earnest Proposition", "href": "/quests/8906"},
					{"row_type": "quest", "quest_id": int64(8907), "title": "Variant Two", "href": "/quests/8907"},
				}},
			},
			Main: "Turn-in cost: 20 gold (200,000 copper)",
			Body: "An Earnest Proposition (quest #8906) requires this turn-in cost (money = -200000 copper in v_field_provenance).",
		},
		{
			HasResult: true, Query: "zone level",
			Resp: askengine.Response{
				Status: "answered", Intent: "zone.level", Build: "1.60.1.69893", Provenance: []string{"client"},
				Entity: &askengine.Entity{Kind: "zone", ID: 40, Name: "Westfall", Href: "/zones/40"},
				View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "zone_level", Provenance: []string{"client"}, Rows: []map[string]any{{"min_level": 9, "max_level": 18, "method_label": "quest band"}}},
			},
			Main: "Westfall: levels 9–18",
		},
		{
			HasResult: true, Query: "npc quests",
			Resp: askengine.Response{
				Status: "answered", Intent: "npc.quests_given", Build: "1.60.1.69893", Provenance: []string{"world:questie"},
				Entity: &askengine.Entity{Kind: "npc", ID: 240, Name: "Marshal McBride", Href: "/npcs/240"},
				View: &askengine.ViewPayload{Kind: "dungeon_level", Mode: "npc_quests", Provenance: []string{"world:questie"}, Rows: []map[string]any{
					{"row_type": "given", "quest_id": int64(54), "title": "Charger's Training", "level": int64(4), "href": "/quests/54", "given_total": 13},
					{"row_type": "finished", "quest_id": int64(5), "title": "Jitters' Growling Gut", "level": int64(20), "href": "/quests/5", "finished_total": 1},
				}},
			},
			Main: "Marshal McBride gives 13 quests",
			Body: "Marshal McBride is recorded as a giver on 13 quests (world:questie givers/finishers in v_field_provenance, matching the NPC record page).",
		},
		{
			HasResult: true, Query: "prereq",
			Resp: askengine.Response{
				Status: "answered", Intent: "quest.prereq", Reason: "class_mask_ok", Build: "1.60.1.69893", Provenance: []string{"world:questie"},
				Entity: &askengine.Entity{Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Href: "/quests/5"},
				Fields: map[string]any{"quest_id": int64(5), "prereq_ids": []any{float64(163)}},
				View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "quest_prereq", Provenance: []string{"world:questie"}, Rows: []map[string]any{{"id": int64(163), "name": "Raven Hill", "href": "/quests/163", "mode": "all", "breadcrumb": true}}},
			},
			Main: "Prerequisites for Jitters' Growling Gut",
		},
		{
			HasResult: true, Query: "zone npcs",
			Resp: askengine.Response{
				Status: "answered", Intent: "zone.npcs", Build: "1.60.1.69893", Provenance: []string{"world:questie"},
				Entity: &askengine.Entity{Kind: "zone", ID: 40, Name: "Westfall", Href: "/zones/40"},
				View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: "zone_npcs", Zone: &askengine.ViewZone{ID: 40, Name: "Westfall"}, Rows: []map[string]any{{"id": int64(2001), "name": "Valley Mob 1", "href": "/npcs/2001", "level": "10-12"}}},
			},
			Main: "Westfall: 1 NPC in held zone data",
		},
		{
			HasResult: true, Query: "dungeon level",
			Resp: askengine.Response{
				Status: "answered", Intent: "dungeon.level", Build: "1.60.1.69893", Provenance: []string{"client"},
				Entity: &askengine.Entity{Kind: "dungeon", ID: 70, Name: "Uldaman", Href: "/dungeons/70"},
				Fields: map[string]any{
					"name": "Uldaman", "instance_type": "dungeon", "min_level": int64(41), "max_level_suggestion": int64(51), "max_players": int64(5),
					"group_finder_activities": []any{map[string]any{"id": "807", "difficulty_name": "Normal"}},
				},
				View: &askengine.ViewPayload{Kind: "dungeon_level", Rows: []map[string]any{{"min_level": int64(41)}}},
			},
			Main: "Uldaman: level 41–51", Body: "Recommended levels 41–51; group size up to 5.",
		},
		{
			HasResult: true, Query: "spell attr",
			Resp: askengine.Response{
				Status: "answered", Intent: "spell.attr", Build: "1.60.1.69893", Provenance: []string{"client"},
				Entity: &askengine.Entity{Kind: "spell", ID: 116, Name: "Frostbolt", Href: "/spells/116"},
				Fields: baseFields,
			},
			Main: "Frostbolt — Cast time: 1.5 sec",
		},
		{
			HasResult: true, Query: "item mask",
			Resp: askengine.Response{
				Status: "partial", Intent: "item.class_mask", Reason: "class_mask_ok", Build: "1.60.1.69893", Provenance: []string{"client"},
				Entity: &askengine.Entity{Kind: "item", ID: 1, Name: "Ley Orb", Href: "/items/1"},
				Fields: spellFields,
			},
			Main: "Ley Orb — Classes: Mage",
		},
	}
	// Attach consistent partition fields and deliberately poison ViewHTML with a raw sentinel.
	for i := range vms {
		vm := &vms[i]
		if vm.Resp.Fields != nil {
			primary, detail := partitionFieldPairs(vm.Resp.Fields, nil)
			if (vm.Resp.View == nil || !bespokeViewMode(vm.Resp.View.Mode)) && vm.Resp.Intent != "dungeon.level" {
				vm.FieldPairs = primary
			}
			vm.DetailFieldPairs = detail
		}
		if vm.Resp.Intent == "dungeon.level" {
			primary, detail := partitionFieldPairs(vm.Resp.Fields, nil)
			vm.FieldPairs = primary
			vm.DetailFieldPairs = detail
		}
		vm.ViewHTML = "<script>raw-sentinel-xyz</script>"
	}
	return vms
}

func TestAnswerTemplateConvertedModesHideMachineryAndRawBypass(t *testing.T) {
	for _, vm := range convertedHermeticVMs() {
		raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
		// (a) No raw status badge, intent or reason codes in badges outside <details>.
		visDoc.Find(".badge").Each(func(_ int, s *goquery.Selection) {
			txt := strings.TrimSpace(s.Text())
			if txt == "answered" || txt == "partial" || txt == "ambiguous" || txt == "not_found" {
				t.Errorf("raw status badge %q outside <details>", txt)
			}
			for _, bad := range []string{"spell.attr", "item.class_mask", "quest.prereq", "zone.npcs", "class_mask_ok"} {
				if txt == bad || strings.Contains(txt, bad) {
					t.Errorf("machine intent/reason badge %q outside <details>", txt)
				}
			}
		})
		// (b) No <th> with underscores outside <details>.
		visDoc.Find("th").Each(func(_ int, s *goquery.Selection) {
			if strings.Contains(s.Text(), "_") {
				t.Errorf("snake_case <th> outside <details>: %q", s.Text())
			}
		})
		// (c) No raw JSON array/object prefixes or v_field_provenance in visible text.
		visText := visDoc.Text()
		for _, bad := range []string{`["`, `[{`, `v_field_provenance`, "raw-sentinel-xyz", "money = -200000"} {
			if strings.Contains(visText, bad) {
				t.Errorf("visible text leaked %q for intent %s", bad, vm.Resp.Intent)
			}
		}
		// (d) Raw ViewHTML bypass closed on converted modes.
		if strings.Contains(raw, "raw-sentinel-xyz") {
			t.Errorf("ViewHTML sentinel rendered for converted intent %s", vm.Resp.Intent)
		}
		// Headline present once in an h2 and h1->h2 hierarchy only (fragment has h2s).
		if visDoc.Find("section.card h2").Length() == 0 {
			t.Errorf("missing h2 heading inside answer card")
		}
		_ = fullDoc
	}
}

func TestAnswerTemplateCostRowExactAndMatchingQuestDisclosure(t *testing.T) {
	var costVM AskViewModel
	for _, vm := range convertedHermeticVMs() {
		if vm.Resp.Intent == "quest.money" {
			costVM = vm
			break
		}
	}
	raw, _, _ := renderAskResultForTemplateTest(t, costVM)
	want := `data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>`
	if !strings.Contains(raw, want) {
		t.Fatalf("missing exact cost markup: %s", raw)
	}
	if strings.Contains(raw, "No turn-in cost") {
		t.Fatalf("contradictory no-cost text rendered alongside cost row")
	}

	// Long variant list (>8) collapses overflow into an inner details disclosure with all links preserved.
	v := &askengine.ViewPayload{Mode: "quest_money", Provenance: []string{"world:questie"}, Rows: []map[string]any{
		{"row_type": "money", "money_text": "Turn-in cost: 20 gold (200,000 copper)", "money_kind": "cost"},
	}}
	for i := 1; i <= 34; i++ {
		id := int64(8900 + i)
		v.Rows = append(v.Rows, map[string]any{"row_type": "quest", "quest_id": id, "title": "An Earnest Proposition", "href": "/quests/" + idString(id)})
	}
	cvm := AskViewModel{HasResult: true, Main: "Turn-in cost: 20 gold (200,000 copper)", Resp: askengine.Response{Status: "answered", Intent: "quest.money", View: v}}
	craw, cdoc, cvis := renderAskResultForTemplateTest(t, cvm)
	if !strings.Contains(craw, `data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>`) || strings.Contains(craw, "No turn-in cost") {
		t.Fatalf("long variant cost render failed cost contract")
	}
	if cdoc.Find(`[data-view-mode="quest_money"] a[href^="/quests/"]`).Length() != 34 {
		t.Fatalf("expected all 34 variant quest links preserved in HTML")
	}
	if cvis.Find(`[data-view-mode="quest_money"] a[href^="/quests/"]`).Length() != 8 {
		t.Fatalf("expected 8 visible variant links outside details, got %d", cvis.Find(`[data-view-mode="quest_money"] a[href^="/quests/"]`).Length())
	}
	if !strings.Contains(craw, "Show all 34 matching quests") {
		t.Fatalf("missing Show all N matching quests summary")
	}
	// Live eglink shape: money_text carried on quest rows (no row_type=money row) -> one cost line, never No-cost.
	vq := &askengine.ViewPayload{Mode: "quest_money", Provenance: []string{"world:eglink"}, Rows: []map[string]any{
		{"row_type": "quest", "quest_id": int64(8905), "title": "An Earnest Proposition", "money_text": "Turn-in cost: 20 gold (200,000 copper)"},
		{"row_type": "quest", "quest_id": int64(8906), "title": "An Earnest Proposition", "money_text": "Turn-in cost: 20 gold (200,000 copper)"},
	}}
	qh := renderQuestMoneyViewHTML(vq)
	if strings.Count(qh, "Turn-in cost: 20 gold (200,000 copper)") != 1 || strings.Contains(qh, "No turn-in cost") || !strings.Contains(qh, `data-money-kind="cost"`) {
		t.Fatalf("quest-row money_text must render one cost line and never no-cost: %s", qh)
	}
	if strings.Contains(craw, `text-[11px]`) {
		t.Fatalf("11px text inside quest_money view")
	}
}

func TestHumanFactRowsLabelsAndDetailPartition(t *testing.T) {
	cases := map[string]string{
		"power_cost":           "Power cost",
		"cast_time_ms":         "Cast time",
		"instance_type":        "Instance type",
		"max_level_suggestion": "Max level suggestion",
		"min_level":            "Min level",
		"custom_stat_key":      "Custom stat key",
	}
	for k, want := range cases {
		got := fieldDisplayLabel(k)
		if got != want || strings.Contains(got, "_") {
			t.Errorf("fieldDisplayLabel(%q) = %q, want %q (no underscores)", k, got, want)
		}
	}
	primary, detail := partitionFieldPairs(map[string]any{
		"cast_time_ms":            int64(1500),
		"power_cost":              "25 Mana",
		"spell_attr":              "cast_time_ms",
		"group_finder_activities": []any{map[string]any{"id": "807"}},
		"prereq_ids":              []any{int64(163)},
	}, nil)
	pk := map[string]bool{}
	for _, p := range primary {
		pk[p.Key] = true
		if strings.Contains(fieldDisplayLabel(p.Key), "_") {
			t.Errorf("primary display label has underscore: %s", fieldDisplayLabel(p.Key))
		}
		if isRawJSONValue(p.Value) {
			t.Errorf("primary pair value is raw JSON: %s", p.Value)
		}
	}
	if !pk["cast_time_ms"] || !pk["power_cost"] {
		t.Errorf("clean scalars missing from primary: %v", primary)
	}
	dk := map[string]bool{}
	for _, d := range detail {
		dk[d.Key] = true
	}
	for _, want := range []string{"spell_attr", "group_finder_activities", "prereq_ids"} {
		if !dk[want] {
			t.Errorf("expected %s in DetailFieldPairs, got %v", want, detail)
		}
	}
	// Render HumanFactRows directly: labels human, zero <th>.
	var buf strings.Builder
	if err := HumanFactRows(primary).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	hdoc, _ := goquery.NewDocumentFromReader(strings.NewReader(buf.String()))
	if hdoc.Find("th").Length() != 0 {
		t.Errorf("HumanFactRows emitted th elements: %s", buf.String())
	}
	hdoc.Find("dt").Each(func(_ int, dt *goquery.Selection) {
		if strings.Contains(dt.Text(), "_") || dt.Text() == "cast_time_ms" {
			t.Errorf("HumanFactRows leaked raw key in dt: %q", dt.Text())
		}
	})
}

func TestProvenanceDisclosureAndStatusBadgeBehavior(t *testing.T) {
	// Answered renders no status badge; non-answered renders human label only.
	var b1, b2 strings.Builder
	_ = AnswerStatusBadge("answered").Render(context.Background(), &b1)
	_ = AnswerStatusBadge("partial").Render(context.Background(), &b2)
	if b1.String() != "" {
		t.Errorf("answered status badge should render nothing, got %q", b1.String())
	}
	if !strings.Contains(b2.String(), "Partial answer") || strings.Contains(b2.String(), ">partial</span>") {
		t.Errorf("partial badge wrong: %q", b2.String())
	}

	// DetailFieldPairs with JSON arrays format inside disclosure with table-fixed wrapping and no literal [{ outside details.
	vm := AskViewModel{
		HasResult: true,
		Resp:      askengine.Response{Status: "partial", Intent: "item.class_mask", Reason: "unsupported_class_for_forever", Build: "1.60.1.69893", Provenance: []string{"client"}},
		Main:      "Unsupported class",
	}
	_, detail := partitionFieldPairs(map[string]any{"allowed_classes": []any{"Mage"}}, nil)
	vm.DetailFieldPairs = detail
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	d := fullDoc.Find("details")
	if d.Length() != 1 {
		t.Fatalf("expected one provenance details element, got %d", d.Length())
	}
	sum := d.Find("summary").First()
	if strings.TrimSpace(sum.Text()) != "Where this came from" {
		t.Errorf("summary text = %q", sum.Text())
	}
	if fullDoc.Find(`details table th[style*="table-fixed"], details table[style*="table-layout:fixed"]`).Length() == 0 {
		t.Errorf("detail table missing fixed-layout wrapper")
	}
	if strings.Contains(visDoc.Text(), "unsupported_class_for_forever") || strings.Contains(visDoc.Text(), `["`) {
		t.Errorf("reason/JSON leaked outside details: %q", visDoc.Text())
	}
	if !strings.Contains(raw, `overflow-wrap:anywhere`) {
		t.Errorf("detail cells missing anywhere wrapping")
	}
}

func TestAnswerTemplateSourceFilesHaveNoRawOrHTMLStrings(t *testing.T) {
	tmplSrc, err := os.ReadFile("answer_templates.templ")
	if err != nil {
		t.Fatalf("read answer_templates.templ: %v", err)
	}
	if strings.Contains(string(tmplSrc), "@templ.Raw") {
		t.Errorf("answer_templates.templ contains @templ.Raw")
	}
	helperSrc, err := os.ReadFile("answer_template_helpers.go")
	if err != nil {
		t.Fatalf("read answer_template_helpers.go: %v", err)
	}
	if strings.Contains(string(helperSrc), `return "<`) || strings.Contains(string(helperSrc), `fmt.Sprintf("<`) {
		t.Errorf("answer_template_helpers.go builds HTML strings")
	}
}

func TestAnswerTemplateAreaAndLocateLayoutContracts(t *testing.T) {
	// Area: single source caption, no Source column / <th>, clean rows.
	avTot := 3
	av := &askengine.ViewPayload{
		Kind: "area", Zone: &askengine.ViewZone{ID: 40, Name: "Westfall"},
		TotalMatch: &avTot,
		Rows: []map[string]any{
			{"id": int64(1), "title": "Quest A", "level": int64(9), "provenance": map[string]any{"source": "world:questie", "target_build": "1.60.1.69893"}},
			{"id": int64(2), "title": "Quest B", "level": int64(10), "provenance": map[string]any{"source": "world:questie", "target_build": "1.60.1.69893"}},
		},
	}
	ah := renderAreaView(av)
	if strings.Contains(ah, "<th") || !strings.Contains(ah, "area-table") || strings.Count(ah, "world:questie") != 1 {
		t.Errorf("area source/table layout regression: %s", ah)
	}

	// Locate: framed map, legend + target label, exact pinned <a> pin tag and single circle, stacked list not table.
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1431.png", 400, 200)
	lv := &askengine.ViewPayload{
		Kind: "map", Mode: "locate", Alt: "Jitters pins",
		Zone: &askengine.ViewZone{ID: 10, Name: "Duskwood", UIMapID: i64p(1431)},
		Layers: []askengine.ViewMapLayer{{
			ID: "pins", Kind: "pins", Label: "Jitters", Entity: askengine.ViewEntityRef{Kind: "npc", ID: 288},
			Precision: "approx", Provenance: "world:questie", Shown: 1, Total: 1,
			Points: []askengine.ViewMapPoint{{X: 18.38, Y: 56.37, Precision: "approx", Source: "world:questie"}},
		}},
		Rows: []map[string]any{{"label": "Jitters", "kind": "npc", "id": int64(288), "x": 18.38, "y": 56.37, "precision": "approx", "source": "world:questie"}},
	}
	lh := renderMapView(lv)
	for _, want := range []string{
		`<a class="locate-pin zone-pin" href="/npcs/288">`,
		"Spawn — approximate",
		"[Jitters]",
		`<img src="/map-art/1431.png" alt="Map of Duskwood"`,
	} {
		if !strings.Contains(lh, want) {
			t.Errorf("locate HTML missing %q: %s", want, lh)
		}
	}
	if strings.Contains(lh, "<table") || len(circleCoords(t, lh)) != 1 {
		t.Errorf("locate should use stacked list with exactly one circle pin: %s", lh)
	}
}
