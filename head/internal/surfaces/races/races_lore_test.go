package races

import (
	"strings"
	"testing"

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
	if !strings.Contains(lore.Text(), "client:ChrRaces.lore_description") && !strings.Contains(body, "client:ChrRaces.lore_description") {
		t.Errorf("lore provenance source missing")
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
	for _, banned := range []string{"1.60.", "annot:", "world:", "Data from"} {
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
