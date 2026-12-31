package dungeons

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/zones"
)

// DungeonFloorMap is one public.dungeon_floor_maps row.
type DungeonFloorMap struct {
	MapID      int64
	AreaID     int64
	FloorIndex int
	ImageFile  string
	URL        string
	ZMin       *float64
	ZMax       *float64
	Source     string
}

// InteriorPoint is one point of a kind='npc_spawn', property='interior_points'
// statement value array.
type InteriorPoint struct {
	MapID      int64   `json:"map_id"`
	AreaID     int64   `json:"area_id"`
	FloorIndex int     `json:"floor_index"`
	UPct       float64 `json:"u_pct"`
	VPct       float64 `json:"v_pct"`
}

// InteriorSpawn groups the interior points of one NPC on one map.
type InteriorSpawn struct {
	NPCID  int64
	Points []InteriorPoint
}

// FloorMapQuerier is the optional extension of Querier for dungeon floor
// maps. poolQuerier implements it against PostgreSQL; hermetic stubs that do
// not implement it render the legacy detail page byte-identically (no panel).
type FloorMapQuerier interface {
	DungeonFloorMaps(ctx context.Context, mapID int64) ([]DungeonFloorMap, error)
	DungeonInteriorPoints(ctx context.Context, mapID int64) ([]InteriorSpawn, error)
	DungeonNPCNames(ctx context.Context, npcIDs []int64) (map[int64]string, error)
}

func (q poolQuerier) DungeonFloorMaps(ctx context.Context, mapID int64) ([]DungeonFloorMap, error) {
	var exists bool
	if err := q.pool.QueryRow(ctx, `SELECT to_regclass('public.dungeon_floor_maps') IS NOT NULL`).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check dungeon_floor_maps: %w", err)
	}
	if !exists {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, `
SELECT map_id, area_id, floor_index, image_file, COALESCE(url, ''), z_min, z_max, COALESCE(source, '')
  FROM public.dungeon_floor_maps
 WHERE map_id = $1
 ORDER BY floor_index`, mapID)
	if err != nil {
		return nil, fmt.Errorf("query dungeon_floor_maps: %w", err)
	}
	defer rows.Close()
	var out []DungeonFloorMap
	for rows.Next() {
		var f DungeonFloorMap
		if err := rows.Scan(&f.MapID, &f.AreaID, &f.FloorIndex, &f.ImageFile, &f.URL, &f.ZMin, &f.ZMax, &f.Source); err != nil {
			return nil, fmt.Errorf("scan dungeon_floor_maps: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (q poolQuerier) DungeonInteriorPoints(ctx context.Context, mapID int64) ([]InteriorSpawn, error) {
	rows, err := q.pool.Query(ctx, `
SELECT s.entity_id, s.value_json::text
  FROM public.statements s
 WHERE s.kind = 'npc_spawn'
   AND s.property = 'interior_points'
   AND s.layer = 'world:cmangos'
   AND EXISTS (
        SELECT 1 FROM jsonb_array_elements(s.value_json) e
         WHERE e->>'map_id' ~ '^[0-9]+$' AND (e->>'map_id')::int = $1
   )
 ORDER BY s.entity_id, s.guid`, mapID)
	if err != nil {
		return nil, fmt.Errorf("query interior_points: %w", err)
	}
	defer rows.Close()
	var out []InteriorSpawn
	for rows.Next() {
		var entityID, raw string
		if err := rows.Scan(&entityID, &raw); err != nil {
			return nil, fmt.Errorf("scan interior_points: %w", err)
		}
		npcID, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if perr != nil || npcID <= 0 {
			continue
		}
		var pts []InteriorPoint
		if err := json.Unmarshal([]byte(raw), &pts); err == nil && len(pts) > 0 {
			out = append(out, InteriorSpawn{NPCID: npcID, Points: pts})
		}
	}
	return out, rows.Err()
}

func (q poolQuerier) DungeonNPCNames(ctx context.Context, npcIDs []int64) (map[int64]string, error) {
	if len(npcIDs) == 0 {
		return nil, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	for _, id := range npcIDs {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := q.pool.Query(ctx, `
SELECT s.entity_id, s.value_json::text
  FROM public.statements s
 WHERE s.kind = 'npc' AND s.property = 'name' AND s.entity_id = ANY($1::text[])
 ORDER BY s.entity_id, s.rank DESC, s.guid`, idStrs)
	if err != nil {
		return nil, fmt.Errorf("query npc names: %w", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var entityID, raw string
		if err := rows.Scan(&entityID, &raw); err != nil {
			return nil, fmt.Errorf("scan npc name: %w", err)
		}
		if _, dup := out[strconvID(entityID)]; dup {
			continue
		}
		if s, ok := oracle2.DecodeJSONString(raw); ok && strings.TrimSpace(s) != "" {
			out[strconvID(entityID)] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

func strconvID(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func floorTabActive(active bool) string {
	if active {
		return " dg-floor-tab-active"
	}
	return ""
}

// FloorTabVM is one floor-switch link in the dungeon map panel.
type FloorTabVM struct {
	Index  int
	Label  string
	Href   string
	Active bool
}

// FloorPinVM is one positioned NPC pin on the selected floor image.
type FloorPinVM struct {
	NPCID     int64
	Name      string
	Href      string
	Style     string
	DataNPCID string
}

// FloorNPCVM is one entry of the "On this floor" linked name list.
type FloorNPCVM struct {
	NPCID string
	Name  string
	Href  string
}

// FloorMapPanelVM models the SSR dungeon floor map panel. Has is false when
// no floor art is available, in which case the template renders nothing and
// the detail page stays byte-identical to the legacy output.
type FloorMapPanelVM struct {
	Has            bool
	MapID          int64
	DungeonName    string
	SelectedFloor  int
	AreaID         int64
	ZoneHref       string
	ImageURL       string
	ImageAlt       string
	Floors         []FloorTabVM
	Pins           []FloorPinVM
	NPCs           []FloorNPCVM
	OnFloorHeading string
}

var dungeonFloorImageRe = regexp.MustCompile(`^d[0-9]+_f[0-9]+\.png$`)

func round2Pct(v float64) float64 { return math.Round(v*100) / 100 }

func pinStyle(uPct, vPct float64) string {
	// Clamp the pin center at least 10px from the wrapper edges: the pin is
	// 12px wide/high (border-box, so border included) centered via
	// translate(-50%,-50%), giving a 6px half-width; 10px keeps a 4px inner
	// margin even for raw points at 0%/100% (real data reaches v=99.88), so
	// the pin box never protrudes past the <img> box at any viewport width.
	return fmt.Sprintf("position:absolute;left:clamp(10px,%s%%,calc(100%% - 10px));top:clamp(10px,%s%%,calc(100%% - 10px));transform:translate(-50%%,-50%%);width:12px;height:12px;border-radius:9999px;background:#5eb98a;border:2px solid #0d0e11;",
		strconv.FormatFloat(uPct, 'f', 2, 64), strconv.FormatFloat(vPct, 'f', 2, 64))
}

// loadDungeonFloorPanel builds the floor map panel for one dungeon. It is
// fail-soft: any missing table, query error, or missing sidecar PNG yields a
// zero panel (Has=false) so the page still renders HTTP 200 with all existing
// content. Multiple interior points for one NPC on the selected floor are
// averaged (u_pct, v_pct rounded to 2dp) so spawn clusters plot as one pin.
func loadDungeonFloorPanel(ctx context.Context, q Querier, mapID int64, dungeonName, floorParam string) FloorMapPanelVM {
	fq, ok := q.(FloorMapQuerier)
	if !ok || mapID <= 0 {
		return FloorMapPanelVM{}
	}
	floors, err := fq.DungeonFloorMaps(ctx, mapID)
	if err != nil || len(floors) == 0 {
		return FloorMapPanelVM{}
	}
	var usable []DungeonFloorMap
	seenFloor := map[int]bool{}
	for _, f := range floors {
		name := strings.TrimSpace(f.ImageFile)
		if !dungeonFloorImageRe.MatchString(name) || seenFloor[f.FloorIndex] {
			continue
		}
		if !zones.DungeonMapImageExists(name) {
			continue
		}
		seenFloor[f.FloorIndex] = true
		f.ImageFile = name
		usable = append(usable, f)
	}
	if len(usable) == 0 {
		return FloorMapPanelVM{}
	}
	sort.Slice(usable, func(i, j int) bool { return usable[i].FloorIndex < usable[j].FloorIndex })

	selected := usable[0]
	if want, perr := strconv.Atoi(strings.TrimSpace(floorParam)); perr == nil {
		for _, f := range usable {
			if f.FloorIndex == want {
				selected = f
				break
			}
		}
	}

	vm := FloorMapPanelVM{
		Has:           true,
		MapID:         mapID,
		DungeonName:   dungeonName,
		SelectedFloor: selected.FloorIndex,
		AreaID:        selected.AreaID,
		ImageURL:      "/map-art/dungeon/" + selected.ImageFile,
	}
	if dungeonName != "" {
		vm.ImageAlt = fmt.Sprintf("%s map, floor %d", dungeonName, selected.FloorIndex)
	} else {
		vm.ImageAlt = fmt.Sprintf("Dungeon map, floor %d", selected.FloorIndex)
	}
	if selected.AreaID > 0 {
		vm.ZoneHref = "/zones/" + strconv.FormatInt(selected.AreaID, 10)
	}
	for _, f := range usable {
		vm.Floors = append(vm.Floors, FloorTabVM{
			Index:  f.FloorIndex,
			Label:  fmt.Sprintf("Floor %d", f.FloorIndex),
			Href:   fmt.Sprintf("/dungeons/%d?floor=%d", mapID, f.FloorIndex),
			Active: f.FloorIndex == selected.FloorIndex,
		})
	}

	spawns, serr := fq.DungeonInteriorPoints(ctx, mapID)
	if serr != nil || len(spawns) == 0 {
		vm.OnFloorHeading = "On this floor (0)"
		return vm
	}
	type agg struct {
		uSum, vSum float64
		n          int
	}
	grouped := map[int64]*agg{}
	ids := []int64{}
	for _, sp := range spawns {
		if sp.NPCID <= 0 {
			continue
		}
		for _, p := range sp.Points {
			if p.MapID != mapID || p.FloorIndex != selected.FloorIndex {
				continue
			}
			if math.IsNaN(p.UPct) || math.IsNaN(p.VPct) || math.IsInf(p.UPct, 0) || math.IsInf(p.VPct, 0) {
				continue
			}
			if p.UPct < 0 || p.UPct > 100 || p.VPct < 0 || p.VPct > 100 {
				continue
			}
			a, exists := grouped[sp.NPCID]
			if !exists {
				a = &agg{}
				grouped[sp.NPCID] = a
				ids = append(ids, sp.NPCID)
			}
			a.uSum += p.UPct
			a.vSum += p.VPct
			a.n++
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	names, nerr := fq.DungeonNPCNames(ctx, ids)
	if nerr != nil {
		names = nil
	}
	type npcPin struct {
		id   int64
		name string
		u, v float64
	}
	var pins []npcPin
	for _, id := range ids {
		a := grouped[id]
		name := strings.TrimSpace(names[id])
		if name == "" {
			name = fmt.Sprintf("NPC %d", id)
		}
		pins = append(pins, npcPin{id: id, name: name, u: round2Pct(a.uSum / float64(a.n)), v: round2Pct(a.vSum / float64(a.n))})
	}
	sort.Slice(pins, func(i, j int) bool {
		if pins[i].name != pins[j].name {
			return pins[i].name < pins[j].name
		}
		return pins[i].id < pins[j].id
	})
	for _, p := range pins {
		idStr := strconv.FormatInt(p.id, 10)
		vm.Pins = append(vm.Pins, FloorPinVM{
			NPCID:     p.id,
			Name:      p.name,
			Href:      "/npcs/" + idStr,
			Style:     pinStyle(p.u, p.v),
			DataNPCID: idStr,
		})
		vm.NPCs = append(vm.NPCs, FloorNPCVM{NPCID: idStr, Name: p.name, Href: "/npcs/" + idStr})
	}
	vm.OnFloorHeading = fmt.Sprintf("On this floor (%d)", len(vm.NPCs))
	return vm
}
