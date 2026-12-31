package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseClearFiltersOOBContract pins the records browse Clear-filters
// htmx contract: the form always carries a stable #bf-clear-slot wrapper whose
// link content is empty when no filters are active and present when filtered,
// and every HX-Request partial carries an out-of-band carrier for that slot so
// a filter submit refreshes the form action without a full page reload.
func TestBrowseClearFiltersOOBContract(t *testing.T) {
	router := newOfflineRouter()
	for _, tc := range []struct {
		base  string
		query string
	}{
		{base: "/items", query: "q=sword"},
		{base: "/npcs", query: "q=sword"},
	} {
		// Unfiltered full page: slot exists in the form, no Clear link.
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.base, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.base, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find("form.bfilters #bf-clear-slot").Length() != 1 {
			t.Errorf("GET %s form.bfilters missing stable #bf-clear-slot wrapper", tc.base)
		}
		if n := doc.Find("form.bfilters a.bf-clear").Length(); n != 0 {
			t.Errorf("GET %s unfiltered form.bfilters a.bf-clear count = %d, want 0", tc.base, n)
		}
		if n := doc.Find("#bf-clear-slot").Length(); n != 1 {
			t.Errorf("GET %s full page #bf-clear-slot count = %d, want 1", tc.base, n)
		}

		// Filtered full page: Clear link lives inside the slot in the form.
		filtered := tc.base + "?" + tc.query
		frec := httptest.NewRecorder()
		router.ServeHTTP(frec, httptest.NewRequest(http.MethodGet, filtered, nil))
		if frec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", filtered, frec.Code)
		}
		fdoc := semtest.ParseHTML(t, frec.Body.String())
		link := fdoc.Find("form.bfilters #bf-clear-slot a.bf-clear")
		if link.Length() != 1 {
			t.Fatalf("GET %s form.bfilters #bf-clear-slot a.bf-clear count = %d, want 1", filtered, link.Length())
		}
		if href, _ := link.Attr("href"); href != tc.base {
			t.Errorf("GET %s Clear filters href = %q, want %q", filtered, href, tc.base)
		}
		if got := strings.TrimSpace(link.Text()); got != "Clear filters" {
			t.Errorf("GET %s Clear filters text = %q", filtered, got)
		}
		if n := fdoc.Find("#bf-clear-slot").Length(); n != 1 {
			t.Errorf("GET %s full page #bf-clear-slot count = %d, want 1", filtered, n)
		}

		// Filtered HX fragment: OOB carrier fills the slot with the Clear link.
		hxReq := httptest.NewRequest(http.MethodGet, filtered, nil)
		hxReq.Header.Set("HX-Request", "true")
		hxRec := httptest.NewRecorder()
		router.ServeHTTP(hxRec, hxReq)
		if hxRec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", filtered, hxRec.Code)
		}
		hxBody := hxRec.Body.String()
		if strings.Contains(hxBody, "<!DOCTYPE") || strings.Contains(hxBody, "<html") {
			t.Errorf("HX GET %s rendered the full shell", filtered)
		}
		if n := strings.Count(hxBody, `id="browse-results"`); n != 1 {
			t.Errorf("HX GET %s #browse-results count = %d, want 1", filtered, n)
		}
		hxDoc := semtest.ParseHTML(t, hxBody)
		oob := hxDoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
		if oob.Length() != 1 {
			t.Fatalf("HX GET %s OOB #bf-clear-slot[hx-swap-oob=innerHTML] count = %d, want 1", filtered, oob.Length())
		}
		oobLink := oob.Find("a.bf-clear")
		if oobLink.Length() != 1 {
			t.Fatalf("HX GET %s filtered OOB a.bf-clear count = %d, want 1", filtered, oobLink.Length())
		}
		if href, _ := oobLink.Attr("href"); href != tc.base {
			t.Errorf("HX GET %s OOB Clear filters href = %q, want %q", filtered, href, tc.base)
		}
		if got := strings.TrimSpace(oobLink.Text()); got != "Clear filters" {
			t.Errorf("HX GET %s OOB Clear filters text = %q", filtered, got)
		}

		// Unfiltered HX fragment: still carries the OOB carrier, with no link.
		uhxReq := httptest.NewRequest(http.MethodGet, tc.base, nil)
		uhxReq.Header.Set("HX-Request", "true")
		uhxRec := httptest.NewRecorder()
		router.ServeHTTP(uhxRec, uhxReq)
		if uhxRec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", tc.base, uhxRec.Code)
		}
		uhxDoc := semtest.ParseHTML(t, uhxRec.Body.String())
		if n := strings.Count(uhxRec.Body.String(), `id="browse-results"`); n != 1 {
			t.Errorf("HX GET %s #browse-results count = %d, want 1", tc.base, n)
		}
		uoob := uhxDoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
		if uoob.Length() != 1 {
			t.Fatalf("HX GET %s OOB #bf-clear-slot[hx-swap-oob=innerHTML] count = %d, want 1", tc.base, uoob.Length())
		}
		if n := uoob.Find("a.bf-clear").Length(); n != 0 {
			t.Errorf("HX GET %s unfiltered OOB a.bf-clear count = %d, want 0", tc.base, n)
		}
	}
}
