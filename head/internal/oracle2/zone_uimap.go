package oracle2

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// overworldZoneMatch is one top-level zone candidate for an entrance UiMap.
type overworldZoneMatch struct {
	id   int64
	name string
}

// uniqueOverworldZone returns the candidate only when exactly one row matched.
// Zero or multiple matches return (0, "") so callers never pick arbitrarily.
func uniqueOverworldZone(matches []overworldZoneMatch) (int64, string) {
	if len(matches) != 1 || matches[0].id <= 0 {
		return 0, ""
	}
	return matches[0].id, matches[0].name
}

// QueryOverworldZoneByUIMap resolves an entrance UiMap to its top-level zone
// (parent_area_id = 0 AND uimap_id = uimap). It returns the zone only when the
// match count is exactly 1; 0 or >1 matches return (0, "", nil).
func QueryOverworldZoneByUIMap(ctx context.Context, pool *pgxpool.Pool, uimap int64) (id int64, name string, err error) {
	const q = `
SELECT ui.entity_id,
       COALESCE(n.value_json #>> '{}', '')
  FROM public.v_field_provenance ui
  JOIN public.v_field_provenance pa
    ON pa.kind = 'zone' AND pa.entity_id = ui.entity_id AND pa.property = 'parent_area_id'
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'zone' AND n.entity_id = ui.entity_id AND n.property = 'name'
 WHERE ui.kind = 'zone'
   AND ui.property = 'uimap_id'
   AND (ui.value_json #>> '{}') = $1
   AND (pa.value_json #>> '{}') = '0'
 ORDER BY ui.entity_id`

	rows, err := pool.Query(ctx, q, strconv.FormatInt(uimap, 10))
	if err != nil {
		return 0, "", fmt.Errorf("query overworld zone by uimap %d: %w", uimap, err)
	}
	defer rows.Close()

	var matches []overworldZoneMatch
	for rows.Next() {
		var idStr, zoneName string
		if err := rows.Scan(&idStr, &zoneName); err != nil {
			return 0, "", fmt.Errorf("scan overworld zone by uimap %d: %w", uimap, err)
		}
		zid, perr := strconv.ParseInt(idStr, 10, 64)
		if perr != nil {
			return 0, "", fmt.Errorf("parse zone id %q: %w", idStr, perr)
		}
		matches = append(matches, overworldZoneMatch{id: zid, name: zoneName})
	}
	if err := rows.Err(); err != nil {
		return 0, "", fmt.Errorf("iterate overworld zone by uimap %d: %w", uimap, err)
	}
	id, name = uniqueOverworldZone(matches)
	return id, name, nil
}
