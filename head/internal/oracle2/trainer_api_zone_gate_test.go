package oracle2_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

// heldOracleDefaultPath mirrors layers_held.go's defaultHeldOraclePath: the
// pinned held export the preview reads when NOTTHOTT_HELD_SQLITE is unset.
const heldOracleDefaultPath = "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite"

// zoneGateTrainer is one held trainer row with a non-empty positions array.
type zoneGateTrainer struct {
	ID            int64
	PositionsJSON string
}

type zoneGateRecord struct {
	Availability string `json:"availability"`
	Recorded     *struct {
		Positions []map[string]any `json:"positions"`
	} `json:"recorded"`
}

// gateZoneInt parses a JSON scalar as int64 (JSON numbers decode as float64
// through map[string]any; strings and json.Number are accepted for parity
// with the app's own parser).
func gateZoneInt(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	case int64:
		return n, true
	}
	return 0, false
}

// TestTrainerPositionsZoneGate is the live gate for the trainer position
// zone_id fix: every position must carry a zone_id key, non-null values must be
// positive integers equal to an independently computed ui_map -> zone mapping,
// and the mapping must resolve on the pinned held export. It starts a read-only
// preview of the worktree HEAD and samples trainers from the held export with a
// single parameterized query.
func TestTrainerPositionsZoneGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t) // skips when no live DSN is configured
	base := gatekit.StartServer(t)  // skips when no live DSN is configured

	heldPath := os.Getenv("NOTTHOTT_HELD_SQLITE")
	if heldPath == "" {
		heldPath = heldOracleDefaultPath
	}
	held, err := sql.Open("sqlite", "file:"+heldPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open held oracle read-only: %v", err)
	}
	defer held.Close()
	if err := held.Ping(); err != nil {
		t.Fatalf("ping held oracle: %v", err)
	}

	// Independent mapping source 1: vendor positions in Postgres carry
	// zone_id per position (built at load time from the client
	// UiMapAssignment table), so their ui_map -> zone_id pairs are an
	// independent cross-check of the held mapping.
	vendorZones := map[int64]int64{}
	vendorRows, err := pool.Query(t.Context(), `
SELECT DISTINCT (p.value->>'ui_map')::int AS ui_map, (p.value->>'zone_id')::int AS zone_id
FROM v_field_provenance f, jsonb_array_elements(f.value_json::jsonb) p
WHERE f.kind = 'vendor' AND f.property = 'positions'
  AND p ? 'ui_map' AND p ? 'zone_id'`)
	if err != nil {
		t.Fatalf("query vendor position zones: %v", err)
	}
	defer vendorRows.Close()
	for vendorRows.Next() {
		var uiMap, zoneID int64
		if err := vendorRows.Scan(&uiMap, &zoneID); err != nil {
			t.Fatalf("scan vendor position zone: %v", err)
		}
		if prev, ok := vendorZones[uiMap]; ok && prev != zoneID {
			t.Errorf("vendor layer disagrees for ui_map %d: %d vs %d", uiMap, prev, zoneID)
		}
		vendorZones[uiMap] = zoneID
	}
	if err := vendorRows.Err(); err != nil {
		t.Fatalf("iterate vendor position zones: %v", err)
	}
	if len(vendorZones) == 0 {
		t.Fatalf("vendor layer has no positions with zone_id; cannot cross-check the mapping")
	}

	// Independent mapping source 2: a direct read of the held oracle's
	// oracle_zone_levels, not the production helper under test.
	heldZones := map[int64]int64{}
	heldRows, err := held.Query(`SELECT ui_map_id, area_id FROM oracle_zone_levels
WHERE ui_map_id IS NOT NULL AND area_id > 0`)
	if err != nil {
		t.Fatalf("query held oracle_zone_levels: %v", err)
	}
	defer heldRows.Close()
	for heldRows.Next() {
		var uiMap, areaID int64
		if err := heldRows.Scan(&uiMap, &areaID); err != nil {
			t.Fatalf("scan held oracle_zone_levels: %v", err)
		}
		heldZones[uiMap] = areaID
	}
	if err := heldRows.Err(); err != nil {
		t.Fatalf("iterate held oracle_zone_levels: %v", err)
	}
	for uiMap, zoneID := range vendorZones {
		if held, ok := heldZones[uiMap]; ok && held != zoneID {
			t.Errorf("mapping sources disagree for ui_map %d: vendor %d vs held %d", uiMap, zoneID, held)
		}
	}

	// One parameterized read-only query samples up to 10 trainers with
	// non-empty positions.
	sample := make([]zoneGateTrainer, 0, 10)
	rows, err := held.Query(`SELECT npc_id, positions_json FROM oracle_trainers
WHERE positions_json IS NOT NULL AND trim(positions_json) NOT IN ('', 'null', '[]')
ORDER BY npc_id LIMIT ?`, 10)
	if err != nil {
		t.Fatalf("query sampled trainers: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var tr zoneGateTrainer
		if err := rows.Scan(&tr.ID, &tr.PositionsJSON); err != nil {
			t.Fatalf("scan sampled trainer: %v", err)
		}
		sample = append(sample, tr)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate sampled trainers: %v", err)
	}
	if len(sample) < 8 {
		t.Fatalf("sampled %d trainers with positions, want >= 8", len(sample))
	}
	t.Logf("sampled %d trainers with positions from %s", len(sample), heldPath)

	expectedZone := func(uiMap int64) (int64, bool) {
		if zoneID, ok := vendorZones[uiMap]; ok {
			return zoneID, true
		}
		zoneID, ok := heldZones[uiMap]
		return zoneID, ok
	}

	totalPositions, nonNullPositions := 0, 0
	htmlRenderers := 0
	htmlRendererIDs := make([]int64, 0, len(sample))
	sampledIDs := make([]int64, 0, len(sample))
	for _, tr := range sample {
		sampledIDs = append(sampledIDs, tr.ID)
		var body zoneGateRecord
		gatekit.GetJSON(t, base, fmt.Sprintf("/api/v1/trainers/%d", tr.ID), &body)
		if body.Recorded == nil {
			t.Errorf("trainer %d: recorded block missing (availability %q)", tr.ID, body.Availability)
			continue
		}
		positions := body.Recorded.Positions
		if positions == nil {
			t.Errorf("trainer %d: positions array missing (availability %q)", tr.ID, body.Availability)
			continue
		}
		if len(positions) == 0 {
			t.Errorf("trainer %d: positions array empty despite held positions_json %s", tr.ID, tr.PositionsJSON)
			continue
		}

		allMapped := true
		allNonNull := true
		// allZonesNonNull is the gate condition itself: every API position
		// carries a non-null, positive integer zone_id. It is independent of
		// the ui_map mapping checks below so a mapped-but-wrong zone_id still
		// counts as a rendered zone.
		allZonesNonNull := len(positions) > 0
		pairs := make([]string, 0, len(positions))
		trainerNonNull := 0
		for i, pos := range positions {
			if _, ok := pos["zone_id"]; !ok {
				t.Errorf("trainer %d position %d: no zone_id key: %#v", tr.ID, i, pos)
				allMapped = false
				allNonNull = false
				allZonesNonNull = false
				pairs = append(pairs, fmt.Sprintf("position%d:no-key", i))
				continue
			}
			uiMap, ok := gateZoneInt(pos["ui_map"])
			if !ok {
				t.Errorf("trainer %d position %d: ui_map not numeric: %#v", tr.ID, i, pos["ui_map"])
				allMapped = false
				allNonNull = false
				allZonesNonNull = false
				pairs = append(pairs, fmt.Sprintf("position%d:bad-ui_map", i))
				continue
			}
			totalPositions++
			if pos["zone_id"] == nil {
				allNonNull = false
				allZonesNonNull = false
				pairs = append(pairs, fmt.Sprintf("%d->null", uiMap))
				if _, mapped := expectedZone(uiMap); mapped {
					allMapped = false
					t.Errorf("trainer %d position %d: ui_map %d is mapped but zone_id is null", tr.ID, i, uiMap)
				}
				continue
			}
			zoneID, ok := gateZoneInt(pos["zone_id"])
			if !ok {
				t.Errorf("trainer %d position %d: zone_id not numeric: %#v", tr.ID, i, pos["zone_id"])
				allMapped = false
				allNonNull = false
				allZonesNonNull = false
				pairs = append(pairs, fmt.Sprintf("%d->bad", uiMap))
				continue
			}
			if zoneID <= 0 {
				t.Errorf("trainer %d position %d: zone_id %d is not > 0", tr.ID, i, zoneID)
				allMapped = false
				allNonNull = false
				allZonesNonNull = false
				pairs = append(pairs, fmt.Sprintf("%d->%d(invalid)", uiMap, zoneID))
				continue
			}
			nonNullPositions++
			trainerNonNull++
			pairs = append(pairs, fmt.Sprintf("%d->%d", uiMap, zoneID))
			expected, ok := expectedZone(uiMap)
			if !ok {
				t.Errorf("trainer %d position %d: ui_map %d has no independent mapping", tr.ID, i, uiMap)
				allMapped = false
				allNonNull = false
				continue
			}
			if zoneID != expected {
				t.Errorf("MISMATCH trainer %d position %d: api zone_id %d, mapping %d (ui_map %d)",
					tr.ID, i, zoneID, expected, uiMap)
				allMapped = false
				allNonNull = false
			}
		}
		t.Logf("TABLE trainer=%d positions=%d non_null=%d %s", tr.ID, len(positions), trainerNonNull, strings.Join(pairs, " "))
		if allMapped {
			t.Logf("trainer %d: %d/%d positions mapped with matching zone_id", tr.ID, len(positions), len(positions))
		} else {
			t.Logf("trainer %d: %d positions, %d non-null zone_id so far", tr.ID, len(positions), nonNullPositions)
		}

		// HTML: check every sampled trainer so the >=3 gate is not capped at the
		// first few rows. A trainer counts as a renderer only when every API
		// position carries a non-null positive zone_id and the page text says
		// "Zone #".
		doc := gatekit.GetHTML(t, base, fmt.Sprintf("/trainers/%d", tr.ID))
		text := doc.Text()
		mentions := strings.Count(text, "Zone #")
		if allZonesNonNull && mentions > 0 {
			htmlRenderers++
			htmlRendererIDs = append(htmlRendererIDs, tr.ID)
			t.Logf("html /trainers/%d: Position rows render with zones (%d \"Zone #\" mentions)", tr.ID, mentions)
		} else {
			t.Logf("html /trainers/%d: no \"Zone #\" text with all-non-null positions (mentions=%d allZonesNonNull=%v)",
				tr.ID, mentions, allZonesNonNull)
		}
		if allNonNull && mentions == 0 {
			t.Errorf("trainer %d: API positions all carry zone_id but /trainers/%d renders no \"Zone #\"",
				tr.ID, tr.ID)
		}
	}

	if htmlRenderers < 3 {
		t.Errorf("trainer positions HTML gate: only %d of %d sampled trainers rendered positions with zones (API positions all non-null zone_id >0 AND /trainers/<id> HTML contains \"Zone #\"); sampled ids=%v rendered ids=%v",
			htmlRenderers, len(sample), sampledIDs, htmlRendererIDs)
	}

	if nonNullPositions < 5 {
		t.Errorf("non-null zone_id across %d sampled positions: %d, want >= 5", totalPositions, nonNullPositions)
	}
	if totalPositions == 0 {
		t.Errorf("no positions returned by the candidate preview")
	}
	t.Logf("SUMMARY trainers=%d positions=%d non_null_zone_id=%d html_renderers=%d vendors_mapped_ui_maps=%d held_mapped_ui_maps=%d",
		len(sample), totalPositions, nonNullPositions, htmlRenderers, len(vendorZones), len(heldZones))
}
