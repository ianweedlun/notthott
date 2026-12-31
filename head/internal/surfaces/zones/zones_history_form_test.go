package zones

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestZonesBrowseFilterHistorySyncFullPageOnly(t *testing.T) {
	q := &stubZonesQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ZoneBrowseRow{
			{ID: "44", Name: "Duskwood", State: "ok"},
		},
		total: 1,
		opts: &oracle2.ZoneBrowseOptions{
			States:     []string{"no_uimap", "ok", "quest_sort"},
			Continents: []int64{0, 1},
		},
	}

	// Full page: marker and filter form render exactly once.
	rec := zoneRun(q, "/zones", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones status = %d, want 200", rec.Code)
	}
	full := rec.Body.String()
	if got := strings.Count(full, "/* filter-history-sync */"); got != 1 {
		t.Errorf("full page filter-history-sync marker count = %d, want 1", got)
	}
	doc := semtest.ParseHTML(t, full)
	if got := doc.Find("form.bfilters").Length(); got != 1 {
		t.Errorf("full page form.bfilters count = %d, want 1", got)
	}
	if got := doc.Find("a.bf-clear").Length(); got != 0 {
		t.Errorf("full page unfiltered a.bf-clear count = %d, want 0", got)
	}
	if got := doc.Find("form.bfilters script").Length(); got != 0 {
		t.Errorf("history script rendered inside form.bfilters: %d", got)
	}
	if got := doc.Find("#browse-results script").Length(); got != 0 {
		t.Errorf("history script rendered inside #browse-results: %d", got)
	}

	// Filtered full page keeps the clear anchor pinned once.
	rec = zoneRun(q, "/zones?q=west", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones?q=west status = %d, want 200", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find("a.bf-clear").Length(); got != 1 {
		t.Errorf("filtered full page a.bf-clear count = %d, want 1", got)
	}

	// HX fragment: results only, no inline history script, no full shell.
	rec = zoneRun(q, "/zones?q=west", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones?q=west HX status = %d, want 200", rec.Code)
	}
	frag := rec.Body.String()
	doc = semtest.ParseHTML(t, frag)
	if got := doc.Find("#browse-results").Length(); got != 1 {
		t.Errorf("HX fragment #browse-results count = %d, want 1", got)
	}
	if got := strings.Count(frag, "/* filter-history-sync */"); got != 0 {
		t.Errorf("HX fragment filter-history-sync marker count = %d, want 0", got)
	}
	if strings.Contains(frag, "<!DOCTYPE html>") {
		t.Error("HX fragment rendered the full page shell")
	}
}
