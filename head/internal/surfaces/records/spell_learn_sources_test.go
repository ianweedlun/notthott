package records_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Amended 2026-12-29 under orchestrator amendment grant t_63ed5b39 (rules v1.6):
// spell 116's source-less Tome of Frostbolt DB2 edge (obsolete ItemClass 9, 0
// acquisition sources) is excluded by the availability gate, so the primary
// learned-from block/link must NOT render; the trainer rows keep their
// locations + synthesis derivation labels. The source-backed case below proves
// a legitimate item-taught spell still renders its link.
func TestSpell116LearnedFromClientItemAndTrainerLocations(t *testing.T) {
	synthRows := `[
		{"npc_id":3047,"spell_id":116,"level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29","url":"https://www.wowhead.com/forever/spell=116/frostbolt"},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]},
		{"npc_id":4568,"spell_id":116,"level":40,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29"}]}
	]`
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:116": {
				fieldRow("spell", "116", "name", `"Frostbolt"`),
				fieldRow("spell", "116", "subtext", `"Rank 1"`),
				fieldRow("spell", "116", "description", `"Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."`),
				{
					Kind: "spell", EntityID: "116", Property: "learned_from_items_unconfirmed",
					ValueJSON:      `{"label":"unconfirmed DB2 item links — excluded from primary learn sources","rule":"item-learn-availability-gate-v1.6","items":[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":221802,"item_class_id":9,"reasons":["obsolete_item_class:9","no_held_acquisition_source"],"label":"unconfirmed DB2 item link, no acquisition source"}]}`,
					Rank:           "normal",
					Layer:          "client",
					TargetBuild:    "1.60.1.71619",
					Source:         oracle2.SpellLearnedFromItemsSource,
					StatementCount: 1,
				},
			},
		},
		stmts: []oracle2.StatementRow{
			{
				Kind: "spell", EntityID: "116", Property: "learned_from_items_unconfirmed",
				ValueJSON:   `{"label":"unconfirmed DB2 item links — excluded from primary learn sources","rule":"item-learn-availability-gate-v1.6","items":[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":221802,"item_class_id":9,"reasons":["obsolete_item_class:9","no_held_acquisition_source"],"label":"unconfirmed DB2 item link, no acquisition source"}]}`,
				Rank:        "normal",
				Layer:       "client",
				TargetBuild: "1.60.1.71619",
				Source:      oracle2.SpellLearnedFromItemsSource,
			},
			{
				Kind: "item", EntityID: "3090", Property: "name",
				ValueJSON: `"Tome of Frostbolt"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619",
			},
			{
				Kind: "trainer_service", EntityID: "116", Property: "trainers",
				ValueJSON:   synthRows,
				Rank:        "normal",
				Layer:       "oracle:synth-trainer",
				TargetBuild: "1.60.1.71619",
				Source:      "oracle:synth-trainer trainer-synthesis-v1.6",
			},
			{Kind: "npc", EntityID: "3047", Property: "name", ValueJSON: `"Archmage Shymm"`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
			{Kind: "npc", EntityID: "3047", Property: "zone", ValueJSON: `1638`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
			{
				Kind: "npc_spawn", EntityID: "3047", Property: "points",
				ValueJSON:   `[{"x":22.76,"y":14.53,"z":null,"map":1638}]`,
				Rank:        "normal",
				Layer:       "world:questie",
				TargetBuild: "1.60.1.69893",
			},
			{Kind: "zone", EntityID: "1638", Property: "name", ValueJSON: `"Orgrimmar"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
			{Kind: "npc", EntityID: "4568", Property: "name", ValueJSON: `"Anastasia Hartwell"`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
			{Kind: "npc", EntityID: "4568", Property: "zone", ValueJSON: `1497`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893"},
			{Kind: "zone", EntityID: "1497", Property: "name", ValueJSON: `"Undercity"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3047"}:  "Archmage Shymm",
			{Kind: "npc", ID: "4568"}:  "Anastasia Hartwell",
			{Kind: "item", ID: "3090"}: "Tome of Frostbolt",
			{Kind: "zone", ID: "1638"}: "Orgrimmar",
			{Kind: "zone", ID: "1497"}: "Undercity",
		},
	}
	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/spells/116")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	sec := doc.Find("section[data-section='spell-trainers']")
	if sec.Length() != 1 {
		t.Fatalf("missing spell-trainers section")
	}
	// Source-less obsolete item 3090: no primary learned-from block and no
	// /items/3090 link anywhere on the page.
	if lf := sec.Find("[data-block='learned-from']"); lf.Length() != 0 {
		t.Fatalf("source-less item 3090 must not render the primary learned-from block")
	}
	if strings.Contains(body, "/items/3090") {
		t.Fatalf("spell 116 page must not link /items/3090 as a learn source")
	}

	// Trainer rows: 3047 has held zone + coords; 4568 has zone only (coords —).
	rows := sec.Find("table.trainers-table tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("trainer rows = %d, want 2", rows.Length())
	}
	r0 := rows.Eq(0)
	r0txt := r0.Text()
	for _, want := range []string{"22.8, 14.5"} {
		if !strings.Contains(r0txt, want) {
			t.Errorf("row0 missing bare coords %q: %q", want, r0txt)
		}
	}
	if strings.Contains(r0txt, "%") {
		t.Errorf("row0 visible trainer row still shows %% coords: %q", r0txt)
	}
	if got := strings.TrimSpace(r0.Find("td").Eq(0).Text()); got != "[Archmage Shymm]" {
		t.Errorf("row0 trainer link = %q, want [Archmage Shymm]", got)
	}
	// Clean single-winner UI: provenance chrome is intentionally removed, so
	// no footer provenance drawer / page provenance footer renders.
	if n := doc.Find("details.prov-drawer").Length(); n != 0 {
		t.Errorf("details.prov-drawer count = %d, want 0", n)
	}
	if n := doc.Find("[data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("data-page-prov-footer count = %d, want 0", n)
	}
	if z := r0.Find("a[href='/zones/1638']"); z.Length() != 1 || strings.TrimSpace(z.Text()) != "[Orgrimmar]" {
		t.Errorf("row0 zone link = %d %q, want [Orgrimmar]", z.Length(), z.Text())
	}
	if !strings.Contains(r0.Text(), "22.8, 14.5") {
		t.Errorf("row0 bare coords missing: %q", r0.Text())
	}
	r1 := rows.Eq(1)
	if z := r1.Find("a[href='/zones/1497']"); z.Length() != 1 || strings.TrimSpace(z.Text()) != "[Undercity]" {
		t.Errorf("row1 zone link = %d %q, want [Undercity]", z.Length(), z.Text())
	}
	if strings.Contains(r1.Text(), "%,") {
		t.Errorf("row1 must not invent coords for an unheld spawn point: %q", r1.Text())
	}
	cells := r1.Find("td")
	if cells.Length() != 4 {
		t.Errorf("trainer row cells = %d, want 4 (Trainer, Location, Level, Cost)", cells.Length())
	}
	if got := strings.TrimSpace(cells.Eq(1).Text()); got != "[Undercity]" {
		t.Errorf("row1 Location cell = %q, want [Undercity] with no coords", got)
	}
}

// Regression: spell 116 holds 29 verified trainers (rules v1.6 synthesis); the
// record page must render all 29 rows so page rows == total == API list, not be
// clamped by the old 25-row cap.
func TestSpell116RendersAll29Trainers(t *testing.T) {
	arr := make([]string, 0, 29)
	for i := 1; i <= 29; i++ {
		arr = append(arr, fmt.Sprintf(`{"npc_id":%d,"level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619"}`, 4000+i))
	}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:116": {fieldRow("spell", "116", "name", `"Frostbolt"`)},
		},
		stmts: []oracle2.StatementRow{{
			Kind: "trainer_service", EntityID: "116", Property: "trainers",
			ValueJSON:   "[" + strings.Join(arr, ",") + "]",
			Rank:        "normal",
			Layer:       "oracle:synth-trainer",
			TargetBuild: "1.60.1.71619",
			Source:      "oracle:synth-trainer trainer-synthesis-v1.6",
		}},
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(getDetailHTML(t, newExtraRouter(q), "/spells/116")))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	sec := doc.Find("section[data-section='spell-trainers']")
	if got := sec.Find("table.trainers-table tbody tr").Length(); got != 29 {
		t.Fatalf("trainer rows = %d, want 29 (all held trainers)", got)
	}
	if txt := sec.Find(".flex.flex-wrap.items-baseline.justify-between").First().Text(); !strings.Contains(txt, "29 trainers known") || strings.Contains(txt, "recorded trainers") {
		t.Fatalf("missing 29 trainers known count line: %q", txt)
	}
}

// A source-backed item-taught spell (held acquisition evidence, non-obsolete
// ItemClass — the shape left by the rules-v1.6 gate) still renders its primary
// learned-from link.
func TestSpellSourceBackedItemTaughtStillRenders(t *testing.T) {
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:900": {
				fieldRow("spell", "900", "name", `"Frostbolt"`),
				{
					Kind: "spell", EntityID: "900", Property: "learned_from_items",
					ValueJSON:      `[{"item_id":4000,"required_level":4,"icon_id":133739,"item_effect_id":9001}]`,
					Rank:           "normal",
					Layer:          "client",
					TargetBuild:    "1.60.1.71619",
					Source:         oracle2.SpellLearnedFromItemsSource,
					StatementCount: 1,
				},
			},
		},
		stmts: []oracle2.StatementRow{
			{
				Kind: "spell", EntityID: "900", Property: "learned_from_items",
				ValueJSON:   `[{"item_id":4000,"required_level":4,"icon_id":133739,"item_effect_id":9001}]`,
				Rank:        "normal",
				Layer:       "client",
				TargetBuild: "1.60.1.71619",
				Source:      oracle2.SpellLearnedFromItemsSource,
			},
			{Kind: "item", EntityID: "4000", Property: "name", ValueJSON: `"Source-Backed Tome"`, Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619"},
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "item", ID: "4000"}: "Source-Backed Tome",
		},
	}
	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/spells/900")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	sec := doc.Find("section[data-section='spell-trainers']")
	lf := sec.Find("[data-block='learned-from']")
	if lf.Length() != 1 {
		t.Fatalf("source-backed item-taught spell missing learned-from block")
	}
	link := lf.Find("a[href='/items/4000']")
	if link.Length() != 1 || strings.TrimSpace(link.First().Text()) != "[Source-Backed Tome]" {
		t.Errorf("learned-from link = %d %q", link.Length(), link.Text())
	}
	if txt := lf.Text(); !strings.Contains(txt, "source-backed client item") {
		t.Errorf("learned-from block count prose = %q", txt)
	}
	// Clean single-winner UI: provenance chrome is intentionally removed.
	if n := doc.Find("details.prov-drawer").Length(); n != 0 {
		t.Errorf("details.prov-drawer count = %d, want 0", n)
	}
	if n := doc.Find("[data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("data-page-prov-footer count = %d, want 0", n)
	}
}
