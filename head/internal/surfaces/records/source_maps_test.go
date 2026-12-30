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
	sec := doc.Find("section[data-section='item-source-map']")
	if sec.Length() != 1 || !strings.Contains(sec.Text(), "Source map") {
		t.Fatalf("missing Source map section: %d", sec.Length())
	}
	if sec.Find("img[src='/map-art/1436.png']").Length() != 1 {
		t.Fatalf("expected sidecar art <img src='/map-art/1436.png'>")
	}
	circles := sec.Find("circle[data-pin='1']")
	if circles.Length() != 30 {
		t.Fatalf("pin count = %d, want 30 (50 distinct positioned source NPCs capped at 30)", circles.Length())
	}
	seenHref := map[string]bool{}
	seenXY := map[string]bool{}
	circles.Each(func(_ int, c *goquery.Selection) {
		href, _ := c.Parent().Attr("href")
		if !strings.HasPrefix(href, "/npcs/") || href == "/npcs/9999" || href == "/npcs/8888" {
			t.Errorf("unexpected or non-source pin link %q", href)
		}
		if seenHref[href] {
			t.Errorf("duplicate NPC pin %s", href)
		}
		seenHref[href] = true
		cx, cy := circleAttr(t, c, "cx"), circleAttr(t, c, "cy")
		key := fmt.Sprintf("%.2f,%.2f", cx, cy)
		if seenXY[key] {
			t.Errorf("duplicate pin position %s", key)
		}
		seenXY[key] = true
		// Reverse the min-X selection: chosen point for NPC i is (i, i%40+0.25)
		// only when min-X rule picks (i, ...)? For NPC i, first point x=i is smallest.
		xpct := cx / 2000.0 * 100.0
		ypct := cy / 1000.0 * 100.0
		if xpct < 1-0.05 || xpct > 50+0.05 {
			t.Errorf("xpct %.3f outside expected source range 1..50", xpct)
		}
		m := strings.TrimPrefix(href, "/npcs/")
		idNum, _ := strconv.Atoi(m)
		wantX, wantY := float64(idNum-5000), float64((idNum-5000)%40)+0.25
		if math.Abs(xpct-wantX) > 0.05 || math.Abs(ypct-wantY) > 0.05 {
			t.Errorf("pin %s coords = (%.3f, %.3f), want (%.2f, %.2f) within 0.05", href, xpct, ypct, wantX, wantY)
		}
	})
	if len(seenHref) != 30 {
		t.Fatalf("unique source NPC links = %d, want 30", len(seenHref))
	}
	// The visible caption stays free of layer provenance tokens; the raw
	// layer sentence and build pin live in the provenance drawer.
	provAll := sec.Text() + " " + doc.Find("footer details.prov-drawer").Text()
	if strings.Contains(sec.Find("p").Text(), "world:") || strings.Contains(sec.Find("p").Text(), "item_source") {
		t.Errorf("visible source-map caption leaks layer tokens: %q", sec.Find("p").Text())
	}
	if !strings.Contains(provAll, "world:questie") || !strings.Contains(provAll, "item_source") ||
		!strings.Contains(sec.Text(), "Drawn 30 of 50 positioned source NPCs") {
		t.Errorf("caption not truthful about layer/provenance/counts: %q", provAll)
	}
	// Existing Sources table untouched (30-row cap still intact).
	srcSec := doc.Find("section[data-section='item-sources']")
	if srcSec.Length() != 1 || srcSec.Find("table.sources-table tbody tr").Length() != 30 {
		t.Errorf("existing Sources table altered: len=%d", srcSec.Length())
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

	body := getDetailHTML(t, h, "/items/9001")
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section[data-section='item-source-map']")
	if got := sec.Find("figure.record-map").Length(); got != 2 {
		t.Fatalf("expected 2 zone maps for 8+6 distinct sources, got %d", got)
	}
	if got := sec.Find("circle[data-pin='1']").Length(); got != 14 {
		t.Fatalf("total circles across 2 maps = %d, want 14 unique NPCs", got)
	}

	oneDoc := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/9002"))
	oneSec := oneDoc.Find("section[data-section='item-source-map']")
	if oneSec.Find("circle[data-pin='1']").Length() != 1 || !strings.Contains(oneSec.Text(), "1 pin") || strings.Contains(oneSec.Text(), "1 pins") {
		t.Errorf("1-source caption grammar wrong or pin missing: %q", oneSec.Text())
	}

	for _, id := range []string{"9003", "2770"} {
		d := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/"+id))
		s := d.Find("section[data-section='item-source-map']")
		if s.Length() != 1 {
			t.Fatalf("item %s missing Source map honest-empty section", id)
		}
		if s.Find("img").Length() != 0 || s.Find("circle").Length() != 0 || s.Find("img[src^='/map-art/']").Length() != 0 {
			t.Errorf("item %s 0-positioned section rendered fake map art/pins", id)
		}
		if !strings.Contains(s.Text(), "No verified world:questie source positions") {
			t.Errorf("item %s missing honest empty note: %q", s.Text(), s.Text())
		}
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
	if !strings.Contains(sec.Text(), "2 mapped of 3 trainers in world:questie") {
		t.Errorf("M of N trainer caption wrong: %q", sec.Text())
	}
	if strings.Contains(sec.Text(), "1 pins") {
		t.Errorf("singular grammar regression '1 pins' present: %q", sec.Text())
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
	if zsec.Find("img").Length() != 0 || zsec.Find("circle").Length() != 0 || zsec.Find("img[src^='/map-art/']").Length() != 0 {
		t.Errorf("0-positioned trainer map rendered fake map art")
	}
	if !strings.Contains(zsec.Text(), "No verified world:questie positions for this spell's recorded trainers") {
		t.Errorf("missing honest 0-positioned trainer note: %q", zsec.Text())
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
