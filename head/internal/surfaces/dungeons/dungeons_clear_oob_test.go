package dungeons

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseClearFiltersOOBContract pins the /dungeons browse Clear-filters
// htmx contract: the filter form always carries a stable #bf-clear-slot wrapper
// whose link content is empty when no filters are active and present when
// filtered, and every HX-Request partial carries an out-of-band carrier for
// that slot so a filter submit refreshes the form action without a full reload.
func TestBrowseClearFiltersOOBContract(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.DungeonBrowseRow{
			{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)},
			{ID: "531", Name: "Ahn'Qiraj Temple", InstanceType: "raid", EncounterCount: int64Ptr(9)},
		},
		total: 2,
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

	// Unfiltered full page: slot exists in the form, no Clear link.
	rec := do("/dungeons", false)
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find("form.bfilters #bf-clear-slot").Length() != 1 {
		t.Error("GET /dungeons form.bfilters missing stable #bf-clear-slot wrapper")
	}
	if n := doc.Find("form.bfilters a.bf-clear").Length(); n != 0 {
		t.Errorf("GET /dungeons unfiltered form.bfilters a.bf-clear count = %d, want 0", n)
	}
	if n := doc.Find("#bf-clear-slot").Length(); n != 1 {
		t.Errorf("GET /dungeons full page #bf-clear-slot count = %d, want 1", n)
	}

	// Filtered full page: Clear link lives inside the slot in the form.
	frec := do("/dungeons?type=dungeon", false)
	fdoc := semtest.ParseHTML(t, frec.Body.String())
	link := fdoc.Find(`form.bfilters #bf-clear-slot a.bf-clear[href="/dungeons"]`)
	if link.Length() != 1 {
		t.Errorf(`GET /dungeons?type=dungeon form.bfilters a.bf-clear[href="/dungeons"] count = %d, want 1`, link.Length())
	}
	if got := strings.TrimSpace(link.Text()); got != "Clear filters" {
		t.Errorf("GET /dungeons?type=dungeon Clear filters text = %q", got)
	}
	if n := fdoc.Find("#bf-clear-slot").Length(); n != 1 {
		t.Errorf("GET /dungeons?type=dungeon full page #bf-clear-slot count = %d, want 1", n)
	}
	if n := fdoc.Find("form.bfilters a.bf-clear").Length(); n != 1 {
		t.Errorf("GET /dungeons?type=dungeon form.bfilters a.bf-clear count = %d, want 1", n)
	}

	// Filtered HX fragment: OOB carrier fills the slot with the Clear link.
	fhx := do("/dungeons?type=dungeon", true)
	hxBody := fhx.Body.String()
	if strings.Contains(hxBody, "<!DOCTYPE") || strings.Contains(hxBody, "<html") {
		t.Error("HX GET /dungeons?type=dungeon rendered the full shell")
	}
	if n := strings.Count(hxBody, `id="browse-results"`); n != 1 {
		t.Errorf("HX GET /dungeons?type=dungeon #browse-results count = %d, want 1", n)
	}
	hxDoc := semtest.ParseHTML(t, hxBody)
	oob := hxDoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
	if oob.Length() != 1 {
		t.Fatalf(`HX GET /dungeons?type=dungeon OOB #bf-clear-slot[hx-swap-oob="innerHTML"] count = %d, want 1`, oob.Length())
	}
	oobLink := oob.Find(`a.bf-clear[href="/dungeons"]`)
	if oobLink.Length() != 1 {
		t.Fatalf(`HX GET /dungeons?type=dungeon OOB a.bf-clear[href="/dungeons"] count = %d, want 1`, oobLink.Length())
	}
	if got := strings.TrimSpace(oobLink.Text()); got != "Clear filters" {
		t.Errorf("HX GET /dungeons?type=dungeon OOB Clear filters text = %q", got)
	}
	if !strings.Contains(hxBody, `<a class="bf-clear" href="/dungeons">Clear filters</a>`) {
		t.Error("HX GET /dungeons?type=dungeon OOB link markup does not match the full-page link")
	}

	// Unfiltered HX fragment: still carries the OOB carrier, with no link.
	uhx := do("/dungeons", true)
	uhxBody := uhx.Body.String()
	if n := strings.Count(uhxBody, `id="browse-results"`); n != 1 {
		t.Errorf("HX GET /dungeons #browse-results count = %d, want 1", n)
	}
	uhxDoc := semtest.ParseHTML(t, uhxBody)
	uoob := uhxDoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
	if uoob.Length() != 1 {
		t.Fatalf(`HX GET /dungeons OOB #bf-clear-slot[hx-swap-oob="innerHTML"] count = %d, want 1`, uoob.Length())
	}
	if n := uoob.Find("a").Length(); n != 0 {
		t.Errorf("HX GET /dungeons unfiltered OOB slot contains %d <a>, want 0", n)
	}
}

// TestBrowseClearFiltersOOBRoundTrip simulates the stale-link half of the bug:
// a filtered partial response clears the slot content when the filter form is
// submitted with no active filters (Any + empty name).
func TestBrowseClearFiltersOOBRoundTrip(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)}},
		total: 1,
		types: []string{"dungeon", "raid"},
	}
	for _, target := range []string{"/dungeons?type=&q=", "/dungeons"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("HX-Request", "true")
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		oob := doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
		if oob.Length() != 1 {
			t.Fatalf("HX GET %s OOB slot count = %d, want 1", target, oob.Length())
		}
		if n := oob.Find("a").Length(); n != 0 {
			t.Errorf("HX GET %s cleared filter submit OOB slot contains %d <a>, want 0", target, n)
		}
	}
}
