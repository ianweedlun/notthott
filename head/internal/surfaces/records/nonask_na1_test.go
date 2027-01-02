package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// na1VisibleText returns the rendered text outside <details>, <script> and
// <style> subtrees (the NA-1 outside-details word/count contract).
func na1VisibleText(t *testing.T, raw string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	doc.Find("details, script, style").Remove()
	return strings.Join(strings.Fields(doc.Text()), " ")
}

func na1Get(t *testing.T, path string) (string, *goquery.Document) {
	t.Helper()
	rec := httptest.NewRecorder()
	newOfflineRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
	}
	raw := rec.Body.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return raw, doc
}

func na1Texts(sel *goquery.Selection) []string {
	out := make([]string, 0, sel.Length())
	sel.Each(func(_ int, s *goquery.Selection) {
		out = append(out, strings.Join(strings.Fields(s.Text()), " "))
	})
	return out
}

func TestNA1QuestBrowseReferenceTable(t *testing.T) {
	raw, doc := na1Get(t, "/quests")
	tbl := doc.Find("table.browse-table[data-browse-table='quest']")
	if tbl.Length() != 1 {
		t.Fatalf("quest browse table count = %d, want 1", tbl.Length())
	}
	if got := doc.Find("ul.results").Length(); got != 0 {
		t.Errorf("quest browse still renders ul.results (%d)", got)
	}
	wantHeads := []string{"Quest", "Lvl", "Side", "Zone", "ID"}
	if got := na1Texts(tbl.Find("thead th")); strings.Join(got, "|") != strings.Join(wantHeads, "|") {
		t.Errorf("quest table headers = %v, want %v", got, wantHeads)
	}
	rows := tbl.Find("tbody tr")
	if rows.Length() != 1 {
		t.Fatalf("quest rows = %d, want 1", rows.Length())
	}
	thCount := tbl.Find("thead th").Length()
	rows.Each(func(i int, r *goquery.Selection) {
		if got := r.Find("td").Length(); got != thCount {
			t.Errorf("quest row %d td count = %d, want %d", i, got, thCount)
		}
	})
	wantCells := []string{"[Duskwoven Tunic]", "30", "Horde", "Ashenvale", "#10057"}
	if got := na1Texts(rows.First().Find("td")); strings.Join(got, "|") != strings.Join(wantCells, "|") {
		t.Errorf("quest row cells = %v, want %v", got, wantCells)
	}
	// Kind pill dropped; bracket link and #id preserved.
	if strings.Contains(raw, `>QUEST</span>`) {
		t.Errorf("quest row still renders a QUEST kind pill")
	}
	// "Both factions" explanation lives inside <details> only.
	if vis := na1VisibleText(t, raw); strings.Contains(vis, "Both factions") {
		t.Errorf("quest visible text still repeats 'Both factions': %q", vis)
	}
	if strings.Count(raw, "Both factions") != 1 {
		t.Errorf("raw 'Both factions' count = %d, want 1 (inside Filter notes)", strings.Count(raw, "Both factions"))
	}
	// Side select option values unchanged (stub Sides 1,2).
	var sideVals []string
	doc.Find("form.bfilters select[name='side'] option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		sideVals = append(sideVals, v)
	})
	if strings.Join(sideVals, ",") != ",1,2" {
		t.Errorf("side option values = %v, want ['',1,2]", sideVals)
	}
}

func TestNA1ItemBrowseReferenceTableAndFilters(t *testing.T) {
	raw, doc := na1Get(t, "/items")
	tbl := doc.Find("table.browse-table[data-browse-table='item']")
	if tbl.Length() != 1 {
		t.Fatalf("item browse table count = %d, want 1", tbl.Length())
	}
	if got := doc.Find("ul.results").Length(); got != 0 {
		t.Errorf("item browse still renders ul.results (%d)", got)
	}
	wantHeads := []string{"Item", "iLvl", "Slot", "ID"}
	if got := na1Texts(tbl.Find("thead th")); strings.Join(got, "|") != strings.Join(wantHeads, "|") {
		t.Errorf("item table headers = %v, want %v", got, wantHeads)
	}
	row := tbl.Find("tbody tr")
	if row.Length() != 1 {
		t.Fatalf("item rows = %d, want 1", row.Length())
	}
	if got := row.First().Find("td").Length(); got != tbl.Find("thead th").Length() {
		t.Errorf("item row td count = %d, want %d", got, tbl.Find("thead th").Length())
	}
	wantCells := []string{"[Duskwoven Tunic]", "30", "Chest", "#10057"}
	if got := na1Texts(row.First().Find("td")); strings.Join(got, "|") != strings.Join(wantCells, "|") {
		t.Errorf("item row cells = %v, want %v", got, wantCells)
	}
	if strings.Contains(raw, `>ITEM</span>`) {
		t.Errorf("item row still renders an ITEM kind pill")
	}
	// Icon + house quality color on the [Name] link.
	if row.First().Find("img[src='/icons/132724.png']").Length() != 1 {
		t.Errorf("item row missing icon img /icons/132724.png")
	}
	link := row.First().Find("a[href='/items/10057']")
	if style, _ := link.Attr("style"); !strings.Contains(style, "color: #1eff00;") {
		t.Errorf("item name link style = %q, want house quality color #1eff00", style)
	}

	// Filter bar: primary grid holds q/quality/slot/level pair; More filters
	// holds the remaining controls inside the SAME form.
	form := doc.Find("form.bfilters")
	if form.Length() != 1 {
		t.Fatalf("item form.bfilters count = %d, want 1", form.Length())
	}
	primary := form.Find(".browse-filters-primary")
	for _, sel := range []string{"input[name='q']", "select[name='quality']", "select[name='slot']", "input[name='level_min']", "input[name='level_max']"} {
		if primary.Find(sel).Length() != 1 {
			t.Errorf("primary filter grid missing %s", sel)
		}
	}
	more := form.Find("details.browse-more-filters")
	if more.Length() != 1 {
		t.Fatalf("browse-more-filters details count = %d, want 1", more.Length())
	}
	if got := strings.TrimSpace(more.Find("summary").First().Text()); got != "More filters" {
		t.Errorf("More filters summary = %q", got)
	}
	for _, sel := range []string{"input[name='required_level_min']", "input[name='required_level_max']", "select[name='stat']"} {
		if more.Find(sel).Length() != 1 {
			t.Errorf("More filters missing %s", sel)
		}
	}
	// Every number input has an explicit label (for=) or aria-label.
	form.Find("input[type='number']").Each(func(i int, s *goquery.Selection) {
		if aria, _ := s.Attr("aria-label"); strings.TrimSpace(aria) == "" {
			t.Errorf("number input %d missing aria-label", i)
		}
		if id, _ := s.Attr("id"); id == "" || form.Find("label[for='"+id+"']").Length() != 1 {
			t.Errorf("number input %d missing label[for] (id=%q)", i, id)
		}
	})
	if primary.Find("label[for='bf-level_min']").Text() == "" || primary.Find("label[for='bf-level_max']").Text() == "" {
		t.Errorf("item level min/max inputs lack visible labels")
	}
	// Quality labels humanized by the existing map; values unchanged.
	var qVals, qLabels []string
	form.Find("select[name='quality'] option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		qVals = append(qVals, v)
		qLabels = append(qLabels, strings.TrimSpace(s.Text()))
	})
	if strings.Join(qVals, ",") != ",1,2,3,4" {
		t.Errorf("quality option values = %v", qVals)
	}
	if strings.Join(qLabels, ",") != "Any,Common,Uncommon,Rare,Epic" {
		t.Errorf("quality option labels = %v", qLabels)
	}
	// Wave-2 W2-1: /npcs upgraded to the aligned reference table like /items
	// and /quests; the old list markup is gone.
	_, npcDoc := na1Get(t, "/npcs")
	if got := npcDoc.Find("ul.results > li").Length(); got != 0 {
		t.Errorf("/npcs still renders ul.results rows (%d)", got)
	}
	if got := npcDoc.Find("table.browse-table[data-browse-table='npc'] > tbody > tr").Length(); got == 0 {
		t.Errorf("/npcs missing browse-table rows (got %d)", got)
	}
}

func TestNA1VendorMapCaptionProvenanceInDetails(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	const eglinkBuild = "1.60.1.71542"
	stockFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "stock",
		ValueJSON: `[{"item_id":2129,"name":"Stock Name A","stack":1,"costs":{"5":77},"client_buy_price":77}]`,
		Rank: "normal", Layer: "world:eglink", TargetBuild: eglinkBuild, StatementCount: 1}
	posFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "positions",
		ValueJSON: `[{"map_x":0.4774,"map_y":0.4155,"ui_map":1429,"zone_id":12}]`,
		Rank: "normal", Layer: "world:eglink", TargetBuild: eglinkBuild, StatementCount: 1}
	nameFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "name",
		ValueJSON: `"Tharynn Bouden"`, Rank: "normal", Layer: "world:eglink",
		TargetBuild: eglinkBuild, StatementCount: 1}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{"vendor:66": {nameFR, stockFR, posFR}},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "item", ID: "2129"}: "DB Shield Name",
			{Kind: "npc", ID: "66"}:    "Tharynn Bouden",
			{Kind: "zone", ID: "12"}:   "Elwynn Forest",
		},
	}
	raw := getDetailHTML(t, newExtraRouter(q), "/vendors/66")
	vis := na1VisibleText(t, raw)
	for _, banned := range []string{"world:eglink", eglinkBuild, "annot:", "Data from", "CC BY"} {
		if strings.Contains(vis, banned) {
			t.Errorf("vendor detail outside <details> contains %q: %q", banned, vis)
		}
	}
	if !strings.Contains(vis, "1 position pin") {
		t.Errorf("vendor map caption lost its pin count: %q", vis)
	}
	if strings.Contains(raw, "world:eglink") || strings.Contains(raw, "data-page-prov-footer") || strings.Contains(raw, "prov-drawer") {
		t.Errorf("vendor detail still renders removed world:eglink provenance chrome")
	}
	if !strings.Contains(raw, "Build "+eglinkBuild) {
		t.Errorf("vendor detail lost clean version build attribution")
	}
}
