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
	"unicode/utf8"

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
//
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
	travelMapNodeR        = "6"
	travelMapSpotLabelMax = 10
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
	ID            string
	Name          string
	Href          string
	CX            string
	CY            string
	CXVal         float64
	CYVal         float64
	R             string
	Title         string
	OffBounds     bool
	OffBoundsAttr string
	Label         string
	LabelX        string
	LabelY        string
	LabelAnchor   string
}

type labelBox struct {
	x, y, w, h float64
}

func (b labelBox) overlaps(o labelBox) bool {
	return b.x < o.x+o.w && b.x+b.w > o.x && b.y < o.y+o.h && b.y+b.h > o.y
}

func (b labelBox) containsPoint(x, y float64, pad float64) bool {
	return x >= b.x-pad && x <= b.x+b.w+pad && y >= b.y-pad && y <= b.y+b.h+pad
}

// shortMapLabel returns the place name before any region qualifier (e.g.
// "Stormwind, Elwynn" -> "Stormwind") for compact inline SVG spot labels.
func shortMapLabel(name string) string {
	head, _, _ := strings.Cut(displayName(name), ",")
	head = strings.TrimSpace(head)
	if head == "" {
		return displayName(name)
	}
	return head
}

type travelMapPolylineVM struct {
	PathID      string
	From        string
	To          string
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
	MapID               int64
	MapIDText           string
	Slug                string
	Title               string
	Desc                string
	ViewBox             string
	ViewW               float64
	ViewH               float64
	Nodes               []travelMapNodeVM
	Polylines           []travelMapPolylineVM
	Routes              []travelMapRouteRowVM
	WorldXMinText       string
	WorldXMaxText       string
	WorldYMinText       string
	WorldYMaxText       string
	ConnectedCount      int
	ExcludedBoundsCount int
	OffBoundsCount      int
	HasInset            bool
	InsetRectW          string
	InsetRectH          string
}

type travelMapPageVM struct {
	TargetBuild   string
	Panels        []travelMapPanelVM
	TotalNodes    int
	TotalPaths    int
	DrawablePaths int
	PolylineCount int
	SkippedPaths  int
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
		degree := make(map[string]int, len(pb.nodes))
		for _, line := range pb.lines {
			degree[line.From]++
			degree[line.To]++
		}
		connectedCount := 0
		for _, n := range pb.nodes {
			if degree[n.ID] > 0 {
				connectedCount++
			}
		}
		// Exclude zero-route nodes from bounds when the panel has a real drawn
		// network, so an isolated dev/outlier node cannot stretch the scale.
		useConnectedBounds := len(pb.lines) > 0 && connectedCount > 0
		var b mapBounds
		excludedBounds := 0
		for _, n := range pb.nodes {
			if useConnectedBounds && degree[n.ID] == 0 {
				excludedBounds++
				continue
			}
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
			MapID:               m,
			MapIDText:           strconv.FormatInt(m, 10),
			Slug:                "map-" + strconv.FormatInt(m, 10),
			Title:               mapPanelHeading(m) + " flight network",
			ViewBox:             fmt.Sprintf("0 0 %.0f %.2f", travelMapViewWidth, viewH),
			ViewW:               travelMapViewWidth,
			ViewH:               viewH,
			WorldXMinText:       fmtWorld(b.minWX),
			WorldXMaxText:       fmtWorld(b.maxWX),
			WorldYMinText:       fmtWorld(b.minWY),
			WorldYMaxText:       fmtWorld(b.maxWY),
			ConnectedCount:      connectedCount,
			ExcludedBoundsCount: excludedBounds,
		}

		nodeVMByID := make(map[string]*travelMapNodeVM, len(pb.nodes))
		panel.Nodes = make([]travelMapNodeVM, 0, len(pb.nodes))
		var offIdxs []int
		for _, n := range pb.nodes {
			cx, cy := project(n.X, n.Y)
			offAttr := "false"
			vmNode := travelMapNodeVM{
				ID:    n.ID,
				Name:  displayName(n.Name),
				Href:  "/travel/nodes/" + n.ID,
				CX:    strconv.FormatFloat(cx, 'f', 2, 64),
				CY:    strconv.FormatFloat(cy, 'f', 2, 64),
				CXVal: cx,
				CYVal: cy,
				R:     travelMapNodeR,
				Title: displayName(n.Name) + " — " + n.ID,
			}
			if cx < 0 || cx > travelMapViewWidth || cy < 0 || cy > viewH || math.IsNaN(cx) || math.IsNaN(cy) {
				offAttr = "true"
			}
			vmNode.OffBoundsAttr = offAttr
			panel.Nodes = append(panel.Nodes, vmNode)
		}
		for i := range panel.Nodes {
			nodeVMByID[panel.Nodes[i].ID] = &panel.Nodes[i]
			if panel.Nodes[i].OffBoundsAttr == "true" {
				panel.Nodes[i].OffBounds = true
				offIdxs = append(offIdxs, i)
			}
		}

		// Inset off-bounds nodes in a labelled top-left box so every node stays
		// inside the SVG viewBox and reachable, with no silent position change.
		insetRect := labelBox{}
		if len(offIdxs) > 0 {
			const rowH, colW, circleX0 = 28.0, 240.0, 28.0
			maxRows := int((viewH - 90) / rowH)
			if maxRows < 1 {
				maxRows = 1
			}
			rowsUsed := len(offIdxs)
			if rowsUsed > maxRows {
				rowsUsed = maxRows
			}
			colsUsed := (len(offIdxs)-1)/maxRows + 1
			for k, idx := range offIdxs {
				col, row := k/maxRows, k%maxRows
				cx := circleX0 + float64(col)*colW
				cy := 56.0 + float64(row)*rowH
				n := &panel.Nodes[idx]
				n.CXVal, n.CYVal = cx, cy
				n.CX = strconv.FormatFloat(cx, 'f', 2, 64)
				n.CY = strconv.FormatFloat(cy, 'f', 2, 64)
				n.Label = shortMapLabel(n.Name)
				n.LabelX = strconv.FormatFloat(cx+14, 'f', 2, 64)
				n.LabelY = strconv.FormatFloat(cy+4, 'f', 2, 64)
				n.LabelAnchor = "start"
			}
			rectW := 260.0 + float64(colsUsed-1)*colW
			rectH := 64.0 + float64(rowsUsed-1)*rowH
			panel.HasInset = true
			panel.InsetRectW = strconv.FormatFloat(rectW, 'f', 0, 64)
			panel.InsetRectH = strconv.FormatFloat(rectH, 'f', 0, 64)
			insetRect = labelBox{x: 14, y: 14, w: rectW, h: rectH}
			panel.OffBoundsCount = len(offIdxs)
		}
		panel.Desc = fmt.Sprintf("Linear world-coordinate layout of %d taxi nodes and %d taxi route segments on map %d. North is world +x and points upward; world +y (west) points left. Exact names and links are in the node index below.", len(panel.Nodes), len(pb.lines), m)
		if panel.ExcludedBoundsCount > 0 {
			panel.Desc += fmt.Sprintf(" %d zero-route nodes are excluded from linear bounds; those inside the frame keep their linear positions.", panel.ExcludedBoundsCount)
		}
		if panel.OffBoundsCount > 0 {
			panel.Desc += fmt.Sprintf(" %d node(s) lie outside those linear bounds and are drawn in the labelled top-left inset (not to scale).", panel.OffBoundsCount)
		}

		// Spot-label the busiest route-connected hubs to orient players without hover.
		type hubCand struct {
			vm  *travelMapNodeVM
			deg int
		}
		var hubs []hubCand
		for _, n := range pb.nodes {
			vmn := nodeVMByID[n.ID]
			if vmn != nil && !vmn.OffBounds && degree[n.ID] > 0 {
				hubs = append(hubs, hubCand{vm: vmn, deg: degree[n.ID]})
			}
		}
		sort.SliceStable(hubs, func(i, j int) bool {
			if hubs[i].deg != hubs[j].deg {
				return hubs[i].deg > hubs[j].deg
			}
			ni, nj := strings.ToLower(hubs[i].vm.Name), strings.ToLower(hubs[j].vm.Name)
			if ni != nj {
				return ni < nj
			}
			return numericIDLess(hubs[i].vm.ID, hubs[j].vm.ID)
		})
		var placed []labelBox
		if panel.HasInset {
			placed = append(placed, insetRect)
		}
		for i, h := range hubs {
			if i >= travelMapSpotLabelMax {
				break
			}
			lbl := shortMapLabel(h.vm.Name)
			w := float64(utf8.RuneCountInString(lbl))*8.2 + 6
			cx, cy := h.vm.CXVal, h.vm.CYVal
			cands := []struct {
				x, y, anchor string
				box          labelBox
			}{
				{fmt2(cx + 10), fmt2(cy + 4), "start", labelBox{x: cx + 9, y: cy - 10, w: w, h: 17}},
				{fmt2(cx - 10), fmt2(cy + 4), "end", labelBox{x: cx - 10 - w, y: cy - 10, w: w, h: 17}},
				{fmt2(cx), fmt2(cy - 11), "middle", labelBox{x: cx - w/2, y: cy - 25, w: w, h: 17}},
				{fmt2(cx), fmt2(cy + 21), "middle", labelBox{x: cx - w/2, y: cy + 7, w: w, h: 17}},
			}
			for _, c := range cands {
				if c.box.x < 4 || c.box.y < 4 || c.box.x+c.box.w > travelMapViewWidth-4 || c.box.y+c.box.h > viewH-4 {
					continue
				}
				clash := false
				for _, p := range placed {
					if c.box.overlaps(p) {
						clash = true
						break
					}
				}
				if clash {
					continue
				}
				// Avoid sitting directly over another plotted dot.
				for _, other := range panel.Nodes {
					if other.ID != h.vm.ID && c.box.containsPoint(other.CXVal, other.CYVal, 6) {
						clash = true
						break
					}
				}
				if clash {
					continue
				}
				h.vm.Label = lbl
				h.vm.LabelX = c.x
				h.vm.LabelY = c.y
				h.vm.LabelAnchor = c.anchor
				placed = append(placed, c.box)
				break
			}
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

func fmt2(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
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
