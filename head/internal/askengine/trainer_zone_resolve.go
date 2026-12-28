package askengine

import (
	"context"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// resolveTrainerZoneHits keeps ID and unique exact lookups unchanged. Only
// unresolved names use the area view's held-quest evidence to resolve a zone.
func resolveTrainerZoneHits(ctx context.Context, pool *pgxpool.Pool, zoneID *int64, zoneName string) ([]expandZoneHit, *layerSet, error) {
	hits, ls, err := pgExpandResolveZones(ctx, pool, zoneID, zoneName)
	if err != nil || pool == nil || zoneID != nil || len(hits) == 1 {
		return hits, ls, err
	}

	exact := len(hits) > 0
	if !exact {
		zoneName = strings.TrimSpace(zoneName)
		if zoneName == "" {
			return hits, ls, nil
		}
		hits, err = trainerContainmentHits(ctx, pool, zoneName)
		if err != nil || len(hits) == 0 {
			return hits, ls, err
		}
	}

	quests, err := loadAreaQuests(ctx, pool)
	if err != nil {
		return nil, nil, err
	}
	questCounts := make(map[int64]int, len(hits))
	for _, hit := range hits {
		questCounts[hit.ID] = 0
	}
	for _, q := range quests {
		if _, candidate := questCounts[q.zone]; q.hasZone && candidate {
			questCounts[q.zone]++
		}
	}

	if exact {
		ids := make([]int64, 0, len(hits))
		for _, hit := range hits {
			ids = append(ids, hit.ID)
		}
		if chosen, discarded, ok := disambiguateExactZonesByQuests(ids, questCounts); ok {
			for i, hit := range hits {
				if hit.ID == chosen {
					slog.DebugContext(ctx, "disambiguated trainer zone", "chosen_id", chosen, "discarded_ids", discarded)
					return hits[i : i+1], ls, nil
				}
			}
		}
		return hits, ls, nil
	}

	// As in area, containment without held quests is not zone evidence.
	// Multiple quest-bearing candidates stay ambiguous, regardless of counts.
	kept := hits[:0]
	for _, hit := range hits {
		if questCounts[hit.ID] > 0 {
			kept = append(kept, hit)
		}
	}
	if len(kept) == 1 {
		return pgExpandResolveZones(ctx, pool, &kept[0].ID, "")
	}
	return kept, ls, nil
}

func trainerContainmentHits(ctx context.Context, pool *pgxpool.Pool, name string) ([]expandZoneHit, error) {
	// The fragment is a literal substring, not a user-supplied LIKE pattern.
	fragment := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(name)
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id) entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property IN ('name', 'zone_name')
   AND lower(value_json #>> '{}') LIKE '%' || lower($1) || '%' ESCAPE '\'
 ORDER BY entity_id, CASE WHEN property = 'name' THEN 0 ELSE 1 END
 LIMIT 50`, fragment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []expandZoneHit
	for rows.Next() {
		var eid, name string
		if err := rows.Scan(&eid, &name); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			hits = append(hits, expandZoneHit{ID: id, Name: name})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].ID < hits[j].ID })
	return hits, nil
}
