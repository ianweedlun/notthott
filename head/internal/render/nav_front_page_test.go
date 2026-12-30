package render

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestNavNoDuplicateDestinations pins dwight F5: "What's new" used to appear
// twice (top bar plain link + Database menu) and "Factions"/"Reputation" both
// linked /reputation. Every nav destination must appear exactly once in the
// rendered shell nav.
func TestNavNoDuplicateDestinations(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := Shell(PageMeta{Title: "Test", Build: "1.60.1.71619"}).Render(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	nav := doc.Find("nav")
	for _, href := range []string{"/whats-new", "/reputation", "/vendors"} {
		// Each destination appears exactly once in the desktop nav links and
		// exactly once in the mobile Menu drawer (responsive duplicate, never a
		// duplicate inside either menu).
		if got := nav.Find(`.nav-bar-links a[href="` + href + `"]`).Length(); got != 1 {
			t.Errorf("desktop nav links to %q %d times, want exactly 1", href, got)
		}
		if got := nav.Find(`.nav-menu-details a[href="` + href + `"]`).Length(); got != 1 {
			t.Errorf("mobile nav menu links to %q %d times, want exactly 1", href, got)
		}
		if got := nav.Find(`a[href="` + href + `"]`).Length(); got != 2 {
			t.Errorf("nav links to %q %d times, want exactly 2 (desktop + mobile menu)", href, got)
		}
	}
	// The dropped duplicate "Factions" label must not survive anywhere.
	if nav.Find("a").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "Factions"
	}).Length() != 0 {
		t.Errorf(`nav still carries a "Factions" entry duplicating /reputation`)
	}
}

// TestVendorsCardIsSampledBrowsedKind pins dwight F1: the Vendors home card
// must not claim the 68-row community sample (world:eglink) as a category
// total. Like every other sampled surface it shows Browse, i.e. no CountKind.
func TestVendorsCardIsSampledBrowsedKind(t *testing.T) {
	for _, g := range DatabaseGroups() {
		for _, l := range g.Links {
			if l.Label == "Vendors" {
				if l.CountKind != "" {
					t.Errorf("Vendors link CountKind=%q, want \"\" (sampled surface shows Browse)", l.CountKind)
				}
				return
			}
		}
	}
	t.Fatal("no Vendors link found in DatabaseGroups")
}
