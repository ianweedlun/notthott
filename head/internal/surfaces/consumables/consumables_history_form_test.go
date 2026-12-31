package consumables

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestBrowseFilterHistorySyncScriptOnlyInFullPage(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	get := func(target string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	const marker = "/* filter-history-sync */"

	// Full page: inline history-sync script appears exactly once; form and
	// #bf-clear-slot placement/count stay unchanged.
	rec := get("/consumables", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, marker); got != 1 {
		t.Errorf("full page %q count = %d, want 1", marker, got)
	}
	doc := semtest.ParseHTML(t, body)
	if got := doc.Find("form.bfilters").Length(); got != 1 {
		t.Errorf("full page form.bfilters count = %d, want 1", got)
	}
	if got := doc.Find("#bf-clear-slot").Length(); got != 1 {
		t.Errorf("full page #bf-clear-slot count = %d, want 1", got)
	}
	if got := doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`).Length(); got != 0 {
		t.Errorf("full page OOB slot count = %d, want 0", got)
	}

	// HX fragment: results wrapper and OOB slot unchanged, script never shipped
	// in fragments so swaps cannot duplicate it.
	rec = get("/consumables?q=zz", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("HX GET /consumables?q=zz status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	if got := strings.Count(body, marker); got != 0 {
		t.Errorf("HX fragment %q count = %d, want 0", marker, got)
	}
	doc = semtest.ParseHTML(t, body)
	if got := doc.Find("#browse-results").Length(); got != 1 {
		t.Errorf("HX fragment #browse-results count = %d, want 1", got)
	}
	if got := doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`).Length(); got != 1 {
		t.Errorf("HX fragment OOB slot count = %d, want 1", got)
	}
}
