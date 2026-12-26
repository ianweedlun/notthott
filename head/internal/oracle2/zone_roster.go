package oracle2

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ZoneRosterRef is one NPC or object entry in a zone roster from the
// statement model. Level is populated for NPCs, Type (raw object type id)
// for objects; Layer and Build identify the zone statement's provenance.
type ZoneRosterRef struct {
	ID    string
	Name  string
	Level *int64
	Type  *int64
	Layer string
	Build string
}

// QueryZoneRoster returns the NPCs and objects whose world:questie 'zone'
// statement matches zoneID, ordered deterministically by name then id.
func QueryZoneRoster(ctx context.Context, pool *pgxpool.Pool, zoneID string) (npcs, objects []ZoneRosterRef, err error) {
	npcs, err = queryZoneRosterKind(ctx, pool, zoneID, "npc", "level")
	if err != nil {
		return nil, nil, err
	}
	objects, err = queryZoneRosterKind(ctx, pool, zoneID, "object", "type")
	if err != nil {
		return nil, nil, err
	}
	return npcs, objects, nil
}

func queryZoneRosterKind(ctx context.Context, pool *pgxpool.Pool, zoneID, kind, extraProp string) ([]ZoneRosterRef, error) {
	// extraProp is a fixed internal literal ("level" or "type"), never user input.
	q := fmt.Sprintf(`
SELECT z.entity_id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(x.value_json::text, ''),
       COALESCE(z.layer, ''),
       COALESCE(z.target_build, '')
  FROM public.v_field_provenance z
  LEFT JOIN public.v_field_provenance n
    ON n.kind = $2 AND n.entity_id = z.entity_id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance x
    ON x.kind = $2 AND x.entity_id = z.entity_id AND x.property = '%s'
 WHERE z.kind = $2 AND z.property = 'zone'
   AND (z.value_json #>> '{}') = $1
 ORDER BY lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN z.entity_id ~ '^[0-9]+$' THEN z.entity_id::bigint ELSE 0 END) ASC,
          z.entity_id ASC`, extraProp)
	rows, err := pool.Query(ctx, q, zoneID, kind)
	if err != nil {
		return nil, fmt.Errorf("query zone roster %s: %w", kind, err)
	}
	defer rows.Close()

	var out []ZoneRosterRef
	for rows.Next() {
		var id, name, extraStr, layer, build string
		if err := rows.Scan(&id, &name, &extraStr, &layer, &build); err != nil {
			return nil, fmt.Errorf("scan zone roster %s: %w", kind, err)
		}
		ref := ZoneRosterRef{ID: id, Name: name, Layer: layer, Build: build}
		if kind == "npc" {
			ref.Level = parseRosterLevel(extraStr)
		} else {
			ref.Type = sbOptInt(extraStr)
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate zone roster %s: %w", kind, err)
	}
	return out, nil
}

// parseRosterLevel handles npc.level in this statement model: a [min, max]
// JSON array (e.g. [25, 26] -> min level 25) or a plain scalar integer.
func parseRosterLevel(raw string) *int64 {
	if v := sbOptInt(raw); v != nil {
		return v
	}
	var arr []json.Number
	if err := json.Unmarshal([]byte(raw), &arr); err == nil && len(arr) > 0 {
		if v, err := arr[0].Int64(); err == nil {
			return &v
		}
	}
	return nil
}
