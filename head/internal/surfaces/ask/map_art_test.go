package ask

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func writeSidecarPNG(t *testing.T, root, rel string, w, h int) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(full)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func testLocateView(uimap int64, pts ...askengine.ViewMapPoint) *askengine.ViewPayload {
	return &askengine.ViewPayload{
		Kind: "map", Mode: "locate", Alt: "Test pins", Projection: "uimap-percent",
		Zone: &askengine.ViewZone{ID: 40, Name: "Westfall", UIMapID: &uimap},
		Layers: []askengine.ViewMapLayer{{
			ID: "pins", Kind: "pins", Label: "Pin", Entity: askengine.ViewEntityRef{Kind: "npc", ID: 1213},
			Roles: []string{"npc"}, Provenance: "world:questie", Precision: "approx",
			Points: pts, Shown: len(pts), Total: len(pts),
		}},
		Rows: []map[string]any{{"label": "Pin", "kind": "npc", "id": int64(1213), "source": "world:questie"}},
	}
}

var circleRe = regexp.MustCompile(`<circle cx="([0-9.]+)" cy="([0-9.]+)"`)

func circleCoords(t *testing.T, htmlOut string) [][2]float64 {
	t.Helper()
	matches := circleRe.FindAllStringSubmatch(htmlOut, -1)
	out := make([][2]float64, 0, len(matches))
	for _, m := range matches {
		cx, err1 := strconv.ParseFloat(m[1], 64)
		cy, err2 := strconv.ParseFloat(m[2], 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("bad circle coords %v: %v %v", m, err1, err2)
		}
		out = append(out, [2]float64{cx, cy})
	}
	return out
}

func TestAskMapArtLocateArtBranchPixelPins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1436.png", 200, 100)

	v := testLocateView(1436, askengine.ViewMapPoint{X: 25, Y: 75, Precision: "approx", Source: "world:questie"})
	out := renderAskView(v)
	if !strings.Contains(out, `<figure`) || !strings.Contains(out, `<img src="/map-art/1436.png" alt="Map of Westfall"`) {
		t.Fatalf("art branch must render figure + img: %s", out)
	}
	if !strings.Contains(out, `viewBox="0 0 200 100"`) {
		t.Fatalf("overlay viewBox must match decoded art pixels: %s", out)
	}
	if strings.Contains(out, "Map art unavailable") {
		t.Fatalf("must not claim art unavailable when PNG exists: %s", out)
	}
	if !strings.Contains(out, "sidecar map art") || !strings.Contains(out, "1.60.1.71619") || !strings.Contains(out, "world:questie") {
		t.Fatalf("caption must state sidecar art, build and source layers: %s", out)
	}
	if !strings.Contains(out, `<a class="locate-pin zone-pin" href="/npcs/1213">`) {
		t.Fatalf("pin must be a linked <a> marker: %s", out)
	}
	cs := circleCoords(t, out)
	if len(cs) != 1 {
		t.Fatalf("want 1 circle pin, got %d: %s", len(cs), out)
	}
	cx, cy := cs[0][0], cs[0][1]
	if math.Abs(cx/float64(200)-0.25) > 1e-6 || math.Abs(cy/float64(100)-0.75) > 1e-6 {
		t.Fatalf("pin cx/ArtW must equal xPct/100: got cx=%v cy=%v (ratio %.4f, %.4f)", cx, cy, cx/200, cy/100)
	}
	if math.Abs(cx-25) < 1e-9 {
		t.Fatalf("raw percent 25 plotted in 200px viewBox: %v", cx)
	}
}

func TestAskMapArtSchematicOnlyWhenMissingAndPinBounds(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	v := testLocateView(99999,
		askengine.ViewMapPoint{X: 25, Y: 50, Precision: "approx", Source: "world:questie"},
		askengine.ViewMapPoint{X: -1, Y: -1, Precision: "approx", Source: "world:questie"},
		askengine.ViewMapPoint{X: 2153, Y: -4657, Precision: "approx", Source: "world:polestar"},
	)
	out := renderAskView(v)
	if strings.Contains(out, `<img src="/map-art/`) {
		t.Fatalf("schematic branch must not render img: %s", out)
	}
	if !strings.Contains(out, `viewBox="0 0 100 100"`) || !strings.Contains(out, "Map art unavailable") {
		t.Fatalf("schematic branch missing 0 0 100 100 grid or caption: %s", out)
	}
	cs := circleCoords(t, out)
	if len(cs) != 1 || math.Abs(cs[0][0]-25) > 1e-6 || math.Abs(cs[0][1]-50) > 1e-6 {
		t.Fatalf("schematic circles must be valid 0..100 points only: got %v", cs)
	}
}

func TestAskMapArtRouteAndDungeonEntrance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1415.png", 400, 200)
	route := &askengine.ViewPayload{
		Kind: "route", Alt: "Route",
		UIMap: &askengine.ViewUiMap{ID: 1415, Name: "Eastern Kingdoms"},
		Legs:  []askengine.ViewRouteLeg{{PathID: 1, Points: [][]float64{{25, 50}, {50, 25}}}},
	}
	rOut := renderRouteView(route)
	if !strings.Contains(rOut, `<img src="/map-art/1415.png" alt="Map of Eastern Kingdoms"`) ||
		!strings.Contains(rOut, `viewBox="0 0 400 200"`) ||
		!strings.Contains(rOut, `100.00,100.00`) || strings.Contains(rOut, "Map art unavailable") {
		t.Fatalf("route art branch wrong: %s", rOut)
	}
	rSchem := renderRouteView(&askengine.ViewPayload{
		Kind: "route", Alt: "Route", UIMap: &askengine.ViewUiMap{ID: 99998, Name: "Missing"},
	})
	if !strings.Contains(rSchem, `viewBox="0 0 100 100"`) || !strings.Contains(rSchem, "Map art unavailable") {
		t.Fatalf("route schematic branch wrong: %s", rSchem)
	}

	writeSidecarPNG(t, dir, "1436.png", 200, 100)
	ent := &askengine.ViewPayload{
		Kind: "dungeon_entrance", Alt: "Entrance",
		Rows: []map[string]any{{"ui_map": int64(1436), "x_percent": 25.0, "y_percent": 50.0, "zone_name": "Westfall"}},
	}
	eOut := renderDungeonEntranceView(ent)
	if !strings.Contains(eOut, `<img src="/map-art/1436.png" alt="Map of Westfall"`) {
		t.Fatalf("entrance art branch missing img: %s", eOut)
	}
	ecs := circleCoords(t, eOut)
	if len(ecs) != 1 || math.Abs(ecs[0][0]/200-0.25) > 1e-6 || math.Abs(ecs[0][1]/100-0.5) > 1e-6 {
		t.Fatalf("entrance circle pixel coords wrong: %v", ecs)
	}
	eSchem := renderDungeonEntranceView(&askengine.ViewPayload{
		Kind: "dungeon_entrance", Alt: "Entrance",
		Rows: []map[string]any{{"ui_map": int64(99997), "x_percent": 25.0, "y_percent": 50.0}},
	})
	if !strings.Contains(eSchem, `viewBox="0 0 100 100"`) || !strings.Contains(eSchem, "Map art unavailable") {
		t.Fatalf("entrance schematic branch wrong: %s", eSchem)
	}
}
