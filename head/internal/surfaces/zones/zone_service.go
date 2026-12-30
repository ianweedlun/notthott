package zones

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	zoneSvcCap             = 60
	zoneSvcDefaultSubLayer = "world:polestar"
)

// zoneMainZoneExclusions mirrors the measured exclusion list in
// internal/surfaces/home/curated.go (zoneWorldExclusions): 3 instanced
// battlegrounds + 6 capital cities separate the 45 world zones a player sees on
// the map from the 54 root + named + UiMap-assigned client areas. Kept in sync
// so the /zones subtitle total matches the home Zones card figure.
var zoneMainZoneExclusions = []string{
	"Alterac Valley",
	"Arathi Basin",
	"Warsong Gulch",
	"Darnassus",
	"Ironforge",
	"Orgrimmar",
	"Stormwind City",
	"Thunder Bluff",
	"Undercity",
}

// zoneMainZoneCountSQL counts the curated main world zones (root areas
// parent_area_id = 0, named, with a UiMap assignment, minus exclusions) from
// the statement store. Read-only; recomputed per request (no memo cache).
const zoneMainZoneCountSQL = `
SELECT count(*) FROM (
  SELECT s.entity_id,
    MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'name') AS name,
    MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'parent_area_id') AS parent,
    MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'uimap_id') AS uimap
  FROM public.statements s
  WHERE s.kind = 'zone' AND s.property IN ('name', 'parent_area_id', 'uimap_id')
  GROUP BY s.entity_id) z
WHERE COALESCE(z.name, '') <> '' AND z.parent = '0' AND COALESCE(z.uimap, '') <> ''
  AND z.name <> ALL($1::text[])`

func queryZoneMainZoneCount(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var n int64
	if err := pool.QueryRow(ctx, zoneMainZoneCountSQL, zoneMainZoneExclusions).Scan(&n); err != nil {
		return 0, fmt.Errorf("query zone main count: %w", err)
	}
	return n, nil
}

// zoneSvcRow is one raw candidate row joining an npc subname statement to one
// world:questie npc_spawn point entry.
type zoneSvcRow struct {
	EntityID  string
	Name      string
	Subname   string
	RoleLayer string
	Map       int64
	X         float64
	Y         float64
}

// ZoneServicePinVM is one deduplicated service NPC marker and table row.
type ZoneServicePinVM struct {
	ID        string
	Name      string
	Role      string
	RoleLayer string
	Href      string
	XPct      float64
	YPct      float64
	XText     string
	YText     string
	Title     string
}

// zoneSvcValidRole reports whether sub is a service role: Flight Master,
// Innkeeper, or a suffix '*Trainer' (right(sub, 7) = 'Trainer').
func zoneSvcValidRole(sub string) bool {
	return sub == "Flight Master" || sub == "Innkeeper" || strings.HasSuffix(sub, "Trainer")
}

// zoneSvcSelect picks at most one representative marker per service NPC on
// zoneID. NPCs need at least one non-sentinel [0,100] point with map == zoneID
// and a service role subname. When an NPC carries multiple matching subnames,
// the alphabetically first role string (and that statement's layer) wins.
// Representative point: smallest x then smallest y (same rule as W5-A NPC pins).
// Sort order: Role asc, Name asc, numeric ID asc. Returns drawn items (capped at
// capN) and totalDistinct before capping.
func zoneSvcSelect(zoneID int64, rows []zoneSvcRow, capN int) ([]ZoneServicePinVM, int) {
	type agg struct {
		id        string
		name      string
		role      string
		roleLayer string
		x, y      float64
		hasPoint  bool
	}
	byID := make(map[string]*agg)
	for _, r := range rows {
		if r.EntityID == "" || !zoneSvcValidRole(r.Subname) {
			continue
		}
		g, ok := byID[r.EntityID]
		if !ok {
			name := r.Name
			if name == "" {
				name = "NPC #" + r.EntityID
			}
			g = &agg{id: r.EntityID, name: name}
			byID[r.EntityID] = g
		}
		if g.name == "NPC #"+r.EntityID && r.Name != "" {
			g.name = r.Name
		}
		if g.role == "" || r.Subname < g.role || (r.Subname == g.role && r.RoleLayer < g.roleLayer) {
			g.role = r.Subname
			g.roleLayer = r.RoleLayer
		}
		if r.Map == zoneID && zoneSpawnValidPoint(r.X, r.Y) {
			if !g.hasPoint || r.X < g.x || (r.X == g.x && r.Y < g.y) {
				g.x, g.y, g.hasPoint = r.X, r.Y, true
			}
		}
	}

	items := make([]ZoneServicePinVM, 0, len(byID))
	for _, g := range byID {
		if !g.hasPoint || g.role == "" {
			continue
		}
		layer := g.roleLayer
		if layer == "" {
			layer = zoneSvcDefaultSubLayer
		}
		xt, yt := fmt.Sprintf("%.2f", g.x), fmt.Sprintf("%.2f", g.y)
		items = append(items, ZoneServicePinVM{
			ID: g.id, Name: g.name, Role: g.role, RoleLayer: layer,
			Href: "/npcs/" + g.id, XPct: g.x, YPct: g.y, XText: xt, YText: yt,
			Title: fmt.Sprintf("Service: %s (%s)", g.name, g.role),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Role != items[j].Role {
			return items[i].Role < items[j].Role
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		ai, errI := strconv.ParseInt(items[i].ID, 10, 64)
		aj, errJ := strconv.ParseInt(items[j].ID, 10, 64)
		if errI == nil && errJ == nil && ai != aj {
			return ai < aj
		}
		return items[i].ID < items[j].ID
	})
	totalDistinct := len(items)
	if capN < 0 {
		capN = 0
	}
	if len(items) > capN {
		items = items[:capN]
	}
	return items, totalDistinct
}

// zoneServiceProvider abstracts service subname+spawn lookups for tests.
type zoneServiceProvider interface {
	QueryZoneServiceRows(ctx context.Context, zoneID int64) ([]zoneSvcRow, error)
}

type zoneServiceProviderKey struct{}

// WithZoneServiceProvider attaches a service layer provider to ctx (unit tests).
func WithZoneServiceProvider(ctx context.Context, p zoneServiceProvider) context.Context {
	return context.WithValue(ctx, zoneServiceProviderKey{}, p)
}

func getZoneServiceProvider(ctx context.Context) (zoneServiceProvider, bool) {
	if p, ok := ctx.Value(zoneServiceProviderKey{}).(zoneServiceProvider); ok && p != nil {
		return p, true
	}
	return nil, false
}

// pgZoneServiceProvider reads world:polestar (as stored on the statement row)
// service subnames joined to world:questie npc_spawn points. x/y/map are read as
// text and parsed in Go so malformed values cannot trigger SQL cast errors.
type pgZoneServiceProvider struct {
	pool *pgxpool.Pool
}

const zoneSvcSQL = `
SELECT s.entity_id, s.value_json #>> '{}' AS subname, s.layer AS role_layer,
       COALESCE(n.name_text, '') AS name,
       COALESCE(e.value->>'map', '') AS map_txt,
       COALESCE(e.value->>'x', '') AS x_txt,
       COALESCE(e.value->>'y', '') AS y_txt
FROM statements s
LEFT JOIN LATERAL (
    SELECT n.value_json #>> '{}' AS name_text
    FROM statements n
    WHERE n.kind = 'npc' AND n.entity_id = s.entity_id AND n.property = 'name'
    ORDER BY CASE WHEN n.layer = 'world:questie' THEN 0 ELSE 1 END, n.rank DESC
    LIMIT 1
) n ON true
JOIN statements p ON p.kind = 'npc_spawn' AND p.entity_id = s.entity_id
                 AND p.property = 'points' AND p.layer = 'world:questie'
CROSS JOIN LATERAL jsonb_array_elements(p.value_json) e
WHERE s.kind = 'npc' AND s.property = 'subname'
  AND ((s.value_json #>> '{}' IN ('Flight Master', 'Innkeeper')) OR right(s.value_json #>> '{}', 7) = 'Trainer')
  AND e.value->>'map' = $1`

func (p pgZoneServiceProvider) QueryZoneServiceRows(ctx context.Context, zoneID int64) ([]zoneSvcRow, error) {
	start := time.Now()
	rows, err := p.pool.Query(ctx, zoneSvcSQL, strconv.FormatInt(zoneID, 10))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []zoneSvcRow
	for rows.Next() {
		var entityID, sub, layer, name, mapTxt, xTxt, yTxt string
		if err := rows.Scan(&entityID, &sub, &layer, &name, &mapTxt, &xTxt, &yTxt); err != nil {
			return nil, err
		}
		m, errM := strconv.ParseInt(mapTxt, 10, 64)
		x, errX := strconv.ParseFloat(xTxt, 64)
		y, errY := strconv.ParseFloat(yTxt, 64)
		if errM != nil || errX != nil || errY != nil {
			continue
		}
		out = append(out, zoneSvcRow{
			EntityID: entityID, Name: name, Subname: sub, RoleLayer: layer,
			Map: m, X: x, Y: y,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	log.Printf("zone service query zone=%d points=%d sql_ms=%.1f",
		zoneID, len(out), float64(time.Since(start).Nanoseconds())/1e6)
	return out, nil
}

// attachZoneServiceLayer populates the services map layer state. With a Querier
// stub and no injected zoneServiceProvider it makes zero DB queries (still marks
// mode so services-only rendering stays clean). ShowServiceOption is true when a
// service provider backs the layer (production pool or explicit provider).
func attachZoneServiceLayer(ctx context.Context, mode string, det *oracle2.ZoneDetail, vm *DetailViewModel, hasStub bool) error {
	_, hasSvcProv := getZoneServiceProvider(ctx)
	vm.ShowServiceOption = !hasStub || hasSvcProv
	if mode != zoneSpawnModeServices {
		return nil
	}
	if det.UIMapID != nil {
		vm.SpawnLayerEnabled = true
	}
	zoneIDStr := det.ID
	provText := func(roleLayer string) string {
		if roleLayer == "" {
			roleLayer = zoneSvcDefaultSubLayer
		}
		return fmt.Sprintf("Roles from %s subname; positions from world:questie npc_spawn points on map %s.", roleLayer, zoneIDStr)
	}
	vm.ServiceProvText = provText(zoneSvcDefaultSubLayer)

	if det.UIMapID != nil {
		if zid, err := strconv.ParseInt(det.ID, 10, 64); err == nil && zid > 0 {
			var prov zoneServiceProvider
			if p, ok := getZoneServiceProvider(ctx); ok {
				prov = p
			} else if !hasStub {
				if pool := platform.PoolFromContext(ctx); pool != nil {
					prov = pgZoneServiceProvider{pool: pool}
				}
			}
			if prov != nil {
				rows, err := prov.QueryZoneServiceRows(ctx, zid)
				if err != nil {
					return err
				}
				items, total := zoneSvcSelect(zid, rows, zoneSvcCap)
				vm.ServicePins = items
				vm.ServiceTotal = total
				if len(items) > 0 {
					vm.ServiceProvText = provText(items[0].RoleLayer)
				}
			}
		}
	}
	vm.PinNote = fmt.Sprintf("Service NPC layer on zone %s — Flight Masters, Innkeepers and Trainers; roles from %s, positions from world:questie.", zoneIDStr, zoneSvcDefaultSubLayer)
	vm.SpawnLayerCaption = fmt.Sprintf("Map layers: service NPCs — %d of %d service NPCs drawn (Innkeepers, Trainers, Flight Masters; 1 point per NPC; cap %d)", len(vm.ServicePins), vm.ServiceTotal, zoneSvcCap)
	return nil
}
