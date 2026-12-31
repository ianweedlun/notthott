package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseFilterHistorySyncFullPageOnly pins the records browse history
// restore contract: the inline filter-history-sync script renders exactly once
// on full browse pages (outside the filter form and #browse-results) and never
// in an HX-Request fragment.
func TestBrowseFilterHistorySyncFullPageOnly(t *testing.T) {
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

	// Full pages: marker and filter form render exactly once.
	for _, base := range []string{"/items", "/spells", "/quests", "/npcs", "/objects"} {
		rec := get(base, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", base, rec.Code)
		}
		full := rec.Body.String()
		if got := strings.Count(full, "/* filter-history-sync */"); got != 1 {
			t.Errorf("GET %s full page filter-history-sync marker count = %d, want 1", base, got)
		}
		if !strings.Contains(full, "htmx:restored") {
			t.Errorf("GET %s full page script missing htmx:restored guard", base)
		}
		if !strings.Contains(full, "popstate") {
			t.Errorf("GET %s full page script missing popstate guard", base)
		}
		doc := semtest.ParseHTML(t, full)
		if got := doc.Find("form.bfilters").Length(); got != 1 {
			t.Errorf("GET %s full page form.bfilters count = %d, want 1", base, got)
		}
		if got := doc.Find("#bf-clear-slot").Length(); got != 1 {
			t.Errorf("GET %s full page #bf-clear-slot count = %d, want 1", base, got)
		}
	}

	// HX fragment: results and OOB clear slot only, no inline history script.
	rec := get("/items?q=sword", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /items?q=sword HX status = %d, want 200", rec.Code)
	}
	frag := rec.Body.String()
	doc := semtest.ParseHTML(t, frag)
	if got := doc.Find("#browse-results").Length(); got != 1 {
		t.Errorf("HX fragment #browse-results count = %d, want 1", got)
	}
	if got := doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`).Length(); got != 1 {
		t.Errorf("HX fragment OOB slot count = %d, want 1", got)
	}
	if got := strings.Count(frag, "/* filter-history-sync */"); got != 0 {
		t.Errorf("HX fragment filter-history-sync marker count = %d, want 0", got)
	}
}
