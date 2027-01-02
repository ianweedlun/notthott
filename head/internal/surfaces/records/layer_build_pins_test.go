package records_test

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// True layer pins measured in the served oracle DB (QA-91 RED-6); the site
// statements build is 1.60.1.71619 and no community layer is at it.
const (
	testSiteBuild     = "1.60.1.71619"
	testQuestieBuild  = "1.60.1.69893"
	testPolestarBuild = "1.60.1.71346"
	testEglinkBuild   = "1.60.1.71542"
)

func stmtRowBuild(kind, id, prop, layer, build, val string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: id, Property: prop, Layer: layer,
		ValueJSON: val, Rank: "normal", TargetBuild: build,
	}
}

// TestItemSourcesShowPerLayerLayerBuilds guards QA-91 RED-6 on item records:
// the Sources header must attribute each item_source layer its own target_build
// (world:eglink 71542, world:polestar 71346) and the Source map section must
// carry the world:questie spawn layer's pin (69893), never the site build or a
// world:polestar row's build read in the same query.
func TestItemSourcesShowPerLayerLayerBuilds(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"item:2589": {
				fieldRow("item", "2589", "name", `"Linen Cloth"`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRowBuild("item_source", "2589", "designed", "world:polestar", testPolestarBuild,
				`[{"source_id":5001,"source_kind":"npc","chance":10}]`),
			stmtRowBuild("item_source", "2589", "recorded", "world:eglink", testEglinkBuild,
				`[{"source_id":5002,"source_kind":"npc"}]`),
			stmtRowBuild("npc_spawn", "5001", "points", "world:questie", testQuestieBuild,
				`[{"x":11,"y":22,"map":12}]`),
			// A polestar yard row for the same NPC must not leak its build into
			// the world:questie map section.
			stmtRowBuild("npc_spawn", "5001", "points", "world:polestar", testPolestarBuild,
				`[{"x":-400.5,"y":75.25,"map":12}]`),
			stmtRowBuild("npc_spawn", "5002", "points", "world:questie", testQuestieBuild,
				`[{"x":33,"y":44,"map":12}]`),
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "zone", ID: "12"}: "Elwynn Forest",
		},
	}

	body := getDetailHTML(t, newExtraRouter(q), "/items/2589")
	doc := semtest.ParseHTML(t, body)

	src := doc.Find("section[data-section='item-sources']")
	if src.Length() != 1 {
		t.Fatalf("missing item-sources section: %d", src.Length())
	}
	srcText := src.Text()
	// Clean single-winner UI: the Sources section is now "How to obtain" with
	// no provenance chrome or per-layer build pins anywhere on the page.
	if strings.Contains(srcText, testSiteBuild) {
		t.Errorf("Sources header still prints the site build %s: %q", testSiteBuild, srcText)
	}
	if got := strings.TrimSpace(src.Find("h2.rec-h2").First().Text()); got != "How to obtain" {
		t.Errorf("item sources heading = %q, want How to obtain", got)
	}
	if got := strings.TrimSpace(src.Find("table.sources-table thead th").First().Text()); got != "Where" {
		t.Errorf("item sources first column = %q, want Where", got)
	}
	if !strings.Contains(srcText, "5001") || !strings.Contains(srcText, "5002") || !strings.Contains(srcText, "10%") {
		t.Errorf("item sources missing game-data rows: %q", srcText)
	}
	if strings.Contains(srcText, "world:eglink") || strings.Contains(srcText, "world:polestar") {
		t.Errorf("item sources leaked layer provenance tags: %q", srcText)
	}
	if n := doc.Find("footer details.prov-drawer, footer [data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("provenance footer chrome rendered (%d nodes)", n)
	}

	// Item detail pages no longer render ItemSourceMapSection.
	mp := doc.Find("section[data-section='item-source-map'], #item-source-map")
	if mp.Length() != 0 {
		t.Errorf("item page must not render item-source-map section: %d", mp.Length())
	}
	if n := doc.Find("a[href='#item-source-map']").Length(); n != 0 {
		t.Errorf("item page must not link to #item-source-map: %d", n)
	}
	pageText := doc.Text()
	for _, b := range []string{testEglinkBuild, testPolestarBuild, testQuestieBuild} {
		if strings.Contains(pageText, b) {
			t.Errorf("item page still prints per-layer build pin %s", b)
		}
	}
}

// TestSpellTrainerSectionsUseLayerBuilds guards QA-91 RED-6 on spell records:
// the trainer list carries world:eglink's own build (71542) and the Trainer map
// carries world:questie's spawn pin (69893), not the site build and not a
// world:polestar row's build.
func TestSpellTrainerSectionsUseLayerBuilds(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:116": {
				fieldRow("spell", "116", "name", `"Frostbolt"`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRowBuild("trainer_service", "116", "trainers", "world:eglink", testEglinkBuild,
				`[{"npc_id":3047,"level":10,"costs":{"1":500},"rank_text":"Apprentice"},{"npc_id":3048,"level":0,"costs":{},"rank_text":"Journeyman"}]`),
			stmtRowBuild("npc_spawn", "3047", "points", "world:questie", testQuestieBuild,
				`[{"x":22.76,"y":14.53,"map":12}]`),
			stmtRowBuild("npc_spawn", "3047", "points", "world:polestar", testPolestarBuild,
				`[{"x":-5000,"y":100,"map":12}]`),
			stmtRowBuild("npc_spawn", "3048", "points", "world:questie", testQuestieBuild,
				`[{"x":60,"y":40,"map":12}]`),
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3047"}: "Kael",
			{Kind: "npc", ID: "3048"}: "Lumak",
			{Kind: "zone", ID: "12"}:  "Elwynn Forest",
		},
	}

	body := getDetailHTML(t, newExtraRouter(q), "/spells/116")
	doc := semtest.ParseHTML(t, body)

	tr := doc.Find("section[data-section='spell-trainers']")
	if tr.Length() != 1 {
		t.Fatalf("missing spell-trainers section: %d", tr.Length())
	}
	trText := tr.Text()
	// Clean single-winner UI: provenance chrome is gone, but the trainer list
	// still carries the real game-data rows.
	for _, want := range []string{"Kael", "Lumak", "Elwynn Forest", "22.8, 14.5", "60.0, 40.0"} {
		if !strings.Contains(trText, want) {
			t.Errorf("trainer list missing %q: %q", want, trText)
		}
	}
	if strings.Contains(trText, testSiteBuild) {
		t.Errorf("trainer list still prints the site build %s: %q", testSiteBuild, trText)
	}
	if strings.Contains(trText, "world:eglink") {
		t.Errorf("trainer list leaked layer provenance tag: %q", trText)
	}
	if n := doc.Find("footer details.prov-drawer, footer [data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("provenance footer chrome rendered (%d nodes)", n)
	}

	mp := doc.Find("section[data-section='spell-trainer-map']")
	if mp.Length() != 1 {
		t.Fatalf("missing spell-trainer-map section: %d", mp.Length())
	}
	mpText := mp.Text()
	// The trainer map itself still renders; its caption keeps the questie
	// layer/build context directly (not via the removed page provenance footer).
	if want := "world:questie · build " + testQuestieBuild; !strings.Contains(mpText, want) {
		t.Errorf("Trainer map caption missing questie pin %q: %q", want, mpText)
	}
	if strings.Contains(mpText, testSiteBuild) {
		t.Errorf("Trainer map section still prints the site build %s: %q", testSiteBuild, mpText)
	}
	if strings.Contains(mpText, testPolestarBuild) {
		t.Errorf("Trainer map section borrowed the world:polestar build %s: %q", testPolestarBuild, mpText)
	}
	fig := mp.Find("figure.record-map")
	if fig.Length() != 1 {
		t.Fatalf("expected 1 trainer map figure, got %d", fig.Length())
	}
	if want := "build " + testQuestieBuild; !strings.Contains(fig.Text(), want) {
		t.Errorf("trainer map figure caption missing %q: %q", want, fig.Text())
	}
	if strings.Contains(fig.Text(), testSiteBuild) {
		t.Errorf("trainer map figure caption still prints the site build: %q", fig.Text())
	}
}

// TestVendorExtrasUseEglinkLayerBuild closes the same class-check on the vendor
// stock/positions headers, which name world:eglink and must pin its build.
func TestVendorExtrasUseEglinkLayerBuild(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	stockFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "stock",
		ValueJSON: `[{"item_id":2129,"name":"Stock Name A","stack":1,"costs":{"5":77},"client_buy_price":77}]`,
		Rank: "normal", Layer: "world:eglink", TargetBuild: testEglinkBuild, StatementCount: 1}
	posFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "positions",
		ValueJSON: `[{"map_x":0.4774,"map_y":0.4155,"ui_map":1429,"zone_id":12}]`,
		Rank: "normal", Layer: "world:eglink", TargetBuild: testEglinkBuild, StatementCount: 1}
	nameFR := oracle2.FieldRow{Kind: "vendor", EntityID: "66", Property: "name",
		ValueJSON: `"Tharynn Bouden"`, Rank: "normal", Layer: "world:eglink",
		TargetBuild: testEglinkBuild, StatementCount: 1}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"vendor:66": {nameFR, stockFR, posFR},
		},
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

	doc := semtest.ParseHTML(t, getDetailHTML(t, newExtraRouter(q), "/vendors/66"))
	pos := doc.Find("section[data-section='vendor-positions']")
	if pos.Length() != 1 {
		t.Fatalf("missing vendor-positions section: %d", pos.Length())
	}
	posText := pos.Text()
	// Clean single-winner UI: no provenance drawer/pin, but clean location
	// data still renders.
	for _, want := range []string{"Tharynn Bouden", "Elwynn Forest", "47.7, 41.5"} {
		if !strings.Contains(posText, want) {
			t.Errorf("vendor locations missing %q: %q", want, posText)
		}
	}
	if strings.Contains(posText, "world:eglink") || strings.Contains(posText, "· build ") {
		t.Errorf("vendor locations leaked provenance chrome: %q", posText)
	}
	if n := doc.Find("footer details.prov-drawer, footer [data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("provenance footer chrome rendered (%d nodes)", n)
	}
	if strings.Contains(doc.Text(), "· build "+testSiteBuild) {
		t.Errorf("vendor page still prints the site build %s in a section header", testSiteBuild)
	}
}
