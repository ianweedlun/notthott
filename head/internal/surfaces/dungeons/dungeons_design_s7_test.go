package dungeons

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Locked S7 B (owner-locked 2026-12-30): the /dungeons index uses the shared
// clean unframed index pattern — .idx-wrap with one .bfilters-clean card, a
// mint Filter button, a hairline table and the exact 4-column header. Every
// existing option value / row contract stays untouched.
func TestS7BDungeonsIndexUnframedAndClean(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.DungeonBrowseRow{
			{ID: "531", Name: "Ahn'Qiraj Temple", InstanceType: "raid", EncounterCount: int64Ptr(9), ZoneName: "Silithus"},
			{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)},
		},
		total: 2,
		types: []string{"dungeon", "raid"},
	}
	req := httptest.NewRequest(http.MethodGet, "/dungeons", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if n := doc.Find("div.idx-wrap").Length(); n != 1 {
		t.Errorf("div.idx-wrap count = %d, want 1", n)
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Dungeons" {
		t.Errorf("h1 = %q, want Dungeons", got)
	}
	form := doc.Find("form.bfilters.bfilters-clean").First()
	if form.Length() != 1 {
		t.Fatalf("form.bfilters.bfilters-clean count = %d, want 1", doc.Find("form.bfilters.bfilters-clean").Length())
	}
	if n := form.ParentsFiltered(".rounded-box, .bg-base-200, .sec-card").Length(); n != 0 {
		t.Errorf("filter card sits inside %d outer bordered card(s) (box-in-box)", n)
	}
	labels := form.Find("label.fg-col")
	if labels.Length() < 2 {
		t.Fatalf("fg-col labels = %d, want >= 2", labels.Length())
	}
	labels.Each(func(_ int, s *goquery.Selection) {
		if s.Find("span").Length() != 1 || s.Find("input, select").Length() != 1 {
			t.Errorf("fg-col wrapper malformed: %q", s.Text())
		}
	})
	if btn := form.Find("button.bf-btn"); btn.Length() != 1 || strings.TrimSpace(btn.Text()) != "Filter" {
		t.Errorf("mint Filter button count=%d text=%q", btn.Length(), strings.TrimSpace(btn.Text()))
	}

	var typeVals []string
	form.Find(`select[name="type"] option`).Each(func(_ int, o *goquery.Selection) {
		typeVals = append(typeVals, o.AttrOr("value", ""))
	})
	if got := strings.Join(typeVals, "|"); got != "|dungeon|raid" {
		t.Errorf("type option values = %q, want |dungeon|raid", got)
	}

	var heads []string
	doc.Find("table.results thead th").Each(func(_ int, s *goquery.Selection) {
		heads = append(heads, strings.TrimSpace(s.Text()))
	})
	if got := strings.Join(heads, "|"); got != "Dungeon|Type|Encounters|Zone" {
		t.Errorf("thead = %q, want Dungeon|Type|Encounters|Zone", got)
	}
	if n := doc.Find(`table.results thead th.col-enc`).Length(); n != 1 {
		t.Errorf("Encounters th.col-enc count = %d, want 1", n)
	}
	if n := doc.Find(`table.results tbody tr td.col-enc`).Length(); n == 0 {
		t.Error("Encounters td.col-enc missing (must stay in DOM for mobile hide)")
	}
	if n := doc.Find(`table.results thead th.dungeons-zone-col`).Length(); n != 1 {
		t.Errorf("Zone th.dungeons-zone-col count = %d, want 1", n)
	}
	rows := doc.Find("table.results tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("rows = %d, want 2", rows.Length())
	}
	rows.Each(func(i int, tr *goquery.Selection) {
		if cells := tr.Find("td"); cells.Length() != 4 {
			t.Errorf("row %d td count = %d, want 4 (hidden columns stay in DOM)", i, cells.Length())
		}
	})
	if rmeta := doc.Find("p.rmeta").First(); rmeta.Length() != 1 || !strings.HasPrefix(strings.Join(strings.Fields(rmeta.Text()), " "), "Showing ") {
		t.Errorf("p.rmeta malformed: %q", rmeta.Text())
	}

	for _, css := range []string{
		".dg-index .idx-wrap { min-width: 0; }",
		"form.bfilters-clean { margin: 12px 0 14px; padding: 12px 14px; background-color: #14161a; border: 1px solid #23262c; border-radius: 12px; display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-end; }",
		"height: 34px;",
		"background-color: #5eb98a;",
		"table.results.res-t .col-enc { display: none; }",
		"table.results .dungeons-zone-col { display: none; }",
	} {
		if !strings.Contains(body, css) {
			t.Errorf("/dungeons missing scoped S7 CSS %q", css)
		}
	}
	for _, banned := range []string{"preview-bar", "data-view-panel", "data-v=", "break-all"} {
		if strings.Contains(body, banned) {
			t.Errorf("/dungeons contains banned marker %q", banned)
		}
	}
}

func s7DesignDetailRequest(t *testing.T) (string, *oracle2.DungeonRecord) {
	t.Helper()
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "1436.png"), 1002, 668)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)

	rec := deadminesStubRec()
	rec.MinLevel = int64Ptr(17)
	rec.MaxLevelSuggestion = int64Ptr(26)
	rec.MaxPlayers = int64Ptr(5)
	rec.GroupFinderActivities = []oracle2.DungeonActivity{
		{ID: 799, DifficultyName: "Normal", MinLevel: int64Ptr(17), MaxLevelSuggestion: int64Ptr(26), MaxPlayers: int64Ptr(5)},
	}
	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
			rec:        rec,
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: []oracle2.StatementRow{
			{Kind: "item_source", EntityID: "1206", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 0.3, "source_id": 643, "source_kind": "npc"}]`},
		},
		metaRows: []oracle2.StatementRow{
			{Kind: "item", EntityID: "1206", Property: "name", ValueJSON: `"Moss Agate"`},
			{Kind: "item", EntityID: "1206", Property: "icon_id", ValueJSON: `134105`},
			{Kind: "item", EntityID: "1206", Property: "quality", ValueJSON: `2`},
		},
	}
	recut := newDetailReq(t, "/dungeons/36", q)
	if recut.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %.300s)", recut.Code, recut.Body.String())
	}
	return recut.Body.String(), rec
}

// TestS7BDungeonDetailLockedLayout pins the owner-locked S7 B dungeon detail
// structure: .zhead summary band with hero-sum-card fact-grid + one JSON link,
// side-by-side .map-split-b (unified Getting there card holding both coords and
// the entrance map figure | Encounters + hairline Group finder sub-block),
// full-width Loot card with visible Item/Boss source/Chance columns (Source
// kept in DOM, hidden), and unframed bottom drawers.
func TestS7BDungeonDetailLockedLayout(t *testing.T) {
	body, _ := s7DesignDetailRequest(t)
	doc := semtest.ParseHTML(t, body)

	// Header & summary band.
	if n := doc.Find(".zhead.dg-zhead").Length(); n != 1 {
		t.Errorf(".zhead.dg-zhead count = %d, want 1", n)
	}
	if got := strings.TrimSpace(doc.Find(".zhead h1").First().Text()); got != "Deadmines" {
		t.Errorf("header h1 = %q, want Deadmines", got)
	}
	if n := doc.Find(".zhead .level-range").Length(); n != 1 {
		t.Errorf(".zhead .level-range count = %d, want 1", n)
	}
	if n := doc.Find(".hero-sum-card .fact-grid .fg-cell").Length(); n != 4 {
		t.Errorf("hero-sum-card fact-grid cells = %d, want 4", n)
	}
	if got := strings.TrimSpace(doc.Find(".meta-strip .id-mono").First().Text()); got != "#36" {
		t.Errorf(".meta-strip #id chip = %q, want #36", got)
	}
	jsonLinks := doc.Find(`a[href="/api/v1/dungeons/36"]`)
	if jsonLinks.Length() != 1 {
		t.Fatalf("Raw data (JSON) link count = %d, want exactly 1", jsonLinks.Length())
	}
	if got := strings.TrimSpace(jsonLinks.Text()); got != "Raw data (JSON)" {
		t.Errorf("JSON link text = %q, want Raw data (JSON)", got)
	}

	// Side-by-side pair: one .map-split-b grid with the unified Getting there
	// card (coords + map figure share the card) and the Encounters card.
	split := doc.Find(".map-split-b.dg-map-split-b")
	if split.Length() != 1 {
		t.Fatalf(".map-split-b count = %d, want 1", split.Length())
	}
	if got := split.Children().Length(); got != 2 {
		t.Errorf(".map-split-b children = %d, want 2 columns", got)
	}
	card := doc.Find(".sec-card.dg-getting-card")
	if card.Length() != 1 {
		t.Fatalf(".sec-card.dg-getting-card count = %d, want 1", card.Length())
	}
	gtSec := card.Find(`section[aria-labelledby="getting-there-heading"]`)
	mapSec := card.Find(`section[aria-labelledby="entrance-map-heading"]`)
	if gtSec.Length() != 1 || mapSec.Length() != 1 {
		t.Fatalf("getting-there/map sections inside unified card = %d/%d, want 1/1", gtSec.Length(), mapSec.Length())
	}
	if n := card.Find("figure").Length(); n != 1 {
		t.Errorf("entrance map figure inside unified card = %d, want 1", n)
	}
	if n := gtSec.Find("figure").Length(); n != 0 {
		t.Error("figure must live in the entrance-map section, not the Getting there line section")
	}
	coordsLine := doc.Find(".dg-g-line").First()
	if coordsLine.Length() != 1 {
		t.Fatal("missing .dg-g-line entrance coords line")
	}
	if !strings.Contains(coordsLine.Text(), "38.2, 77.5") {
		t.Errorf("entrance line missing bare coords: %q", coordsLine.Text())
	}
	if strings.Contains(coordsLine.Text(), "%") {
		t.Errorf("entrance coords line leaks a percent sign: %q", coordsLine.Text())
	}
	// Map stage contract: relative stage with absolute img + svg children.
	stage := mapSec.Find(".dg-map-stage")
	if stage.Length() != 1 {
		t.Errorf(".dg-map-stage count = %d, want 1", stage.Length())
	}
	if n := stage.ChildrenFiltered("img").Length(); n != 1 {
		t.Errorf(".dg-map-stage direct img children = %d, want 1", n)
	}
	if n := stage.ChildrenFiltered("svg").Length(); n != 1 {
		t.Errorf(".dg-map-stage direct svg children = %d, want 1", n)
	}

	// Encounters card: ID | Encounter only, no adjacent Boss duplicate column.
	encCard := doc.Find(".sec-card.dg-enc-card")
	if encCard.Length() != 1 {
		t.Fatalf(".sec-card.dg-enc-card count = %d, want 1", encCard.Length())
	}
	encHeads := encCard.Find("table thead th")
	if encHeads.Length() != 2 {
		t.Errorf("encounter table headers = %d, want 2", encHeads.Length())
	}
	if got := strings.Join([]string{strings.TrimSpace(encHeads.Eq(0).Text()), strings.TrimSpace(encHeads.Eq(1).Text())}, "|"); got != "ID|Encounter" {
		t.Errorf("encounter headers = %q, want ID|Encounter", got)
	}
	if encCard.Find("table thead th").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "Boss"
	}).Length() != 0 {
		t.Error("encounter table still renders a duplicate Boss column")
	}
	// Hairline Group finder sub-block inside the Encounters card.
	gf := encCard.Find(".dg-gf-sub")
	if gf.Length() != 1 {
		t.Errorf("group finder sub-block count = %d, want 1", gf.Length())
	}
	if got := strings.TrimSpace(gf.Find("h3").First().Text()); got != "Group finder" {
		t.Errorf("group finder h3 = %q, want Group finder", got)
	}
	if got := strings.TrimSpace(gf.Find("li[data-activity-id]").First().Text()); got != "Normal · levels 17–26 · 5 players" {
		t.Errorf("group finder activity line = %q", got)
	}
	if n := gf.Find("table, .sec-card, .bg-base-200, .rounded-box").Length(); n != 0 {
		t.Errorf("group finder sub-block nests %d card/box elements", n)
	}

	// Loot section: full-width card + drawer sibling OUTSIDE the card.
	lootSec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if lootSec.Length() != 1 {
		t.Fatalf("loot section count = %d, want 1", lootSec.Length())
	}
	lootCard := lootSec.Find(".sec-card.dg-loot-card")
	if lootCard.Length() != 1 {
		t.Fatalf("loot .sec-card.dg-loot-card count = %d, want 1", lootCard.Length())
	}
	if n := lootCard.Find("details").Length(); n != 0 {
		t.Errorf("loot card contains %d nested <details> (drawer must sit outside the card)", n)
	}
	lootDrawer := lootSec.Find("details.dg-drawer")
	if lootDrawer.Length() != 1 {
		t.Fatalf("loot provenance drawer count = %d, want 1", lootDrawer.Length())
	}
	if got := strings.TrimSpace(lootDrawer.Find("summary").First().Text()); got != "Loot source layers & provenance" {
		t.Errorf("loot drawer summary = %q", got)
	}
	lootHeads := lootCard.Find("table.dungeons-loot-table thead th")
	if lootHeads.Length() != 4 {
		t.Errorf("loot headers in DOM = %d, want 4 (Source stays in DOM)", lootHeads.Length())
	}
	if n := lootCard.Find("table.dungeons-loot-table thead th.dungeons-loot-basis-col").Length(); n != 1 {
		t.Errorf("hidden Source th count = %d, want 1", n)
	}
	lootRows := lootCard.Find("table.dungeons-loot-table tbody tr")
	if lootRows.Length() != 1 {
		t.Fatalf("loot rows = %d, want 1", lootRows.Length())
	}
	if cells := lootRows.First().Find("td"); cells.Length() != 4 {
		t.Errorf("loot row td count = %d, want 4", cells.Length())
	}
	if n := lootCard.Find(`img[src="/icons/134105.png"]`).Length(); n != 1 {
		t.Errorf("loot item 22px icon img count = %d, want 1", n)
	}
	if n := lootCard.Find(`a[href="/items/1206"][data-notthott="item:1206"]`).Length(); n != 1 {
		t.Errorf("loot item tooltip link count = %d, want 1", n)
	}

	// Bottom drawers stack holds the Data & provenance drawer, closed.
	stack := doc.Find(".drawers-stack")
	if stack.Length() != 1 {
		t.Errorf(".drawers-stack count = %d, want 1", stack.Length())
	}
	if n := stack.Find("details.dg-drawer > summary").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "Data & provenance"
	}).Length(); n != 1 {
		t.Errorf("Data & provenance drawer summary count = %d, want 1", n)
	}
	stack.Find("details").Each(func(_ int, d *goquery.Selection) {
		if _, hasOpen := d.Attr("open"); hasOpen {
			t.Error("drawer must be closed by default")
		}
	})

	for _, css := range []string{
		".map-split-b.dg-map-split-b { display: grid; grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr); gap: 20px; align-items: start; }",
		".dg-map-stage > img, .dg-map-stage > svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }",
		"table.dungeons-loot-table .dungeons-loot-basis-col { display: none; }",
		".drawers-stack { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; min-width: 0; margin-top: 16px; }",
		".zhead.dg-zhead { background: #14161a; border: 1px solid #2e3239; border-radius: 12px; padding: 16px 20px; min-width: 0; }",
	} {
		if !strings.Contains(body, css) {
			t.Errorf("detail page missing scoped S7 CSS %q", css)
		}
	}
	for _, banned := range []string{"preview-bar", "data-view-panel", "data-v=", "break-all", "ml-1.5"} {
		if strings.Contains(body, banned) {
			t.Errorf("detail page contains banned marker %q", banned)
		}
	}
}

// TestS7BLootQualityColorAndMeta pins the presentation-only item-quality
// colour mapping and the batched meta parse (no per-row HTTP).
func TestS7BLootQualityColorAndMeta(t *testing.T) {
	collected := []collectedLoot{{itemID: "1206", npcID: 643, property: "designed", layer: "world:polestar"}}
	meta := []oracle2.StatementRow{
		{Kind: "item", EntityID: "1206", Property: "name", ValueJSON: `"Moss Agate"`},
		{Kind: "item", EntityID: "1206", Property: "icon_id", ValueJSON: `134105`},
		{Kind: "item", EntityID: "1206", Property: "quality", ValueJSON: `2`},
	}
	rows := buildLootRows(collected, map[int64]string{643: "Sneed"}, meta)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].Quality != 2 || rows[0].IconID != 134105 {
		t.Errorf("quality/icon = %d/%d, want 2/134105", rows[0].Quality, rows[0].IconID)
	}
	if got := lootQualityColor(2); got != "#1eff00" {
		t.Errorf("lootQualityColor(2) = %q, want #1eff00", got)
	}
	if got := lootQualityColor(99); got != "" {
		t.Errorf("lootQualityColor(99) = %q, want empty", got)
	}
}
