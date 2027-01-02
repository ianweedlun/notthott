package travel

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

func int64Ptr(v int64) *int64 { return &v }

func renderMapHTML(t *testing.T, vm travelMapPageVM) string {
	t.Helper()
	var buf bytes.Buffer
	meta := render.PageMeta{Title: "Flight network map", Build: vm.TargetBuild}
	if err := TravelMapPage(meta, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render TravelMapPage: %v", err)
	}
	return buf.String()
}

func findCircleByID(doc *goquery.Document, mapID, nodeID string) *goquery.Selection {
	sel := doc.Find(fmt.Sprintf(`section[data-map-id="%s"] circle[data-node-id="%s"]`, mapID, nodeID))
	return sel.First()
}

func TestTravelMapNorthUpStormwindAboveSentinelHill(t *testing.T) {
	// Real client TaxiNodes Pos_0 (x) / Pos_1 (y) magnitudes on map 0:
	// Stormwind (-8832.77, 478.62), Sentinel Hill (-10628.89, 1036.68),
	// Undercity (+1568.62, 267.97). North is world +x.
	nodes := []NodeRecord{
		{ID: "2", Name: "Stormwind, Elwynn", ContinentID: 0, HasContinent: true, X: -8832.77, Y: 478.62, HasXY: true},
		{ID: "4", Name: "Sentinel Hill, Westfall", ContinentID: 0, HasContinent: true, X: -10628.89, Y: 1036.68, HasXY: true},
		{ID: "11", Name: "Undercity, Tirisfal", ContinentID: 0, HasContinent: true, X: 1568.62, Y: 267.97, HasXY: true},
	}
	paths := []mapPathRow{
		{
			ID: "6", FromNode: 2, ToNode: 4,
			Points: []mapWaypoint{
				{X: -8841.96, Y: 491.15, Map: int64Ptr(0)},
				{X: -9700.0, Y: 760.0, Map: int64Ptr(0)},
				{X: -10629.06, Y: 1039.44, Map: int64Ptr(0)},
			},
		},
		{
			ID: "7", FromNode: 11, ToNode: 2,
			Points: []mapWaypoint{
				{X: 1568.62, Y: 267.97, Map: int64Ptr(0)},
				{X: -3000.0, Y: 370.0, Map: int64Ptr(0)},
				{X: -8832.77, Y: 478.62, Map: int64Ptr(0)},
			},
		},
	}
	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	if len(vm.Panels) != 1 || vm.Panels[0].MapID != 0 {
		t.Fatalf("expected single map 0 panel, got %+v", vm.Panels)
	}
	byID := map[string]travelMapNodeVM{}
	for _, n := range vm.Panels[0].Nodes {
		byID[n.ID] = n
	}
	for _, id := range []string{"2", "4", "11"} {
		if byID[id].OffBounds {
			t.Fatalf("connected node %s unexpectedly placed in off-bounds inset", id)
		}
	}
	if !(byID["11"].CYVal < byID["2"].CYVal && byID["2"].CYVal < byID["4"].CYVal) {
		t.Fatalf("north-up order violated: UC cy=%.2f, SW cy=%.2f, SH cy=%.2f",
			byID["11"].CYVal, byID["2"].CYVal, byID["4"].CYVal)
	}

	doc := semHTML(t, renderMapHTML(t, vm))
	swCY, err := strconv.ParseFloat(findCircleByID(doc, "0", "2").AttrOr("cy", ""), 64)
	if err != nil {
		t.Fatalf("Stormwind cy parse: %v", err)
	}
	shCY, err := strconv.ParseFloat(findCircleByID(doc, "0", "4").AttrOr("cy", ""), 64)
	if err != nil {
		t.Fatalf("Sentinel Hill cy parse: %v", err)
	}
	if !(swCY < shCY) {
		t.Fatalf("rendered Stormwind cy (%.2f) not smaller than Sentinel Hill cy (%.2f)", swCY, shCY)
	}
}

func semHTML(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	return doc
}

func TestTravelMapViewBoxContainsAllPointsAndMarkerContract(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "1", Name: "Alpha", ContinentID: 0, HasContinent: true, X: -12000, Y: 5000, HasXY: true},
		{ID: "2", Name: "Beta", ContinentID: 0, HasContinent: true, X: 14000, Y: -7000, HasXY: true},
		{ID: "3", Name: "Gamma", ContinentID: 1, HasContinent: true, X: -8000, Y: 3000, HasXY: true},
	}
	var many []mapWaypoint
	for i := 0; i < 600; i++ {
		many = append(many, mapWaypoint{X: -11000 + float64(i)*40, Y: 4800 - float64(i)*15, Map: int64Ptr(0)})
	}
	paths := []mapPathRow{
		{ID: "10", FromNode: 1, ToNode: 2, Points: many},
		// Cross-map path: map 0 run then map 1 run.
		{ID: "11", FromNode: 1, ToNode: 3, Points: []mapWaypoint{
			{X: -12000, Y: 5000, Map: int64Ptr(0)},
			{X: -9000, Y: 4200, Map: int64Ptr(0)},
			{X: 5000, Y: 1000, Map: int64Ptr(1)},
			{X: -8000, Y: 3000, Map: int64Ptr(1)},
		}},
	}
	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	if len(vm.Panels) != 2 {
		t.Fatalf("panels = %d, want 2 (map 0 and map 1 only)", len(vm.Panels))
	}
	doc := semHTML(t, renderMapHTML(t, vm))
	for _, p := range vm.Panels {
		svg := doc.Find(fmt.Sprintf(`section[data-map-id="%d"] svg`, p.MapID))
		if svg.Length() != 1 {
			t.Fatalf("svg count for map %d = %d", p.MapID, svg.Length())
		}
		if svg.AttrOr("role", "") != "img" || svg.ChildrenFiltered("title").Length() == 0 {
			t.Errorf("map %d svg missing role=img or direct title", p.MapID)
		}
		st := svg.AttrOr("style", "")
		if !strings.Contains(st, "width:100%") || !strings.Contains(st, "height:auto") {
			t.Errorf("map %d svg style = %q", p.MapID, st)
		}
		fields := strings.Fields(p.ViewBox)
		if len(fields) != 4 || fields[0] != "0" || fields[1] != "0" {
			t.Fatalf("bad viewBox %q", p.ViewBox)
		}
		vw, _ := strconv.ParseFloat(fields[2], 64)
		vh, _ := strconv.ParseFloat(fields[3], 64)
		svg.Find("circle").Each(func(_ int, c *goquery.Selection) {
			cx, _ := strconv.ParseFloat(c.AttrOr("cx", ""), 64)
			cy, _ := strconv.ParseFloat(c.AttrOr("cy", ""), 64)
			r, _ := strconv.ParseFloat(c.AttrOr("r", ""), 64)
			if cx < 0 || cx > vw || cy < 0 || cy > vh {
				t.Errorf("map %d circle out of viewBox: cx=%.2f cy=%.2f box=%v", p.MapID, cx, cy, p.ViewBox)
			}
			if r < 3.5 {
				t.Errorf("circle r = %.2f < 3.5", r)
			}
			if parent := c.Parent(); parent.Is("a") {
				href := parent.AttrOr("href", "")
				if href != "/travel/nodes/"+c.AttrOr("data-node-id", "") {
					t.Errorf("circle parent href %q mismatch", href)
				}
			} else {
				t.Errorf("circle not wrapped in <a>")
			}
			if title := strings.TrimSpace(c.Find("title").Text()); title == "" || !strings.Contains(title, " — ") {
				t.Errorf("circle title missing name — id format: %q", title)
			}
		})
		svg.Find("polyline").Each(func(_ int, pl *goquery.Selection) {
			sw, _ := strconv.ParseFloat(pl.AttrOr("stroke-width", ""), 64)
			if sw < 1.5 {
				t.Errorf("polyline stroke-width %.2f < 1.5", sw)
			}
			pts := strings.Fields(pl.AttrOr("points", ""))
			if len(pts) == 0 || len(pts) > 24 {
				t.Errorf("polyline point count = %d, want 1..24", len(pts))
			}
			for _, pair := range pts {
				xy := strings.Split(pair, ",")
				x, _ := strconv.ParseFloat(xy[0], 64)
				y, _ := strconv.ParseFloat(xy[1], 64)
				if x < 0 || x > vw || y < 0 || y > vh {
					t.Errorf("map %d polyline point out of viewBox: %s box=%v", p.MapID, pair, p.ViewBox)
				}
			}
		})
	}
}

// Verify pure VM and live DB geometry agree on north-up ordering.
func TestTravelMapCrossMapSplitAndSentinelNoLink(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "1", Name: "Alpha", ContinentID: 0, HasContinent: true, X: 0, Y: 0, HasXY: true},
		{ID: "3", Name: "Gamma", ContinentID: 1, HasContinent: true, X: 100, Y: 200, HasXY: true},
	}
	paths := []mapPathRow{
		{ID: "20", FromNode: 0, ToNode: 3, Points: []mapWaypoint{
			{X: 0, Y: 0, Map: nil}, // missing map falls back to from node? from=0 missing -> 0
			{X: 10, Y: 5, Map: nil},
		}},
		{ID: "21", FromNode: 3, ToNode: 1, Points: []mapWaypoint{
			{X: 100, Y: 200, Map: nil}, // fallback map = 3's continent_id = 1
			{X: 110, Y: 210, Map: nil},
			{X: 1, Y: 1, Map: int64Ptr(0)},
			{X: 2, Y: 2, Map: int64Ptr(0)},
		}},
		{ID: "22", FromNode: 1, ToNode: 3, Points: nil}, // no points row -> skipped
	}
	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	if vm.DrawablePaths != 2 || vm.SkippedPaths != 1 {
		t.Fatalf("DrawablePaths=%d SkippedPaths=%d, want 2 and 1", vm.DrawablePaths, vm.SkippedPaths)
	}
	html := renderMapHTML(t, vm)
	if strings.Contains(html, `href="/travel/nodes/0"`) {
		t.Fatalf("sentinel node 0 must never be linked")
	}
	doc := semHTML(t, html)
	p0Polys := doc.Find(`section[data-map-id="0"] polyline`).Length()
	p1Polys := doc.Find(`section[data-map-id="1"] polyline`).Length()
	// path 20 -> 2 points on map 0 (1 polyline); path 21 -> 2 pts on map 1 + 2 pts on map 0 (2 polylines).
	if p0Polys != 2 || p1Polys != 1 {
		t.Fatalf("polylines map0=%d map1=%d, want 2 and 1", p0Polys, p1Polys)
	}
	for _, title := range []string{"Eastern Kingdoms flight network", "Kalimdor flight network"} {
		if !strings.Contains(html, title) {
			t.Errorf("missing heading %q", title)
		}
	}
	for _, s := range []string{"Boats, zeppelins"} {
		if !strings.Contains(html, s) {
			t.Errorf("missing honest copy %q", s)
		}
	}
	text := doc.Find("body").Text()
	for _, s := range []string{"layer: client", "source: client", "client TaxiNodes", "client TaxiPathNode"} {
		if strings.Contains(text, s) {
			t.Errorf("rendered text leaked provenance copy %q", s)
		}
	}
	// Node index links use [Name] brackets.
	idxLink := doc.Find(`section[data-map-id="0"] table.taxi-node-index a.node-link`).First()
	if idxLink.Length() != 1 || idxLink.Text() != "[Alpha]" {
		t.Errorf("node index link text = %q", idxLink.Text())
	}

	// /travel index carries link to /travel/map.
	var buf bytes.Buffer
	if err := BrowsePage(render.PageMeta{Title: "Flight points", Build: "1.60.1.71619"}, BrowseViewModel{}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	bdoc := semHTML(t, buf.String())
	if bdoc.Find(`a[href="/travel/map"]`).Length() != 1 {
		t.Errorf("/travel index missing single link to /travel/map")
	}

	// Nil pool returns 503 like sibling handlers.
	rec := httptest.NewRecorder()
	handleTravelMap(rec, httptest.NewRequest(http.MethodGet, "/travel/map", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("nil pool status = %d, want 503", rec.Code)
	}
}

func TestTravelMapZeroRouteOutlierExcludedFromBounds(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "2", Name: "Stormwind, Elwynn", ContinentID: 0, HasContinent: true, X: -8832.77, Y: 478.62, HasXY: true},
		{ID: "11", Name: "Undercity, Tirisfal", ContinentID: 0, HasContinent: true, X: 1568.62, Y: 267.97, HasXY: true},
		{ID: "4", Name: "Sentinel Hill, Westfall", ContinentID: 0, HasContinent: true, X: -10628.89, Y: 1036.68, HasXY: true},
		{ID: "6", Name: "Ironforge, Dun Morogh", ContinentID: 0, HasContinent: true, X: -4821.78, Y: -1155.4, HasXY: true},
		// 0-route dev node far outside the real network: must not set linear bounds.
		{ID: "3", Name: "Programmer Isle", ContinentID: 0, HasContinent: true, X: 16391.8, Y: 16341.2, HasXY: true},
		// 0-route node inside the network footprint: excluded from bounds but stays at linear position.
		{ID: "1", Name: "Northshire Abbey", ContinentID: 0, HasContinent: true, X: -8889.0, Y: -0.5, HasXY: true},
	}
	paths := []mapPathRow{
		{ID: "10", FromNode: 2, ToNode: 11, Points: []mapWaypoint{{X: -8832.77, Y: 478.62, Map: int64Ptr(0)}, {X: 1568.62, Y: 267.97, Map: int64Ptr(0)}}},
		{ID: "11", FromNode: 2, ToNode: 4, Points: []mapWaypoint{{X: -8832.77, Y: 478.62, Map: int64Ptr(0)}, {X: -10628.89, Y: 1036.68, Map: int64Ptr(0)}}},
		{ID: "12", FromNode: 11, ToNode: 6, Points: []mapWaypoint{{X: 1568.62, Y: 267.97, Map: int64Ptr(0)}, {X: -4821.78, Y: -1155.4, Map: int64Ptr(0)}}},
		{ID: "13", FromNode: 6, ToNode: 4, Points: []mapWaypoint{{X: -4821.78, Y: -1155.4, Map: int64Ptr(0)}, {X: -10628.89, Y: 1036.68, Map: int64Ptr(0)}}},
	}

	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	if len(vm.Panels) != 1 {
		t.Fatalf("panels = %d, want 1", len(vm.Panels))
	}
	p := vm.Panels[0]
	if len(p.Nodes) != 6 {
		t.Fatalf("panel nodes = %d, want all 6 (no silent drops)", len(p.Nodes))
	}
	if p.ExcludedBoundsCount != 2 || p.OffBoundsCount != 1 {
		t.Errorf("ExcludedBoundsCount=%d OffBoundsCount=%d, want 2 and 1", p.ExcludedBoundsCount, p.OffBoundsCount)
	}
	if p.WorldXMaxText != "1568.6" {
		t.Errorf("WorldXMaxText = %q, want 1568.6 (Programmer Isle excluded from bounds)", p.WorldXMaxText)
	}
	byID := map[string]travelMapNodeVM{}
	for _, n := range p.Nodes {
		byID[n.ID] = n
	}
	if !byID["3"].OffBounds {
		t.Errorf("Programmer Isle (node 3) should be marked off-bounds/inset, got %+v", byID["3"])
	}
	if byID["1"].OffBounds {
		t.Errorf("Northshire Abbey (node 1) lies inside linear bounds and must keep linear position")
	}
	if !(byID["1"].CYVal > byID["2"].CYVal) {
		t.Errorf("in-bounds 0-route Northshire cy=%.2f should be slightly south (larger) than Stormwind cy=%.2f", byID["1"].CYVal, byID["2"].CYVal)
	}
	minCX, maxCX := 1e9, -1e9
	for _, id := range []string{"2", "4", "6", "11"} {
		n := byID[id]
		if n.OffBounds {
			t.Errorf("connected node %s must not be in inset", id)
		}
		minCX = math.Min(minCX, n.CXVal)
		maxCX = math.Max(maxCX, n.CXVal)
	}
	if maxCX-minCX < 0.6*p.ViewW {
		t.Errorf("connected network horizontal spread = %.1f of viewW %.1f, want >= 60%%", maxCX-minCX, p.ViewW)
	}

	doc := semHTML(t, renderMapHTML(t, vm))
	svg := doc.Find(`section[data-map-id="0"] svg.taxi-map-svg`)
	if svg.Find("text").Length() < 3 {
		t.Errorf("expected inline <text> labels (hub labels + inset label), got %d", svg.Find("text").Length())
	}
	c3 := findCircleByID(doc, "0", "3")
	if c3.AttrOr("data-off-bounds", "") != "true" {
		t.Errorf("node 3 circle missing data-off-bounds=true")
	}
	if href := c3.Parent().AttrOr("href", ""); href != "/travel/nodes/3" {
		t.Errorf("node 3 circle parent href = %q, want /travel/nodes/3", href)
	}
	if rowNote := doc.Find(`section[data-map-id="0"] tr[data-node-row="3"]`).Text(); !strings.Contains(rowNote, "inset") {
		t.Errorf("node 3 table row must disclose inset placement, got %q", rowNote)
	}
	note := doc.Find(`section[data-map-id="0"] .taxi-map-bounds-note`).Text()
	for _, want := range []string{"zero-route", "inset"} {
		if !strings.Contains(note, want) {
			t.Errorf("bounds note missing %q: %q", want, note)
		}
	}
}

func TestTravelMapResampleAtMost24(t *testing.T) {
	in := make([]mapWaypoint, 500)
	for i := range in {
		in[i] = mapWaypoint{X: float64(i), Y: float64(i * 2), Map: int64Ptr(0)}
	}
	out := resampleWaypoints(in, 24)
	if len(out) != 24 {
		t.Fatalf("len = %d, want 24", len(out))
	}
	if out[0].X != in[0].X || out[len(out)-1].X != in[len(in)-1].X {
		t.Fatalf("first/last not preserved: %+v %+v", out[0], out[len(out)-1])
	}
	short := in[:7]
	if got := resampleWaypoints(short, 24); len(got) != 7 {
		t.Fatalf("short slice len = %d, want 7", len(got))
	}
}

func TestTravelMapLiveDB(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if strings.TrimSpace(dsn) == "" {
		t.Skip("NOTTHOTT_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	cfg.MaxConns = 4
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	nodes, paths, build, err := loadTravelMapData(ctx, pool)
	if err != nil {
		t.Fatalf("loadTravelMapData: %v", err)
	}
	if build != "1.60.1.71619" {
		t.Errorf("target build = %q, want 1.60.1.71619", build)
	}
	vm := buildTravelMapVM(nodes, paths, build)
	if len(vm.Panels) < 2 {
		t.Fatalf("expected at least map 0 and map 1 panels, got %d", len(vm.Panels))
	}

	// Cross-check per-panel circle counts against SQL continent_id counts.
	var dbCount int
	for _, p := range vm.Panels {
		if p.MapID != 0 && p.MapID != 1 {
			continue
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM (
			SELECT DISTINCT entity_id FROM public.v_field_provenance
			WHERE kind = 'taxi_node' AND property = 'continent_id' AND value_json::text = $1
		) s`, strconv.FormatInt(p.MapID, 10)).Scan(&dbCount); err != nil {
			t.Fatalf("count SQL: %v", err)
		}
		if len(p.Nodes) != dbCount {
			t.Errorf("panel %d nodes = %d, SQL continent count = %d", p.MapID, len(p.Nodes), dbCount)
		}
	}

	// Render through the real router (GET /travel/map + pool middleware).
	router := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, "/travel/map", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /travel/map status = %d, body=%s", rec.Code, rec.Body.String()[:200])
	}
	doc := semHTML(t, rec.Body.String())
	swCY, err1 := strconv.ParseFloat(findCircleByID(doc, "0", "2").AttrOr("cy", ""), 64)
	shCY, err2 := strconv.ParseFloat(findCircleByID(doc, "0", "4").AttrOr("cy", ""), 64)
	if err1 != nil || err2 != nil || !(swCY < shCY) {
		t.Fatalf("live Stormwind cy=%v (err=%v) should be < Sentinel Hill cy=%v (err=%v)", swCY, err1, shCY, err2)
	}
	if doc.Find("polyline").Length() == 0 || doc.Find("circle").Length() == 0 {
		t.Fatalf("expected polylines and circles in live SVG")
	}

	breq := httptest.NewRequest(http.MethodGet, "/travel", nil).WithContext(ctx)
	brec := httptest.NewRecorder()
	router.ServeHTTP(brec, breq)
	if brec.Code != http.StatusOK || !strings.Contains(brec.Body.String(), `href="/travel/map"`) {
		t.Errorf("/travel index status=%d or missing /travel/map link", brec.Code)
	}
}

// Mobile un-highlighted dots must render at least 6.0 CSS px (target >=6.5) in
// diameter at a 340 CSS px panel width on a 1000-unit viewBox; the fix uses a
// scoped mobile CSS geometry rule on circle.taxi-node-circle so desktop keeps
// the compact attribute radius. Assert the shipped CSS + attribute math.
func TestTravelMapMobileDotDiameterMath(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "2", Name: "Stormwind, Elwynn", ContinentID: 0, HasContinent: true, X: -8832.77, Y: 478.62, HasXY: true},
		{ID: "4", Name: "Sentinel Hill, Westfall", ContinentID: 0, HasContinent: true, X: -10628.89, Y: 1036.68, HasXY: true},
	}
	paths := []mapPathRow{
		{ID: "10", FromNode: 2, ToNode: 4, Points: []mapWaypoint{{X: -8832.77, Y: 478.62, Map: int64Ptr(0)}, {X: -10628.89, Y: 1036.68, Map: int64Ptr(0)}}},
	}
	vm := buildTravelMapVM(nodes, paths, "1.60.1.71619")
	doc := semHTML(t, renderMapHTML(t, vm))

	var styleText strings.Builder
	doc.Find("style").Each(func(_ int, s *goquery.Selection) { styleText.WriteString(s.Text()) })
	mediaRe := regexp.MustCompile(`@media\s*\(max-width:\s*500px\)\s*\{\s*[^{}]*circle\.taxi-node-circle\s*\{\s*r:\s*([0-9.]+)\s*;?\s*\}`)
	m := mediaRe.FindStringSubmatch(styleText.String())
	if m == nil {
		t.Fatalf("missing mobile @media (max-width:500px) rule setting circle.taxi-node-circle r (style=%q)", styleText.String())
	}
	rEff, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("parse mobile r %q: %v", m[1], err)
	}
	svg := doc.Find(`section[data-map-id="0"] svg.taxi-map-svg`).First()
	fields := strings.Fields(svg.AttrOr("viewBox", ""))
	if len(fields) != 4 {
		t.Fatalf("bad viewBox %q", svg.AttrOr("viewBox", ""))
	}
	viewW, _ := strconv.ParseFloat(fields[2], 64)
	diamMobile := 2 * rEff * (340.0 / viewW)
	if diamMobile < 6.0 || diamMobile < 6.5 {
		t.Errorf("mobile un-highlighted dot diameter at 340px width = %.3f CSS px (r=%v viewBox=%v), want >= 6.5", diamMobile, rEff, viewW)
	}

	svg.Find("circle[data-node-id]").Each(func(_ int, c *goquery.Selection) {
		if !strings.Contains(c.AttrOr("class", ""), "taxi-node-circle") {
			t.Errorf("node circle missing taxi-node-circle class: class=%q", c.AttrOr("class", ""))
		}
		rAttr, err := strconv.ParseFloat(c.AttrOr("r", ""), 64)
		if err != nil || rAttr <= 0 {
			t.Fatalf("bad base circle r %q", c.AttrOr("r", ""))
		}
		// Desktop (1440px viewport, wide map SVG ~1000px) keeps attribute radius.
		diamDesktop := 2 * rAttr * (1000.0 / viewW)
		if diamDesktop < 8 || diamDesktop > 16 {
			t.Errorf("desktop dot diameter at 1000px SVG width = %.3f CSS px, want 8..16 (not oversized)", diamDesktop)
		}
	})
}
