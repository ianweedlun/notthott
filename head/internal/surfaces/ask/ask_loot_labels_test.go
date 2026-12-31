package ask

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestLootSourceEntryLabel(t *testing.T) {
	cases := []struct {
		name         string
		sourceOrigin string
		inDrop       bool
		designed     bool
		want         string
	}{
		{"in drop and designed flags", "dropped_by+designed", true, true, "Drop table + designed"},
		{"in drop only flags", "dropped_by", true, false, "Drop table"},
		{"combined origin fallback", "dropped_by+designed", false, false, "Drop table + designed"},
		{"dropped_by origin fallback", "dropped_by", false, false, "Drop table"},
		{"designed origin", "designed", false, true, "Game data"},
		{"designed origin no flag", "designed", false, false, "Game data"},
		{"recorded origin", "recorded", false, false, "Player sample"},
		{"empty origin", "", false, false, "Game data"},
		{"empty origin designed", "", false, true, "Game data"},
		{"underscore tag humanized", "recorded_base_sources", false, false, "Recorded Base Sources"},
		{"layer-prefixed tag humanized", "annot:whatitdrops", false, false, "Whatitdrops"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lootSourceEntryLabel(tc.sourceOrigin, tc.inDrop, tc.designed)
			if got != tc.want {
				t.Fatalf("lootSourceEntryLabel(%q,%v,%v) = %q, want %q", tc.sourceOrigin, tc.inDrop, tc.designed, got, tc.want)
			}
			if strings.Contains(got, "_") || strings.Contains(got, "annot:") || strings.Contains(got, "world:") {
				t.Fatalf("label %q leaks a raw internal tag", got)
			}
		})
	}
}

func stripDetailsBlocks(html string) string {
	// No nested <details> in this fragment; repeatedly remove non-greedy blocks.
	re := regexp.MustCompile(`(?s)<details[^>]*>.*?</details>`)
	return re.ReplaceAllString(html, "")
}

func visibleText(html string) string {
	text := regexp.MustCompile(`<[^>]+>`).Split(html, -1)
	return strings.Join(strings.Fields(strings.Join(text, " ")), " ")
}

func TestNPCLootLabelsRenderCleanOutsideDetails(t *testing.T) {
	v := &askengine.ViewPayload{
		Kind: "npc_drops", Mode: "npc_drops", Cap: 200,
		Rows: []map[string]any{
			{
				"item_id": int64(117), "name": "Melon Juice", "href": "/items/117",
				"in_dropped_by": true, "designed": true,
				"source_origin": "dropped_by+designed", "rate": "100%",
				"provenance": "annot:whatitdrops (1.60.1.71619)",
			},
			{
				"item_id": int64(2564), "name": "Pattern: Heavy Scorpid Belt", "href": "/items/2564",
				"in_dropped_by": true, "designed": false,
				"source_origin": "dropped_by", "rate": "12.5%",
				"provenance": "annot:whatitdrops (1.60.1.71619)",
			},
			{
				"item_id": int64(13), "name": "Designed Only Item", "href": "/items/13",
				"in_dropped_by": false, "designed": true,
				"source_origin": "designed", "rate": "not recorded",
				"provenance": "world:polestar (1.60.1.71619)",
			},
			{
				"item_id": int64(14), "name": "Recorded Only Item", "href": "/items/14",
				"in_dropped_by": false, "designed": false,
				"source_origin": "recorded", "rate": "3%",
				"provenance": "world:eglink (1.60.1.71619)",
			},
			{
				"item_id": int64(15), "name": "Plain Item", "href": "/items/15",
				"in_dropped_by": false, "designed": false,
				"source_origin": "", "rate": "",
				"provenance": "annot:dondata-quest-rates (1.60.1.71619)",
			},
		},
		Provenance: []string{"annot:whatitdrops (1.60.1.71619)"},
	}

	// Data projection: visible headers keep Item/Source entries/Rate; the raw
	// Source column is separated into the provenance drawer verbatim.
	tv := expandTableData(v)
	if got := strings.Join(tv.Headers, "|"); got != "Item|Source entries|Rate" {
		t.Fatalf("visible headers = %v, want [Item Source entries Rate]", tv.Headers)
	}
	if len(tv.ProvHeaders) != 1 || tv.ProvHeaders[0] != "Source" || len(tv.Rows) != 5 || len(tv.ProvRows) != 5 {
		t.Fatalf("provenance separation mismatch headers=%v prov=%v rows=%d provRows=%d", tv.Headers, tv.ProvHeaders, len(tv.Rows), len(tv.ProvRows))
	}
	wantLabels := []string{"Drop table + designed", "Drop table", "Game data", "Player sample", "Game data"}
	for i, want := range wantLabels {
		if got := tv.Rows[i][1].Text; got != want {
			t.Errorf("row %d source-entry label = %q, want %q", i, got, want)
		}
	}
	if tv.ProvRows[0][0].Text != "annot:whatitdrops (1.60.1.71619)" {
		t.Errorf("provenance must stay verbatim inside drawer, got %q", tv.ProvRows[0][0].Text)
	}

	html := renderAskView(v)
	if html == "" {
		t.Fatal("renderAskView returned empty for npc_drops")
	}
	outside := stripDetailsBlocks(html)
	vis := visibleText(outside)
	for _, bad := range []string{"dropped_by", "annot:whatitdrops", "annot:", "world:polestar", "world:eglink", "source_origin"} {
		if strings.Contains(vis, bad) {
			t.Errorf("visible text outside <details> leaks %q: %s", bad, vis)
		}
		if strings.Contains(outside, bad) {
			// hrefs/names in fixtures contain none of these; any raw occurrence
			// outside details in markup text nodes would already fail the
			// visible-text check, but tag-level leaks count too.
			t.Errorf("markup outside <details> contains %q: %s", bad, outside)
		}
	}
	for _, want := range []string{"Drop table + designed", "Drop table", "Game data", "Player sample", "100%", "12.5%", "Melon Juice", "Item", "Source entries", "Rate"} {
		if !strings.Contains(vis, want) {
			t.Errorf("visible text missing %q: %s", want, vis)
		}
	}
	// Raw provenance stays verbatim inside the closed drawer.
	if !strings.Contains(html, "annot:whatitdrops (1.60.1.71619)") {
		t.Errorf("raw provenance missing from drawer: %s", html)
	}
	if idx := strings.Index(html, "<details"); idx < 0 || !strings.Contains(html[idx:], "annot:whatitdrops") {
		t.Errorf("raw provenance not inside <details>: %s", html)
	}
	if strings.Contains(html, `href="#"`) {
		t.Errorf("rendered html contains href=\"#\": %s", html)
	}
}
