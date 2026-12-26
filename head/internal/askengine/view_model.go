package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	viewCapArea        = 50
	viewCapMap         = 120
	viewCapRoute       = 50
	viewCapChain       = 200
	viewCapRare        = 20
	viewCapRep         = 500
	viewRepConflictCap = 200
	viewCapSources     = 100
	viewArtW           = 1002
	viewArtH           = 668
)

func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }

type gapPair struct {
	Code  string
	Count *int
}

func gapList(pairs ...gapPair) []GapEntry {
	out := make([]GapEntry, 0, len(pairs))
	for _, p := range pairs {
		if p.Code == "" {
			continue
		}
		if p.Count != nil && *p.Count == 0 {
			continue
		}
		out = append(out, GapEntry{Code: p.Code, Count: p.Count})
	}
	return out
}

func gapPairCount(code string, count int) gapPair {
	if count <= 0 {
		return gapPair{Code: code}
	}
	return gapPair{Code: code, Count: intPtr(count)}
}

// normalizeView makes every ViewPayload serialize deterministically and keeps
// the shared envelope fields non-null (OpenAPI requires arrays, not null).
func normalizeView(v *ViewPayload) {
	if v == nil {
		return
	}
	if v.Provenance == nil {
		v.Provenance = []string{}
	}
	if v.Gaps == nil {
		v.Gaps = []GapEntry{}
	}
	if v.Rows == nil {
		v.Rows = []map[string]any{}
	}
	if v.ZoneCandidates == nil {
		v.ZoneCandidates = []ViewZone{}
	}
	if v.ByLevelBand == nil {
		v.ByLevelBand = []ViewAreaBand{}
	}
	if v.Suggestions == nil {
		v.Suggestions = []ViewAreaSuggestion{}
	}
	if v.Conflicts == nil {
		v.Conflicts = []map[string]any{}
	}
	if v.Cap == 0 {
		switch v.Kind {
		case "area":
			v.Cap = viewCapArea
		case "map":
			v.Cap = viewCapMap
		case "route":
			v.Cap = viewCapRoute
		case "chain":
			v.Cap = viewCapChain
		case "rare":
			v.Cap = viewCapRare
		case "reputation":
			v.Cap = viewCapRep
		case "item_sources":
			v.Cap = viewCapSources
		}
	}
	if v.TotalMatch != nil && v.Cap > 0 && *v.TotalMatch > v.Cap && v.Kind != "area" && v.Kind != "rare" && v.Kind != "item_sources" {
		v.Truncated = true
	}
	if v.Kind == "rare" {
		if v.Listed != nil {
			v.TotalMatch = intPtr(*v.Listed)
		}
	}
	if v.Kind == "reputation" && v.Faction == nil {
		v.Faction = &ViewRepFaction{ItemLinks: []map[string]any{}}
	}
	if v.Kind == "map" {
		if v.Focus != nil {
			v.Mode = "locate"
		}
		v.Projection = "uimap-percent"
		if v.Layers == nil {
			v.Layers = []ViewMapLayer{}
		}
	}
	if v.Kind == "chain" {
		if v.Nodes == nil {
			v.Nodes = []ViewChainNode{}
		}
		if v.Edges == nil {
			v.Edges = []ViewChainEdge{}
		}
	}
}

func jsonScalarFloat(raw string) (float64, bool) {
	s := jsonScalarString(raw)
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// zoneGeom carries the rotated-frame region box plus continent frame emitted by
// the zone cookbook (Region_0..4 = minX, minY, maxX, maxY).
type zoneGeom struct {
	Zone               ViewZone
	Layer              string
	Build              string
	HasRegion          bool
	R0, R1, R3, R4     float64
	HasContinent       bool
	hasContinentFrame  bool
	ContinentUIMap     int64
	ContinentName      string
	CR0, CR1, CR3, CR4 float64
}

func loadZoneGeom(ctx context.Context, pool *pgxpool.Pool, zoneID int64) (*zoneGeom, *layerSet) {
	g := &zoneGeom{Zone: ViewZone{ID: zoneID}}
	ls := newLayerSet()
	if pool == nil {
		return g, ls
	}
	rows, err := queryFieldRows(ctx, pool, "zone", strconv.FormatInt(zoneID, 10),
		"name", "zone_name", "continent_id", "parent_area_id", "faction_group_mask",
		"uimap_id", "uimap_name", "parent_uimap_id", "region_0", "region_1", "region_3", "region_4",
		"continent_uimap_id", "continent_uimap_name", "continent_region_0", "continent_region_1",
		"continent_region_3", "continent_region_4")
	if err != nil {
		return g, ls
	}
	zoneName := ""
	for _, r := range rows {
		ls.add(r.Layer, r.Build, r.Source)
		switch r.Property {
		case "name":
			g.Zone.Name = jsonScalarString(r.ValueJSON)
		case "zone_name":
			zoneName = jsonScalarString(r.ValueJSON)
		case "continent_id":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.Zone.ContinentID = int64Ptr(n)
			}
		case "parent_area_id":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.Zone.ParentAreaID = int64Ptr(n)
			}
		case "faction_group_mask":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.Zone.FactionGroupMask = int64Ptr(n)
			}
		case "uimap_id":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.Zone.UIMapID = int64Ptr(n)
			}
		case "uimap_name":
			s := jsonScalarString(r.ValueJSON)
			if s != "" {
				g.Zone.UIMapName = strPtr(s)
			}
		case "parent_uimap_id":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.Zone.ParentUIMapID = int64Ptr(n)
			}
		case "region_0":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.R0 = f
			}
		case "region_1":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.R1 = f
				g.HasRegion = true
			}
		case "region_3":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.R3 = f
			}
		case "region_4":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.R4 = f
			}
		case "continent_uimap_id":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				g.ContinentUIMap = n
			}
		case "continent_uimap_name":
			g.ContinentName = jsonScalarString(r.ValueJSON)
		case "continent_region_0":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.CR0 = f
			}
		case "continent_region_1":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.CR1 = f
			}
		case "continent_region_3":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.CR3 = f
			}
		case "continent_region_4":
			if f, ok := jsonScalarFloat(r.ValueJSON); ok {
				g.CR4 = f
				g.hasContinentFrame = true
			}
		}
	}
	if g.hasContinentFrame && g.ContinentUIMap != 0 {
		g.HasContinent = true
	}
	if g.Zone.Name == "" {
		g.Zone.Name = zoneName
	}
	return g, ls
}

// zoneRegionChain returns the set of area ids in a zone's ancestor chain.
func zoneRegionChain(areas []areaZone, id int64) map[int64]bool {
	byID := make(map[int64]areaZone, len(areas))
	for _, a := range areas {
		byID[a.ID] = a
	}
	out := map[int64]bool{}
	cur := id
	for i := 0; i < 32 && cur != 0; i++ {
		if out[cur] {
			break
		}
		out[cur] = true
		a, ok := byID[cur]
		if !ok {
			break
		}
		if a.Parent == 0 {
			break
		}
		cur = a.Parent
	}
	return out
}

// worldToUIMapPct maps world yards to UiMap percent in the rotated frame:
// mapX% = (maxY - worldY) / (maxY - minY) * 100,
// mapY% = (maxX - worldX) / (maxX - minX) * 100.
func worldToUIMapPct(r0, r1, r3, r4, wx, wy float64) (float64, float64) {
	xp := (r4 - wy) / (r4 - r1) * 100.0
	yp := (r3 - wx) / (r3 - r0) * 100.0
	return xp, yp
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

type locateEntity struct {
	Kind     string
	ID       int64
	Name     string
	Roles    []string
	Points   []spawnPoint
	Layers   *layerSet
	HasSpawn bool
}

// pgSpawnPoints reads an NPC's (kind npc_spawn) or object's (kind object_spawn)
// spawn points from public.statements across ALL per-layer rows (not the single
// v_field_provenance winner), stamping each tuple with its true DB layer.
func pgSpawnPoints(ctx context.Context, pool *pgxpool.Pool, kind string, id int64) ([]spawnPoint, *layerSet, bool) {
	stmtKind := "npc_spawn"
	if kind == "object" {
		stmtKind = "object_spawn"
	}
	ls := newLayerSet()
	if pool == nil {
		return nil, ls, false
	}
	rows, err := pool.Query(ctx, `
SELECT layer, value_json::text, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.statements
 WHERE kind = $1 AND entity_id = $2 AND property = 'points'
 ORDER BY layer, guid`, stmtKind, strconv.FormatInt(id, 10))
	if err != nil {
		return nil, ls, false
	}
	defer rows.Close()
	var pts []spawnPoint
	found := false
	for rows.Next() {
		var layer, valueJSON, build, source string
		if err := rows.Scan(&layer, &valueJSON, &build, &source); err != nil {
			return nil, ls, false
		}
		var rowPts []spawnPoint
		if err := json.Unmarshal([]byte(valueJSON), &rowPts); err != nil {
			continue
		}
		found = true
		ls.add(layer, build, source)
		for i := range rowPts {
			rowPts[i].Layer = layer
		}
		pts = append(pts, rowPts...)
	}
	if rows.Err() != nil || !found {
		return nil, ls, false
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].Map != pts[j].Map {
			return pts[i].Map < pts[j].Map
		}
		if pts[i].X != pts[j].X {
			return pts[i].X < pts[j].X
		}
		if pts[i].Y != pts[j].Y {
			return pts[i].Y < pts[j].Y
		}
		return pts[i].Layer < pts[j].Layer
	})
	return pts, ls, true
}

type questLocateInfo struct {
	ID          int64
	Title       string
	Level       *int64
	Zone        *int64
	Givers      []locateRef
	Finishers   []locateRef
	Targets     []locateRef
	HasObj      bool
	Layers      *layerSet
	WorldExport bool
}

type locateRef struct {
	Kind string
	ID   int64
}

// pgQuestLocate reads a quest's title/level/zone/givers/finishers/objective
// targets from the statement model.
func pgQuestLocate(ctx context.Context, pool *pgxpool.Pool, qid int64) (*questLocateInfo, bool) {
	rows, err := queryFieldRows(ctx, pool, "quest", strconv.FormatInt(qid, 10),
		"title", "level", "zone", "givers", "finishers", "typed_objectives", "objective_text")
	if err != nil || len(rows) == 0 {
		return nil, false
	}
	info := &questLocateInfo{ID: qid, Layers: newLayerSet()}
	for _, r := range rows {
		info.Layers.add(r.Layer, r.Build, r.Source)
		switch r.Property {
		case "title":
			info.Title = jsonScalarString(r.ValueJSON)
			info.WorldExport = r.Layer == "world:questie"
		case "level":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				info.Level = int64Ptr(n)
			}
		case "zone":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				info.Zone = int64Ptr(n)
			}
		case "givers":
			info.Givers = parseLocateRefs(r.ValueJSON)
		case "finishers":
			info.Finishers = parseLocateRefs(r.ValueJSON)
		case "typed_objectives":
			info.Targets = parseTypedObjectives(r.ValueJSON)
			info.HasObj = true
		}
	}
	return info, true
}

func parseLocateRefs(raw string) []locateRef {
	var arr []struct {
		Kind string `json:"kind"`
		ID   int64  `json:"id"`
	}
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		var ids []int64
		if err2 := json.Unmarshal([]byte(raw), &ids); err2 == nil {
			out := make([]locateRef, 0, len(ids))
			for _, id := range ids {
				out = append(out, locateRef{Kind: "npc", ID: id})
			}
			return out
		}
		return nil
	}
	out := make([]locateRef, 0, len(arr))
	for _, e := range arr {
		k := e.Kind
		if k == "" {
			k = "npc"
		}
		out = append(out, locateRef{Kind: k, ID: e.ID})
	}
	return out
}

func parseTypedObjectives(raw string) []locateRef {
	var arr []struct {
		Kind   string `json:"kind"`
		Target int64  `json:"target"`
	}
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return nil
	}
	out := make([]locateRef, 0, len(arr))
	for _, e := range arr {
		kind := "npc"
		switch e.Kind {
		case "kill", "npc":
			kind = "npc"
		case "object":
			kind = "object"
		case "item":
			kind = "item"
		default:
			continue
		}
		if e.Target != 0 {
			out = append(out, locateRef{Kind: kind, ID: e.Target})
		}
	}
	return out
}

// pgQuestLocateInfo is kept for the worldAnswer path in engine.go; it returns
// the same richer record when available.
func pgQuestLocateInfo(ctx context.Context, pool *pgxpool.Pool, qid int64) (*questLocateInfo, bool) {
	return pgQuestLocate(ctx, pool, qid)
}

// artBlock returns the deterministic sidecar geometry block for a UiMap.
func artBlock(uimapID int64, build string) *ViewArt {
	return &ViewArt{
		Kind: "sidecar", Key: uimapID, Width: viewArtW, Height: viewArtH,
		Build:      strPtr(build),
		Provenance: fmt.Sprintf("client UiMapArt %s (sidecar; schematic grid when the sidecar is not served)", build),
	}
}
