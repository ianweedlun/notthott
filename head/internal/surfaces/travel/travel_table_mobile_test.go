package travel

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Regression gate for t_a022bc82: on /travel/nodes/<id> the Measured flight
// times table must keep all four columns (including Layer) in the server HTML
// and hide the Layer column only via scoped CSS below 768px.
func TestDetailMeasuredFlightsLayerColumnCSSOnlyHide(t *testing.T) {
	vm := DetailViewModel{
		ID:          "2",
		Name:        "Stormwind, Elwynn",
		DisplayName: "Stormwind, Elwynn",
		TargetBuild: "1.60.1.71619",
		Fields: []FieldVM{
			{Property: "node_name", Label: "Name", ValueText: "Stormwind, Elwynn", Status: "present"},
		},
		MeasuredFlights: MeasuredFlightsVM{
			Available:         true,
			Layer:             "world:inflight",
			SourceURL:         "https://github.com/LudiusMaximus/InFlight",
			License:           "MIT",
			SourceCommitShort: "38c6a71",
			Legs: []MeasuredFlightRowVM{
				{ToNode: "4", ToName: "Sentinel Hill, Westfall", Href: "/travel/nodes/4", LinkText: "[Sentinel Hill, Westfall]", Duration: "1m 18s", Seconds: "78", Layer: "world:inflight"},
			},
		},
	}
	body := renderDetailVMHTML(t, vm)
	doc := semtest.ParseHTML(t, body)

	table := doc.Find("table.measured-flights-table")
	if table.Length() != 1 {
		t.Fatalf("table.measured-flights-table count = %d, want 1", table.Length())
	}
	if got := table.Find("thead th").Length(); got != 3 {
		t.Errorf("measured table headers = %d, want 3", got)
	}
	if got := table.Find("thead th.mft-layer").Length(); got != 0 {
		t.Errorf("Layer header th.mft-layer count = %d, want 0", got)
	}
	row := table.Find("tr.measured-flight-row")
	if row.Length() != 1 {
		t.Fatalf("measured rows = %d, want 1", row.Length())
	}
	if got := row.Find("td").Length(); got != 3 {
		t.Errorf("measured row td count = %d, want 3 (Layer column removed)", got)
	}
	if got := row.Find("td.mft-layer").Length(); got != 0 {
		t.Errorf("Layer cell td.mft-layer count = %d, want 0", got)
	}
	if got := strings.TrimSpace(row.Find("a.measured-flight-link").Text()); got != "[Sentinel Hill, Westfall]" {
		t.Errorf("destination link = %q, want [Sentinel Hill, Westfall]", got)
	}
	sec := doc.Find("section#measured-flights")
	if strings.Contains(sec.Text(), "world:inflight") {
		t.Error("section#measured-flights server HTML leaked world:inflight")
	}
	if !strings.Contains(sec.Text(), "InFlight") || !strings.Contains(sec.Text(), "MIT") {
		t.Errorf("section#measured-flights missing InFlight/MIT attribution: %q", sec.Text())
	}
	if doc.Find(".mft-layer").Length() != 0 {
		t.Errorf("mft-layer elements = %d, want 0", doc.Find(".mft-layer").Length())
	}
	if row.Find("a.measured-flight-link").Length() != 1 || row.Find("a.measured-flight-link").AttrOr("href", "") != "/travel/nodes/4" {
		t.Errorf("measured flight link count/href changed: %d", row.Find("a.measured-flight-link").Length())
	}
	theadCols := table.Find("thead th").Length()
	table.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		if tr.Find("td").Length() != theadCols {
			t.Errorf("row td count = %d != thead th count %d", tr.Find("td").Length(), theadCols)
		}
	})

	// Scoped <style> hides Layer only below 768px and tightens mobile padding.
	var styleText strings.Builder
	doc.Find("style").Each(func(_ int, s *goquery.Selection) { styleText.WriteString(s.Text()) })
	css := styleText.String()
	mediaStart := strings.Index(css, "@media (max-width: 767px)")
	hideRule := strings.Index(css, ".mft-layer")
	if mediaStart < 0 {
		t.Error("scoped style missing @media (max-width: 767px) query")
	}
	if hideRule >= 0 {
		t.Error("scoped style still contains obsolete .mft-layer rule")
	}
	for _, want := range []string{"table.fields-table", "padding-inline: 12px"} {
		if !strings.Contains(css, want) {
			t.Errorf("scoped style missing mobile fields-table rule marker %q", want)
		}
	}
}
