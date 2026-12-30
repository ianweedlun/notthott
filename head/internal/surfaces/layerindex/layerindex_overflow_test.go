package layerindex

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestIndexTableWrapInlineScroll checks that BrowseResults wraps the index table
// in a local horizontal scroll container so wide tables never overflow the page
// at 390px (QA-61 #294), without depending on global app.css rules.
func TestIndexTableWrapInlineScroll(t *testing.T) {
	store := newLayerStore()
	cases := []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{"vendors", handleVendors, "/vendors"},
		{"trainers", handleTrainers, "/trainers"},
		{"vendors_hx", handleVendors, "/vendors?q=Susan"},
	}
	for _, tc := range cases {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.name, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		wrap := doc.Find("div.sources-tablewrap").First()
		if wrap.Length() == 0 {
			t.Fatalf("%s missing div.sources-tablewrap", tc.name)
		}
		style, _ := wrap.Attr("style")
		compact := strings.ReplaceAll(style, " ", "")
		if !strings.Contains(compact, "overflow-x:auto") {
			t.Errorf("%s .sources-tablewrap style = %q, want inline overflow-x: auto", tc.name, style)
		}
		if !strings.Contains(compact, "max-width:100%") {
			t.Errorf("%s .sources-tablewrap style = %q, want inline max-width: 100%%", tc.name, style)
		}
	}
}

// TestIndexDrawerDetailKeyValueLayout checks the per-row detail values inside
// the "How this is counted" drawer render as a compact 2-column key/value
// layout (label | value) rather than a wide 5-column table that overflowed the
// viewport at 390px with the drawer open (amy R2 REFUSE t_790561e9). Every
// detail value stays present in the HTML.
func TestIndexDrawerDetailKeyValueLayout(t *testing.T) {
	vis, src := int64(5), int64(2)
	store := &stubIndexStore{
		meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		vendorTotal: 1,
		vendorRows: []oracle2.VendorIndexRow{
			{NPCID: 10, Name: strp("Susan"), EntriesCount: 4, DistinctItems: 3, Visits: &vis, Sources: &src, LastSeen: strp("2026-12-19"), Layer: "world:eglink"},
		},
		trainerTotal: 1,
		trainerRows: []oracle2.TrainerIndexRow{
			{NPCID: 1430, Name: "Tomas", TrainerType: "cooking", ServicesCount: 3, PositionsCnt: 1, Layer: "world:eglink"},
		},
	}
	cases := []struct {
		name     string
		handler  http.HandlerFunc
		target   string
		wantName string
		wantVals []string
	}{
		{
			name: "vendors", handler: handleVendors, target: "/vendors", wantName: "Susan",
			wantVals: []string{"Stock entries", "4", "Distinct items", "3", "Seen (sessions / players)", "5 / 2", "Last seen", "2026-12-19"},
		},
		{
			name: "trainers", handler: handleTrainers, target: "/trainers", wantName: "Tomas",
			wantVals: []string{"EG services", "3", "Tier", "EG"},
		},
	}
	for _, tc := range cases {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.name, rec.Code)
		}
		body := rec.Body.String()
		// Scoped grid CSS is present in the page style and wraps long values.
		for _, css := range []string{
			"grid-template-columns: minmax(90px, 40%) minmax(0, 1fr)",
			".li-details .li-kv dd",
			"overflow-wrap: anywhere",
			"min-width: 0",
		} {
			if !strings.Contains(body, css) {
				t.Errorf("%s page missing scoped key/value CSS %q", tc.name, css)
			}
		}
		doc := semtest.ParseHTML(t, body)
		if n := doc.Find("details.li-details table.li-detail-table").Length(); n != 0 {
			t.Errorf("%s drawer regression: %d wide li-detail-table(s) rendered", tc.name, n)
		}
		// No table inside the drawer may have more than 2 cells in any row.
		doc.Find("details.li-details table tr").Each(func(_ int, tr *goquery.Selection) {
			if n := tr.ChildrenFiltered("th, td").Length(); n > 2 {
				t.Errorf("%s drawer table row has %d cells, want <= 2: %q", tc.name, n, strings.TrimSpace(tr.Text()))
			}
		})
		items := doc.Find("details.li-details .li-detail-list .li-detail-item")
		if items.Length() != 1 {
			t.Fatalf("%s drawer detail items = %d, want 1", tc.name, items.Length())
		}
		item := items.Eq(0)
		if got := strings.TrimSpace(item.Find(".li-detail-name").Text()); got != tc.wantName {
			t.Errorf("%s detail item name = %q, want %q", tc.name, got, tc.wantName)
		}
		dl := item.Find("dl.li-kv")
		if dl.Length() != 1 {
			t.Fatalf("%s detail item missing dl.li-kv", tc.name)
		}
		if dt, dd := dl.Find("dt").Length(), dl.Find("dd").Length(); dt != len(tc.wantVals)/2 || dd != len(tc.wantVals)/2 {
			t.Errorf("%s dt/dd counts = %d/%d, want %d each", tc.name, dt, dd, len(tc.wantVals)/2)
		}
		var pairs []string
		dl.Find("dt, dd").Each(func(_ int, s *goquery.Selection) { pairs = append(pairs, strings.TrimSpace(s.Text())) })
		if got := strings.Join(pairs, "|"); got != strings.Join(tc.wantVals, "|") {
			t.Errorf("%s key/value pairs = %q, want %q", tc.name, got, strings.Join(tc.wantVals, "|"))
		}
	}
}

// TestIndexOutOfRangeDocumentTitle checks that out-of-range 404 pages keep status
// 404 and render a house document title rather than the generic Notthott — Notthott.
func TestIndexOutOfRangeDocumentTitle(t *testing.T) {
	store := newLayerStore()
	for _, tc := range []struct {
		handler http.HandlerFunc
		target  string
		want    string
	}{
		{handleVendors, "/vendors?page=999", "Vendors — Notthott"},
		{handleTrainers, "/trainers?page=999", "Trainers — Notthott"},
	} {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		got := strings.TrimSpace(doc.Find("title").First().Text())
		if got != tc.want {
			t.Errorf("%s <title> = %q, want %q", tc.target, got, tc.want)
		}
	}
}
