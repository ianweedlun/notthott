package dungeons

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseFilterHistorySyncFullPageOnly pins that the inline
// /* filter-history-sync */ script renders exactly once on the full /dungeons
// page and never inside the HX partial swapped into #browse-results.
func TestBrowseFilterHistorySyncFullPageOnly(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.DungeonBrowseRow{
			{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)},
		},
		total: 1,
		types: []string{"dungeon", "raid"},
	}
	do := func(target string, hx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s (hx=%v) status = %d, want 200", target, hx, rec.Code)
		}
		return rec
	}

	// Full page: marker and filter form render exactly once.
	full := do("/dungeons", false).Body.String()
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
	frag := do("/dungeons?q=dead", true).Body.String()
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
