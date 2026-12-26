package zones

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// zoneSpawnPoint is one raw spawn point entry from a world's points statement.
// Map is the classic AreaTable zone ID carried by point.map (not UiMap ID).
type zoneSpawnPoint struct {
	EntityID string
	Name     string
	Map      int64
	X        float64
	Y        float64
	Layer    string
}

// zoneSpawnItem is one deduplicated representative spawn marker.
type zoneSpawnItem struct {
	Kind  string // "npc" or "object"
	ID    string
	Name  string
	Href  string
	XPct  float64
	YPct  float64
	Layer string
}

// zoneSpawnProvider abstracts spawn-point lookups for hermetic unit tests.
// kind is "npc" or "object"; zoneID is the AreaTable zone ID (det.ID).
type zoneSpawnProvider interface {
	QueryZoneSpawnPoints(ctx context.Context, kind string, zoneID int64) ([]zoneSpawnPoint, error)
}

type zoneSpawnProviderKey struct{}

// WithZoneSpawnProvider attaches a test spawn provider to ctx.
func WithZoneSpawnProvider(ctx context.Context, p zoneSpawnProvider) context.Context {
	return context.WithValue(ctx, zoneSpawnProviderKey{}, p)
}

func getZoneSpawnProvider(ctx context.Context) (zoneSpawnProvider, bool) {
	if p, ok := ctx.Value(zoneSpawnProviderKey{}).(zoneSpawnProvider); ok && p != nil {
		return p, true
	}
	return nil, false
}

const (
	zoneSpawnNPCCap       = 80
	zoneSpawnObjectCap    = 60
	zoneSpawnDataLayer    = "world:questie"
	zoneSpawnModeNPC      = "npc"
	zoneSpawnModeObj      = "object"
	zoneSpawnModeBoth     = "both"
	zoneSpawnModeNone     = "none"
	zoneSpawnModeServices = "services"
)

// zoneSpawnParseMode maps ?map_layers= to a supported layer mode. Unknown or
// empty values fall back leniently to "npc" (matching existing detail params).
func zoneSpawnParseMode(raw string) string {
	switch raw {
	case zoneSpawnModeNPC, zoneSpawnModeObj, zoneSpawnModeBoth, zoneSpawnModeNone, zoneSpawnModeServices:
		return raw
	default:
		return zoneSpawnModeNPC
	}
}

// zoneSpawnValidPoint reports whether (x, y) is an in-range non-sentinel 0–100
// map percentage (-1 sentinels, out-of-range values and NaN are rejected).
func zoneSpawnValidPoint(x, y float64) bool {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return false
	}
	return x >= 0 && x <= 100 && y >= 0 && y <= 100
}

// zoneSpawnSelect deduplicates raw points to at most one representative point
// per entity ID for zoneID. Points whose Map != zoneID (even if a provider
// returned them for a different zone) and sentinel/out-of-range coordinates are
// excluded. Deterministic representative rule: smallest x, then smallest y.
// Output order is Name asc, numeric ID asc, then ID string asc; at most capN
// items are returned. Returns (selected, totalDistinctEntities, totalValidPoints).
func zoneSpawnSelect(kind string, zoneID int64, pts []zoneSpawnPoint, capN int) ([]zoneSpawnItem, int, int) {
	type agg struct {
		item   zoneSpawnItem
		points int
	}
	byID := make(map[string]*agg)
	layerFallback := zoneSpawnDataLayer
	totalPoints := 0
	for _, p := range pts {
		if p.Map != zoneID || p.EntityID == "" || !zoneSpawnValidPoint(p.X, p.Y) {
			continue
		}
		totalPoints++
		layer := p.Layer
		if layer == "" {
			layer = layerFallback
		}
		g, ok := byID[p.EntityID]
		if !ok {
			name := p.Name
			if name == "" {
				prefix := "NPC #"
				if kind == "object" {
					prefix = "Object #"
				}
				name = prefix + p.EntityID
			}
			prefixHref := "/npcs/"
			if kind == "object" {
				prefixHref = "/objects/"
			}
			byID[p.EntityID] = &agg{
				item: zoneSpawnItem{
					Kind: kind, ID: p.EntityID, Name: name,
					Href: prefixHref + p.EntityID, XPct: p.X, YPct: p.Y, Layer: layer,
				},
				points: 1,
			}
			continue
		}
		g.points++
		if p.X < g.item.XPct || (p.X == g.item.XPct && p.Y < g.item.YPct) {
			g.item.XPct = p.X
			g.item.YPct = p.Y
		}
		if g.item.Layer == "" {
			g.item.Layer = layer
		}
	}

	totalDistinct := len(byID)
	out := make([]zoneSpawnItem, 0, totalDistinct)
	for _, g := range byID {
		out = append(out, g.item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		ai, errI := strconv.ParseInt(out[i].ID, 10, 64)
		aj, errJ := strconv.ParseInt(out[j].ID, 10, 64)
		if errI == nil && errJ == nil && ai != aj {
			return ai < aj
		}
		return out[i].ID < out[j].ID
	})
	if capN < 0 {
		capN = 0
	}
	if len(out) > capN {
		out = out[:capN]
	}
	return out, totalDistinct, totalPoints
}

// zoneSpawnLayerLabel picks a representative layer name from selected items.
func zoneSpawnLayerLabel(items ...[]zoneSpawnItem) string {
	for _, group := range items {
		for _, it := range group {
			if it.Layer != "" {
				return it.Layer
			}
		}
	}
	return zoneSpawnDataLayer
}

// zoneSpawnPinNote builds the map pin provenance sentence for loaded spawn data.
func zoneSpawnPinNote(mode, layer string, zoneID int64, npcTotal, objTotal int) string {
	switch mode {
	case zoneSpawnModeNone:
		return fmt.Sprintf("Dungeon/vendor pins on zone %d only (map_layers=none turns off community spawn layers).", zoneID)
	case zoneSpawnModeObj:
		if objTotal == 0 {
			return fmt.Sprintf("Dungeon/vendor pins plus 0 objects with %s spawn points in held layers on zone %d.", layer, zoneID)
		}
		return fmt.Sprintf("Dungeon/vendor pins plus %s object spawn layer on zone %d; positions from held community/questie layer (not client DB2 pins).", layer, zoneID)
	case zoneSpawnModeBoth:
		if npcTotal == 0 && objTotal == 0 {
			return fmt.Sprintf("Dungeon/vendor pins plus 0 NPCs with %s spawn points in held layers and 0 object spawn records on zone %d.", layer, zoneID)
		}
		return fmt.Sprintf("Dungeon/vendor pins plus %s NPC and object spawn layers on zone %d; positions from held community/questie layer (not client DB2 pins).", layer, zoneID)
	default: // npc
		if npcTotal == 0 {
			return fmt.Sprintf("Dungeon/vendor pins plus 0 NPCs with %s spawn points in held layers on zone %d.", layer, zoneID)
		}
		return fmt.Sprintf("Dungeon/vendor pins plus %s NPC spawn layer on zone %d; positions from held community/questie layer (not client DB2 pins).", layer, zoneID)
	}
}

// zoneSpawnMapCaption builds the caption directly beneath the map. When
// map_layers=none it reports the dungeon/vendor pin count from basePinCount.
func zoneSpawnMapCaption(mode, layer string, basePinCount int, npcDrawn, npcTotal, npcPoints, objDrawn, objTotal, objPoints int) string {
	switch mode {
	case zoneSpawnModeNone:
		return fmt.Sprintf("Map layers: spawn layers off — showing %d dungeon/vendor pins only", basePinCount)
	case zoneSpawnModeObj:
		return fmt.Sprintf("Map layers: object spawns — %d of %d distinct objects drawn (%s; 1 representative point per object; %d total point spawns in held layer)", objDrawn, objTotal, layer, objPoints)
	case zoneSpawnModeBoth:
		return fmt.Sprintf("Map layers: NPC and object spawns — %d of %d distinct NPCs and %d of %d distinct objects drawn (%s; 1 representative point per record; %d NPC and %d object point spawns in held layer)", npcDrawn, npcTotal, objDrawn, objTotal, layer, npcPoints, objPoints)
	default:
		return fmt.Sprintf("Map layers: NPC spawns — %d of %d distinct NPCs drawn (%s; 1 representative point per NPC; %d total point spawns in held layer)", npcDrawn, npcTotal, layer, npcPoints)
	}
}

// zoneSpawnTableSummary builds the <summary> count caption for the companion
// table. The first integer after "Showing" is always the plotted row count.
func zoneSpawnTableSummary(mode, layer string, npcDrawn, npcTotal, objDrawn, objTotal int) string {
	switch mode {
	case zoneSpawnModeObj:
		return fmt.Sprintf("Showing %d of %d distinct object records with %s spawn points on this zone (1 representative point per record)", objDrawn, objTotal, layer)
	case zoneSpawnModeBoth:
		return fmt.Sprintf("Showing %d of %d distinct NPC and object records with %s spawn points on this zone (1 representative point per record)", npcDrawn+objDrawn, npcTotal+objTotal, layer)
	default:
		return fmt.Sprintf("Showing %d of %d distinct NPC records with %s spawn points on this zone (1 representative point per record)", npcDrawn, npcTotal, layer)
	}
}

// pgZoneSpawnProvider reads world:questie spawn points from statements filtered
// to rows containing a point with map == zoneID (string compare avoids bigint
// cast errors on non-numeric map strings) and resolves display names via an
// indexed LATERAL lookup on (kind, entity_id, property) preferring questie names.
type pgZoneSpawnProvider struct {
	pool *pgxpool.Pool
}

const zoneSpawnSQL = `
SELECT s.entity_id, s.layer, s.value_json, COALESCE(n.name_text, '')
FROM statements s
LEFT JOIN LATERAL (
    SELECT n.value_json #>> '{}' AS name_text
    FROM statements n
    WHERE n.kind = $2 AND n.entity_id = s.entity_id AND n.property = 'name'
    ORDER BY CASE WHEN n.layer = 'world:questie' THEN 0 ELSE 1 END, n.rank DESC
    LIMIT 1
) n ON true
WHERE s.kind = $1 AND s.property = 'points' AND s.layer = 'world:questie'
  AND EXISTS (
      SELECT 1 FROM jsonb_array_elements(s.value_json) e
      WHERE e.value->>'map' = $3
  )`

func (p pgZoneSpawnProvider) QueryZoneSpawnPoints(ctx context.Context, kind string, zoneID int64) ([]zoneSpawnPoint, error) {
	spawnKind, entityKind := "npc_spawn", "npc"
	if kind == "object" {
		spawnKind, entityKind = "object_spawn", "object"
	}
	start := time.Now()
	rows, err := p.pool.Query(ctx, zoneSpawnSQL, spawnKind, entityKind, strconv.FormatInt(zoneID, 10))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []zoneSpawnPoint
	rowCount := 0
	for rows.Next() {
		rowCount++
		var (
			entityID string
			layer    string
			raw      []byte
			name     string
		)
		if err := rows.Scan(&entityID, &layer, &raw, &name); err != nil {
			return nil, err
		}
		var entries []struct {
			X   float64 `json:"x"`
			Y   float64 `json:"y"`
			Map int64   `json:"map"`
		}
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("decode %s points for %s: %w", spawnKind, entityID, err)
		}
		for _, e := range entries {
			if e.Map != zoneID {
				continue
			}
			out = append(out, zoneSpawnPoint{
				EntityID: entityID, Name: name, Map: e.Map, X: e.X, Y: e.Y, Layer: layer,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	log.Printf("zone spawn query kind=%s zone=%d statement_rows=%d points=%d sql_ms=%.1f",
		spawnKind, zoneID, rowCount, len(out), float64(time.Since(start).Nanoseconds())/1e6)
	return out, nil
}
