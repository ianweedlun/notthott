package search

import (
	"context"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// prodEntityKinds is the distinct set of kind values measured in production
// public.entities and public.statements on 2026-12-27 (28 kinds).
var prodEntityKinds = []string{
	"creature_family",
	"dungeon",
	"faction",
	"holiday",
	"item",
	"item_detail",
	"item_set",
	"item_source",
	"mount",
	"npc",
	"npc_rare",
	"npc_spawn",
	"object",
	"object_spawn",
	"quest",
	"quest_relation",
	"race",
	"reputation",
	"spell",
	"talent",
	"talent_tab",
	"taxi_node",
	"taxi_path",
	"title",
	"trainer_service",
	"vendor",
	"zone",
	"zone_level",
}

func TestSearchKindBadgeLabelKnownKinds(t *testing.T) {
	known := append([]string{}, prodEntityKinds...)
	known = append(known, oracle2.KindOrder...)
	for k := range searchKindLabels {
		known = append(known, k)
	}
	for _, k := range known {
		got := searchKindBadgeLabel(k)
		if got == "" {
			t.Errorf("searchKindBadgeLabel(%q) is empty", k)
			continue
		}
		if strings.Contains(got, "_") {
			t.Errorf("searchKindBadgeLabel(%q) = %q contains underscore", k, got)
		}
		if got == k {
			t.Errorf("searchKindBadgeLabel(%q) returned raw kind key", k)
		}
		first, _ := utf8.DecodeRuneInString(got)
		if unicode.IsLower(first) {
			t.Errorf("searchKindBadgeLabel(%q) = %q starts with lowercase letter", k, got)
		}
	}

	expected := map[string]string{
		"item":            "Item",
		"item_set":        "Item set",
		"talent_tab":      "Talent tab",
		"creature_family": "Creature family",
		"npc_rare":        "Rare NPC",
		"mount":           "Mount",
		"race":            "Race",
		"title":           "Title",
		"taxi_path":       "Flight path",
		"taxi_node":       "Flight point",
		"spell":           "Spell",
	}
	for k, want := range expected {
		if got := searchKindBadgeLabel(k); got != want {
			t.Errorf("searchKindBadgeLabel(%q) = %q, want %q", k, got, want)
		}
	}
}

func TestSearchKindBadgeLabelFallback(t *testing.T) {
	cases := map[string]string{
		"some_new_kind":    "Some New Kind",
		"item_source":      "Item source",
		"brand_new_thing":  "Brand New Thing",
		"already_spaced_x": "Already Spaced X",
	}
	for k, want := range cases {
		got := searchKindBadgeLabel(k)
		if strings.Contains(got, "_") || got == "" {
			t.Errorf("fallback searchKindBadgeLabel(%q) = %q invalid", k, got)
		}
		if _, ok := searchKindBadgeLabels[k]; !ok && got != want {
			t.Errorf("fallback searchKindBadgeLabel(%q) = %q, want %q", k, got, want)
		}
	}
	if got := searchKindBadgeLabel("___"); strings.Contains(got, "_") || got == "" {
		t.Errorf("searchKindBadgeLabel(\"___\") = %q invalid", got)
	}
}

func TestSearchKindBadgePageRender(t *testing.T) {
	vm := SearchViewModel{
		Query:     "frostbolt",
		LiveKinds: []string{"talent_tab", "item", "taxi_node"},
		Hits: []oracle2.SearchHit{
			{Kind: "talent_tab", ID: "1", Name: "Frost Talents", Href: ""},
			{Kind: "item", ID: "19019", Name: "Thunderfury", Href: "/items/19019"},
			{Kind: "some_new_kind", ID: "9", Name: "Unknown Thing"},
		},
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(renderHTML(t, vm)))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	var badges []string
	doc.Find("td").Each(func(_ int, td *goquery.Selection) {
		if td.Find("span.badge-ghost").Length() > 0 {
			badges = append(badges, strings.TrimSpace(td.Text()))
		}
	})
	wantBadges := []string{"Talent tab", "Item", "Some New Kind"}
	if strings.Join(badges, "|") != strings.Join(wantBadges, "|") {
		t.Fatalf("badge labels = %v, want %v", badges, wantBadges)
	}

	opt := doc.Find(`select[name="kind"] option[value="talent_tab"]`)
	if opt.Length() != 1 {
		t.Fatalf("expected <option value=\"talent_tab\"> to remain raw machine key, found %d", opt.Length())
	}
	if opt.First().Text() != searchKindLabel("talent_tab") {
		t.Fatalf("option visible text = %q, want searchKindLabel(%q)", opt.First().Text(), "talent_tab")
	}
}

func renderHTML(t *testing.T, vm SearchViewModel) string {
	t.Helper()
	var buf strings.Builder
	if err := SearchPage(render.PageMeta{Title: "Search"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render SearchPage: %v", err)
	}
	return buf.String()
}
