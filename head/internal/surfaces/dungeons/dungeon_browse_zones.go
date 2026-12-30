package dungeons

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// ZoneRef is a verified overworld zone resolved from a dungeon's held entrance
// or dungeon_zones UiMap. It is only produced when exactly one overworld zone
// (parent_area_id = 0) matches the map — the same unique rule as
// oracle2.QueryOverworldZoneByUIMap used on the detail page.
type ZoneRef struct {
	ID   int64
	Name string
}

// BrowseZoneResolver is the optional extension of Querier that resolves a page
// of dungeon browse rows to their overworld zones in one read-only query.
// poolQuerier implements it; tests inject a fake without PostgreSQL.
type BrowseZoneResolver interface {
	ResolveDungeonBrowseZones(ctx context.Context, dungeonIDs []string) (map[string]ZoneRef, error)
}

// dungeonBrowseZoneSQL picks each dungeon's held map (entrance ui_map first,
// else the first dungeon_zones entry) and resolves it to the unique root zone
// (parent_area_id = 0, same rule as QueryOverworldZoneByUIMap). Zero or
// multiple matches are dropped so a name is never picked arbitrarily.
const dungeonBrowseZoneSQL = `
WITH d AS (
  SELECT e.id,
         COALESCE(NULLIF(ent.value_json->>'ui_map', ''), dz.value_json->>0) AS map_txt
    FROM public.entities e
    LEFT JOIN public.v_field_provenance ent
      ON ent.kind = 'dungeon' AND ent.entity_id = e.id AND ent.property = 'entrance'
    LEFT JOIN public.v_field_provenance dz
      ON dz.kind = 'dungeon' AND dz.entity_id = e.id AND dz.property = 'dungeon_zones'
   WHERE e.kind = 'dungeon' AND e.id = ANY($1::text[])
),
matches AS (
  SELECT d.id AS dungeon_id,
         ui.entity_id AS zone_id,
         COALESCE(zn.value_json #>> '{}', '') AS zone_name
    FROM d
    JOIN public.v_field_provenance ui
      ON ui.kind = 'zone' AND ui.property = 'uimap_id'
     AND (ui.value_json #>> '{}') = d.map_txt
    JOIN public.v_field_provenance pa
      ON pa.kind = 'zone' AND pa.entity_id = ui.entity_id
     AND pa.property = 'parent_area_id' AND (pa.value_json #>> '{}') = '0'
    LEFT JOIN public.v_field_provenance zn
      ON zn.kind = 'zone' AND zn.entity_id = ui.entity_id AND zn.property = 'name'
   WHERE d.map_txt ~ '^[0-9]+$'
)
SELECT dungeon_id, MIN(zone_id), MIN(zone_name), COUNT(DISTINCT zone_id)
  FROM matches
 GROUP BY dungeon_id
HAVING COUNT(DISTINCT zone_id) = 1`

func (q poolQuerier) ResolveDungeonBrowseZones(ctx context.Context, dungeonIDs []string) (map[string]ZoneRef, error) {
	if len(dungeonIDs) == 0 {
		return nil, nil
	}
	rows, err := q.pool.Query(ctx, dungeonBrowseZoneSQL, dungeonIDs)
	if err != nil {
		return nil, fmt.Errorf("query dungeon browse zones: %w", err)
	}
	defer rows.Close()
	out := make(map[string]ZoneRef, len(dungeonIDs))
	for rows.Next() {
		var dungeonID, zoneIDStr, zoneName string
		var n int64
		if err := rows.Scan(&dungeonID, &zoneIDStr, &zoneName, &n); err != nil {
			return nil, fmt.Errorf("scan dungeon browse zone: %w", err)
		}
		zid, perr := strconv.ParseInt(strings.TrimSpace(zoneIDStr), 10, 64)
		if perr != nil || zid <= 0 || n != 1 {
			continue
		}
		out[dungeonID] = ZoneRef{ID: zid, Name: strings.TrimSpace(zoneName)}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dungeon browse zones: %w", err)
	}
	return out, nil
}

// dungeonZoneCellName picks the player-facing Zone cell text for a browse row.
// Existing zone_name wins when it differs from the dungeon name (existing
// behavior); otherwise a verified map-resolved overworld zone is used; when
// neither exists the cell stays an em dash.
func applyBrowseZoneResolution(item *BrowseItem, rawName string, resolved map[string]ZoneRef) {
	name := strings.TrimSpace(item.Name)
	zoneName := strings.TrimSpace(item.ZoneName)
	if zoneName != "" && !strings.EqualFold(zoneName, rawName) && !strings.EqualFold(zoneName, name) {
		return
	}
	zr, ok := resolved[item.ID]
	if !ok || strings.TrimSpace(zr.Name) == "" || strings.EqualFold(zr.Name, name) {
		return
	}
	item.ZoneName = strings.TrimSpace(zr.Name)
	// Newly resolved rows render as plain text (no zone anchor) so the default
	// /dungeons row href sequence stays identical to prod.
	item.ZoneID = nil
}

var _ BrowseZoneResolver = poolQuerier{}
