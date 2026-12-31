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
	if got := table.Find("thead th").Length(); got != 4 {
		t.Errorf("measured table headers = %d, want 4", got)
	}
	if got := table.Find("thead th.mft-layer").Length(); got != 1 {
		t.Errorf("Layer header th.mft-layer count = %d, want 1", got)
	}
	row := table.Find("tr.measured-flight-row")
	if row.Length() != 1 {
		t.Fatalf("measured rows = %d, want 1", row.Length())
	}
	if got := row.Find("td").Length(); got != 4 {
		t.Errorf("measured row td count = %d, want 4 (Layer stays in DOM)", got)
	}
	layerTD := row.Find("td.mft-layer")
	if layerTD.Length() != 1 || strings.TrimSpace(layerTD.Text()) != "world:inflight" {
		t.Errorf("Layer cell missing/wrong: n=%d text=%q", layerTD.Length(), layerTD.Text())
	}
	if got := strings.TrimSpace(row.Find("a.measured-flight-link").Text()); got != "[Sentinel Hill, Westfall]" {
		t.Errorf("destination link = %q, want [Sentinel Hill, Westfall]", got)
	}
	if sec := doc.Find("section#measured-flights"); !strings.Contains(sec.Text(), "world:inflight") {
		t.Error("section#measured-flights server HTML lost world:inflight")
	}

	// No inline hiding: Layer cells rely on the scoped mobile media query only.
	layerCells := table.Find(".mft-layer")
	if layerCells.Length() != 2 {
		t.Errorf("mft-layer cells = %d, want 2 (th + td)", layerCells.Length())
	}
	layerCells.Each(func(_ int, sel *goquery.Selection) {
		if st, ok := sel.Attr("style"); ok && strings.Contains(strings.ReplaceAll(st, " ", ""), "display:none") {
			t.Errorf("Layer cell uses inline display:none: %q", st)
		}
		if _, ok := sel.Attr("hidden"); ok {
			t.Error("Layer cell carries hidden attribute")
		}
	})

	// Scoped <style> hides Layer only below 768px and tightens mobile padding.
	var styleText strings.Builder
	doc.Find("style").Each(func(_ int, s *goquery.Selection) { styleText.WriteString(s.Text()) })
	css := styleText.String()
	mediaStart := strings.Index(css, "@media (max-width: 767px)")
	hideRule := strings.Index(css, ".mft-layer { display: none; }")
	if mediaStart < 0 {
		t.Error("scoped style missing @media (max-width: 767px) query")
	}
	if hideRule < 0 {
		t.Error("scoped style missing .mft-layer { display: none; } rule")
	}
	if mediaStart >= 0 && hideRule >= 0 {
		if hideRule < mediaStart {
			t.Error(".mft-layer display:none rule sits outside the mobile media query")
		}
		if rel := strings.Index(css[mediaStart:], ".mft-layer"); strings.Contains(css[:mediaStart], ".mft-layer") || rel < 0 {
			t.Error(".mft-layer must only appear inside the mobile media query")
		}
	}
	for _, want := range []string{"table.fields-table", "padding-inline: 12px"} {
		if !strings.Contains(css, want) {
			t.Errorf("scoped style missing mobile fields-table rule marker %q", want)
		}
	}
}
