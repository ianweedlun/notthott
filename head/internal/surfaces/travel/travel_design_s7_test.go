package travel

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Locked S7 B (owner-locked 2026-12-30): /travel is a side-by-side route
// finder + measured durations pair above a clean unframed Flight points &
// routes table. These assertions are equal-or-stricter additions: the four
// legacy travel test files stay byte-identical and keep passing.
func TestS7BTravelSideBySideFinderLayout(t *testing.T) {
	s := sampleStub()
	rec := doBrowse(t, "/travel", s)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Header card (.zhead) holds the live h1 and summary line verbatim.
	zhead := doc.Find(".zhead.tv-zhead")
	if zhead.Length() != 1 {
		t.Fatalf(".zhead.tv-zhead count = %d, want 1", zhead.Length())
	}
	if got := strings.TrimSpace(zhead.Find("h1").First().Text()); got != "Flight points" {
		t.Errorf("header h1 = %q, want Flight points", got)
	}
	if !strings.Contains(body, `<strong>56</strong> flight points · <strong>7</strong> flight routes — ticket prices shown in silver and gold.`) {
		t.Error("header summary line lost its exact live markup")
	}

	// Side-by-side pair: Finder card on the left, Measured durations on the right.
	split := doc.Find(".map-split-b.tv-split")
	if split.Length() != 1 {
		t.Fatalf(".map-split-b.tv-split count = %d, want 1", split.Length())
	}
	if got := split.Children().Length(); got != 2 {
		t.Fatalf(".map-split-b.tv-split children = %d, want 2 columns", got)
	}
	finder := split.Children().First()
	if !finder.HasClass("tv-finder") || finder.Find("h2.tv-h2").Length() != 1 {
		t.Fatalf("split first column is not the .tv-finder heading card: %s", finder.Text())
	}
	if got := strings.TrimSpace(finder.Find("h2.tv-h2").First().Text()); got != "Find flight time" {
		t.Errorf("finder h2 = %q, want Find flight time", got)
	}
	if n := finder.Find("form.flight-picker").Length(); n != 1 {
		t.Fatalf("finder card holds %d form.flight-picker, want 1", n)
	}
	if n := finder.Find("form.flight-picker").ParentsFiltered("details").Length(); n != 0 {
		t.Error("flight picker form must sit outside <details>")
	}

	// Picker selects keep every node option and the label-attribute-only markup.
	form := doc.Find("form.flight-picker").First()
	if got, _ := form.Attr("action"); got != "/travel" {
		t.Errorf("picker action = %q, want /travel", got)
	}
	if got, _ := form.Attr("method"); got != "get" {
		t.Errorf("picker method = %q, want get", got)
	}
	fromSel := form.Find(`select[name="from"]`)
	toSel := form.Find(`select[name="to"]`)
	if fromSel.Length() != 1 || toSel.Length() != 1 {
		t.Fatalf("from/to select count = %d/%d, want 1/1", fromSel.Length(), toSel.Length())
	}
	const wantNodeOpts = 56
	for _, sel := range []*goquery.Selection{fromSel, toSel} {
		opts := sel.Find("option")
		if got := opts.Length(); got != wantNodeOpts+1 {
			t.Errorf("select option count = %d, want %d (placeholder + nodes)", got, wantNodeOpts+1)
		}
		labels := 0
		opts.Each(func(i int, o *goquery.Selection) {
			v, _ := o.Attr("value")
			lbl, hasLabel := o.Attr("label")
			if i == 0 {
				if v != "" || hasLabel {
					t.Errorf("placeholder option = value %q label %q", v, lbl)
				}
				return
			}
			if v == "" || lbl == "" || !hasLabel {
				t.Errorf("node option missing value/label: value=%q label=%q", v, lbl)
			}
			if strings.TrimSpace(o.Text()) != "" {
				t.Errorf("node option value=%q carries a text node %q (label attr only)", v, o.Text())
			}
			labels++
		})
		if labels != wantNodeOpts {
			t.Errorf("select label attrs = %d, want %d", labels, wantNodeOpts)
		}
	}
	if got := strings.TrimSpace(form.Find(`button[type="submit"]`).Text()); got != "Find flight time" {
		t.Errorf("picker submit button = %q, want Find flight time", got)
	}

	// Selection round-trip on /travel?from=2&to=4 (hermetic summary unavailable
	// still renders the finder and preserves the chosen options).
	recSel := doBrowse(t, "/travel?from=2&to=4", s)
	if recSel.Code != http.StatusOK {
		t.Fatalf("/travel?from=2&to=4 status = %d, want 200", recSel.Code)
	}
	selDoc := semtest.ParseHTML(t, recSel.Body.String())
	if selDoc.Find(`form.flight-picker select[name="from"] option[value="2"][selected]`).Length() != 1 ||
		selDoc.Find(`form.flight-picker select[name="to"] option[value="4"][selected]`).Length() != 1 {
		t.Error("selected from/to options not preserved server-side")
	}

	// Right column: Measured flight durations card, never inside <details>.
	durations := split.Children().Eq(1)
	if durations.Length() != 1 || !durations.HasClass("tv-card") {
		t.Fatalf("split second column is not the measured durations card: %s", durations.Text())
	}
	summary := doc.Find("section#measured-flight-summary")
	if summary.Length() != 1 {
		t.Fatalf("section#measured-flight-summary count = %d, want 1", summary.Length())
	}
	if summary.ParentsFiltered("details").Length() != 0 || summary.HasClass("tv-finder") {
		t.Error("measured summary card misplaced")
	}
	if got := strings.TrimSpace(summary.Find("h2").First().Text()); got != "Measured flight durations" {
		t.Errorf("summary h2 = %q, want Measured flight durations", got)
	}
	if n := summary.Find("form.flight-picker").Length(); n != 0 {
		t.Errorf("measured summary card must not duplicate the finder form (%d)", n)
	}

	// Picker exists exactly once on the page.
	if got := doc.Find("form.flight-picker").Length(); got != 1 {
		t.Errorf("page-wide form.flight-picker count = %d, want 1", got)
	}

	// Flight points & routes section: clean card, one unframed filter form,
	// 5 headers and 5 cells per row with the mobile-hidden columns in the DOM.
	pts := doc.Find("section#flight-points")
	if pts.Length() != 1 || !pts.HasClass("tv-card") {
		t.Fatalf("section#flight-points card count/class wrong: %d", pts.Length())
	}
	if got := strings.TrimSpace(pts.Find("h2").First().Text()); got != "Flight points & routes" {
		t.Errorf("points h2 = %q, want Flight points & routes", got)
	}
	filter := pts.Find("form.bfilters.bfilters-clean")
	if filter.Length() != 1 {
		t.Fatalf("form.bfilters.bfilters-clean count = %d, want 1", filter.Length())
	}
	if got, _ := filter.Attr("action"); got != "/travel" {
		t.Errorf("filter action = %q, want /travel", got)
	}
	if got := filter.Find("label.fg-col").Length(); got < 2 {
		t.Errorf("filter fg-col labels = %d, want >= 2", got)
	}
	var contVals []string
	filter.Find(`select[name="continent"] option`).Each(func(_ int, o *goquery.Selection) {
		contVals = append(contVals, o.AttrOr("value", ""))
	})
	if got := strings.Join(contVals, ","); got != ",0,1,30,2991" {
		t.Errorf("continent option values = %q, want ,0,1,30,2991", got)
	}
	if got := strings.TrimSpace(filter.Find("button.bf-btn").Text()); got != "Filter" {
		t.Errorf("filter button = %q, want Filter", got)
	}

	var heads []string
	pts.Find("table.travel-table thead th").Each(func(_ int, th *goquery.Selection) {
		heads = append(heads, strings.TrimSpace(th.Text()))
	})
	if got := strings.Join(heads, "|"); got != "Flight point|Continent|Outbound|Inbound|Ticket price" {
		t.Errorf("travel table headers = %q, want Flight point|Continent|Outbound|Inbound|Ticket price", got)
	}
	if n := pts.Find(`table.travel-table thead th.col-cont`).Length(); n != 1 {
		t.Errorf("Continent th.col-cont count = %d, want 1", n)
	}
	if n := pts.Find(`table.travel-table thead th.col-out`).Length(); n != 1 {
		t.Errorf("Outbound th.col-out count = %d, want 1", n)
	}
	rows := pts.Find("tr.travel-row")
	if rows.Length() != 50 {
		t.Fatalf("travel rows = %d, want 50", rows.Length())
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		if got := tr.Find("td").Length(); got != 5 {
			t.Errorf("row %d td count = %d, want 5 (mobile-hidden columns stay in DOM)", i, got)
		}
		if got := tr.Find("td.col-cont").Length(); got != 1 {
			t.Errorf("row %d td.col-cont count = %d, want 1", i, got)
		}
		if got := tr.Find("td.col-out").Length(); got != 1 {
			t.Errorf("row %d td.col-out count = %d, want 1", i, got)
		}
	})
	// PR #590 fare cell markup stays verbatim.
	if got := strings.TrimSpace(rows.First().Find("span.cost-range").Text()); got != "0c–1s 10c" {
		t.Errorf("first row fare cell = %q, want 0c–1s 10c", got)
	}

	// Scoped CSS markers for the locked layout.
	for _, css := range []string{
		".map-split-b.tv-split { display: grid; grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr); gap: 16px; align-items: start; }",
		"@media (max-width: 1023px) { .map-split-b.tv-split { grid-template-columns: minmax(0, 1fr); gap: 14px; } }",
		".tv-finder form.flight-picker { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; align-items: end;",
		"table.travel-table .col-cont, table.travel-table .col-out { display: none; }",
		"details.tv-prov-details",
		"#5eb98a",
	} {
		if !strings.Contains(body, css) {
			t.Errorf("/travel missing scoped S7 CSS %q", css)
		}
	}
	for _, banned := range []string{"preview-bar", "data-view-panel", "data-v=", "break-all"} {
		if strings.Contains(body, banned) {
			t.Errorf("/travel contains banned marker %q", banned)
		}
	}
}
