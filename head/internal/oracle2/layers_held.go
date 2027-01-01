package oracle2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// heldOracleOriginKey is the exact producer origin for the held trainer
// sidecars (public.pg_held_oracle_*). Every held query filters on it plus the
// latest snapshot for that origin so a re-ingest never double-counts and a
// newer snapshot never cross-joins with an older one.
const heldOracleOriginKey = "held-oracle-v14-20261223"

// heldPGPool returns the process-default pool for legacy ctx-less callers.
func heldPGPool() *pgxpool.Pool { return platform.DefaultPool() }

func heldPGContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func heldPoolOrErr() (*pgxpool.Pool, context.Context, context.CancelFunc, error) {
	pool := heldPGPool()
	if pool == nil {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return nil, ctx, func() {}, errors.New("held trainer layer unavailable: no PostgreSQL pool")
	}
	ctx, cancel := heldPGContext()
	return pool, ctx, cancel, nil
}

// heldSnapshotFilter is the correlated latest-snapshot predicate for a
// sidecar table aliased or not; table is a Go constant identifier only.
func heldSnapshotFilter(table string) string {
	return "snapshot_id = (SELECT max(snapshot_id) FROM public." + table + " WHERE origin_key = $1)"
}

// TrainerIndexRow is one EG Link trainer row for the /trainers index. The
// trainer layer lives in the held oracle sidecars (pg_held_oracle_trainers /
// pg_held_oracle_trainer_services), not in the statement model, so the index
// reads the sidecar directly and reports trainer_layer_unavailable when the
// pool or sidecar is absent.
type TrainerIndexRow struct {
	NPCID         int64  `json:"npc_id"`
	Name          string `json:"name"`
	TrainerType   string `json:"trainer_type"`
	Tradeskill    bool   `json:"tradeskill"`
	ServicesCount int64  `json:"services_count"`
	PositionsCnt  int64  `json:"positions_count"`
	Players       *int64 `json:"players"`
	LastSeen      string `json:"last_seen"`
	Layer         string `json:"layer"`
}

// QueryTrainersIndex returns one page of the EG Link trainer index and the full
// total. It reports an error when the held oracle is missing or the layer
// tables are unreadable (the caller renders trainer_layer_unavailable).
func QueryTrainersIndex(page, pageSize int) ([]TrainerIndexRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, 0, err
	}
	defer cancel()

	var total int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers"), heldOracleOriginKey).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	// positions per npc from the held JSON column; the layer is small, so one
	// extra pass keeps the page query simple and the count honest.
	posCounts := map[int64]int64{}
	if prows, err := pool.Query(ctx, `SELECT npc_id, positions_json FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers"), heldOracleOriginKey); err == nil {
		for prows.Next() {
			var id int64
			var raw *string
			if err := prows.Scan(&id, &raw); err == nil {
				if n := countJSONArray(stringOrEmpty(raw)); n > 0 {
					posCounts[id] = n
				}
			}
		}
		prows.Close()
	}

	rows, err := pool.Query(ctx, `
SELECT npc_id,
       COALESCE(name_oracle, ''),
       COALESCE(trainer_type, -1),
       COALESCE(tradeskill, 0),
       COALESCE(services_count, 0),
       COALESCE(sources_players, -1),
       COALESCE(last_seen, '')
FROM public.pg_held_oracle_trainers
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers")+`
ORDER BY npc_id
LIMIT $2 OFFSET $3`, heldOracleOriginKey, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]TrainerIndexRow, 0, pageSize)
	for rows.Next() {
		var (
			id          int64
			name        string
			trainerType int64
			tradeskill  int64
			services    int64
			players     int64
			lastSeen    string
		)
		if err := rows.Scan(&id, &name, &trainerType, &tradeskill, &services, &players, &lastSeen); err != nil {
			return nil, 0, err
		}
		row := TrainerIndexRow{
			NPCID:         id,
			Name:          name,
			ServicesCount: services,
			PositionsCnt:  posCounts[id],
			LastSeen:      lastSeen,
			Layer:         "world:eglink",
		}
		if trainerType >= 0 {
			row.TrainerType = strconv.FormatInt(trainerType, 10)
		}
		row.Tradeskill = tradeskill != 0
		if players >= 0 {
			v := players
			row.Players = &v
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func stringOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func int64OrZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// countJSONArray returns len(arr) for a JSON array text, else 0. It never
// panics on malformed or empty input.
func countJSONArray(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return 0
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return 0
	}
	return int64(len(arr))
}

// TrainerZone is one resolved /trainers?zone= filter value. The zero value means
// "no filter". ZoneUnknown matches trainers with no recorded position mapped to
// any area; ZoneArea matches trainers with at least one position whose ui_map
// resolves to AreaID through the held oracle_zone_levels mapping. A trainer with
// positions in several areas matches any of them.
type TrainerZone struct {
	Kind   int
	AreaID int64
}

const (
	trainerZoneNone = iota
	trainerZoneUnknown
	trainerZoneArea
)

// ParseTrainerZone parses a raw zone query value. An empty string is not a
// filter and reports ok=false with the zero value; "unknown" is the
// unmapped-position sentinel; anything else must be a base-10 integer, with
// negative area ids valid (the /api/v1/quests house pattern). A non-integer,
// non-"unknown" value reports ok=false so the caller can answer 400
// invalid_filter instead of silently ignoring the parameter.
func ParseTrainerZone(raw string) (TrainerZone, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return TrainerZone{}, false
	}
	if trimmed == "unknown" {
		return TrainerZone{Kind: trainerZoneUnknown}, true
	}
	areaID, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return TrainerZone{}, false
	}
	return TrainerZone{Kind: trainerZoneArea, AreaID: areaID}, true
}

// String renders the filter back into a query value: the decimal area id, the
// "unknown" sentinel, or "" for the zero value.
func (z TrainerZone) String() string {
	switch z.Kind {
	case trainerZoneUnknown:
		return "unknown"
	case trainerZoneArea:
		return strconv.FormatInt(z.AreaID, 10)
	}
	return ""
}

// IsArea reports whether the zone is an area filter (as opposed to the
// "unknown" sentinel or the zero value).
func (z TrainerZone) IsArea() bool { return z.Kind == trainerZoneArea }

// TrainerInZone reports whether a trainer matches a resolved zone filter against
// a membership map from QueryTrainerZoneMembership. A npc missing from the map
// matches neither sentinel (the map covers every oracle_trainers row, so a miss
// means the row is not in the held layer and must not be guessed).
func TrainerInZone(npcID int64, zone TrainerZone, membership map[int64]map[int64]struct{}) bool {
	areas, ok := membership[npcID]
	if !ok {
		return false
	}
	if zone.Kind == trainerZoneUnknown {
		return len(areas) == 0
	}
	_, ok = areas[zone.AreaID]
	return ok
}

// QueryTrainerZoneMembership maps every npc_id in the held trainer layer to the
// set of area ids its recorded positions resolve to through the held
// oracle_zone_levels.ui_map_id -> area_id mapping. Trainers with no position
// mapped to any area — no positions at all, or positions only on unmapped
// ui_maps — get an empty set; nothing is guessed as 0 and a mapped trainer is
// never reported as unmapped. The map covers every oracle_trainers row so the
// "unknown" sentinel is computable without a second scan.
func QueryTrainerZoneMembership() (map[int64]map[int64]struct{}, error) {
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, err
	}
	defer cancel()

	uiMapAreas := map[int64][]int64{}
	rows, err := pool.Query(ctx, `SELECT ui_map_id, area_id FROM public.pg_held_oracle_zone_levels
WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_zone_levels")+` AND ui_map_id > 0 AND area_id > 0`, heldOracleOriginKey)
	if err != nil {
		return nil, fmt.Errorf("query trainer zone ui_map mapping: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uiMap, areaID int64
		if err := rows.Scan(&uiMap, &areaID); err != nil {
			return nil, fmt.Errorf("scan trainer zone ui_map mapping: %w", err)
		}
		uiMapAreas[uiMap] = append(uiMapAreas[uiMap], areaID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trainer zone ui_map mapping: %w", err)
	}

	membership := map[int64]map[int64]struct{}{}
	posRows, err := pool.Query(ctx, `SELECT npc_id, positions_json FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers"), heldOracleOriginKey)
	if err != nil {
		return nil, fmt.Errorf("query trainer positions: %w", err)
	}
	defer posRows.Close()
	for posRows.Next() {
		var npcID int64
		var raw *string
		if err := posRows.Scan(&npcID, &raw); err != nil {
			return nil, fmt.Errorf("scan trainer position: %w", err)
		}
		areas := membership[npcID]
		if areas == nil {
			areas = map[int64]struct{}{}
			membership[npcID] = areas
		}
		for _, pos := range formatPositions(stringOrEmpty(raw)) {
			uiMap, ok := positionUIMap(pos)
			if !ok || uiMap <= 0 {
				continue
			}
			for _, areaID := range uiMapAreas[uiMap] {
				areas[areaID] = struct{}{}
			}
		}
	}
	if err := posRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trainer positions: %w", err)
	}
	return membership, nil
}

// QueryTrainerRecord returns one held-oracle trainer row by npc_id (or nil
// when the npc is not in the layer). It mirrors QueryTrainersIndex's projection
// so the API detail route and the index agree.
func QueryTrainerRecord(npcID int64) (*TrainerIndexRow, error) {
	pool, ctx, cancel, err := heldPoolOrErr()
	if err != nil {
		return nil, err
	}
	defer cancel()

	posCounts := map[int64]int64{}
	if prows, err := pool.Query(ctx, `SELECT npc_id, positions_json FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers"), heldOracleOriginKey); err == nil {
		for prows.Next() {
			var id int64
			var raw *string
			if err := prows.Scan(&id, &raw); err == nil {
				if n := countJSONArray(stringOrEmpty(raw)); n > 0 {
					posCounts[id] = n
				}
			}
		}
		prows.Close()
	}

	var (
		id          int64
		name        string
		trainerType int64
		tradeskill  int64
		services    int64
		players     int64
		lastSeen    string
	)
	err = pool.QueryRow(ctx, `SELECT npc_id,
       COALESCE(name_oracle, ''),
       COALESCE(trainer_type, -1),
       COALESCE(tradeskill, 0),
       COALESCE(services_count, 0),
       COALESCE(sources_players, -1),
       COALESCE(last_seen, '')
	FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND `+heldSnapshotFilter("pg_held_oracle_trainers")+` AND npc_id = $2`, heldOracleOriginKey, npcID).
		Scan(&id, &name, &trainerType, &tradeskill, &services, &players, &lastSeen)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	row := TrainerIndexRow{
		NPCID:         id,
		Name:          name,
		ServicesCount: services,
		PositionsCnt:  posCounts[id],
		Layer:         "world:eglink",
	}
	if trainerType >= 0 {
		row.TrainerType = strconv.FormatInt(trainerType, 10)
	}
	row.Tradeskill = tradeskill != 0
	if players >= 0 {
		v := players
		row.Players = &v
	}
	row.LastSeen = lastSeen
	return &row, nil
}
