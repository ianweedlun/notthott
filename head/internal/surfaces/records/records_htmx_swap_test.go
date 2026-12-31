package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseHtmxSwapOuterHTMLAndFragment pins the browse filter contract:
// every rendered element targeting #browse-results must swap outerHTML (the
// HX-Request response is the outer <div id="browse-results"> fragment, so an
// innerHTML default nests duplicate ids after a filter submit), and the
// HX-Request response still carries exactly one #browse-results outer div.
func TestBrowseHtmxSwapOuterHTMLAndFragment(t *testing.T) {
	router := newOfflineRouter()
	for _, path := range []string{"/items", "/spells", "/quests", "/npcs", "/objects"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		assertAllBrowseTargetsOuterHTML(t, path, doc)

		hxReq := httptest.NewRequest(http.MethodGet, path+"?q=a", nil)
		hxReq.Header.Set("HX-Request", "true")
		hxRec := httptest.NewRecorder()
		router.ServeHTTP(hxRec, hxReq)
		if hxRec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", path, hxRec.Code)
		}
		body := hxRec.Body.String()
		if strings.Contains(body, "<html") || strings.Contains(body, "<!DOCTYPE") {
			t.Errorf("HX GET %s rendered the full shell", path)
		}
		if !strings.Contains(body, `id="browse-results"`) {
			t.Errorf("HX GET %s missing outer id=\"browse-results\" fragment", path)
		}
		if n := strings.Count(body, `id="browse-results"`); n != 1 {
			t.Errorf("HX GET %s #browse-results count = %d, want 1", path, n)
		}
	}
}

func assertAllBrowseTargetsOuterHTML(t *testing.T, path string, doc *goquery.Document) {
	t.Helper()
	targets := doc.Find(`[hx-target]`)
	if targets.Length() == 0 {
		t.Errorf("GET %s rendered no [hx-target] element", path)
		return
	}
	targets.Each(func(_ int, s *goquery.Selection) {
		target, _ := s.Attr("hx-target")
		if target != "#browse-results" {
			t.Errorf("GET %s unexpected hx-target %q", path, target)
			return
		}
		if swap, _ := s.Attr("hx-swap"); swap != "outerHTML" {
			t.Errorf("GET %s [hx-target=\"#browse-results\"] element hx-swap = %q, want outerHTML", path, swap)
		}
	})
}
