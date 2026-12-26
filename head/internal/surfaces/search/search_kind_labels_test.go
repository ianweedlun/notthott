package search

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/render"
)

func TestSearchKindLabelKnownDistinct(t *testing.T) {
	if len(searchKindLabels) == 0 {
		t.Fatal("searchKindLabels is empty")
	}
	seen := make(map[string]string, len(searchKindLabels))
	for k := range searchKindLabels {
		got := searchKindLabel(k)
		if got == "" {
			t.Fatalf("empty label for kind %q", k)
		}
		if prev, dup := seen[got]; dup {
			t.Fatalf("duplicate label %q for kinds %q and %q", got, prev, k)
		}
		seen[got] = k
	}
	if searchKindLabel("item") != "Items" {
		t.Fatalf("item label = %q, want Items", searchKindLabel("item"))
	}
	if searchKindLabel("item_detail") == searchKindLabel("item") {
		t.Fatal("item_detail and item must have distinct labels")
	}
}

func TestSearchKindLabelFallback(t *testing.T) {
	cases := map[string]string{
		"foo_bar":         "Foo Bar",
		"item_source":     "Item Source",
		"zone_level":      "Zone Level",
		"npc_spawn":       "Npc Spawn",
		"quest_relation":  "Quest Relation",
		"taxi_node":       "Taxi Node",
		"trainer_service": "Trainer Service",
		"reputation":      "Reputation",
	}
	seen := map[string]string{}
	for k, want := range searchKindLabels {
		seen[want] = k
	}
	for k, want := range cases {
		got := searchKindLabel(k)
		if got != want {
			t.Errorf("searchKindLabel(%q) = %q, want %q", k, got, want)
		}
		if strings.Contains(got, "_") {
			t.Errorf("fallback label %q for %q still contains underscore", got, k)
		}
		if prev, dup := seen[got]; dup {
			t.Errorf("fallback label %q for %q collides with %q", got, k, prev)
		}
		seen[got] = k
	}
}

func TestSearchLiveKindsSummary(t *testing.T) {
	got := searchLiveKindsSummary([]string{"item", "npc_rare", "object_spawn"})
	if !strings.Contains(got, "Items") || !strings.Contains(got, "Rare NPC records") {
		t.Fatalf("summary missing expected labels: %q", got)
	}
	for _, tok := range strings.Split(got, ", ") {
		if tok == "item" || tok == "npc_rare" || tok == "object_spawn" {
			t.Fatalf("summary contains raw kind token %q: %q", tok, got)
		}
	}
	if strings.Contains(got, "npc_rare") || strings.Contains(got, "object_spawn") {
		t.Fatalf("summary contains snake_case kinds: %q", got)
	}
}

func TestSearchKindLabelPageRender(t *testing.T) {
	vm := SearchViewModel{
		Query:     "linen",
		LiveKinds: []string{"item", "item_detail", "npc", "npc_rare", "object_spawn", "taxi_path"},
	}
	var buf bytes.Buffer
	if err := SearchPage(render.PageMeta{Title: "Search"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render SearchPage: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<option value="item_detail"`,
		`>Item detail rows</option>`,
		`<option value="npc_rare"`,
		`>Rare NPC records</option>`,
		`value="item_detail"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML missing %q", want)
		}
	}
	for _, bad := range []string{
		`>item_detail</option>`,
		`>npc_rare</option>`,
		`>object_spawn</option>`,
		`>taxi_path</option>`,
	} {
		if strings.Contains(html, bad) {
			t.Errorf("rendered HTML contains raw option label %q", bad)
		}
	}
	start := strings.Index(html, "<header")
	end := strings.Index(html, "</header>")
	if start < 0 || end < start {
		t.Fatal("header block not found in rendered HTML")
	}
	header := html[start:end]
	if strings.Contains(header, "item_detail") || strings.Contains(header, "taxi_path") {
		t.Errorf("header summary contains raw snake_case kind: %s", header)
	}
	if !strings.Contains(header, "Items") || !strings.Contains(header, "Item detail rows") {
		t.Errorf("header summary missing human labels: %s", header)
	}
}
