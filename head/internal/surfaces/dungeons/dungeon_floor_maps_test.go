package dungeons

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/zones"
)

// floorStubQuerier wraps the legacy stubQuerier and adds FloorMapQuerier, so
// legacy stubs without it prove the byte-identical absent-panel path.
type floorStubQuerier struct {
	*stubQuerier
	floors    []DungeonFloorMap
	spawns    []InteriorSpawn
	names     map[int64]string
	floorsErr error
}

func (s *floorStubQuerier) DungeonFloorMaps(_ context.Context, _ int64) ([]DungeonFloorMap, error) {
	if s.floorsErr != nil {
		return nil, s.floorsErr
	}
	return s.floors, nil
}

func (s *floorStubQuerier) DungeonInteriorPoints(_ context.Context, _ int64) ([]InteriorSpawn, error) {
	return s.spawns, nil
}

func (s *floorStubQuerier) DungeonNPCNames(_ context.Context, _ []int64) (map[int64]string, error) {
	return s.names, nil
}

func deadminesRec() *oracle2.DungeonRecord {
	return &oracle2.DungeonRecord{
		ID:           36,
		Name:         "The Deadmines",
		InstanceType: "dungeon",
		ZoneName:     "Westfall",
		MinLevel:     int64Ptr(18),
		Fields: []oracle2.FieldRow{
			{Kind: "dungeon", EntityID: "36", Property: "name", ValueJSON: `"The Deadmines"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		},
	}
}

func deadminesFloors() []DungeonFloorMap {
	return []DungeonFloorMap{
		{MapID: 36, AreaID: 1581, FloorIndex: 1, ImageFile: "d36_f1.png", URL: "/map-art/dungeon/d36_f1.png", Source: "client:CASC WorldMap BLP"},
		{MapID: 36, AreaID: 1581, FloorIndex: 2, ImageFile: "d36_f2.png", URL: "/map-art/dungeon/d36_f2.png", Source: "client:CASC WorldMap BLP"},
	}
}

// VanCleef averages to (75.69, 28.58) on floor 1; Cookie is floor 1, and
// each also has a floor-2-only counterpart NPC only on floor 2 below.
func deadminesSpawns() []InteriorSpawn {
	return []InteriorSpawn{
		{NPCID: 639, Points: []InteriorPoint{
			{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 74.00, VPct: 28.00},
			{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 77.38, VPct: 29.16},
			{MapID: 36, AreaID: 1581, FloorIndex: 2, UPct: 10.00, VPct: 90.00},
		}},
		{NPCID: 123, Points: []InteriorPoint{
			{MapID: 36, AreaID: 1581, FloorIndex: 1, UPct: 10.50, VPct: 20.25},
		}},
		{NPCID: 900, Points: []InteriorPoint{
			{MapID: 36, AreaID: 1581, FloorIndex: 2, UPct: 50.00, VPct: 50.00},
		}},
	}
}

func setupFloorArt(t *testing.T, files ...string) {
	t.Helper()
	dir := t.TempDir()
	dst := filepath.Join(dir, "dungeon")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join("/home/ian/notthott-backups/dungeon-art-poc/spec-floors", name))
		if err != nil {
			t.Skipf("real spec floor %s unavailable: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	zones.SetMapArtDir(dir)
	t.Cleanup(func() { zones.SetMapArtDir("") })
}

func floorDetailReq(t *testing.T, target string, q Querier) (int, string) {
	t.Helper()
	rec := newDetailReq(t, target, q)
	return rec.Code, rec.Body.String()
}

var detailsStripRe = regexp.MustCompile(`(?s)<details\b.*?</details>`)

func TestDungeonFloorPanelFloor1AndFloor2(t *testing.T) {
	setupFloorArt(t, "d36_f1.png", "d36_f2.png")
	q := &floorStubQuerier{
		stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()},
		floors:      deadminesFloors(),
		spawns:      deadminesSpawns(),
		names:       map[int64]string{639: "VanCleef", 123: "Cookie", 900: "Mr. Smite"},
	}

	code, body := floorDetailReq(t, "/dungeons/36", q)
	if code != http.StatusOK {
		t.Fatalf("floor default status = %d, want 200", code)
	}
	for _, want := range []string{
		`<img src="/map-art/dungeon/d36_f1.png"`,
		`alt="The Deadmines map, floor 1"`,
		`href="/dungeons/36?floor=1"`,
		`href="/dungeons/36?floor=2"`,
		`>Floor 1<`,
		`>Floor 2<`,
		`dg-floor-tab-active`,
		`data-npc-id="639"`,
		`left:clamp(10px,75.69%,calc(100% - 10px));top:clamp(10px,28.58%,calc(100% - 10px))`,
		`left:clamp(10px,10.50%,calc(100% - 10px));top:clamp(10px,20.25%,calc(100% - 10px))`,
		`On this floor (2)`,
		`[Cookie]`,
		`[VanCleef]`,
		`data-notthott="npc:639"`,
		`href="/npcs/639"`,
		`href="/zones/1581"`,
		`Open zone overview`,
		`Where this map and these positions came from`,
		`world:cmangos creature_1_12_1`,
		`c68b2b7a3a97381fc28310549fcd1949fffc32a9`,
		`GPL-3.0`,
		`client:CASC WorldMap BLP`,
		`1.60.1.71619`,
		`pfQuest`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("floor1 body missing %q", want)
		}
	}
	// Floor-2-only NPC must not appear on floor 1; order: Cookie before VanCleef.
	if strings.Contains(body, "[Mr. Smite]") {
		t.Error("floor1 body lists floor-2-only NPC")
	}
	if strings.Index(body, "[Cookie]") > strings.Index(body, "[VanCleef]") {
		t.Error("NPC list not sorted by name ascending")
	}
	if strings.Contains(body, `href="#"`) || strings.Contains(body, `href='#'`) {
		t.Error("body contains href=\"#\"")
	}
	if strings.Contains(strings.ToLower(body), "wowhead") {
		t.Error("body contains wowhead")
	}
	outside := detailsStripRe.ReplaceAllString(body, "")
	for _, banned := range []string{"world:cmangos", "client:CASC"} {
		if strings.Contains(outside, banned) {
			t.Errorf("provenance string %q appears outside <details>", banned)
		}
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`section.dg-floor-panel img[src="/map-art/dungeon/d36_f1.png"]`).Length() != 1 {
		t.Error("floor panel img not found exactly once")
	}
	if doc.Find(`a.dg-floor-pin[data-npc-id="639"]`).Length() != 1 {
		t.Error("VanCleef pin not found")
	}
	if doc.Find(`details.dg-drawer`).Length() == 0 {
		t.Error("floor provenance drawer missing")
	}
	_ = httptest.NewRecorder

	code, body2 := floorDetailReq(t, "/dungeons/36?floor=2", q)
	if code != http.StatusOK {
		t.Fatalf("floor2 status = %d, want 200", code)
	}
	for _, want := range []string{
		`<img src="/map-art/dungeon/d36_f2.png"`,
		`alt="The Deadmines map, floor 2"`,
		`left:clamp(10px,50.00%,calc(100% - 10px));top:clamp(10px,50.00%,calc(100% - 10px))`,
		`[Mr. Smite]`,
		`On this floor (2)`,
		dataNotthott900(),
	} {
		if !strings.Contains(body2, want) {
			t.Errorf("floor2 body missing %q", want)
		}
	}
	if strings.Contains(body2, "[Cookie]") {
		t.Error("floor2 body lists floor-1-only NPC Cookie")
	}

	// Out-of-range / unparsable floor defaults to smallest floor_index.
	for _, target := range []string{"/dungeons/36?floor=99", "/dungeons/36?floor=abc", "/dungeons/36?floor=0"} {
		c, b := floorDetailReq(t, target, q)
		if c != http.StatusOK || !strings.Contains(b, "/map-art/dungeon/d36_f1.png") {
			t.Errorf("%s status=%d defaults wrong (floor1 img absent)", target, c)
		}
	}
}

func dataNotthott900() string { return `data-notthott="npc:900"` }

func TestDungeonFloorPanelAbsentIsByteIdenticalLegacy(t *testing.T) {
	setupFloorArt(t, "d36_f1.png", "d36_f2.png")
	legacy := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()}
	emptyFloors := &floorStubQuerier{
		stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()},
		floors:      nil,
		spawns:      deadminesSpawns(),
		names:       map[int64]string{639: "VanCleef"},
	}
	errFloors := &floorStubQuerier{
		stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()},
		floorsErr:   errors.New("boom"),
	}
	code1, body1 := floorDetailReq(t, "/dungeons/36", legacy)
	for name, qq := range map[string]Querier{"empty": emptyFloors, "error": errFloors} {
		code, body := floorDetailReq(t, "/dungeons/36", qq)
		if code != http.StatusOK {
			t.Fatalf("%s floors status = %d, want 200", name, code)
		}
		if body != body1 {
			t.Errorf("%s floors body differs from legacy stub body (%d vs %d bytes)", name, len(body), len(body1))
		}
		if strings.Contains(body, "dg-floor-panel") || strings.Contains(body, "d36_f1.png") {
			t.Errorf("%s floors body leaks floor panel markup", name)
		}
	}
	if code1 != http.StatusOK {
		t.Fatalf("legacy status = %d, want 200", code1)
	}
}

func TestDungeonFloorPanelMissingPNGOmitsPanel(t *testing.T) {
	// Art dir exists but holds no dungeon PNGs: never emit a broken <img>.
	setupFloorArt(t)
	q := &floorStubQuerier{
		stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: deadminesRec()},
		floors:      deadminesFloors(),
		spawns:      deadminesSpawns(),
		names:       map[int64]string{639: "VanCleef"},
	}
	code, body := floorDetailReq(t, "/dungeons/36", q)
	if code != http.StatusOK {
		t.Fatalf("missing PNG status = %d, want 200", code)
	}
	if strings.Contains(body, "/map-art/dungeon/") || strings.Contains(body, "dg-floor-panel") {
		t.Error("missing sidecar PNG still emitted floor panel / broken img")
	}
}
