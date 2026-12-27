package search

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func TestSearchDropdownLabels(t *testing.T) {
	cases := []struct{ kind, label string }{
		{"creature_family", "Creature families"},
		{"holiday", "Holidays"},
		{"item_source", "Item sources"},
		{"mount", "Mounts"},
		{"npc_spawn", "NPC spawns"},
		{"quest_relation", "Quest relations"},
		{"race", "Races"},
		{"reputation", "Reputation"},
		{"talent", "Talents"},
		{"talent_tab", "Talent tabs"},
		{"taxi_node", "Flight points"},
		{"title", "Titles"},
		{"trainer_service", "Trainer services"},
		{"zone_level", "Zone levels"},
	}
	vm := SearchViewModel{Query: "frostbolt"}
	for _, tc := range cases {
		vm.LiveKinds = append(vm.LiveKinds, tc.kind)
	}
	var buf bytes.Buffer
	if err := SearchPage(render.PageMeta{Title: "Search"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			if got := searchKindLabels[tc.kind]; got != tc.label {
				t.Errorf("explicit label = %q, want %q", got, tc.label)
			}
			if got := searchKindLabel(tc.kind); got != tc.label {
				t.Errorf("searchKindLabel = %q, want %q", got, tc.label)
			}
			opt := doc.Find(`select[name="kind"] option[value="` + tc.kind + `"]`)
			if opt.Length() != 1 || opt.Text() != tc.label {
				t.Errorf("option with raw value %q: count=%d, text=%q; want one with text %q", tc.kind, opt.Length(), opt.Text(), tc.label)
			}
		})
	}

	seen := make(map[string]bool, len(searchKindLabels))
	for kind, label := range searchKindLabels {
		if strings.Contains(label, "_") {
			t.Errorf("label %q for %q contains an underscore", label, kind)
		}
		seen[label] = true
	}
	if len(seen) != len(searchKindLabels) {
		t.Errorf("%d distinct labels for %d known kinds", len(seen), len(searchKindLabels))
	}
}
