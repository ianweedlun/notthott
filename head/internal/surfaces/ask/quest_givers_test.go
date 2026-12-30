package ask

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

// Synthetic fixture (no committed world-layer text) for mixed-kind givers chips:
// NPC 7724, item 5791, object 19861 render with their own href + resolved name.
func qgAskFixtureStore() w2sStore {
	return w2sStore{byKind: map[string]map[int64]*askengine.RecordData{
		"npc": {
			7724: {Kind: "npc", ID: 7724, Name: "Synthetic Ask Giver", Fields: map[string]any{"name": "Synthetic Ask Giver"}},
		},
		"item": {
			5791: {Kind: "item", ID: 5791, Name: "Synthetic Ask Book", Fields: map[string]any{"name": "Synthetic Ask Book"}},
		},
		"object": {
			19861: {Kind: "object", ID: 19861, Name: "Synthetic Ask Crate", Fields: map[string]any{"name": "Synthetic Ask Crate"}},
		},
		"quest": {
			1100: {Kind: "quest", ID: 1100, Name: "Synthetic Ask Journal", Fields: map[string]any{
				"title":         "Synthetic Ask Journal",
				"givers":        []any{map[string]any{"id": int64(5791), "kind": "item"}},
				"object_givers": map[string]any{"object_ids": []any{int64(19861)}},
			}},
			10: {Kind: "quest", ID: 10, Name: "Synthetic Ask Ten", Fields: map[string]any{
				"title":  "Synthetic Ask Ten",
				"givers": []any{map[string]any{"id": int64(7724), "kind": "npc"}},
			}},
		},
	}}
}

func TestAskQuestGiversMixedKindLinkChips(t *testing.T) {
	st := qgAskFixtureStore()
	html := w2sGetHTML(t, st, "who+gives+quest+1100%3F", false)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		href string
		text string
		attr string
	}{
		{href: "/items/5791", text: "[Synthetic Ask Book]", attr: "item:5791"},
		{href: "/objects/19861", text: "[Synthetic Ask Crate]", attr: "object:19861"},
	}
	for _, w := range want {
		sel := `a[href="` + w.href + `"][data-notthott="` + w.attr + `"]`
		found := doc.Find(sel)
		if found.Length() == 0 || strings.TrimSpace(found.First().Text()) != w.text {
			t.Errorf("missing %s chip %q (got len=%d text=%q)", w.href, w.text, found.Length(), found.First().Text())
		}
	}
	if strings.Contains(html, "wowhead") {
		t.Errorf("Ask HTML must never contain wowhead")
	}
	// Visible (outside details) view has no raw JSON braces for givers and no
	// helper total rows leaked into the primary fact list.
	vis := doc.Clone()
	vis.Find("details").Remove()
	visText := vis.Text()
	if strings.Contains(visText, `{"id"`) || strings.Contains(visText, `"kind":`) {
		t.Errorf("visible Ask HTML leaked raw givers JSON: %q", visText)
	}
	for _, bad := range []string{"giver_total", "Giver total", "Giver item total", "Giver object total"} {
		if strings.Contains(visText, bad) {
			t.Errorf("visible Ask HTML leaked helper total %q", bad)
		}
	}
	det := doc.Find("details").Text()
	if !strings.Contains(det, "giver_total") && !strings.Contains(det, "Giver total") {
		t.Errorf("provenance drawer missing helper giver_total row")
	}

	// NPC giver renders /npcs/7724 with the resolved name.
	npcDoc, err := goquery.NewDocumentFromReader(strings.NewReader(w2sGetHTML(t, st, "who+gives+quest+10%3F", false)))
	if err != nil {
		t.Fatal(err)
	}
	np := npcDoc.Find(`a[href="/npcs/7724"][data-notthott="npc:7724"]`)
	if np.Length() == 0 || strings.TrimSpace(np.First().Text()) != "[Synthetic Ask Giver]" {
		t.Errorf("missing /npcs/7724 [Synthetic Ask Giver] chip: len=%d text=%q", np.Length(), np.First().Text())
	}
}

func TestAskQuestGiversFinishersBranchUnchanged(t *testing.T) {
	st := qgAskFixtureStore()
	html := w2sGetHTML(t, st, "who+do+I+turn+in+quest+5+to%3F", false)
	if strings.Contains(html, `/items/5791`) || strings.Contains(html, `/objects/19861`) {
		t.Errorf("finishers branch leaked givers links")
	}
}
