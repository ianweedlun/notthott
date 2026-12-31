package consumables

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestBrowsePageHubLinksToCampingAndSources(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	for _, want := range []struct {
		href string
		text string
	}{
		{href: "/camping", text: "Camping"},
		{href: "/sources", text: "Sources & provenance"},
	} {
		sel := doc.Find(`a[href="` + want.href + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("hub link %s count = %d, want 1", want.href, sel.Length())
		}
		if got := strings.TrimSpace(sel.Text()); got != want.text {
			t.Errorf("hub link %s text = %q, want %q", want.href, got, want.text)
		}
		if _, ok := sel.Attr("data-notthott"); ok {
			t.Errorf("hub link %s must not carry data-notthott", want.href)
		}
		// Outside details drawers, filter selects/forms, and results table.
		if doc.Find(`details a[href="`+want.href+`"]`).Length() != 0 {
			t.Errorf("hub link %s must not be inside <details>", want.href)
		}
		if doc.Find(`select a[href="`+want.href+`"]`).Length() != 0 {
			t.Errorf("hub link %s must not be inside <select>", want.href)
		}
		if doc.Find(`form a[href="`+want.href+`"]`).Length() != 0 {
			t.Errorf("hub link %s must not be inside the filter form", want.href)
		}
		if doc.Find(`table a[href="`+want.href+`"]`).Length() != 0 {
			t.Errorf("hub link %s must not be inside the results table", want.href)
		}
		sel.Each(func(_ int, s *goquery.Selection) {
			if n := s.ParentsFiltered("details, select, form, table").Length(); n != 0 {
				t.Errorf("hub link %s has %d forbidden ancestors (details/select/form/table)", want.href, n)
			}
		})
	}
}
