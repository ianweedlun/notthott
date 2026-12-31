package zones

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// renderZoneS7 runs /zones/{id} through handleDetail with the given querier and
// optional spawn/service providers (so the live map_layers toolbar renders).
func renderZoneS7(t *testing.T, q Querier, withProviders bool, target string) string {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/zones/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := WithQuerier(req.Context(), q)
	if withProviders {
		ctx = WithZoneSpawnProvider(ctx, &zoneSpawnFakeProvider{})
		ctx = WithZoneServiceProvider(ctx, &zoneSvcFakeProvider{})
	}
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
	}
	return rec.Body.String()
}

func zoneS7DetailStub() *detailStubQuerier {
	var quests []oracle2.ZoneQuestRow
	for i := 1; i <= 14; i++ {
		lv := int64(i)
		quests = append(quests, oracle2.ZoneQuestRow{
			ID:    fmt.Sprintf("%d", 9000+i),
			Title: fmt.Sprintf("Quest %02d", i),
			Level: &lv,
		})
	}
	uimap := int64(1429)
	return &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID:      "12",
			Name:    "Elwynn Forest",
			State:   "ok",
			UIMapID: &uimap,
			Dungeons: []oracle2.ZoneDungeonRef{
				{ID: 36, Name: "The Deadmines", InstanceType: "Dungeon"},
			},
			Quests: quests,
		},
		npcs: []oracle2.ZoneRosterRef{
			{ID: "201", Name: "Marshal McBride", Layer: "world:questie", Build: "1.60.1.69893"},
		},
		objects: []oracle2.ZoneRosterRef{
			{ID: "301", Name: "Wanted Poster", Layer: "world:questie", Build: "1.60.1.69893"},
		},
	}
}

func zoneS7FindDetails(doc *goquery.Document, summary string) []*goquery.Selection {
	var out []*goquery.Selection
	all := doc.Find("details")
	for i := 0; i < all.Length(); i++ {
		s := all.Eq(i)
		if strings.TrimSpace(s.Find("summary").First().Text()) == summary {
			out = append(out, s)
		}
	}
	return out
}

// Locked S7 B: side-by-side map explorer zone detail contract.
func TestZoneDetailS7BMapExplorerContract(t *testing.T) {
	q := zoneS7DetailStub()
	body := renderZoneS7(t, q, true, "/zones/12")
	doc := semtest.ParseHTML(t, body)

	// 1. Header band: zhead + right hero-sum-card 2-col fact grid + meta strip.
	head := doc.Find(".zn-headband")
	if head.Length() != 1 {
		t.Fatalf("zn-headband count = %d, want 1", head.Length())
	}
	if got := strings.TrimSpace(head.Find(".zhead h1").Text()); got != "Elwynn Forest" {
		t.Errorf("zhead h1 = %q, want Elwynn Forest", got)
	}
	if got := strings.TrimSpace(head.Find(".zhead .z-sub").Text()); got != "Zone #12" {
		t.Errorf("z-sub = %q, want Zone #12", got)
	}
	if got := strings.TrimSpace(head.Find(".zhead .level-range").Text()); got != "no level range recorded" {
		// no LevelRange set on the fixture -> honest fallback text
		t.Errorf("level-range = %q, want honest fallback", got)
	}
	facts := head.Find(".hero-sum-card .fact-grid .fg-cell")
	if facts.Length() != 4 {
		t.Errorf("fact-grid cells = %d, want 4", facts.Length())
	}
	if dt := head.Find(".hero-sum-card .fact-grid .fg-cell dt").Length(); dt != 4 {
		t.Errorf("fact-grid dt labels = %d, want 4", dt)
	}
	if !strings.Contains(body, ".zn-page .fact-grid { margin: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr));") {
		t.Error("fact-grid 2-column CSS missing")
	}
	strip := head.Find(".meta-strip")
	if strip.Length() != 1 {
		t.Fatalf("meta-strip count = %d, want 1", strip.Length())
	}
	if got := strings.TrimSpace(strip.Find(".id-mono").Text()); got != "#12" {
		t.Errorf("meta-strip id chip = %q, want #12", got)
	}
	jsonLinks := doc.Find(`a[href="/api/v1/zones/12"]`)
	if jsonLinks.Length() != 1 {
		t.Errorf("Raw data (JSON) link count = %d, want 1", jsonLinks.Length())
	}
	if got := strings.TrimSpace(jsonLinks.First().Text()); got != "Raw data (JSON)" {
		t.Errorf("JSON link text = %q, want Raw data (JSON)", got)
	}

	// 2. Side-by-side split with map card left and stacked cards right.
	split := doc.Find(".map-split-b")
	if split.Length() != 1 {
		t.Fatalf("map-split-b count = %d, want 1", split.Length())
	}
	if !strings.Contains(body, "grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr);") {
		t.Error("map-split-b 2-column CSS missing")
	}
	if !strings.Contains(body, "max-width: 1023px") || !strings.Contains(body, "grid-template-columns: minmax(0, 1fr);") {
		t.Error("map-split-b <1024px 1-column collapse missing")
	}
	mapCard := split.Find(`section[aria-label="Zone map"]`)
	if mapCard.Length() != 1 {
		t.Fatalf("Zone map card count = %d, want 1", mapCard.Length())
	}
	if got := strings.TrimSpace(mapCard.Find("h2").First().Text()); got != "Zone map" {
		t.Errorf("Zone map h2 = %q, want Zone map", got)
	}

	// 3. Map overlay CSS contract + real figure DOM.
	for _, want := range []string{
		".zone-map-stage { position: relative; overflow: hidden;",
		".zone-map-stage > img, .zone-map-stage > svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("map overlay CSS contract missing %q", want)
		}
	}
	stage := mapCard.Find("figure.zone-map .zone-map-stage")
	if stage.Length() != 1 {
		t.Fatalf("zone-map-stage count = %d, want 1", stage.Length())
	}
	if stage.Children().Filter("svg").Length() != 1 {
		t.Errorf("zone-map-stage direct svg children = %d, want 1", stage.Children().Filter("svg").Length())
	}
	if !strings.Contains(body, `data-map-zoom="true"`) {
		t.Error("map zoom hook data-map-zoom missing from stage")
	}

	// 4. Map pins toolbar: exact select name/options/order, label and button.
	form := mapCard.Find("form.bfilters")
	if form.Length() != 1 {
		t.Fatalf("map toolbar form.bfilters count = %d, want 1", form.Length())
	}
	if m, _ := form.Attr("method"); !strings.EqualFold(m, "get") {
		t.Errorf("map toolbar method = %q, want get", m)
	}
	if a, _ := form.Attr("action"); a != "/zones/12" {
		t.Errorf("map toolbar action = %q, want /zones/12", a)
	}
	sel := form.Find(`select[name="map_layers"]`)
	if sel.Length() != 1 {
		t.Fatalf("select[name=map_layers] count = %d, want 1", sel.Length())
	}
	var vals []string
	sel.Find("option").Each(func(_ int, s *goquery.Selection) {
		vals = append(vals, s.AttrOr("value", ""))
	})
	if strings.Join(vals, ",") != "npc,object,both,none,services" {
		t.Errorf("map_layers option order = %v, want [npc object both none services]", vals)
	}
	if !strings.Contains(strings.TrimSpace(form.Find("label").First().Text()), "Map pins") {
		t.Errorf("toolbar label = %q, want Map pins prefix", strings.TrimSpace(form.Find("label").First().Text()))
	}
	if form.Find("label select").Length() != 1 {
		t.Error("Map pins label must wrap the map_layers select")
	}
	if got := strings.TrimSpace(form.Find(`button[type="submit"]`).Text()); got != "Update map" {
		t.Errorf("toolbar submit text = %q, want Update map", got)
	}

	// 5. Right column: Dungeons card (real links) and Quests preview card.
	rstack := split.Find(".r-stack")
	if rstack.Length() != 1 {
		t.Fatalf("r-stack count = %d, want 1", rstack.Length())
	}
	dsec := rstack.Find(`section[aria-label="Dungeons in this zone"]`)
	if dsec.Length() != 1 {
		t.Fatalf("Dungeons in this zone card count = %d, want 1", dsec.Length())
	}
	if dsec.Find(`a[href="/dungeons/36"]`).Length() != 1 {
		t.Error("Dungeons card missing real /dungeons/36 link")
	}
	qsec := rstack.Find(`section[aria-label="Quests in this zone"]`)
	if qsec.Length() != 1 {
		t.Fatalf("Quests in this zone card count = %d, want 1", qsec.Length())
	}
	if got := strings.TrimSpace(qsec.Find("h2").Text()); got != "Quests in this zone (14)" {
		t.Errorf("quests card h2 = %q, want Quests in this zone (14)", got)
	}
	if n := qsec.Find(".zn-qlist li").Length(); n != 12 {
		t.Errorf("quest preview links = %d, want 12 (cap)", n)
	}
	if !strings.Contains(qsec.Text(), "Showing 12 of the 14 quests listed on this page") {
		t.Errorf("quest preview note missing count explanation: %q", qsec.Text())
	}

	// 6. Drawers: checklist holds ALL rows (14), closed by default, Fields drawer
	// holds every tr[data-field], roster drawers closed.
	chk := zoneS7FindDetails(doc, "Zone quest checklist")
	if len(chk) != 1 {
		t.Fatalf("Zone quest checklist details count = %d, want 1", len(chk))
	}
	if _, hasOpen := chk[0].Attr("open"); hasOpen {
		t.Error("Zone quest checklist drawer must be closed by default")
	}
	if n := chk[0].Find("input[data-quest-check]").Length(); n != 14 {
		t.Errorf("checklist checkboxes = %d, want 14 (all rows)", n)
	}
	if n := chk[0].Find("tr[data-checklist-quest]").Length(); n != 14 {
		t.Errorf("checklist rows = %d, want 14", n)
	}
	if n := chk[0].Find(`a[href^="/quests/"]`).Length(); n != 14 {
		t.Errorf("checklist quest links = %d, want 14", n)
	}
	fdraw := zoneS7FindDetails(doc, "Fields & provenance")
	if len(fdraw) != 1 {
		t.Fatalf("Fields & provenance details count = %d, want 1", len(fdraw))
	}
	if _, hasOpen := fdraw[0].Attr("open"); hasOpen {
		t.Error("Fields & provenance drawer must be closed by default")
	}
	allFields := doc.Find("tr[data-field]").Length()
	inDrawer := fdraw[0].Find("tr[data-field]").Length()
	if allFields == 0 || inDrawer != allFields {
		t.Errorf("tr[data-field] inside Fields drawer = %d of %d total, want all", inDrawer, allFields)
	}
	for _, sum := range []string{"NPCs in this zone (1)", "Objects in this zone (1)"} {
		d := zoneS7FindDetails(doc, sum)
		if len(d) != 1 {
			t.Errorf("%s details count = %d, want 1", sum, len(d))
			continue
		}
		if _, hasOpen := d[0].Attr("open"); hasOpen {
			t.Errorf("%s drawer must be closed by default", sum)
		}
	}

	// 7. Scripts: zonemap.js and tooltips.js each present once.
	if n := doc.Find(`script[src="/static/zonemap.js"][defer]`).Length(); n != 1 {
		t.Errorf("zonemap.js script count = %d, want 1", n)
	}
	if n := doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); n != 1 {
		t.Errorf("tooltips.js script count = %d, want 1", n)
	}
}

// Locked S7 B: no dungeon links -> no Dungeons in this zone card (never an
// empty heading panel); single-column split when the right column is empty.
func TestZoneDetailS7BOmitsEmptyDungeonsCard(t *testing.T) {
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det:  &oracle2.ZoneDetail{ID: "20", Name: "Empty Zone", State: "ok"},
	}
	body := renderZoneS7(t, q, false, "/zones/20")
	doc := semtest.ParseHTML(t, body)
	if n := doc.Find(`section[aria-label="Dungeons in this zone"]`).Length(); n != 0 {
		t.Errorf("empty zone Dungeons card count = %d, want 0", n)
	}
	visible := doc.Find("main").Clone()
	visible.Find("details").Remove()
	if strings.Contains(visible.Text(), "Dungeons in this zone") {
		t.Error("visible page still renders an empty Dungeons in this zone heading")
	}
	if doc.Find(".map-split-b.zn-split-single").Length() != 1 {
		t.Error("empty right column should collapse map-split-b to one column")
	}
	// Drawers still render honest zero-count summaries.
	for _, sum := range []string{"Zone quest checklist", "NPCs in this zone (0)", "Objects in this zone (0)", "Fields & provenance"} {
		if len(zoneS7FindDetails(doc, sum)) != 1 {
			t.Errorf("missing %q drawer on empty zone", sum)
		}
	}
}

// Locked S7 B derived-dungeon case still renders the card with derived label.
func TestZoneDetailS7BDerivedDungeonCardShown(t *testing.T) {
	uimap := int64(1436)
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID: "40", Name: "Westfall", State: "ok", UIMapID: &uimap,
			Pins: []oracle2.ZonePin{{Kind: "dungeon", ID: "36", Name: "Deadmines"}},
		},
	}
	body := renderZoneS7(t, q, false, "/zones/40")
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-label="Dungeons in this zone"]`)
	if sec.Length() != 1 {
		t.Fatalf("derived dungeon card count = %d, want 1", sec.Length())
	}
	if sec.Find(`a[href="/dungeons/36"]`).Length() != 1 {
		t.Error("derived card missing /dungeons/36 link")
	}
	if !strings.Contains(sec.Text(), "(entrance on this map, derived)") {
		t.Error("derived card missing derived label")
	}
}

// Locked S7 /zones index: clean unframed filter card, exact table headers and
// .col-id class on the ID column (kept in DOM, hidden <768px via CSS).
func TestZonesIndexS7BCleanPattern(t *testing.T) {
	q := &stubZonesQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ZoneBrowseRow{
			{ID: "12", Name: "Elwynn Forest", State: "ok"},
			{ID: "44", Name: "Duskwood", State: "ok"},
		},
		total:     2,
		mainZones: 2,
		opts: &oracle2.ZoneBrowseOptions{
			States:     []string{"no_uimap", "ok", "quest_sort"},
			Continents: []int64{0, 1},
		},
	}
	rec := zoneRun(q, "/zones", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	form := doc.Find("form.bfilters.bfilters-clean")
	if form.Length() != 1 {
		t.Fatalf("clean filter form count = %d, want 1", form.Length())
	}
	// No outer bordered/panel wrapper between the filter form and <main>.
	form.Parents().Each(func(_ int, s *goquery.Selection) {
		if s.Is("main") {
			return
		}
		cls := s.AttrOr("class", "")
		if strings.Contains(cls, "bg-base-200") || strings.Contains(cls, "border-neutral") || strings.Contains(cls, "rounded-box") {
			t.Errorf("filter form has an outer wrapper card ancestor class %q", cls)
		}
	})
	if !strings.Contains(body, ".zn-idx .bfilters-clean { background: #14161a; border: 1px solid #23262c; border-radius: 12px; padding: 12px 14px;") {
		t.Error("bfilters-clean panel CSS missing")
	}
	if !strings.Contains(body, ".zn-idx .col-id { display: none; }") {
		t.Error("col-id mobile display:none CSS missing")
	}
	var vals []string
	form.Find("select option").Each(func(_ int, s *goquery.Selection) {
		vals = append(vals, s.AttrOr("value", ""))
	})
	if strings.Join(vals, ",") != ",no_uimap,ok,quest_sort,,0,1" {
		t.Errorf("filter option value order = %v, want empty+3 states+empty+2 continents", vals)
	}
	headers := doc.Find("table.results thead th")
	if headers.Length() != 3 {
		t.Fatalf("thead th count = %d, want 3", headers.Length())
	}
	for i, want := range []string{"Zone", "Level", "ID"} {
		if got := strings.TrimSpace(headers.Eq(i).Text()); got != want {
			t.Errorf("header %d = %q, want %q", i, got, want)
		}
	}
	if got := headers.Eq(2).AttrOr("class", ""); !strings.Contains(got, "col-id") {
		t.Errorf("ID th class = %q, want col-id", got)
	}
	rows := doc.Find("table.results tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("row count = %d, want 2", rows.Length())
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() != 3 {
			t.Errorf("row %d td count = %d, want 3 (ID td kept in DOM)", i, tds.Length())
		}
		if got := tds.Eq(2).AttrOr("class", ""); !strings.Contains(got, "col-id") {
			t.Errorf("row %d ID td class = %q, want col-id", i, got)
		}
	})
	// Bracketed zone links stay on the Zone column.
	if got := strings.TrimSpace(rows.Eq(0).Find("td").Eq(0).Find("a").Text()); got != "[Elwynn Forest]" {
		t.Errorf("row 0 zone link = %q, want [Elwynn Forest]", got)
	}
}
