package records_test

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestSpell116LearnedFromClientItemAndTrainerLocations proves the record page
// renders (a) the tier-0 client item-taught source (Tome of Frostbolt, item
// 3090) with its client build label and required level, and (b) trainer rows
// with held zone name + world:questie coords, omitting unheld coords honestly.
func TestSpell116LearnedFromClientItemAndTrainerLocations(t *testing.T) {
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:116": {
				fieldRow("spell", "116", "name", `"Frostbolt"`),
				fieldRow("spell", "116", "subtext", `"Rank 1"`),
				fieldRow("spell", "116", "description", `"Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."`),
				{
					Kind: "spell", EntityID: "116", Property: "learned_from_items",
					ValueJSON:      `[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":402264}]`,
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
				Kind: "spell", EntityID: "116", Property: "learned_from_items",
				ValueJSON:   `[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":402264}]`,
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
				ValueJSON:   `[{"npc_id":3047,"level":0,"rank_text":"Rank 1","costs":{"6":90}},{"npc_id":4568,"level":40,"rank_text":"Rank 1","costs":{"6":90}}]`,
				Rank:        "normal",
				Layer:       "world:eglink",
				TargetBuild: "1.60.1.71542",
				Source:      "world:eglink trainers.json",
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
	lf := sec.Find("[data-block='learned-from']")
	if lf.Length() != 1 {
		t.Fatalf("missing learned-from block")
	}
	itemLink := lf.Find("a[href='/items/3090']")
	if itemLink.Length() != 1 {
		t.Fatalf("learned-from item link /items/3090 missing; block=%q", lf.Text())
	}
	if got := strings.TrimSpace(itemLink.First().Text()); got != "[Tome of Frostbolt]" {
		t.Errorf("item link text = %q, want [Tome of Frostbolt]", got)
	}
	lfText := lf.Text()
	for _, want := range []string{"required level 4", "client · build 1.60.1.71619", "ItemXItemEffect → ItemEffect TriggerType=6"} {
		if !strings.Contains(lfText, want) {
			t.Errorf("learned-from block missing %q: %q", want, lfText)
		}
	}

	// Trainer rows: 3047 has held zone + coords; 4568 has zone only (coords —).
	rows := sec.Find("table.trainers-table tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("trainer rows = %d, want 2", rows.Length())
	}
	r0 := rows.Eq(0)
	if !strings.Contains(r0.Text(), "world:eglink") {
		t.Errorf("row0 missing layer: %q", r0.Text())
	}
	if z := r0.Find("a[href='/zones/1638']"); z.Length() != 1 || strings.TrimSpace(z.Text()) != "[Orgrimmar]" {
		t.Errorf("row0 zone link = %d %q, want [Orgrimmar]", z.Length(), z.Text())
	}
	if !strings.Contains(r0.Text(), "22.8%, 14.5%") {
		t.Errorf("row0 coords missing: %q", r0.Text())
	}
	r1 := rows.Eq(1)
	if z := r1.Find("a[href='/zones/1497']"); z.Length() != 1 || strings.TrimSpace(z.Text()) != "[Undercity]" {
		t.Errorf("row1 zone link = %d %q, want [Undercity]", z.Length(), z.Text())
	}
	if strings.Contains(r1.Text(), "%,") {
		t.Errorf("row1 must not invent coords for an unheld spawn point: %q", r1.Text())
	}
	cells := r1.Find("td")
	if strings.TrimSpace(cells.Eq(6).Text()) != "—" {
		t.Errorf("row1 coords cell = %q, want — (not held)", strings.TrimSpace(cells.Eq(6).Text()))
	}
}
