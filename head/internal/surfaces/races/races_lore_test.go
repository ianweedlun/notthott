package races

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// visibleMainTextWithoutDetails returns the /races main text outside closed
// disclosures (used to pin the W2-5 calm-header contract).
func visibleMainTextWithoutDetails(t *testing.T, body string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

// TestBrowseLoreConsolidatedAndCalmHeader pins the W2-5 unfragmented card grid:
// per-card Lore drawers are gone (one consolidated drawer holds every race's
// lore text + provenance), cards are uniform, and the build string stays inside
// <details> only.
func TestBrowseLoreConsolidatedAndCalmHeader(t *testing.T) {
	q := sampleFixtures(t)
	rec, doc := serveTest(t, q, "/races")
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	// No per-card details widgets remain; the cards are uniform blocks.
	if got := doc.Find("article[data-race-card] details").Length(); got != 0 {
		t.Fatalf("details inside race cards = %d, want 0", got)
	}
	if got := doc.Find("article[data-race-card] details.rc-lore").Length(); got != 0 {
		t.Fatalf("per-card rc-lore drawers = %d, want 0", got)
	}

	// One consolidated closed drawer holds every race's lore + provenance.
	lore := doc.Find("details.race-lore")
	if lore.Length() != 1 {
		t.Fatalf("consolidated details.race-lore count = %d, want 1", lore.Length())
	}
	if !strings.Contains(lore.Text(), "Humans are a young race") {
		t.Errorf("consolidated lore drawer missing Human lore text: %q", lore.Text())
	}
	if !strings.Contains(lore.Text(), "No lore text held for this race") {
		t.Errorf("consolidated lore drawer missing explicit-empty lore note for Orc")
	}
	if lore.Find(`[data-race-lore="1"]`).Length() != 1 || lore.Find(`[data-race-lore="2"]`).Length() != 1 {
		t.Errorf("consolidated lore drawer missing per-race blocks")
	}
	if lore.Find(`[data-field="lore_description"]`).Length() != 2 {
		t.Errorf("lore provenance rows = %d, want 2", lore.Find(`[data-field="lore_description"]`).Length())
	}
	if strings.Contains(lore.Text(), "layer:") || strings.Contains(lore.Text(), "source:") || strings.Contains(lore.Text(), "rank:") {
		t.Errorf("lore drawer still renders provenance layer/source/rank labels")
	}

	// Footer page-prov drawer no longer collected from card lore (details <= 7).
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("footer provenance drawer = %d, want 0 (lore provenance lives in the consolidated drawer)", got)
	}
	if got := doc.Find("details").Length(); got > 7 {
		t.Errorf("total <details> elements = %d, want <= 7", got)
	}

	// Build string and caveats stay in raw HTML inside <details>, never visible.
	visible := visibleMainTextWithoutDetails(t, body)
	for _, banned := range []string{"1.60.", "annot:", "world:", "Data from", "%s", "held"} {
		if strings.Contains(visible, banned) {
			t.Errorf("visible main text contains %q", banned)
		}
	}
	if !strings.Contains(body, "1.60.1.71619") {
		t.Error("build string missing from raw HTML")
	}
	if n := len(strings.Fields(visible)); n > 320 {
		t.Errorf("visible words outside details = %d, want <= 320", n)
	}
}

// TestBrowseMatrixPlainCopyAndRelatedLink pins the fresh-eyes P0-10/P1-23 copy
// fixes: no internal "held" vocabulary outside <details>, plain English matrix
// summary + footnote computed from the view model, plain class-filter labels
// with unchanged option values, and the /pets link moved out of the title row.
func TestBrowseMatrixPlainCopyAndRelatedLink(t *testing.T) {
	q := sampleFixtures(t)
	rec, doc := serveTest(t, q, "/races")
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	visible := visibleMainTextWithoutDetails(t, body)
	if strings.Contains(strings.ToLower(visible), "held") {
		t.Errorf("visible main text (outside details) still contains 'held': %q", visible)
	}
	for _, jargon := range []string{"10 races with held rows", "blank = no held row", "48 sub-races without held rows"} {
		if strings.Contains(body, jargon) {
			t.Errorf("old matrix jargon still present: %q", jargon)
		}
	}
	wantSummary := "Shown: 2 races × 9 classes (5 combinations have data)."
	if !strings.Contains(visible, wantSummary) {
		t.Errorf("matrix summary missing %q in visible text: %q", wantSummary, visible)
	}
	if !strings.Contains(visible, "blank = no data recorded") {
		t.Errorf("matrix footnote missing plain blank wording")
	}

	// Class filter select keeps exact option values; labels are plain English.
	sel := doc.Find(`select[name="classes"] option`)
	var vals, labels []string
	sel.Each(func(_ int, s *goquery.Selection) {
		vals = append(vals, s.AttrOr("value", ""))
		labels = append(labels, strings.TrimSpace(s.Text()))
	})
	if strings.Join(vals, "|") != "|held|none" {
		t.Errorf("classes option values = %v, want [\"\" \"held\" \"none\"]", vals)
	}
	for _, lbl := range labels {
		if strings.Contains(strings.ToLower(lbl), "held") {
			t.Errorf("classes option label still says held: %q", lbl)
		}
	}
	if strings.Join(labels, "|") != "Any class availability|Has class data (2)|No class data (1)" {
		t.Errorf("classes option labels = %v", labels)
	}

	// /pets link is preserved in the page body but no longer sits in the title row.
	if got := doc.Find(`main a[href="/pets"]`).Length(); got != 1 {
		t.Errorf("/pets link count in <main> = %d, want 1", got)
	}
	if got := doc.Find("main h1").Parent().Find(`a[href="/pets"]`).Length(); got != 0 {
		t.Errorf("/pets link still in the Races title row (%d)", got)
	}
}
