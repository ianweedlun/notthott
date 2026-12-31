package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowsePageTooltipsScriptShellOnly pins that the full browse shell loads
// /embed/tooltips.js exactly once (defer) so browse-row data-notthott hooks
// work, while HX-Request partials never re-emit the script (the shell script
// delegates on document, so swapped rows need no second copy).
func TestBrowsePageTooltipsScriptShellOnly(t *testing.T) {
	router := newOfflineRouter()
	get := func(target string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range []struct {
		path         string
		rowHref      string
		rowSpec      string
	}{
		{"/items", "/items/10057", "item:10057"},
		{"/quests", "/quests/10057", "quest:10057"},
	} {
		rec := get(tc.path, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		scripts := doc.Find(`script[src="/embed/tooltips.js"]`)
		if scripts.Length() != 1 {
			t.Errorf("GET %s script[src=/embed/tooltips.js] count = %d, want 1", tc.path, scripts.Length())
		} else if _, hasDefer := scripts.First().Attr("defer"); !hasDefer {
			t.Errorf("GET %s /embed/tooltips.js script missing defer attribute", tc.path)
		}
		// Script must live outside the htmx-swapped #browse-results container.
		if doc.Find(`#browse-results script[src="/embed/tooltips.js"]`).Length() != 0 {
			t.Errorf("GET %s tooltips.js script must be outside #browse-results", tc.path)
		}
		if got := doc.Find(`a[href="` + tc.rowHref + `"][data-notthott="` + tc.rowSpec + `"]`).Length(); got != 1 {
			t.Errorf("GET %s browse row a[href=%q][data-notthott=%q] count = %d, want 1", tc.path, tc.rowHref, tc.rowSpec, got)
		}
	}

	// HX partial: never re-emit the script tag.
	for _, path := range []string{"/items", "/quests"} {
		rec := get(path+"?q=sword", true)
		if rec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", path, rec.Code)
		}
		body := rec.Body.String()
		if n := strings.Count(body, `src="/embed/tooltips.js"`); n != 0 {
			t.Errorf("HX GET %s tooltips.js script count = %d, want 0", path, n)
		}
		doc := semtest.ParseHTML(t, body)
		if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 0 {
			t.Errorf("HX GET %s parsed tooltips.js script count = %d, want 0", path, got)
		}
		if got := doc.Find("#browse-results").Length(); got != 1 {
			t.Errorf("HX GET %s #browse-results count = %d, want 1", path, got)
		}
	}
}
