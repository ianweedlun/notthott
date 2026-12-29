package zones

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// QA-UX-ROUND-91 RED-2: default /zones rows must not print the raw client
// `state` code (`state ok`, `state no_uimap`). The State filter select keeps
// its humanized labels; the row detail carries level info only.
func TestZonesBrowseRowsDropRawStateCode(t *testing.T) {
	minLv, maxLv := int64(45), int64(45)
	q := &stubZonesQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ZoneBrowseRow{
			{ID: "1700", Name: "Level Zone", State: "ok", MinLevel: &minLv, MaxLevel: &maxLv},
			{ID: "17042", Name: "Map-less Zone", State: "no_uimap"},
			{ID: "2079", Name: "Quest Category", State: "quest_sort"},
		},
		total: 3,
	}
	rec := zoneRun(q, "/zones", false)
	if rec.Code != 200 {
		t.Fatalf("GET /zones status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	rows := doc.Find("ul.results > li")
	if rows.Length() != 3 {
		t.Fatalf("/zones rows = %d, want 3", rows.Length())
	}
	rows.Each(func(i int, li *goquery.Selection) {
		text := li.Text()
		for _, bad := range []string{"state ok", "state no_uimap", "state quest_sort", "no_uimap", "quest_sort"} {
			if strings.Contains(text, bad) {
				t.Errorf("row %d still renders raw state %q: %q", i, bad, text)
			}
		}
	})
	// Level detail still renders for map-backed rows.
	if first := strings.TrimSpace(rows.Eq(0).Text()); !strings.Contains(first, "Level 45") {
		t.Errorf("row 0 dropped level detail: %q", first)
	}
}
