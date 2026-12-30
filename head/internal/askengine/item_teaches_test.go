package askengine

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type itemTeachesFakeStore struct {
	*exFakeStore
	snap *itemTeachSnapshot
}

func (s *itemTeachesFakeStore) ItemTeachSnapshot(context.Context) (*itemTeachSnapshot, error) {
	return s.snap, nil
}

func newItemTeachesFakeStore() *itemTeachesFakeStore {
	base := newExFakeStore()
	base.records["item"][728] = &RecordData{Kind: "item", ID: 728, Name: "Synthetic Recipe Book", Build: "1.60.1.71619"}
	base.records["item"][4001] = &RecordData{Kind: "item", ID: 4001, Name: "Synthetic Recipe Book II", Build: "1.60.1.71619"}
	base.records["item"][3090] = &RecordData{Kind: "item", ID: 3090, Name: "Synthetic Tome", Build: "1.60.1.71619"}
	base.records["spell"][2543] = &RecordData{Kind: "spell", ID: 2543, Name: "Synthetic Recipe Alpha", Build: "1.60.1.71619"}
	base.records["spell"][2544] = &RecordData{Kind: "spell", ID: 2544, Name: "Synthetic Unlearned Recipe", Build: "1.60.1.71619"}
	base.records["spell"][116] = &RecordData{Kind: "spell", ID: 116, Name: "Synthetic Frost Spell", Build: "1.60.1.71619"}
	return &itemTeachesFakeStore{
		exFakeStore: base,
		snap: &itemTeachSnapshot{
			RecipeByItem: map[int64]oracle2.HeldRecipeTeach{
				728: {
					ItemID:              728,
					SpellIDs:            []int64{2543},
					DeclaredCount:       1,
					Attribution:         oracle2.ForeverFraddonsAttribution,
					Source:              "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i",
					TargetBuild:         "1.60.1.71542",
					SliceBuild:          "2026-12-29",
					ClientCorroboration: "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619",
					Layer:               "annot:foreverfraddons",
				},
				4001: {
					ItemID:              4001,
					SpellIDs:            []int64{2543},
					DeclaredCount:       1,
					Attribution:         oracle2.ForeverFraddonsAttribution,
					Source:              "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i",
					TargetBuild:         "1.60.1.71542",
					SliceBuild:          "2026-12-29",
					ClientCorroboration: "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619",
					Layer:               "annot:foreverfraddons",
				},
			},
			LearnByItem: map[int64][]oracle2.SpellLearnEdge{},
		},
	}
}

func TestItemTeachesAskRoutesNotUnheld(t *testing.T) {
	cases := []struct {
		q      string
		kind   string
		intent string
	}{
		{"what item teaches 2543?", "item_teaches_spell", intentItemTeaches},
		{"which item teaches 2543?", "item_teaches_spell", intentItemTeaches},
		{"what item teaches Synthetic Recipe Alpha?", "item_teaches_spell", intentItemTeaches},
		{"what does item 728 teach?", "item_what_teaches", intentItemTeaches},
		{"what does item 728 teach", "item_what_teaches", intentItemTeaches},
	}
	for _, tc := range cases {
		rule, _, ok := matchExpandRule(tc.q)
		if !ok || rule.kind != tc.kind || rule.intent != tc.intent {
			t.Errorf("%q -> rule=%+v ok=%v, want kind=%s intent=%s", tc.q, rule, ok, tc.kind, tc.intent)
		}
	}
	// Trainer form must stay untouched (never hijacked by the item rule).
	rule, _, ok := matchExpandRule("what does Brother Wilhelm teach?")
	if !ok || rule.intent != intentTrainerSpells {
		t.Errorf("trainer form -> rule=%+v ok=%v, want trainer.spells_taught_by", rule, ok)
	}
	// The old unheld reason key stays in the reason map (string assertions).
	resp := Response{Status: "not_found", Intent: intentUnheldDomain, Reason: "no_item_teaches_spell_data", Build: "1.60.1.71619"}
	if m, _ := Headline(resp); m != "We don't have item-teaches-spell data yet" {
		t.Errorf("no_item_teaches_spell_data main = %q", m)
	}
}

func TestAskWhatItemTeachesSpell(t *testing.T) {
	s := newItemTeachesFakeStore()
	for _, q := range []string{"what item teaches 2543?", "which item teaches 2543?"} {
		resp := Ask(context.Background(), s, q, nil)
		if resp.Status != "answered" || resp.Intent != intentItemTeaches {
			t.Fatalf("%q -> status/intent = %s/%s reason=%s", q, resp.Status, resp.Intent, resp.Reason)
		}
		if resp.Entity == nil || resp.Entity.Kind != "spell" || resp.Entity.ID != 2543 {
			t.Fatalf("%q entity = %+v, want spell 2543", q, resp.Entity)
		}
		if len(resp.Entities) != 2 || resp.Entities[0].ID != 728 || resp.Entities[1].ID != 4001 {
			t.Fatalf("%q entities = %+v, want items 728,4001 sorted", q, resp.Entities)
		}
		if got := fieldInt64(resp.Fields, "item_count"); got != 2 {
			t.Errorf("%q item_count = %d, want 2", q, got)
		}
		main, body := Headline(resp)
		if !strings.Contains(main, "Synthetic Recipe Alpha") || !strings.Contains(main, "2 recipe-book item") {
			t.Errorf("%q main = %q", q, main)
		}
		for _, want := range []string{
			"[Synthetic Recipe Book] (/items/728)",
			"[Synthetic Recipe Book II] (/items/4001)",
			"foreverfraddons/forever-db",
			"ItemEffect TriggerType=6",
			"1.60.1.71619",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%q body missing %q: %s", q, want, body)
			}
		}
		if strings.Contains(main, "We don't have item-teaches-spell data yet") || strings.Contains(body, "We don't have item-teaches-spell data yet") {
			t.Errorf("%q fell into unheld copy: %s / %s", q, main, body)
		}
		assertNoWowhead(t, q, resp)
	}
}

func TestAskWhatItemTeachesSpellNoHeldLink(t *testing.T) {
	s := newItemTeachesFakeStore()
	resp := Ask(context.Background(), s, "what item teaches 2544?", nil)
	if resp.Status != "not_found" || resp.Intent != intentItemTeaches || resp.Reason != "no_item_teach_link" {
		t.Fatalf("status/intent/reason = %s/%s/%s, want not_found/item.teaches/no_item_teach_link", resp.Status, resp.Intent, resp.Reason)
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "No held item teach link") || !strings.Contains(body, "no held item teach link") {
		t.Errorf("honest miss copy wrong: %q / %q", main, body)
	}
	if strings.Contains(main, "We don't have item-teaches-spell data yet") || strings.Contains(body, "We don't have item-teaches-spell data yet") {
		t.Errorf("must not use unheld copy when recipe-teach data is held: %s / %s", main, body)
	}
	assertNoWowhead(t, "what item teaches 2544?", resp)
}

func TestAskWhatDoesItemTeach(t *testing.T) {
	s := newItemTeachesFakeStore()
	resp := Ask(context.Background(), s, "what does item 728 teach?", nil)
	if resp.Status != "answered" || resp.Intent != intentItemTeaches {
		t.Fatalf("status/intent = %s/%s reason=%s", resp.Status, resp.Intent, resp.Reason)
	}
	if resp.Entity == nil || resp.Entity.Kind != "item" || resp.Entity.ID != 728 {
		t.Fatalf("entity = %+v, want item 728", resp.Entity)
	}
	if got := fieldInt64(resp.Fields, "spell_count"); got != 1 {
		t.Errorf("spell_count = %d, want 1", got)
	}
	rows, ok := resp.Fields["teaches_spells"].([]map[string]any)
	if !ok || len(rows) != 1 || rows[0]["spell_id"] != int64(2543) || rows[0]["href"] != "/spells/2543" {
		t.Fatalf("teaches_spells = %#v", resp.Fields["teaches_spells"])
	}
	main, body := Headline(resp)
	if !strings.Contains(main, "Synthetic Recipe Book") || !strings.Contains(main, "teaches 1 spell") {
		t.Errorf("main = %q", main)
	}
	if !strings.Contains(body, "[Synthetic Recipe Alpha] (/spells/2543)") {
		t.Errorf("body missing recipe link: %s", body)
	}
	assertNoWowhead(t, "what does item 728 teach?", resp)

	// Spell names resolve from the store too (name-based target).
	respName := Ask(context.Background(), s, "what does item Synthetic Recipe Book teach?", nil)
	if respName.Status != "answered" || respName.Intent != intentItemTeaches {
		t.Fatalf("name target -> %s/%s reason=%s", respName.Status, respName.Intent, respName.Reason)
	}
}

func TestAskItem3090DoesNotClaimTeach(t *testing.T) {
	s := newItemTeachesFakeStore()
	resp := Ask(context.Background(), s, "what does item 3090 teach?", nil)
	if resp.Status != "not_found" || resp.Intent != intentItemTeaches || resp.Reason != "no_item_teach_link" {
		t.Fatalf("item 3090 -> %s/%s/%s, want not_found/item.teaches/no_item_teach_link", resp.Status, resp.Intent, resp.Reason)
	}
	if resp.Entity == nil || resp.Entity.ID != 3090 {
		t.Fatalf("item 3090 entity = %+v", resp.Entity)
	}
	if _, present := resp.Fields["teaches_spells"]; present {
		t.Errorf("item 3090 must not carry teaches_spells: %v", resp.Fields["teaches_spells"])
	}
	for _, e := range resp.Entities {
		if e.Kind == "spell" && e.ID == 116 {
			t.Errorf("item 3090 must not claim spell 116 as taught: %+v", resp.Entities)
		}
	}
	main, body := Headline(resp)
	if strings.Contains(main, "Synthetic Frost Spell") || strings.Contains(body, "Synthetic Frost Spell") || strings.Contains(body, "teaches 1 spell") {
		t.Errorf("item 3090 answer claims a teach relation: %q / %q", main, body)
	}
	if !strings.Contains(main, "No held item teach link") {
		t.Errorf("item 3090 main = %q", main)
	}
	assertNoWowhead(t, "what does item 3090 teach?", resp)
}
