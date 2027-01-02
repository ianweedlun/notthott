package records_test

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestItemSourceMapCapsPinsDedupesAndCoords(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1436.png"), 2000, 1000)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	var srcEntries []string
	for i := 1; i <= 50; i++ {
		nid := 5000 + i
		srcEntries = append(srcEntries, fmt.Sprintf(`{"source_id":%d,"source_kind":"npc","chance":12.5}`, nid))
	}
	itemSrcArr := "[" + strings.Join(srcEntries, ",") + "]"
	// Build one multi-point statement per NPC so fakeExtraQuerier entity filter matches cleanly.
	var stmts []oracle2.StatementRow
	stmts = append(stmts, stmtRow("item_source", "2589", "designed", "world:polestar", itemSrcArr))
	stmts = append(stmts, stmtRow("item_source", "2589", "recorded", "world:eglink", itemSrcArr))
	for i := 1; i <= 50; i++ {
		nid := 5000 + i
		// 3 spawn points per NPC -> one pin per distinct NPC on the map.
		arr := fmt.Sprintf(`[{"x":%.2f,"y":%.2f,"map":40},{"x":%.2f,"y":%.2f,"map":40},{"x":%.2f,"y":%.2f,"map":40}]`,
			float64(i), float64(i%40)+0.25, float64(i)+0.5, float64(i%40)+1.0, float64(i)+1.0, float64(i%40)+2.0)
		stmts = append(stmts, stmtRow("npc_spawn", strconv.Itoa(nid), "points", "world:questie", arr))
		stmts = append(stmts, stmtRow("npc_spawn", strconv.Itoa(nid), "points", "world:polestar", `[{"x":-9000,"y":-500,"map":40}]`))
	}
	// Polestar-only NPC and (-1,-1) sentinel NPC must never be plotted.
	stmts = append(stmts, stmtRow("item_source", "2589", "chance", "world:polestar", `{"source_id":9999,"source_kind":"npc","chance":5}`))
	stmts = append(stmts, stmtRow("npc_spawn", "9999", "points", "world:polestar", `[{"x":-8000,"y":-100,"map":40}]`))
	stmts = append(stmts, stmtRow("item_source", "2589", "recorded", "world:eglink", `[{"source_id":8888,"source_kind":"npc"}]`))
	stmts = append(stmts, stmtRow("npc_spawn", "8888", "points", "world:questie", `[{"x":-1,"y":-1,"map":40}]`))

	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"item:2589": {fieldRow("item", "2589", "name", `"Linen Cloth"`)},
		},
		stmts: append(stmts,
			stmtRow("zone", "40", "name", "client", `"Westfall"`),
			stmtRow("zone", "40", "uimap_id", "client", "1436"),
		),
		names: map[oracle2.EntityRef]string{{Kind: "zone", ID: "40"}: "Westfall"},
	}

	body := getDetailHTML(t, newExtraRouter(q), "/items/2589")
	doc := semtest.ParseHTML(t, body)

	// Clean single-winner UI: the legacy Source map section is no longer
	// rendered on item detail pages — no section, no anchor, no pins, no art.
	if got := doc.Find("section[data-section='item-source-map']").Length(); got != 0 {
		t.Fatalf("legacy Source map section still rendered: %d", got)
	}
	if got := doc.Find("#item-source-map").Length(); got != 0 {
		t.Errorf("legacy #item-source-map anchor target count = %d, want 0", got)
	}
	if got := doc.Find("a[href='#item-source-map']").Length(); got != 0 {
		t.Errorf("legacy nav Source map link count = %d, want 0", got)
	}
	if got := doc.Find("circle[data-pin='1']").Length(); got != 0 {
		t.Errorf("item page rendered %d map pins, want 0", got)
	}
	if got := doc.Find("img[src='/map-art/1436.png']").Length(); got != 0 {
		t.Errorf("item page rendered legacy source map art")
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}

	// The clean Sources table stays untouched (30-row cap and dedupe intact).
	srcSec := doc.Find("section[data-section='item-sources']")
	trs := srcSec.Find("table.sources-table tbody tr")
	if srcSec.Length() != 1 || trs.Length() != 30 {
		t.Fatalf("existing Sources table altered: len=%d rows=%d", srcSec.Length(), trs.Length())
	}
	if !strings.Contains(srcSec.Text(), "How to obtain") {
		t.Errorf("Sources section missing single How to obtain heading: %q", srcSec.Text())
	}
	if strings.Contains(srcSec.Text(), "world:") || strings.Contains(srcSec.Text(), "item_source") || strings.Contains(srcSec.Text(), "annot:") {
		t.Errorf("visible Sources section leaks layer tokens: %q", srcSec.Text())
	}
	seenHref := map[string]bool{}
	trs.Each(func(_ int, tr *goquery.Selection) {
		href, ok := tr.Find("a[href^='/npcs/']").First().Attr("href")
		if !ok || href == "" {
			t.Errorf("source row missing /npcs/ link: %q", tr.Text())
			return
		}
		if seenHref[href] {
			t.Errorf("duplicate source NPC row %s", href)
		}
		seenHref[href] = true
	})
	if len(seenHref) != 30 {
		t.Fatalf("unique source NPC links = %d, want 30 (50 distinct sources capped at 30)", len(seenHref))
	}
}

func TestItemSourceMapTwoZonesAndEmptyStates(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1401.png"), 800, 600)
	writePNGSized(t, filepath.Join(artDir, "1402.png"), 800, 600)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	var src []string
	var stmts []oracle2.StatementRow
	// Area 101: 8 distinct NPCs (map 1). Area 102: 6 distinct NPCs (>=5 -> map 2).
	for i := 1; i <= 14; i++ {
		nid := 7000 + i
		src = append(src, fmt.Sprintf(`{"source_id":%d,"source_kind":"npc"}`, nid))
		area := 102
		if i <= 8 {
			area = 101
		}
		stmts = append(stmts, stmtRow("npc_spawn", strconv.Itoa(nid), "points", "world:questie",
			fmt.Sprintf(`[{"x":10,"y":20,"map":%d}]`, area)))
	}
	stmts = append(stmts,
		stmtRow("item_source", "9001", "designed", "world:eglink", "["+strings.Join(src, ",")+"]"),
		stmtRow("zone", "101", "uimap_id", "client", "1401"),
		stmtRow("zone", "102", "uimap_id", "client", "1402"),
		stmtRow("zone", "101", "name", "client", `"Zone Alpha"`),
		stmtRow("zone", "102", "name", "client", `"Zone Beta"`),
	)
	// Item 9002: only 1 positioned NPC -> 1 pin singular caption grammar check.
	stmts = append(stmts,
		stmtRow("item_source", "9002", "designed", "world:eglink", `[{"source_id":8001,"source_kind":"npc"}]`),
		stmtRow("npc_spawn", "8001", "points", "world:questie", `[{"x":12,"y":34,"map":101}]`),
		// Item 9003: source NPCs with ONLY polestar yards + (-1,-1) sentinel -> 0 positioned.
		stmtRow("item_source", "9003", "designed", "world:polestar", `[{"source_id":8002,"source_kind":"npc"}]`),
		stmtRow("npc_spawn", "8002", "points", "world:polestar", `[{"x":-1234.5,"y":678.9,"map":101}]`),
		stmtRow("npc_spawn", "8002", "points", "world:questie", `[{"x":-1,"y":-1,"map":101}]`),
	)
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"item:9001": {fieldRow("item", "9001", "name", `"Two Zone Item"`)},
			"item:9002": {fieldRow("item", "9002", "name", `"One Source Item"`)},
			"item:9003": {fieldRow("item", "9003", "name", `"Polestar Only Item"`)},
			"item:2770": {fieldRow("item", "2770", "name", `"No Source Item"`)},
		},
		stmts: stmts,
		names: map[oracle2.EntityRef]string{},
	}
	h := newExtraRouter(q)

	// Clean single-winner UI: item detail pages no longer render the legacy
	// Source map section (zero zones maps, pins, art) — only the Sources table.
	body := getDetailHTML(t, h, "/items/9001")
	doc := semtest.ParseHTML(t, body)
	if got := doc.Find("section[data-section='item-source-map']").Length(); got != 0 {
		t.Fatalf("legacy Source map section still rendered: %d", got)
	}
	if got := doc.Find("#item-source-map").Length(); got != 0 {
		t.Errorf("legacy #item-source-map anchor target count = %d, want 0", got)
	}
	if got := doc.Find("a[href='#item-source-map']").Length(); got != 0 {
		t.Errorf("legacy nav Source map link count = %d, want 0", got)
	}
	if got := doc.Find("figure.record-map").Length(); got != 0 {
		t.Errorf("item page rendered %d legacy zone maps, want 0", got)
	}
	if got := doc.Find("circle[data-pin='1']").Length(); got != 0 {
		t.Errorf("item page rendered %d map pins, want 0", got)
	}
	if got := doc.Find("img[src^='/map-art/']").Length(); got != 0 {
		t.Errorf("item page rendered legacy map art")
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}
	// The clean Sources table still lists every distinct positioned source NPC.
	srcSec := doc.Find("section[data-section='item-sources']")
	if got := srcSec.Find("table.sources-table tbody tr").Length(); got != 14 {
		t.Fatalf("sources table rows = %d, want 14 unique source NPCs", got)
	}

	oneBody := getDetailHTML(t, h, "/items/9002")
	oneDoc := semtest.ParseHTML(t, oneBody)
	if got := oneDoc.Find("section[data-section='item-source-map']").Length(); got != 0 {
		t.Errorf("item 9002 legacy Source map section count = %d, want 0", got)
	}
	if got := oneDoc.Find("circle[data-pin='1']").Length(); got != 0 {
		t.Errorf("item 9002 rendered %d map pins, want 0", got)
	}
	oneSec := oneDoc.Find("section[data-section='item-sources']")
	if got := oneSec.Find("table.sources-table tbody tr").Length(); got != 1 {
		t.Errorf("item 9002 sources rows = %d, want 1", got)
	}
	if oneTxt := oneSec.Text(); !strings.Contains(oneTxt, "1 source") || strings.Contains(oneTxt, "1 sources") || strings.Contains(oneTxt, "1 pins") {
		t.Errorf("1-source caption grammar wrong: %q", oneTxt)
	}

	for _, id := range []string{"9003", "2770"} {
		body := getDetailHTML(t, h, "/items/"+id)
		d := semtest.ParseHTML(t, body)
		s := d.Find("section[data-section='item-source-map']")
		if s.Length() != 0 {
			t.Fatalf("item %s still renders legacy Source map section: %d", id, s.Length())
		}
		if d.Find("figure.record-map").Length() != 0 || d.Find("circle[data-pin='1']").Length() != 0 || d.Find("img[src^='/map-art/']").Length() != 0 {
			t.Errorf("item %s rendered legacy map art/pins", id)
		}
		// Provenance-only map caption must not leak into clean page HTML.
		if strings.Contains(body, "No verified world:questie source positions") || strings.Contains(body, "world:questie") {
			t.Errorf("item %s leaked provenance-only map caption", id)
		}
		if d.Find("footer details.prov-drawer").Length() != 0 {
			t.Errorf("item %s rendered a footer provenance drawer", id)
		}
	}
	// Item 9003 keeps its single source row; item 2770 (no item_source) keeps an
	// honest empty state: no sources section/table and no fabricated rows.
	d9003 := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/9003"))
	if got := d9003.Find("section[data-section='item-sources'] table.sources-table tbody tr").Length(); got != 1 {
		t.Errorf("item 9003 sources rows = %d, want 1", got)
	}
	d2770 := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/2770"))
	if got := d2770.Find("section[data-section='item-sources']").Length(); got != 0 {
		t.Errorf("item 2770 (no item_source) sources section count = %d, want 0", got)
	}
	if got := d2770.Find("table.sources-table").Length(); got != 0 {
		t.Errorf("item 2770 (no item_source) sources table count = %d, want 0", got)
	}
	if !strings.Contains(d2770.Text(), "No Source Item") {
		t.Errorf("item 2770 page lost the item name")
	}
}

func TestSpellTrainerMapAndLabelHygiene(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1456.png"), 1200, 900)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	stmts := []oracle2.StatementRow{
		stmtRow("trainer_service", "10", "trainers", "world:eglink", `[
			{"npc_id":3047,"level":0,"costs":{},"rank_text":"Apprentice"},
			{"npc_id":3047,"level":10,"costs":{},"rank_text":"Journeyman"},
			{"npc_id":4568,"level":0,"costs":{},"rank_text":"Artisan"},
			{"npc_id":7777,"level":0,"costs":{},"rank_text":"Unpositioned"}
		]`),
		stmtRow("npc_spawn", "3047", "points", "world:questie", `[{"x":22.76,"y":14.53,"map":1638}]`),
		stmtRow("npc_spawn", "4568", "points", "world:questie", `[{"x":85.14,"y":10.03,"map":1497}]`),
		stmtRow("npc_spawn", "7777", "points", "world:polestar", `[{"x":-5000,"y":100,"map":1638}]`),
		stmtRow("zone", "1638", "uimap_id", "client", "1456"),
		stmtRow("zone", "1497", "uimap_id", "client", "1458"),
		stmtRow("zone", "1638", "name", "client", `"Tirisfal Glades"`),
		stmtRow("zone", "1497", "name", "client", `"Undercity"`),
		// Unpositioned spell 11
		stmtRow("trainer_service", "11", "trainers", "world:eglink", `[{"npc_id":7777,"level":0,"costs":{},"rank_text":"X"}]`),
	}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:10": {
				fieldRow("spell", "10", "name", `"Fireball"`),
				fieldRow("spell", "10", "description", `"Hurls a fiery ball"`),
				fieldRow("spell", "10", "power_cost", `"120"`),
			},
			"spell:11": {
				fieldRow("spell", "11", "name", `"Frostbolt"`),
			},
		},
		stmts: stmts,
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3047"}: "Kael",
			{Kind: "npc", ID: "4568"}: "Lumak",
			{Kind: "npc", ID: "7777"}: "Ghost Trainer",
		},
	}
	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/spells/10")
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section[data-section='spell-trainer-map']")
	if sec.Length() != 1 {
		t.Fatal("missing Trainer map section")
	}
	if got := sec.Find("circle[data-pin='1']").Length(); got != 2 {
		t.Fatalf("trainer map circles = %d, want 2 (only positioned trainers 3047,4568)", got)
	}
	if sec.Find("a[href='/npcs/7777']").Length() != 0 || sec.Find("circle").Length() != 2 {
		t.Errorf("unpositioned trainer 7777 plotted or unexpected extra circles")
	}
	for _, href := range []string{"/npcs/3047", "/npcs/4568"} {
		if sec.Find("a[href='"+href+"']").Length() == 0 {
			t.Errorf("missing trainer link %s in map legend", href)
		}
	}
	svg := sec.Find("img[src='/map-art/1456.png']").Closest("figure").Find("svg")
	if vb, _ := svg.Attr("viewBox"); vb != "0 0 1200 900" {
		t.Fatalf("art svg viewBox = %q", vb)
	}
	cx := circleAttr(t, svg.Find("circle").First(), "cx")
	cy := circleAttr(t, svg.Find("circle").First(), "cy")
	if math.Abs(cx/1200*100-22.76) > 0.05 || math.Abs(cy/900*100-14.53) > 0.05 {
		t.Errorf("trainer pin pct = (%.4f, %.4f), want (22.76, 14.53)", cx/1200*100, cy/900*100)
	}
	if !strings.Contains(sec.Text(), "2 of 3 trainers mapped on these maps") {
		t.Errorf("M of N trainer caption wrong: %q", sec.Text())
	}
	if strings.Contains(sec.Text(), "world:questie") || strings.Contains(sec.Text(), "1 pins") {
		t.Errorf("trainer map caption leaked layer provenance or singular grammar regression: %q", sec.Text())
	}
	// Label hygiene + <td> values unchanged.
	if got := strings.TrimSpace(doc.Find("tr[data-field='power_cost'] th").Text()); got != "Power cost" {
		t.Errorf("power_cost label = %q, want Power cost", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='power_cost'] td").First().Text()); got != "120" {
		t.Errorf("power_cost td value = %q, want 120", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='description'] th").Text()); got != "Description" {
		t.Errorf("spell description label = %q, want Description", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='description'] td").First().Text()); got != "Hurls a fiery ball" {
		t.Errorf("description td value changed: %q", got)
	}

	zeroBody := getDetailHTML(t, h, "/spells/11")
	zeroDoc := semtest.ParseHTML(t, zeroBody)
	zsec := zeroDoc.Find("section[data-section='spell-trainer-map']")
	if zsec.Length() != 0 || zeroDoc.Find("img[src^='/map-art/']").Length() != 0 || zeroDoc.Find("circle[data-pin='1']").Length() != 0 {
		t.Errorf("0-positioned trainer map rendered empty map drawer or fake map art: sections=%d", zsec.Length())
	}
	if strings.Contains(zeroBody, "world:questie") {
		t.Errorf("0-positioned spell page leaked world:questie provenance")
	}
}

func TestQuestDescriptionLabelAndValueUnchanged(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"quest:5": {
				fieldRow("quest", "5", "title", `"The Missing Heirloom"`),
				fieldRow("quest", "5", "description", `"I've been stuck hiding in this ghost town"`),
			},
		},
	}
	body := getDetailHTML(t, newExtraRouter(q), "/quests/5")
	doc := semtest.ParseHTML(t, body)
	if got := strings.TrimSpace(doc.Find("tr[data-field='description'] th").Text()); got != "Description" {
		t.Errorf("quest description <th> = %q, want Description", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='description'] td").First().Text()); got != "I've been stuck hiding in this ghost town" {
		t.Errorf("quest description <td> changed: %q", got)
	}
}
