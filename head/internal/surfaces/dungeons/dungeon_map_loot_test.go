package dungeons

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type lootStubQuerier struct {
	*stubQuerier
	sourceRows []oracle2.StatementRow
	metaRows   []oracle2.StatementRow
}

func (s *lootStubQuerier) ItemSourceRows(_ context.Context, _ []int64) ([]oracle2.StatementRow, error) {
	return s.sourceRows, nil
}

func (s *lootStubQuerier) ItemMetaRows(_ context.Context, _ []string) ([]oracle2.StatementRow, error) {
	return s.metaRows, nil
}

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
}

func TestEntranceMapArtBranchPixelPin(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "1436.png"), 1002, 668)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)

	q := &stubQuerier{
		meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
		rec:        deadminesStubRec(),
		uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
	}
	rec := newDetailReq(t, "/dungeons/36", q)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="entrance-map-heading"]`)
	if sec.Length() != 1 {
		t.Fatalf("entrance map section count = %d, want 1", sec.Length())
	}
	if got := sec.Find("h2").First().Text(); got != "Entrance map" {
		t.Errorf("h2 = %q, want Entrance map", got)
	}
	img := sec.Find(`img[src="/map-art/1436.png"]`)
	if img.Length() != 1 {
		t.Fatalf("map-art img count = %d, want 1", img.Length())
	}
	svg := sec.Find("svg")
	if vb, _ := svg.Attr("viewBox"); vb != "0 0 1002 668" {
		t.Errorf("viewBox = %q, want 0 0 1002 668", vb)
	}
	circle := svg.Find("circle").First()
	cx, _ := strconv.ParseFloat(attr(circle, "cx"), 64)
	cy, _ := strconv.ParseFloat(attr(circle, "cy"), 64)
	if math.Abs(cx/1002-0.382) > 1e-9 {
		t.Errorf("cx/ArtW = %v, want 0.382 (cx=%v)", cx/1002, cx)
	}
	if math.Abs(cy/668-0.775) > 1e-9 {
		t.Errorf("cy/ArtH = %v, want 0.775 (cy=%v)", cy/668, cy)
	}
	if got := strings.TrimSpace(sec.Find("svg title").Text()); got != "Entrance: Deadmines" {
		t.Errorf("svg title = %q, want clean Entrance: Deadmines", got)
	}
	if !strings.Contains(sec.Text(), "Entrance: Deadmines") || strings.Contains(sec.Text(), "Entrance: Deadmines (annot:cjber)") {
		t.Errorf("svg title must render the clean pin title without layer provenance")
	}
	if !strings.Contains(sec.Text(), "annot:cjber") {
		t.Error("entrance map provenance must keep annot:cjber inside a details drawer")
	}
	caption := sec.Find("figcaption").Text()
	for _, want := range []string{"annot:cjber", "1.60.1.71542", "1436", "zone_not_recorded"} {
		if !strings.Contains(caption, want) {
			t.Errorf("caption missing %q: %s", want, caption)
		}
	}
	// Entrance map section must sit immediately after Getting there, which stays byte-unchanged.
	gt := doc.Find(`section[aria-labelledby="getting-there-heading"]`)
	next := gt.NextFiltered("section")
	if id, _ := next.Attr("aria-labelledby"); id != "entrance-map-heading" {
		t.Errorf("section after getting-there = %q, want entrance-map-heading", id)
	}
	wantVisible := "Entrance: [Westfall] (38.2, 77.5)"
	wantProv := "derived from entrance UiMap (annot:cjber, build 1.60.1.71542); zone not recorded in client dungeon data."
	gtText := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gtText, wantVisible) || !strings.Contains(gtText, wantProv) || !strings.Contains(gtText, "zone_not_recorded") {
		t.Errorf("Getting there text changed: %s", gtText)
	}
	gtVisible := gt.Clone()
	gtVisible.Find("details").Remove()
	if strings.Contains(gtVisible.Text(), "annot:cjber") || strings.Contains(gtVisible.Text(), "1.60.1") {
		t.Errorf("Getting there visible text still carries provenance outside <details>: %s", gtVisible.Text())
	}
	if strings.Contains(gtVisible.Text(), "UiMap") || strings.Contains(gtVisible.Text(), "zone_not_recorded") || strings.Contains(gtVisible.Text(), "gaps:") {
		t.Errorf("Getting there visible text leaks UiMap/gap tokens outside <details>: %s", gtVisible.Text())
	}
	if strings.TrimSpace(strings.Join(strings.Fields(gt.Find("h2").Text()), " ")) != "Getting there" {
		t.Errorf("Getting there heading changed: %q", gt.Find("h2").Text())
	}
}

func attr(s interface{ Attr(string) (string, bool) }, name string) string {
	v, _ := s.Attr(name)
	return v
}

func TestEntranceMapSchematicBranchWhenArtAbsent(t *testing.T) {
	dir := t.TempDir() // no PNGs
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	q := &stubQuerier{
		meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		rec:        deadminesStubRec(),
		uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="entrance-map-heading"]`)
	if sec.Find(`img[src^="/map-art/"]`).Length() != 0 {
		t.Error("schematic branch must not render a map-art <img>")
	}
	svg := sec.Find("svg")
	if vb, _ := svg.Attr("viewBox"); vb != "0 0 100 100" {
		t.Errorf("schematic viewBox = %q, want 0 0 100 100", vb)
	}
	circle := svg.Find("circle").First()
	cx, _ := strconv.ParseFloat(attr(circle, "cx"), 64)
	cy, _ := strconv.ParseFloat(attr(circle, "cy"), 64)
	if math.Abs(cx-38.2) > 1e-9 || math.Abs(cy-77.5) > 1e-9 {
		t.Errorf("schematic pin = (%v, %v), want (38.2, 77.5)", cx, cy)
	}
	cap := sec.Find("figcaption").Text()
	if !strings.Contains(strings.ToLower(cap), "schematic") || !strings.Contains(cap, "zone_not_recorded") || !strings.Contains(cap, "annot:cjber") {
		t.Errorf("schematic caption missing honesty/provenance: %s", cap)
	}
}

func TestSidecarCandidatePaths(t *testing.T) {
	for _, sub := range []string{"", "zone/art", "zone"} {
		dir := t.TempDir()
		p := filepath.Join(dir, filepath.FromSlash(sub), "1436.png")
		writeTestPNG(t, p, 1002, 668)
		w, h, ok := findSidecarArtPNG(dir, 1436)
		if !ok || w != 1002 || h != 668 {
			t.Errorf("candidate %q: got (%d, %d, %v), want (1002, 668, true)", sub, w, h, ok)
		}
	}
	// Non-PNG or corrupt file must not count as art.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "1436.png"), []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := findSidecarArtPNG(dir, 1436); ok {
		t.Error("corrupt PNG reported as valid art")
	}
}

func TestEntranceMapAbsentEntranceNoFakePin(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "1436.png"), 1002, 668)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)

	r := deadminesStubRec()
	r.Entrance = nil
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: r}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="entrance-map-heading"]`)
	if sec.Find("circle").Length() != 0 || sec.Find("svg").Length() != 0 || sec.Find(`img[src^="/map-art/"]`).Length() != 0 {
		t.Error("missing entrance rendered a fake pin or map image")
	}
	if !strings.Contains(sec.Text(), "No entrance coordinates recorded.") {
		t.Errorf("missing honest no-entrance note: %s", sec.Text())
	}
	gt := sectionText(t, body, "getting-there-heading")
	if !strings.Contains(gt, "No entrance or zone recorded in this build.") {
		t.Errorf("Getting there honest text disturbed: %s", gt)
	}

	// Out-of-bounds coordinates also never plot.
	r2 := deadminesStubRec()
	r2.Entrance = &oracle2.DungeonEntrance{UIMap: 1436, X: 1.5, Y: -0.2}
	vm := buildEntranceMapVM(r2, dir)
	if vm.HasCoords || vm.HasArt || vm.IsSchematic {
		t.Errorf("out-of-bounds coords produced map VM: %+v", vm)
	}
}

func TestItemSourceValueShapesParseWithoutPanic(t *testing.T) {
	arr := parseItemSourceValue(`[{"chance": 13, "source_id": 639, "source_kind": "npc"}, {"chance": null, "source_id": 643, "source_kind": "npc"}]`)
	if len(arr) != 2 || arr[0].Chance == nil || *arr[0].Chance != 13 || arr[1].Chance != nil {
		t.Fatalf("array parse = %+v", arr)
	}
	obj := parseItemSourceValue(`{"chance": 16.67, "windows": 6, "source_id": 639, "source_kind": "npc"}`)
	if len(obj) != 1 || obj[0].Chance == nil || *obj[0].Chance != 16.67 {
		t.Fatalf("single-object parse = %+v", obj)
	}
	for _, bad := range []string{"", "null", "123", `"str"`, "[bad", "{bad", "true"} {
		_ = parseItemSourceValue(bad) // must never panic
	}
	if got := formatLootChance(nil); got != "not recorded" {
		t.Errorf("null chance = %q, want not recorded", got)
	}
	c := 33.33
	if got := formatLootChance(&c); got != "33.33%" {
		t.Errorf("33.33 chance = %q, want 33.33%%", got)
	}
}

func TestLootTableRowsNullChanceLayersAndUnmatchedExcluded(t *testing.T) {
	dir := t.TempDir() // schematic map keeps art fixture irrelevant here
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	sources := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "2589", Property: "designed", Layer: "world:polestar", ValueJSON: `[
			{"chance": 13, "source_id": 639, "source_kind": "npc"},
			{"chance": null, "source_id": 643, "source_kind": "npc"},
			{"chance": 5, "source_id": 2741, "source_kind": "npc"},
			{"chance": 88, "source_id": 2741, "source_kind": "object"}
		]`},
		{Kind: "item_source", EntityID: "1206", Property: "recorded", Layer: "world:eglink", ValueJSON: `[
			{"chance": 33.33, "context": "group", "windows": 3, "source_id": 643, "source_kind": "npc"}
		]`},
		{Kind: "item_source", EntityID: "1207", Property: "chance", Layer: "world:eglink", ValueJSON: `{"chance": 16.67, "windows": 6, "source_id": 639, "source_kind": "npc"}`},
		{Kind: "item_source", EntityID: "99999", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 50, "source_id": 999999, "source_kind": "npc"}]`},
	}
	meta := []oracle2.StatementRow{
		{Kind: "item", EntityID: "2589", Property: "name", ValueJSON: `"Defias Rapier"`},
		{Kind: "item", EntityID: "2589", Property: "icon_id", ValueJSON: `132759`},
		{Kind: "item", EntityID: "1206", Property: "name", ValueJSON: `"Linen Cloth"`},
		// 1207 deliberately has no name and no icon_id statements.
	}
	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			rec:        deadminesStubRec(),
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: sources,
		metaRows:   meta,
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if sec.Length() != 1 {
		t.Fatalf("loot section count = %d, want 1", sec.Length())
	}
	if !strings.Contains(sec.Text(), "Showing 4 of 4 item-source links") {
		t.Errorf("missing exact caption: %s", sec.Text())
	}
	trows := sec.Find("tbody tr")
	if trows.Length() != 4 {
		t.Fatalf("loot tbody rows = %d, want 4 (unmatched 2741 / object / 999999 must be excluded)", trows.Length())
	}
	// No unmatched boss or cross-dungeon NPC link.
	if sec.Find(`a[href="/npcs/2741"]`).Length() != 0 || strings.Contains(sec.Text(), "Rhahk'Zor") {
		t.Error("unmatched Rhahk'Zor (2741) leaked into loot links")
	}
	// Bracketed item + boss links, icon only where icon_id present.
	itemLink := sec.Find(`a[href="/items/2589"]`)
	if itemLink.Length() != 2 || itemLink.First().Text() != "[Defias Rapier]" {
		t.Errorf("item 2589 link = count %d text %q", itemLink.Length(), itemLink.First().Text())
	}
	fallbackLink := sec.Find(`a[href="/items/1207"]`)
	if fallbackLink.Length() != 1 || fallbackLink.Text() != "[Item #1207]" {
		t.Errorf("fallback item link = count %d text %q, want [Item #1207]", fallbackLink.Length(), fallbackLink.Text())
	}
	iconTotal := 0
	for i := 0; i < trows.Length(); i++ {
		iconsInRow := trows.Eq(i).Find(`img[src="/icons/132759.png"]`).Length()
		brokenInRow := trows.Eq(i).Find(`img[src="/icons/0.png"], img[src="/icons/.png"]`).Length()
		if brokenInRow != 0 {
			t.Errorf("row %d has broken icon src", i)
		}
		has2589 := trows.Eq(i).Find(`a[href="/items/2589"]`).Length() == 1
		if has2589 && iconsInRow != 1 {
			t.Errorf("row %d (item 2589) icon count = %d, want 1", i, iconsInRow)
		}
		if !has2589 && iconsInRow != 0 {
			t.Errorf("row %d (no icon_id) rendered icon", i)
		}
		iconTotal += iconsInRow
	}
	if iconTotal != 2 {
		t.Errorf("expected 2 icon imgs for the 2 rows of item 2589, got %d", iconTotal)
	}
	bossLink := sec.Find(`a[href="/npcs/639"]`)
	if bossLink.Length() < 1 || bossLink.First().Text() != "[Edwin VanCleef]" {
		t.Errorf("boss source link = count %d text %q", bossLink.Length(), bossLink.First().Text())
	}
	// Null chance cell renders 'not recorded' and never 0%.
	var sawNotRecorded, sawChance int
	for i := 0; i < trows.Length(); i++ {
		cells := trows.Eq(i).Find("td")
		ct := cells.Eq(2).Text()
		if ct == "not recorded" {
			sawNotRecorded++
		} else if strings.HasSuffix(ct, "%") {
			sawChance++
			if ct == "0%" {
				t.Errorf("row %d rendered 0%% chance where only non-null chances expected: %q", i, ct)
			}
		} else {
			t.Errorf("unexpected chance cell %q", ct)
		}
	}
	if sawNotRecorded != 1 || sawChance != 3 {
		t.Errorf("not recorded count=%d, numeric count=%d, want 1 and 3", sawNotRecorded, sawChance)
	}
	secText := strings.Join(strings.Fields(sec.Text()), " ")
	for _, want := range []string{"designed · world:polestar", "recorded · world:eglink", "world:polestar", "world:eglink", "not Forever-addon observed drop rates"} {
		if !strings.Contains(secText, want) {
			t.Errorf("loot section missing %q", want)
		}
	}
	if got := semtest.MeasureHTML(body).Reading; got > 800 {
		t.Errorf("reading words = %d, want <= 800", got)
	}
}

func TestLootCap30AndEmptyState(t *testing.T) {
	// Build 40 matching designed entries across distinct items -> capped at 30.
	var stmts []oracle2.StatementRow
	for i := 1; i <= 40; i++ {
		stmts = append(stmts, oracle2.StatementRow{
			Kind: "item_source", EntityID: strconv.Itoa(1000 + i), Property: "designed", Layer: "world:polestar",
			ValueJSON: fmt.Sprintf(`[{"chance": %d, "source_id": 639, "source_kind": "npc"}]`, i),
		})
	}
	collected, total := collectMatchedLoot(stmts, map[int64]string{639: "Edwin VanCleef"})
	if total != 40 || len(collected) != 30 {
		t.Fatalf("collectMatchedLoot = len %d total %d, want 30 and 40", len(collected), total)
	}
	rows := buildLootRows(collected, map[int64]string{639: "Edwin VanCleef"}, nil)
	if len(rows) != 30 || rows[0].ChanceText != "1%" {
		t.Fatalf("buildLootRows unexpected first row: %+v", rows)
	}
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			rec:        deadminesStubRec(),
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: stmts,
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if sec.Find("tbody tr").Length() != 30 || !strings.Contains(sec.Text(), "Showing 30 of 40 item-source links") {
		t.Errorf("cap 30 failed: rows=%d text=%s", sec.Find("tbody tr").Length(), sec.Find("p.rmeta").Text())
	}
	if got := semtest.MeasureHTML(body).Reading; got > 800 {
		t.Errorf("30-row page reading words = %d, want <= 800", got)
	}

	// Empty state: no item_source rows match.
	qEmpty := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
			rec:        deadminesStubRec(),
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: []oracle2.StatementRow{
			{Kind: "item_source", EntityID: "555", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 5, "source_id": 424242, "source_kind": "npc"}]`},
		},
	}
	emptyBody := newDetailReq(t, "/dungeons/36", qEmpty).Body.String()
	emptySec := semtest.ParseHTML(t, emptyBody).Find(`section[aria-labelledby="loot-sources-heading"]`)
	if !strings.Contains(emptySec.Text(), "No item-source rows recorded for matched bosses.") || emptySec.Find("table").Length() != 0 {
		t.Errorf("loot empty state mismatch: %s", emptySec.Text())
	}
}
