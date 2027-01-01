package embed

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestEmbedNineKinds(t *testing.T) {
	want := map[string]string{
		"item": "items", "spell": "spells", "quest": "quests", "npc": "npcs", "object": "objects",
		"item-set": "item-sets", "dungeon": "dungeons", "zone": "zones", "faction": "factions",
		"mount": "mounts", "title": "titles",
	}
	router := newEmbedRouter(t)
	script := get(t, router, http.MethodGet, "/embed/tooltips.js").Body.String()
	kinds := regexp.MustCompile(`var KINDS = \{([^}]+)\}`).FindStringSubmatch(script)
	if len(kinds) != 2 {
		t.Fatal("served script has no KINDS table")
	}
	entries := regexp.MustCompile(`'?([a-z-]+)'?: '([a-z-]+)'`).FindAllStringSubmatch(kinds[1], -1)
	got := map[string]string{}
	for _, entry := range entries {
		got[entry[1]] = entry[2]
	}
	if len(entries) != 11 || len(got) != 11 || len(entries) != len(want) || len(got) != len(want) {
		t.Errorf("served KINDS = %v; want exactly eleven entries", got)
	}
	for kind, plural := range want {
		if got[kind] != plural {
			t.Errorf("served KINDS[%q] = %q; want %q", kind, got[kind], plural)
		}
	}
	if len(embedKinds) != 11 || len(embedKinds) != len(want) {
		t.Errorf("view-model rows = %d; want 11", len(embedKinds))
	}
	for _, row := range embedKinds {
		if !regexp.MustCompile(`^[0-9]+$`).MatchString(row.ExampleID) || want[row.Kind] != row.Plural {
			t.Errorf("bad example row: %+v", row)
		}
	}
}

func TestEmbedSnippetAndLiveExamples(t *testing.T) {
	rec := get(t, newEmbedRouter(t), http.MethodGet, "/embed")
	doc := semtest.ParseHTML(t, rec.Body.String())
	snippet := doc.Find("pre code").Text()
	if !strings.Contains(snippet, `src="https://notthott.bot/embed/tooltips.js"`) || strings.Contains(rec.Body.String(), "notthott.example") {
		t.Errorf("snippet does not use the public origin: %s", snippet)
	}
	for _, example := range []string{"item-set:1", "dungeon:36", "zone:145", "faction:1"} {
		if doc.Find(`a[data-notthott="`+example+`"]`).Length() != 1 {
			t.Errorf("missing live demo for %q", example)
		}
	}
}
