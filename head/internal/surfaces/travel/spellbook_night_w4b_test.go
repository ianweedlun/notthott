package travel

import (
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func assertW4bHashLinks(t *testing.T, doc *goquery.Document) {
	t.Helper()
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("id"); ok {
			ids[id] = true
		}
	})
	doc.Find(`a[href^="#"]`).Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if href == "#" {
			t.Errorf("bare href=\"#\" link in rendered HTML")
			return
		}
		target := strings.TrimPrefix(href, "#")
		if target == "" || !ids[target] {
			t.Errorf("hash link %q does not resolve to a DOM id", href)
		}
	})
}

func assertW4bNoSourceHeaderAndNoProvDrawer(t *testing.T, label string, doc *goquery.Document, body string) {
	t.Helper()
	if strings.Contains(body, "prov-drawer") || doc.Find(".prov-drawer").Length() != 0 {
		t.Errorf("%s rendered provenance drawer markup", label)
	}
	if strings.Contains(body, "PageProvFooter") {
		t.Errorf("%s rendered PageProvFooter markup", label)
	}
	doc.Find("th").Each(func(_ int, th *goquery.Selection) {
		if strings.TrimSpace(th.Text()) == "Source" {
			t.Errorf("%s rendered a Source table header", label)
		}
	})
}

func assertW4bHeaderHouse(t *testing.T, label string, doc *goquery.Document, wrapSelector string) {
	t.Helper()
	wrap := doc.Find(wrapSelector).First()
	if wrap.Length() != 1 {
		t.Errorf("%s missing wrapper %s", label, wrapSelector)
		return
	}
	h1 := doc.Find("h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) == "" {
		t.Errorf("%s missing non-empty single h1 (count=%d)", label, h1.Length())
	}
	if doc.Find("h1 + .krow").Length() != 1 {
		t.Errorf("%s missing .krow dateline directly after h1", label)
	}
	clone := wrap.Clone()
	clone.Find("details").Remove()
	if strings.Contains(clone.Text(), "1.60") {
		t.Errorf("%s shows build 1.60 outside details", label)
	}
}

func assertW4bBrowseColumnsAndCSS(t *testing.T, doc *goquery.Document, body string) {
	t.Helper()
	for _, cls := range []string{"col-from", "col-to", "col-cost"} {
		if n := doc.Find("table.travel-table thead th." + cls).Length(); n < 1 {
			t.Errorf("browse thead th.%s count = %d, want >=1", cls, n)
		}
		if n := doc.Find("tr.travel-row td." + cls).Length(); n < 1 {
			t.Errorf("browse tr.travel-row td.%s count = %d, want >=1", cls, n)
		}
	}
	thCount := doc.Find("table.travel-table thead th").Length()
	if thCount != 5 {
		t.Errorf("browse header th count = %d, want 5", thCount)
	}
	doc.Find("tr.travel-row").Each(func(i int, tr *goquery.Selection) {
		if got := tr.Find("td").Length(); got != thCount {
			t.Errorf("browse row %d td count = %d, want header count %d", i, got, thCount)
		}
	})

	var styleText strings.Builder
	doc.Find("style").Each(func(_ int, s *goquery.Selection) { styleText.WriteString(s.Text()) })
	css := styleText.String()
	mediaRe := regexp.MustCompile(`@media\s*\(\s*max-width\s*:\s*767px\s*\)`)
	locs := mediaRe.FindAllStringIndex(css, -1)
	if len(locs) == 0 {
		t.Fatalf("browse style missing @media (max-width:767px)")
	}
	var block string
	var blockStart = -1
	for _, loc := range locs {
		open := strings.Index(css[loc[0]:], "{")
		if open < 0 {
			continue
		}
		open += loc[0]
		depth := 0
		end := -1
		for i := open; i < len(css); i++ {
			switch css[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			continue
		}
		cand := css[open : end+1]
		if strings.Contains(cand, ".col-from") && strings.Contains(cand, ".col-to") && strings.Contains(cand, ".col-cost") {
			block = cand
			blockStart = loc[0]
			break
		}
	}
	if block == "" {
		t.Fatalf("no 767px media block carries the col-from/col-to/col-cost rules")
	}
	base := strings.Index(css, "table.travel-table")
	if base < 0 || base > blockStart {
		t.Errorf("base table.travel-table rules missing or not before the 767px media block (base=%d media=%d)", base, blockStart)
	}
	hideRe := regexp.MustCompile(`(?s)\.col-from[^{}]*\.col-to[^{}]*\.col-cost[^{}]*\{[^{}]*display\s*:\s*none`)
	if !hideRe.MatchString(block) {
		t.Errorf("767px media block missing display:none for col-from/col-to/col-cost: %q", block)
	}
	for _, want := range []string{".col-from", ".col-to", ".col-cost"} {
		if !strings.Contains(block, want) {
			t.Errorf("767px media block missing selector %q", want)
		}
	}
	if !strings.Contains(body, "display: none;") {
		t.Errorf("rendered style missing display:none rule")
	}
}

func TestW4bTravelBrowseHouseLayout(t *testing.T) {
	s := sampleStub()
	rec := doBrowse(t, "/travel", s)
	if rec.Code != 200 {
		t.Fatalf("/travel status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if doc.Find("main").Length() != 1 {
		t.Errorf("browse main landmark count = %d, want 1", doc.Find("main").Length())
	}
	if got := doc.Find("form.bfilters.filters").Length(); got != 1 {
		t.Errorf("browse form.bfilters.filters count = %d, want 1", got)
	}
	if got := doc.Find("table.travel-table.grid").Length(); got != 1 {
		t.Errorf("browse table.travel-table.grid count = %d, want 1", got)
	}
	assertW4bNoSourceHeaderAndNoProvDrawer(t, "browse", doc, body)
	assertW4bHeaderHouse(t, "browse", doc, ".w4b-travel.w4b-browse")
	assertW4bBrowseColumnsAndCSS(t, doc, body)
	assertW4bHashLinks(t, doc)

	form := doc.Find("form.flight-picker")
	if form.Length() != 1 {
		t.Fatalf("browse form.flight-picker count = %d, want 1", form.Length())
	}
	nodeOpts := form.Find(`select[name="from"] option`).FilterFunction(func(_ int, o *goquery.Selection) bool {
		v, _ := o.Attr("value")
		return strings.TrimSpace(v) != ""
	})
	if nodeOpts.Length() == 0 {
		t.Errorf("flight picker has no non-empty option values")
	}
	if nodeOpts.Length() != 56 {
		t.Errorf("flight picker origin option values = %d, want 56", nodeOpts.Length())
	}
	if n := form.Find(`button[type="submit"]`).Length(); n < 1 {
		t.Errorf("flight picker submit buttons = %d, want >=1", n)
	}
	rows := doc.Find("tr.travel-row")
	if rows.Length() != 50 {
		t.Errorf("browse rows = %d, want 50", rows.Length())
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		if got := strings.TrimSpace(tr.Find("span.cost-range").Text()); got == "" {
			t.Errorf("browse row %d cost-range text empty", i)
		}
		if got := strings.TrimSpace(tr.Find(".continent-cell").Text()); got == "" {
			t.Errorf("browse row %d continent/type text empty", i)
		}
	})
}

func TestW4bTravelDetailHouseLayout(t *testing.T) {
	s := sampleStub()
	rec := doDetail(t, "/travel/nodes/2", s)
	if rec.Code != 200 {
		t.Fatalf("/travel/nodes/2 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if doc.Find("main").Length() != 1 {
		t.Errorf("detail main landmark count = %d, want 1", doc.Find("main").Length())
	}
	if got := doc.Find(".cols").Length(); got != 1 {
		t.Errorf("detail .cols count = %d, want 1", got)
	}
	if got := doc.Find(".cols > .main").Length(); got != 1 {
		t.Errorf("detail .cols > .main count = %d, want 1", got)
	}
	if got := doc.Find(".cols > .margin").Length(); got != 1 {
		t.Errorf("detail .cols > .margin count = %d, want 1", got)
	}
	if got := doc.Find(".margin .lbl").Length(); got < 1 {
		t.Errorf("detail margin missing .lbl Quick facts heading")
	}
	if got := doc.Find(".margin .kv").Length(); got < 3 {
		t.Errorf("detail margin .kv rows = %d, want >=3", got)
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Flight Point 2" {
		t.Errorf("detail h1 = %q, want Flight Point 2", got)
	}
	if got := strings.TrimSpace(doc.Find(".meta").First().Text()); got == "" {
		t.Errorf("detail meta line is empty")
	}
	if doc.Find("section#measured-flights").Length() != 1 {
		t.Errorf("detail missing measured-flights section")
	}
	assertW4bNoSourceHeaderAndNoProvDrawer(t, "detail", doc, body)
	assertW4bHeaderHouse(t, "detail", doc, ".w4b-travel.w4b-node")
	assertW4bHashLinks(t, doc)
}

func TestW4bTravelMapHouseLayout(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "2", Name: "Stormwind, Elwynn", ContinentID: 0, HasContinent: true, X: -8832.77, Y: 478.62, HasXY: true},
		{ID: "4", Name: "Sentinel Hill, Westfall", ContinentID: 0, HasContinent: true, X: -10628.89, Y: 1036.68, HasXY: true},
		{ID: "3", Name: "Programmer Isle", ContinentID: 0, HasContinent: true, X: 16391.8, Y: 16341.2, HasXY: true},
	}
	paths := []mapPathRow{
		{ID: "10", FromNode: 2, ToNode: 4, Points: []mapWaypoint{{X: -8832.77, Y: 478.62, Map: int64Ptr(0)}, {X: -10628.89, Y: 1036.68, Map: int64Ptr(0)}}},
	}
	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	body := renderMapHTML(t, vm)
	doc := semtest.ParseHTML(t, body)

	if doc.Find("main").Length() != 1 {
		t.Errorf("map main landmark count = %d, want 1", doc.Find("main").Length())
	}
	if got := doc.Find(".w4b-travel.w4b-map").Length(); got != 1 {
		t.Errorf("map .w4b-travel.w4b-map count = %d, want 1", got)
	}
	if got := doc.Find("section.taxi-map-panel").Length(); got < 1 {
		t.Errorf("map section.taxi-map-panel count = %d, want >=1", got)
	}
	if got := doc.Find("section.taxi-map-panel.w4b-mapplate").Length(); got < 1 {
		t.Errorf("map section.taxi-map-panel.w4b-mapplate count = %d, want >=1", got)
	}
	if got := doc.Find(".w4b-travel .card").Length(); got < 1 {
		t.Errorf("map missing house .card panels: %d", got)
	}
	assertW4bNoSourceHeaderAndNoProvDrawer(t, "map", doc, body)
	assertW4bHeaderHouse(t, "map", doc, ".w4b-travel.w4b-map")
	assertW4bHashLinks(t, doc)
}
