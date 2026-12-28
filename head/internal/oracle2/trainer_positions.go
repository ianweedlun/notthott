package oracle2

import (
	"database/sql"
	"fmt"
	"strings"
)

// trainerPositionZonesSQL reads the held ui_map -> area mapping that vendor
// positions use. oracle_zone_levels is the held export of the same client
// UiMapAssignment/AreaTable mapping vendor.go applies through
// client.UIMapToArea; the two agree on every ui_map present in the trainer and
// vendor position data (asserted by TestTrainerPositionsZoneGate). Placeholders
// are filled only from the ui_maps parsed out of the record being rendered, so
// the statement is bounded by that record and carries no interpolated input.
const trainerPositionZonesSQL = `SELECT ui_map_id, area_id FROM oracle_zone_levels WHERE ui_map_id IN (%s) AND area_id > 0`

// loadTrainerPositionZones loads the held ui_map -> zone_id mapping for the
// given ui_maps with one parameterized statement (SQLite `?` binding; pgx
// `$1`/ANY syntax is pgx-only and would not parse here). The caller passes the
// distinct ui_maps parsed from the record, so the statement is bounded by the
// record and carries no interpolated identifiers. Rows are always closed and
// rows.Err() is checked; a zero/unknown ui_map is simply absent from the
// result, and the caller keeps zone_id nil for it (never 0, never guessed).
func loadTrainerPositionZones(db *sql.DB, uiMaps []int64) (map[int64]int64, error) {
	unique := make([]int64, 0, len(uiMaps))
	seen := make(map[int64]bool, len(uiMaps))
	for _, uiMap := range uiMaps {
		if uiMap <= 0 || seen[uiMap] {
			continue
		}
		seen[uiMap] = true
		unique = append(unique, uiMap)
	}
	zones := make(map[int64]int64, len(unique))
	if len(unique) == 0 {
		return zones, nil
	}
	placeholders := make([]string, len(unique))
	args := make([]any, len(unique))
	for i, uiMap := range unique {
		placeholders[i] = "?"
		args[i] = uiMap
	}
	query := fmt.Sprintf(trainerPositionZonesSQL, strings.Join(placeholders, ", "))
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("load trainer position zones: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uiMap, areaID int64
		if err := rows.Scan(&uiMap, &areaID); err != nil {
			return nil, fmt.Errorf("scan trainer position zone: %w", err)
		}
		if uiMap > 0 && areaID > 0 {
			zones[uiMap] = areaID
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trainer position zones: %w", err)
	}
	return zones, nil
}

// positionUIMaps returns the distinct positive ui_map ids in base in first-seen
// order, so the mapping query stays bounded by the record.
func positionUIMaps(base []map[string]any) []int64 {
	out := make([]int64, 0, len(base))
	seen := make(map[int64]bool, len(base))
	for _, pos := range base {
		uiMap, ok := positionUIMap(pos)
		if !ok || uiMap <= 0 || seen[uiMap] {
			continue
		}
		seen[uiMap] = true
		out = append(out, uiMap)
	}
	return out
}

// formatPositionsWithZones builds the trainer position list from the held JSON
// and fills "zone_id" (int64) for every position whose ui_map is mapped in the
// held export. It calls formatPositions(raw) for the base maps, resolves the
// record's ui_maps through loadTrainerPositionZones (one parameterized
// statement), then enriches. Positions with no ui_map, an unmapped ui_map, or
// a non-positive zone keep "zone_id": nil; every other field is byte-identical
// to formatPositions. A nil/unreadable db keeps the pre-fix null zones rather
// than failing the whole record or guessing.
func formatPositionsWithZones(raw string, db *sql.DB) []map[string]any {
	base := formatPositions(raw)
	if db == nil {
		return base
	}
	uiMaps := positionUIMaps(base)
	if len(uiMaps) == 0 {
		return base
	}
	zones, err := loadTrainerPositionZones(db, uiMaps)
	if err != nil {
		return base
	}
	return formatPositionsWithZonesMap(base, zones)
}

// formatPositionsWithZonesMap is the pure enrichment over an already-loaded
// ui_map -> zone_id map; the hermetic test exercises this directly.
func formatPositionsWithZonesMap(base []map[string]any, zones map[int64]int64) []map[string]any {
	out := make([]map[string]any, len(base))
	for i, pos := range base {
		next := make(map[string]any, len(pos)+1)
		for key, value := range pos {
			next[key] = value
		}
		if uiMap, ok := positionUIMap(pos); ok {
			if zoneID, ok := zones[uiMap]; ok && zoneID > 0 {
				next["zone_id"] = zoneID
			}
		}
		out[i] = next
	}
	return out
}

// positionUIMap reads the ui_map that formatPositions emits (a *int64, or an
// int64 when the value came from a non-pointer source). A nil/absent ui_map is
// not mapped.
func positionUIMap(pos map[string]any) (int64, bool) {
	switch v := pos["ui_map"].(type) {
	case *int64:
		if v == nil {
			return 0, false
		}
		return *v, true
	case int64:
		return v, true
	}
	return 0, false
}