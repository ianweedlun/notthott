package layerindex

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestTrainerPositionRowMapping pins the pure mapping from an API position map
// to the display row: a positive zone_id renders "Zone #<id>" (with the optional
// zone name), while nil or zero is missing data and renders "—" — never a fake
// first zone. A zone name alone must not invent a zone either.
func TestTrainerPositionRowMapping(t *testing.T) {
	cases := []struct {
		name string
		in   map[string]any
		want TrainerPositionVM
	}{
		{
			name: "zone id renders with coordinates",
			in:   map[string]any{"ui_map": int64(1429), "zone_id": int64(12), "map_x": 0.4429, "map_y": 0.66},
			want: TrainerPositionVM{UIMap: "1429", Zone: "Zone #12", Coords: "(0.4429, 0.6600)"},
		},
		{
			name: "nil zone is missing data",
			in:   map[string]any{"ui_map": int64(1429), "zone_id": nil, "map_x": 0.5, "map_y": 0.25},
			want: TrainerPositionVM{UIMap: "1429", Zone: "—", Coords: "(0.5000, 0.2500)"},
		},
		{
			name: "zero zone is never a fake first zone",
			in:   map[string]any{"ui_map": int64(1429), "zone_id": int64(0), "map_x": 0.5, "map_y": 0.25},
			want: TrainerPositionVM{UIMap: "1429", Zone: "—", Coords: "(0.5000, 0.2500)"},
		},
		{
			name: "zone name renders alongside the id",
			in:   map[string]any{"ui_map": int64(1429), "zone_id": int64(12), "zone_name": "Elwynn Forest", "map_x": 0.5, "map_y": 0.25},
			want: TrainerPositionVM{UIMap: "1429", Zone: "Zone #12 (Elwynn Forest)", Coords: "(0.5000, 0.2500)"},
		},
		{
			name: "name without id never invents a zone",
			in:   map[string]any{"ui_map": int64(1429), "zone_id": nil, "zone_name": "Elwynn Forest", "map_x": 0.5, "map_y": 0.25},
			want: TrainerPositionVM{UIMap: "1429", Zone: "—", Coords: "(0.5000, 0.2500)"},
		},
		{
			name: "missing coords and ui map fall back to dash",
			in:   map[string]any{"zone_id": int64(12)},
			want: TrainerPositionVM{UIMap: "—", Zone: "Zone #12", Coords: "—"},
		},
		{
			name: "json numbers decode as float64",
			in:   map[string]any{"ui_map": float64(1429), "zone_id": float64(12), "map_x": 0.5, "map_y": 0.25},
			want: TrainerPositionVM{UIMap: "1429", Zone: "Zone #12", Coords: "(0.5000, 0.2500)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := trainerPositionRow(tc.in); got != tc.want {
				t.Errorf("trainerPositionRow(%v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

// gateTrainerPositions mirrors the recorded block of /api/v1/trainers/{id}.
type gateTrainerPositions struct {
	Recorded *struct {
		Positions []map[string]any `json:"positions"`
	} `json:"recorded"`
}

// gateZoneID parses a JSON scalar as int64 (numbers decode as float64 through
// map[string]any; strings and json.Number are accepted for parity with the
// app's own parser).
func gateZoneID(v any) (int64, bool) {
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
	case int:
		return int64(n), true
	}
	return 0, false
}

type gateSampledTrainer struct {
	id            int64
	positionsJSON string
}

// TestTrainerPositionsHTMLGate is the live gate for /trainers/{id} rendering
// Positions/zones from the API data. It samples real trainers with positions
// from the same held trainer layer QueryTrainerRecordCore reads, asserts each
// page's HTML shows "Zone #<id>" for every non-null API zone_id, cross-checks
// the mapping against the vendor layer, and re-asserts the card's 1430 -> 12
// example. It skips cleanly without a live DSN.
func TestTrainerPositionsHTMLGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t) // skips cleanly when no live DSN is configured
	base := gatekit.StartServer(t)  // skips cleanly when no live DSN is configured

	held, err := oracle2.OpenHeldOracle()
	if err != nil {
		t.Fatalf("open held trainer layer: %v", err)
	}
	defer held.Close()

	// Same source as QueryTrainerRecordCore: the held oracle_trainers
	// positions_json column, read-only.
	rows, err := held.Query(`SELECT npc_id, positions_json FROM oracle_trainers
WHERE positions_json IS NOT NULL AND trim(positions_json) NOT IN ('', 'null', '[]')
ORDER BY npc_id LIMIT ?`, 10)
	if err != nil {
		t.Fatalf("query sampled trainers with positions: %v", err)
	}
	defer rows.Close()

	sample := make([]gateSampledTrainer, 0, 10)
	for rows.Next() {
		var tr gateSampledTrainer
		if err := rows.Scan(&tr.id, &tr.positionsJSON); err != nil {
			t.Fatalf("scan sampled trainer: %v", err)
		}
		sample = append(sample, tr)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate sampled trainers: %v", err)
	}
	if len(sample) < 3 {
		t.Fatalf("sampled %d trainers with positions, want >= 3", len(sample))
	}
	t.Logf("sampled %d trainers with positions from the held trainer layer", len(sample))

	// Independent mapping source: vendor positions carry zone_id per position
	// in the provenance layer, so their ui_map -> zone_id pairs cross-check
	// the held mapping the app enriches with.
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

	renderers := 0
	rowsWithPositionsBlock := 0
	for _, tr := range sample {
		var api gateTrainerPositions
		gatekit.GetJSON(t, base, fmt.Sprintf("/api/v1/trainers/%d", tr.id), &api)
		if api.Recorded == nil || len(api.Recorded.Positions) == 0 {
			t.Errorf("trainer %d: API has no recorded positions (recorded block nil/empty)", tr.id)
			continue
		}
		doc := gatekit.GetHTML(t, base, fmt.Sprintf("/trainers/%d", tr.id))
		text := doc.Text()
		if strings.Contains(text, "Recorded positions") && strings.Contains(text, "UiMap #") {
			rowsWithPositionsBlock++
		}
		rendered := false
		for i, pos := range api.Recorded.Positions {
			uiMap, ok := gateZoneID(pos["ui_map"])
			if !ok || uiMap <= 0 {
				t.Errorf("trainer %d position %d: ui_map is not a positive integer: %#v", tr.id, i, pos["ui_map"])
				continue
			}
			zoneID, hasZone := gateZoneID(pos["zone_id"])
			if hasZone && zoneID > 0 {
				want := fmt.Sprintf("Zone #%d", zoneID)
				if !strings.Contains(text, want) {
					t.Errorf("trainer %d position %d: API zone_id %d but /trainers/%d HTML lacks %q",
						tr.id, i, zoneID, tr.id, want)
					continue
				}
				rendered = true
				if vendorZone, mapped := vendorZones[uiMap]; mapped && vendorZone != zoneID {
					t.Errorf("trainer %d position %d: API zone_id %d disagrees with vendor mapping %d for ui_map %d",
						tr.id, i, zoneID, vendorZone, uiMap)
				}
			} else if hasZone && zoneID == 0 {
				t.Errorf("trainer %d position %d: zone_id is 0, which must render as a missing zone, not a fake zone", tr.id, i)
			}
		}
		if rendered {
			renderers++
			t.Logf("html /trainers/%d: Position rows render with zones (%d positions)", tr.id, len(api.Recorded.Positions))
		}
	}
	if renderers < 2 {
		t.Errorf("trainer positions HTML gate: only %d of %d sampled trainers rendered Position rows with a non-null zone_id (need >= 2); sampled ids=%v",
			renderers, len(sample), gateTrainerIDs(sample))
	}
	if rowsWithPositionsBlock < 2 {
		t.Errorf("trainer positions HTML gate: %d sampled pages contained the Recorded positions block (need >= 2)", rowsWithPositionsBlock)
	}

	// The card's named example, re-asserted in the same run: 1430 -> zone_id 12
	// on the API and "Zone #12" on the HTML page.
	var one430 gateTrainerPositions
	gatekit.GetJSON(t, base, "/api/v1/trainers/1430", &one430)
	if one430.Recorded == nil || len(one430.Recorded.Positions) == 0 {
		t.Fatalf("trainer 1430: API has no recorded positions")
	}
	zone12, ok := gateZoneID(one430.Recorded.Positions[0]["zone_id"])
	if !ok || zone12 != 12 {
		t.Errorf("trainer 1430 API positions[0].zone_id = %v (ok=%v), want 12", one430.Recorded.Positions[0]["zone_id"], ok)
	}
	html1430 := gatekit.GetHTML(t, base, "/trainers/1430")
	if !strings.Contains(html1430.Text(), "Zone #12") {
		t.Errorf("trainer 1430 HTML lacks \"Zone #12\" for the API zone_id 12")
	}
	t.Logf("SUMMARY trainers=%d html_renderers=%d pages_with_positions_block=%d vendor_mapped_ui_maps=%d",
		len(sample), renderers, rowsWithPositionsBlock, len(vendorZones))
}

func gateTrainerIDs(sample []gateSampledTrainer) []int64 {
	ids := make([]int64, len(sample))
	for i, tr := range sample {
		ids[i] = tr.id
	}
	return ids
}
