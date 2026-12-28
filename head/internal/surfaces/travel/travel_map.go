package travel

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// /travel/map coordinate convention (verified read-only against live client
// TaxiNodes Pos_0/Pos_1 values on build 1.60.1.71619):
//   - world X (Pos_0) increases northward: Undercity x=+1568.62 > Ironforge
//     x=-4821.78 > Stormwind x=-8832.77 > Sentinel Hill x=-10628.89.
//   - world Y (Pos_1) increases westward (Orgrimmar y=-4315.71 is east of
//     Thunder Bluff y=+29.71; Sentinel Hill y=+1036.68 is west of Stormwind
//     y=+478.62).
// Therefore north-up / east-right linear projection is:
//
//	svg_x = (maxWorldY - worldY) * scale   (east on the right)
//	svg_y = (maxWorldX - worldX) * scale   (north at the top)
//
// This puts Stormwind visually above (smaller cy) Sentinel Hill with no axis
// flipping hacks, and is labelled honestly as linear world coordinates.
const (
	travelMapDefaultBuild = "1.60.1.71619"
	travelMapMaxPolyPts   = 24
	travelMapViewWidth    = 1000.0
	travelMapMinViewH     = 240.0
	travelMapMinSpan      = 100.0
	travelMapMarginFrac   = 0.04
)

type mapWaypoint struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Map *int64  `json:"map"`
}

type mapPathRow struct {
	ID       string
	FromNode int64
	ToNode   int64
	Points   []mapWaypoint
}

type travelMapNodeVM struct {
	ID    string
	Name  string
	Href  string
	CX    string
	CY    string
	CXVal float64
	CYVal float64
	R     string
	Title string
}

type travelMapPolylineVM struct {
	PathID      string
	From         string
	To           string
	PointsAttr  string
	Title       string
	StrokeWidth string
}

type travelMapRouteRowVM struct {
	FromHref  string
	FromText  string
	HasFrom   bool
	FromPlain string
	ToHref    string
	ToText    string
	HasTo     bool
	ToPlain   string
	FromID    string
	ToID      string
}

type travelMapPanelVM struct {
	MapID      int64
	MapIDText  string
	Slug       string
	Title      string
	ViewBox    string
	ViewW      float64
	ViewH      float64
	Nodes      []travelMapNodeVM
	Polylines  []travelMapPolylineVM
	Routes     []travelMapRouteRowVM
	WorldXMinText string
	WorldXMaxText string
	WorldYMinText string
	WorldYMaxText string
}

type travelMapPageVM struct {
	TargetBuild    string
	Panels         []travelMapPanelVM
	TotalNodes     int
	TotalPaths     int
	DrawablePaths  int
	PolylineCount  int
	SkippedPaths   int
}

func mapPanelHeading(id int64) string {
	switch id {
	case 0, 1:
		return continentDisplayName(id)
	case 30, 2991:
		return continentDisplayName(id)
	default:
		return fmt.Sprintf("Map #%d", id)
	}
}

func waypointMap(w mapWaypoint, fallback int64) int64 {
	if w.Map != nil {
		return *w.Map
	}
	return fallback
}

// resampleWaypoints returns at most maxN evenly spaced waypoints including
// the first and last point.
func resampleWaypoints(in []mapWaypoint, maxN int) []mapWaypoint {
	if maxN < 2 || len(in) <= maxN {
		out := make([]mapWaypoint, len(in))
		copy(out, in)
		return out
	}
	out := make([]mapWaypoint, 0, maxN)
	lastIdx := len(in) - 1
	prev := -1
	for i := 0; i < maxN; i++ {
		idx := int(math.Round(float64(i*lastIdx) / float64(maxN-1)))
		if idx > lastIdx {
			idx = lastIdx
		}
		if idx != prev {
			out = append(out, in[idx])
			prev = idx
		}
	}
	return out
}

// splitSameMapRuns splits a path's waypoints into consecutive runs sharing
// one effective map id so cross-map jumps never draw lines across continents.
// Runs with fewer than 2 points cannot form a polyline and are skipped.
func splitSameMapRuns(pts []mapWaypoint, fallbackMap int64) map[int64][][]mapWaypoint {
	type run struct {
		m   int64
		pts []mapWaypoint
	}
	var runs []run
	for _, w := range pts {
		m := waypointMap(w, fallbackMap)
		if len(runs) == 0 || runs[len(runs)-1].m != m {
			runs = append(runs, run{m: m, pts: []mapWaypoint{w}})
		} else {
			runs[len(runs)-1].pts = append(runs[len(runs)-1].pts, w)
		}
	}
	out := make(map[int64][][]mapWaypoint)
	for _, r := range runs {
		if len(r.pts) >= 2 {
			out[r.m] = append(out[r.m], r.pts)
		}
	}
	return out
}

type mapBounds struct {
	minWX, maxWX float64
	minWY, maxWY float64
	set          bool
}

func (b *mapBounds) add(x, y float64) {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return
	}
	if !b.set {
		b.minWX, b.maxWX, b.minWY, b.maxWY = x, x, y, y
		b.set = true
		return
	}
	if x < b.minWX {
		b.minWX = x
	}
	if x > b.maxWX {
		b.maxWX = x
	}
	if y < b.minWY {
		b.minWY = y
	}
	if y > b.maxWY {
		b.maxWY = y
	}
}

func fmtWorld(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}

func buildTravelMapVM(nodes []NodeRecord, paths []mapPathRow, targetBuild string) travelMapPageVM {
	if targetBuild == "" {
		targetBuild = travelMapDefaultBuild
	}
	nodesByNum := make(map[int64]NodeRecord, len(nodes))
	for _, n := range nodes {
		if idNum, err := strconv.ParseInt(n.ID, 10, 64); err == nil {
			nodesByNum[idNum] = n
		}
	}

	type panelBuild struct {
		nodes     []NodeRecord
		lines     []travelMapPolylineVM
		routes    []travelMapRouteRowVM
		polyWorld [][]mapWaypoint
	}
	builds := make(map[int64]*panelBuild)
	getBuild := func(m int64) *panelBuild {
		if b, ok := builds[m]; ok {
			return b
		}
		b := &panelBuild{}
		builds[m] = b
		return b
	}
	for _, n := range nodes {
		if !n.HasXY || !n.HasContinent {
			continue
		}
		getBuild(n.ContinentID).nodes = append(getBuild(n.ContinentID).nodes, n)
	}

	vm := travelMapPageVM{TargetBuild: targetBuild, TotalNodes: len(nodes), TotalPaths: len(paths)}
	for _, p := range paths {
		if len(p.Points) < 2 {
			vm.SkippedPaths++
			continue
		}
		fbMap := int64(0)
		if fromN, ok := nodesByNum[p.FromNode]; ok && fromN.HasContinent {
			fbMap = fromN.ContinentID
		}
		fromName := fmt.Sprintf("Node %d", p.FromNode)
		if n, ok := nodesByNum[p.FromNode]; ok {
			fromName = displayName(n.Name)
		}
		toName := fmt.Sprintf("Node %d", p.ToNode)
		if n, ok := nodesByNum[p.ToNode]; ok {
			toName = displayName(n.Name)
		}
		plottedThisPath := false
		runsByMap := splitSameMapRuns(p.Points, fbMap)
		mapIDs := make([]int64, 0, len(runsByMap))
		for m := range runsByMap {
			mapIDs = append(mapIDs, m)
		}
		sort.Slice(mapIDs, func(i, j int) bool { return mapIDs[i] < mapIDs[j] })
		for _, m := range mapIDs {
			for _, runPts := range runsByMap[m] {
				sampled := resampleWaypoints(runPts, travelMapMaxPolyPts)
				if len(sampled) < 2 {
					continue
				}
				pb := getBuild(m)
				pb.polyWorld = append(pb.polyWorld, sampled)
				pb.lines = append(pb.lines, travelMapPolylineVM{
					PathID:      p.ID,
					From:        strconv.FormatInt(p.FromNode, 10),
					To:          strconv.FormatInt(p.ToNode, 10),
					Title:       fromName + " → " + toName,
					StrokeWidth: "1.8",
				})
				rr := travelMapRouteRowVM{
					FromID:    strconv.FormatInt(p.FromNode, 10),
					ToID:      strconv.FormatInt(p.ToNode, 10),
					FromPlain: fromName,
					ToPlain:   toName,
				}
				if fn, ok := nodesByNum[p.FromNode]; ok {
					rr.HasFrom = true
					rr.FromHref = "/travel/nodes/" + fn.ID
					rr.FromText = render.BracketName(displayName(fn.Name))
				}
				if tn, ok := nodesByNum[p.ToNode]; ok {
					rr.HasTo = true
					rr.ToHref = "/travel/nodes/" + tn.ID
					rr.ToText = render.BracketName(displayName(tn.Name))
				}
				pb.routes = append(pb.routes, rr)
				vm.PolylineCount++
				plottedThisPath = true
			}
		}
		if plottedThisPath {
			vm.DrawablePaths++
		} else {
			vm.SkippedPaths++
		}
	}

	mapIDs := make([]int64, 0, len(builds))
	for m := range builds {
		mapIDs = append(mapIDs, m)
	}
	sort.Slice(mapIDs, func(i, j int) bool { return mapIDs[i] < mapIDs[j] })

	for _, m := range mapIDs {
		pb := builds[m]
		var b mapBounds
		for _, n := range pb.nodes {
			b.add(n.X, n.Y)
		}
		for _, pts := range pb.polyWorld {
			for _, w := range pts {
				b.add(w.X, w.Y)
			}
		}
		if !b.set || (len(pb.nodes) == 0 && len(pb.lines) == 0) {
			continue
		}
		spanX := b.maxWX - b.minWX
		if spanX < travelMapMinSpan {
			mid := (b.maxWX + b.minWX) / 2
			b.minWX, b.maxWX = mid-travelMapMinSpan/2, mid+travelMapMinSpan/2
			spanX = travelMapMinSpan
		}
		spanY := b.maxWY - b.minWY
		if spanY < travelMapMinSpan {
			mid := (b.maxWY + b.minWY) / 2
			b.minWY, b.maxWY = mid-travelMapMinSpan/2, mid+travelMapMinSpan/2
			spanY = travelMapMinSpan
		}
		xLow := b.minWX - travelMapMarginFrac*spanX
		xHigh := b.maxWX + travelMapMarginFrac*spanX
		yLow := b.minWY - travelMapMarginFrac*spanY
		yHigh := b.maxWY + travelMapMarginFrac*spanY
		scale := travelMapViewWidth / (yHigh - yLow)
		viewH := (xHigh - xLow) * scale
		if viewH < travelMapMinViewH {
			viewH = travelMapMinViewH
		}
		project := func(wx, wy float64) (float64, float64) {
			return (yHigh - wy) * scale, (xHigh - wx) * scale
		}

		sort.SliceStable(pb.nodes, func(i, j int) bool {
			ni, nj := strings.ToLower(pb.nodes[i].Name), strings.ToLower(pb.nodes[j].Name)
			if ni != nj {
				return ni < nj
			}
			return numericIDLess(pb.nodes[i].ID, pb.nodes[j].ID)
		})
		panel := travelMapPanelVM{
			MapID:     m,
			MapIDText: strconv.FormatInt(m, 10),
			Slug:      "map-" + strconv.FormatInt(m, 10),
			Title:     mapPanelHeading(m) + " flight network",
			ViewBox:   fmt.Sprintf("0 0 %.0f %.2f", travelMapViewWidth, viewH),
			ViewW:     travelMapViewWidth,
			ViewH:     viewH,
			WorldXMinText: fmtWorld(b.minWX),
			WorldXMaxText: fmtWorld(b.maxWX),
			WorldYMinText: fmtWorld(b.minWY),
			WorldYMaxText: fmtWorld(b.maxWY),
		}

		for _, n := range pb.nodes {
			cx, cy := project(n.X, n.Y)
			panel.Nodes = append(panel.Nodes, travelMapNodeVM{
				ID:    n.ID,
				Name:  displayName(n.Name),
				Href:  "/travel/nodes/" + n.ID,
				CX:    strconv.FormatFloat(cx, 'f', 2, 64),
				CY:    strconv.FormatFloat(cy, 'f', 2, 64),
				CXVal: cx,
				CYVal: cy,
				R:     "4.5",
				Title: displayName(n.Name) + " — " + n.ID,
			})
		}
		for i, line := range pb.lines {
			pts := pb.polyWorld[i]
			parts := make([]string, 0, len(pts))
			for _, w := range pts {
				px, py := project(w.X, w.Y)
				parts = append(parts, strconv.FormatFloat(px, 'f', 1, 64)+","+strconv.FormatFloat(py, 'f', 1, 64))
			}
			line.PointsAttr = strings.Join(parts, " ")
			panel.Polylines = append(panel.Polylines, line)
		}
		panel.Routes = pb.routes
		vm.Panels = append(vm.Panels, panel)
	}
	return vm
}

const travelMapNodesSQL = `
SELECT entity_id,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'node_name') AS node_name,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'continent_id') AS continent_id,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'x') AS pos_x,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'y') AS pos_y,
       COALESCE(MAX(target_build), '') AS target_build
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = ANY($2::text[])
 GROUP BY entity_id
 ORDER BY entity_id`

const travelMapPathsSQL = `
SELECT entity_id,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'from_node') AS from_node,
       MAX(value_json #>> '{}') FILTER (WHERE property = 'to_node') AS to_node,
       MAX(value_json::text) FILTER (WHERE property = 'points') AS points_json,
       COALESCE(MAX(target_build), '') AS target_build
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = ANY($2::text[])
 GROUP BY entity_id
 ORDER BY entity_id`

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// loadTravelMapData runs exactly two batch winner queries (taxi_node and
// taxi_path) on the read-only pool. No per-node or per-path SQL loops and no
// package-level memo cache.
func loadTravelMapData(ctx context.Context, pool *pgxpool.Pool) ([]NodeRecord, []mapPathRow, string, error) {
	targetBuild := ""
	nrows, err := pool.Query(ctx, travelMapNodesSQL, kindTaxiNode, []string{"node_name", "continent_id", "x", "y"})
	if err != nil {
		return nil, nil, "", fmt.Errorf("taxi map nodes query: %w", err)
	}
	defer nrows.Close()
	var nodes []NodeRecord
	for nrows.Next() {
		var id, tb string
		var name, cont, xs, ys *string
		if err := nrows.Scan(&id, &name, &cont, &xs, &ys, &tb); err != nil {
			return nil, nil, "", fmt.Errorf("taxi map nodes scan: %w", err)
		}
		if tb != "" {
			targetBuild = tb
		}
		n := NodeRecord{ID: id}
		if name != nil {
			n.Name = *name
		}
		if c, ok := jsonInt(derefStr(cont)); ok {
			n.ContinentID, n.HasContinent = c, true
		}
		xv, xok := jsonFloat(derefStr(xs))
		yv, yok := jsonFloat(derefStr(ys))
		if xok && yok {
			n.X, n.Y, n.HasXY = xv, yv, true
		}
		nodes = append(nodes, n)
	}
	if err := nrows.Err(); err != nil {
		return nil, nil, "", fmt.Errorf("taxi map nodes rows: %w", err)
	}
	nrows.Close()

	prows, err := pool.Query(ctx, travelMapPathsSQL, kindTaxiPath, []string{"from_node", "to_node", "points"})
	if err != nil {
		return nil, nil, "", fmt.Errorf("taxi map paths query: %w", err)
	}
	defer prows.Close()
	var paths []mapPathRow
	for prows.Next() {
		var id, tb string
		var fromS, toS, ptsJSON *string
		if err := prows.Scan(&id, &fromS, &toS, &ptsJSON, &tb); err != nil {
			return nil, nil, "", fmt.Errorf("taxi map paths scan: %w", err)
		}
		if tb != "" {
			targetBuild = tb
		}
		p := mapPathRow{ID: id}
		if v, ok := jsonInt(derefStr(fromS)); ok {
			p.FromNode = v
		}
		if v, ok := jsonInt(derefStr(toS)); ok {
			p.ToNode = v
		}
		if ptsJSON != nil && strings.TrimSpace(*ptsJSON) != "" && strings.TrimSpace(*ptsJSON) != "null" {
			var pts []mapWaypoint
			if err := json.Unmarshal([]byte(*ptsJSON), &pts); err == nil {
				p.Points = pts
			}
		}
		paths = append(paths, p)
	}
	if err := prows.Err(); err != nil {
		return nil, nil, "", fmt.Errorf("taxi map paths rows: %w", err)
	}
	return nodes, paths, targetBuild, nil
}

func handleTravelMap(w http.ResponseWriter, r *http.Request) {
	pool := platform.PoolFromContext(r.Context())
	if pool == nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	nodes, paths, targetBuild, err := loadTravelMapData(r.Context(), pool)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildTravelMapVM(nodes, paths, targetBuild)
	pageMeta := render.PageMeta{Title: "Flight network map", Build: vm.TargetBuild}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := TravelMapPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
