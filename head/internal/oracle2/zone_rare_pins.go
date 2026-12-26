package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ZoneRarePin represents one build-matched listed rare NPC plotted at its first
// recorded world:questie spawn position on a specific AreaTable zone.
type ZoneRarePin struct {
	NPCID   int64
	Name    string
	AreaID  int64
	UIMapID int64
	XPct    float64
	YPct    float64
}

// ZoneRareRawRow is the raw joined input to selectZoneRarePins for pure unit testing.
type ZoneRareRawRow struct {
	NPCID      int64
	Name       string
	RareValue  string
	RareBuild  string
	PointsJSON string
}

type zoneRarePoint struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Map int64   `json:"map"`
}

func decodeZoneRarePoints(raw string) ([]zoneRarePoint, bool) {
	if raw == "" || raw == "null" {
		return nil, false
	}
	var direct []zoneRarePoint
	if err := json.Unmarshal([]byte(raw), &direct); err == nil {
		return direct, true
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &direct); err == nil {
			return direct, true
		}
	}
	return nil, false
}

func validZoneRarePct(x, y float64) bool {
	return !math.IsNaN(x) && !math.IsNaN(y) && !math.IsInf(x, 0) && !math.IsInf(y, 0) &&
		x >= 0 && x <= 100 && y >= 0 && y <= 100
}

// selectZoneRarePins filters positive-only build-matched listed rares, selects
// the first valid world:questie point matching areaZoneID, and sorts ascending by NPCID.
func selectZoneRarePins(rows []ZoneRareRawRow, areaZoneID, uimapID int64, servedBuild string) []ZoneRarePin {
	out := []ZoneRarePin{}
	if areaZoneID <= 0 || servedBuild == "" {
		return out
	}
	for _, row := range rows {
		if row.RareValue != "listed" || row.RareBuild == "" || row.RareBuild != servedBuild {
			continue
		}
		pts, ok := decodeZoneRarePoints(row.PointsJSON)
		if !ok {
			continue
		}
		for _, p := range pts {
			if p.Map != areaZoneID {
				continue
			}
			if !validZoneRarePct(p.X, p.Y) {
				continue
			}
			out = append(out, ZoneRarePin{
				NPCID:   row.NPCID,
				Name:    row.Name,
				AreaID:  areaZoneID,
				UIMapID: uimapID,
				XPct:    p.X,
				YPct:    p.Y,
			})
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NPCID < out[j].NPCID
	})
	return out
}

// QueryZoneRareSpawnPins queries build-matched listed rare NPCs from
// community:foreverdb and their first recorded world:questie spawn point on areaZoneID.
func QueryZoneRareSpawnPins(ctx context.Context, pool *pgxpool.Pool, areaZoneID, uimapID int64, servedBuild string) ([]ZoneRarePin, error) {
	if pool == nil || areaZoneID <= 0 || servedBuild == "" {
		return []ZoneRarePin{}, nil
	}

	type rareEntry struct {
		val   string
		build string
	}
	rareRows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text, COALESCE(target_build, '')
  FROM public.statements
 WHERE kind = 'npc_rare'
   AND property = 'status'
   AND layer = 'community:foreverdb'`)
	if err != nil {
		return nil, fmt.Errorf("query rare npc listings: %w", err)
	}
	defer rareRows.Close()

	rareMap := make(map[string]rareEntry)
	var candidateIDs []string
	for rareRows.Next() {
		var eid, rawVal, tb string
		if err := rareRows.Scan(&eid, &rawVal, &tb); err != nil {
			return nil, fmt.Errorf("scan rare npc listing: %w", err)
		}
		var val string
		if err := json.Unmarshal([]byte(rawVal), &val); err != nil {
			continue
		}
		if val == "listed" && tb != "" && tb == servedBuild {
			if _, seen := rareMap[eid]; !seen {
				rareMap[eid] = rareEntry{val: val, build: tb}
				candidateIDs = append(candidateIDs, eid)
			}
		}
	}
	if err := rareRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rare npc listings: %w", err)
	}
	if len(candidateIDs) == 0 {
		return []ZoneRarePin{}, nil
	}

	ptRows, err := pool.Query(ctx, `
SELECT s.entity_id, s.value_json::text, COALESCE(n.value_json #>> '{}', '')
  FROM public.statements s
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'npc' AND n.entity_id = s.entity_id AND n.property = 'name'
 WHERE s.kind = 'npc_spawn'
   AND s.property = 'points'
   AND s.layer = 'world:questie'
   AND s.entity_id = ANY($1)`, candidateIDs)
	if err != nil {
		return nil, fmt.Errorf("query rare npc spawn points: %w", err)
	}
	defer ptRows.Close()

	var rawRows []ZoneRareRawRow
	for ptRows.Next() {
		var eid, ptsJSON, name string
		if err := ptRows.Scan(&eid, &ptsJSON, &name); err != nil {
			return nil, fmt.Errorf("scan rare npc spawn point: %w", err)
		}
		npcID, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || npcID <= 0 {
			continue
		}
		entry, ok := rareMap[eid]
		if !ok {
			continue
		}
		rawRows = append(rawRows, ZoneRareRawRow{
			NPCID:      npcID,
			Name:       name,
			RareValue:  entry.val,
			RareBuild:  entry.build,
			PointsJSON: ptsJSON,
		})
	}
	if err := ptRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rare npc spawn points: %w", err)
	}

	return selectZoneRarePins(rawRows, areaZoneID, uimapID, servedBuild), nil
}
