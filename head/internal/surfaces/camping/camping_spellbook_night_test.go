package camping

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestCampingSpellbookNightSurfaceClean(t *testing.T) {
	SetIconDir("")
	t.Cleanup(func() { SetIconDir("") })

	for _, target := range []string{"/camping", "/camping?profession=Alchemy", "/camping?station=Sewing+Machine"} {
		code, body := serve(t, fixture(), target)
		if code != 200 {
			t.Fatalf("GET %s status = %d, want 200", target, code)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse %s HTML: %v", target, err)
		}
		if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Camping" {
			t.Errorf("%s h1 = %q, want Camping", target, got)
		}
		h1Pos := strings.Index(body, "<h1")
		krowPos := strings.Index(body, `<div class="krow">`)
		if h1Pos < 0 || krowPos <= h1Pos {
			t.Errorf("%s dateline .krow must sit below h1 (h1=%d krow=%d)", target, h1Pos, krowPos)
		}
		if got := doc.Find("p.meta.camp-count").First().Text(); strings.TrimSpace(got) == "" {
			t.Errorf("%s missing .meta count line under h1", target)
		}
		if got := doc.Find("nav.camp-filters.filters").Length(); got != 1 {
			t.Errorf("%s house filter bar nav.camp-filters.filters count = %d, want 1", target, got)
		}
		if got := doc.Find(".camp-section").Length(); got == 0 {
			t.Errorf("%s rendered no .camp-section blocks", target)
		}
		if !strings.Contains(body, "Spellbook Pages (Night) overrides") {
			t.Errorf("%s missing Night CSS override block", target)
		}
		if n := doc.Find("details.prov-drawer, [class~='prov-drawer']").Length(); n != 0 {
			t.Errorf("%s prov-drawer elements = %d, want 0", target, n)
		}

		// Raw source tags remain available in <details> and absent outside them.
		vis, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse %s visible copy: %v", target, err)
		}
		vis.Find("details").Remove()
		outside := vis.Text()
		if strings.Contains(outside, fixtureSource) || strings.Contains(outside, fixtureCommit) {
			t.Errorf("%s raw source tags leaked outside <details>", target)
		}

		// Fragment links resolve and DOM ids are unique.
		ids := map[string]int{}
		doc.Find("body [id]").Each(func(_ int, s *goquery.Selection) {
			id, _ := s.Attr("id")
			ids[id]++
		})
		for id, n := range ids {
			if n != 1 {
				t.Errorf("%s duplicate id %q (%d occurrences)", target, id, n)
			}
		}
		fragCount := 0
		doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
			href, _ := s.Attr("href")
			fragCount++
			if len(href) <= 1 {
				t.Errorf("%s empty href=# link", target)
				return
			}
			frag := strings.TrimPrefix(href, "#")
			if doc.Find(`[id="`+frag+`"]`).Length() == 0 {
				t.Errorf("%s fragment href %q has no matching id", target, href)
			}
		})
		if fragCount == 0 {
			t.Errorf("%s expected shell skip-link fragment href", target)
		}
	}
}
