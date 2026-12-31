package races

import (
	"strings"
	"testing"
)

// Owner ruling (2026-12-31): /races?classes=none must return the classless
// race cards even without ?all=1. The fixture has 3 races: Human (1) and
// Orc (2) hold class rows; Fel Orc (12) does not.
//
// The races browse surface has no pagination links (every matching card
// renders on one page; the page param is validated only), so preservation
// of classes=none is asserted through the toggle link, the selected
// <option>, and an explicit ?page=1 request.

func TestClassesNoneOwnerRuling(t *testing.T) {
	q := sampleFixtures(t)

	// 1. Bare classes=none (no all param) renders every classless fixture
	// card and zero class-bearing cards, with a consistent caption.
	rec, doc := serveTest(t, q, "/races?classes=none")
	if rec.Code != 200 {
		t.Fatalf("classes=none status = %d, want 200", rec.Code)
	}
	if got := doc.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("classes=none cards = %d, want 1 (only Fel Orc lacks classes)", got)
	}
	if doc.Find(`[data-race-card="12"]`).Length() != 1 {
		t.Fatalf("classes=none must show Fel Orc (12)")
	}
	for _, id := range []string{"1", "2"} {
		if doc.Find(`[data-race-card="`+id+`"]`).Length() != 0 {
			t.Fatalf("classes=none must not show class-bearing race %s", id)
		}
	}
	if doc.Find("[data-race-card]").First().AttrOr("data-has-classes", "") != "false" {
		t.Fatalf("classes=none card data-has-classes = %q, want false", doc.Find("[data-race-card]").First().AttrOr("data-has-classes", ""))
	}
	if doc.Find("[data-empty-results]").Length() != 0 {
		t.Fatalf("classes=none must not render the empty state when classless races match")
	}
	if got := raceCaptionText(doc); !strings.Contains(got, "Showing 1 of 3 race cards — filtered by races without class data") {
		t.Fatalf("classes=none caption = %q, want Showing 1 of 3 ... filtered by races without class data", got)
	}
	if got := doc.Find("[data-race-shown]").AttrOr("data-race-shown", ""); got != "1" {
		t.Fatalf("classes=none data-race-shown = %q, want 1", got)
	}
	// The filter select keeps classes=none selected with the honest count.
	sel := doc.Find(`select[name="classes"] option[value="none"]`)
	if sel.Length() != 1 {
		t.Fatalf("classes=none option count = %d, want 1", sel.Length())
	}
	if _, ok := sel.Attr("selected"); !ok {
		t.Fatalf("classes=none option must be selected on /races?classes=none (body: %s)", sel.Text())
	}
	if got := strings.TrimSpace(sel.Text()); got != "No class data (1)" {
		t.Fatalf("classes=none option label = %q, want %q", got, "No class data (1)")
	}

	// 2. classes=none&all=1 keeps the same classless-only result.
	_, docAll := serveTest(t, q, "/races?classes=none&all=1")
	if got := docAll.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("classes=none&all=1 cards = %d, want 1", got)
	}
	if docAll.Find(`[data-race-card="12"]`).Length() != 1 {
		t.Fatalf("classes=none&all=1 must show Fel Orc (12)")
	}

	// 3. classes=held and the default view stay playable-only.
	_, docHeld := serveTest(t, q, "/races?classes=held")
	if got := docHeld.Find("[data-race-card]").Length(); got != 2 {
		t.Fatalf("classes=held cards = %d, want 2 (Human and Orc)", got)
	}
	if docHeld.Find(`[data-race-card="1"]`).Length() != 1 || docHeld.Find(`[data-race-card="2"]`).Length() != 1 {
		t.Fatalf("classes=held must show Human and Orc only")
	}
	if docHeld.Find(`[data-race-card="12"]`).Length() != 0 {
		t.Fatalf("classes=held must not show Fel Orc")
	}
	_, docDef := serveTest(t, q, "/races")
	if got := docDef.Find("[data-race-card]").Length(); got != 2 {
		t.Fatalf("default cards = %d, want 2 (playable-only default preserved)", got)
	}
	if docDef.Find(`[data-race-card="12"]`).Length() != 0 {
		t.Fatalf("default view must not show Fel Orc")
	}

	// 4. classes=none is preserved by the toggle link in both directions,
	// and an explicit page param does not drop the opt-in.
	toggle, _ := doc.Find("a[data-races-toggle]").Attr("href")
	if !strings.Contains(toggle, "classes=none") || !strings.Contains(toggle, "all=1") {
		t.Fatalf("classes=none toggle href = %q, want classes=none and all=1 preserved", toggle)
	}
	toggleAll, _ := docAll.Find("a[data-races-toggle]").Attr("href")
	if !strings.Contains(toggleAll, "classes=none") || strings.Contains(toggleAll, "all=1") {
		t.Fatalf("classes=none&all=1 toggle href = %q, want classes=none preserved and all dropped", toggleAll)
	}
	recPage, docPage := serveTest(t, q, "/races?classes=none&page=1")
	if recPage.Code != 200 {
		t.Fatalf("classes=none&page=1 status = %d, want 200", recPage.Code)
	}
	if got := docPage.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("classes=none&page=1 cards = %d, want 1 (Fel Orc)", got)
	}
}
