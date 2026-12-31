package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestBrowseFilterHistorySyncFullPageOnly(t *testing.T) {
	router := newItemsetsTestRouter(itemsetsSampleQuerier())
	get := func(target string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Full page: marker and filter form render exactly once.
	rec := get("/item-sets", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets status = %d, want 200", rec.Code)
	}
	full := rec.Body.String()
	if got := strings.Count(full, "/* filter-history-sync */"); got != 1 {
		t.Errorf("full page filter-history-sync marker count = %d, want 1", got)
	}
	doc := semtest.ParseHTML(t, full)
	if got := doc.Find("form.bfilters").Length(); got != 1 {
		t.Errorf("full page form.bfilters count = %d, want 1", got)
	}
	if got := doc.Find("#bf-clear-slot").Length(); got != 1 {
		t.Errorf("full page #bf-clear-slot count = %d, want 1", got)
	}

	// HX fragment: results and OOB clear slot only, no inline history script.
	rec = get("/item-sets?q=a", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets?q=a HX status = %d, want 200", rec.Code)
	}
	frag := rec.Body.String()
	doc = semtest.ParseHTML(t, frag)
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
