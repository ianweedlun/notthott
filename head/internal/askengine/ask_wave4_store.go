package askengine

import (
	"context"
	"sort"
	"strconv"
)

// zoneNPCQuerier is an OPTIONAL secondary interface for Ask Wave 4 zone NPC
// lists. It is type-asserted at runtime and NEVER added to Store, so every
// pre-existing in-memory/fake Store implementation keeps compiling unchanged.
// Its signature uses only exported types so fake stores in other packages
// (surfaces/ask, surfaces/apiv1 tests) can implement it too. NPC name/level
// props are then fetched in ONE BatchEntityProps call on PG via batchPropsOrGet.
type zoneNPCQuerier interface {
	ZoneNPCIDsByZoneID(ctx context.Context, zoneID int64) ([]int64, error)
}

// ZoneNPCIDsByZoneID returns the sorted, distinct NPC entity IDs carrying a
// winning npc.zone field equal to zoneID in public.v_field_provenance. The
// string comparison via value_json #>> '{}' handles both JSON number and string
// encodings; callers pass a positive canonical decimal zone ID (never "0").
func (s *Oracle2Store) ZoneNPCIDsByZoneID(ctx context.Context, zoneID int64) ([]int64, error) {
	pool := s.excellencePool()
	if pool == nil || zoneID <= 0 {
		return nil, ErrLayerUnavailable
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id
  FROM public.v_field_provenance
 WHERE kind = 'npc'
   AND property = 'zone'
   AND (value_json #>> '{}') = $1`, strconv.FormatInt(zoneID, 10))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	ids := make([]int64, 0, 128)
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}
