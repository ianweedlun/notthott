package coverage_test

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestCoveragePlainWordingAndMobileMatrix pins Dwight's fresh-eyes findings
// P0-10 / P1-16 / P2 on /coverage:
//   - plain-English lead, no "held" / "statement store" / "n/a · held" /
//     "Machine form" / "Kind × surface" outside <details>
//   - KPI tiles Working/Missing/Planned/Not applicable, matrix cells read
//     working/missing/planned/not applicable while data-state keeps the raw
//     held_pending_slice disposition
//   - human row names with raw data-kind slugs retained; all 8 tables kept
//   - visible word count outside <details> <= 550
//   - matrix media columns hidden below 640px via component CSS (cells in DOM)
func TestCoveragePlainWordingAndMobileMatrix(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	doc := semtest.ParseHTML(t, body)

	visDoc := semtest.ParseHTML(t, body)
	visDoc.Find("script, style, noscript, template, details, svg").Remove()
	vis := visDoc.Find("main").Text()

	for _, banned := range []string{"held", "statement store", "n/a · held", "Machine form", "Kind × surface"} {
		if strings.Contains(strings.ToLower(vis), strings.ToLower(banned)) {
			t.Errorf("visible /coverage text outside <details> contains %q: %q", banned, vis)
		}
	}
	for _, want := range []string{
		"What works on this site right now — and what's still missing",
		"Feature availability by type",
		"Working",
		"Missing",
		"Planned",
		"Not applicable",
	} {
		if !strings.Contains(vis, want) {
			t.Errorf("visible /coverage text missing %q", want)
		}
	}
	if words := len(strings.Fields(vis)); words > 550 {
		t.Errorf("visible /coverage word count = %d, want <= 550", words)
	}

	// Human row names, raw slug kept in data-kind.
	for kind, label := range map[string]string{"item_set": "Item sets", "faction": "Factions", "item": "Items"} {
		th := doc.Find("main tr[data-kind='" + kind + "'] th").First()
		if got := strings.TrimSpace(th.Text()); got != label {
			t.Errorf("matrix row %s label = %q, want %q", kind, got, label)
		}
	}
	if n := doc.Find("main table.cov-table tr[data-kind]").Length(); n != 10 {
		t.Errorf("matrix rows = %d, want 10", n)
	}

	// Raw held code stays in data-state; player-facing cell word is "planned".
	heldCell := doc.Find("main td[data-cell='object.media_model']")
	if heldCell.Length() != 1 {
		t.Fatal("matrix cell object.media_model missing")
	}
	if got, _ := heldCell.Attr("data-state"); got != "held_pending_slice" {
		t.Errorf("object.media_model data-state = %q, want held_pending_slice", got)
	}
	if got := strings.TrimSpace(heldCell.Find("span.cov-held").Text()); got != "planned" {
		t.Errorf("object.media_model visible label = %q, want planned", got)
	}

	// All 8 tables stay in the HTML; Planned + Missing stay outside <details>.
	if n := doc.Find("main table").Length(); n != 8 {
		t.Errorf("main table count = %d, want 8", n)
	}
	if sec := doc.Find("main section[aria-label='Planned']"); sec.Length() != 1 || sec.ParentsFiltered("details").Length() != 0 {
		t.Errorf("Planned section count=%d insideDetails=%d, want 1 outside details", sec.Length(), sec.ParentsFiltered("details").Length())
	}

	// Calm JSON link replaces the Machine form sentence.
	if link := doc.Find("main a[href='/api/v1/coverage']"); link.Length() != 1 || strings.TrimSpace(link.Text()) != "JSON data" {
		t.Errorf("JSON data link = %d %q", link.Length(), link.Text())
	}

	// Matrix mobile rule hides media columns under 640px, cells remain in DOM.
	if !strings.Contains(body, "@media (max-width: 639px)") {
		t.Error("component <style> missing the <640px media query")
	}
	if !strings.Contains(body, ".cov-table .cov-col-media, .cov-table .cov-col-opt { display: none; }") {
		t.Error("component <style> missing the mobile secondary-column hide rule")
	}
	if n := doc.Find("main table.cov-table td[data-cell]").Length(); n != 100 {
		t.Errorf("matrix data cells in DOM = %d, want 100", n)
	}
	if n := doc.Find("main table.cov-table td.cov-col-media").Length(); n != 40 {
		t.Errorf("media cells carrying cov-col-media = %d, want 40", n)
	}
	if n := doc.Find("main table.cov-table td.cov-col-opt").Length(); n != 30 {
		t.Errorf("secondary cells carrying cov-col-opt = %d, want 30", n)
	}
}
