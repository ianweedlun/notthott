package oracle2

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const testTrainerPositionsJSON = `[
  {"uiMap": 1429, "mapX": 0.4429, "mapY": 0.66, "worldX": -9467.2, "worldY": -1.9},
  {"uiMap": 1458, "mapX": 0.5, "mapY": 0.5, "worldX": 1, "worldY": 2},
  {"uiMap": 9999, "mapX": 0.1, "mapY": 0.2, "worldX": 3, "worldY": 4},
  {"mapX": 0.3, "mapY": 0.4, "worldX": 5, "worldY": 6}
]`

// TestFormatPositionsWithZonesMap pins the pure mapping behaviour: mapped
// ui_map values get the held zone id as int64, unmapped/missing ui_map values
// keep nil (never 0), and every other field stays byte-identical to
// formatPositions, which must remain unchanged.
func TestFormatPositionsWithZonesMap(t *testing.T) {
	zones := map[int64]int64{1429: 12, 1458: 1497}
	base := formatPositions(testTrainerPositionsJSON)
	got := formatPositionsWithZonesMap(base, zones)
	if len(got) != 4 {
		t.Fatalf("got %d positions, want 4", len(got))
	}

	if got[0]["zone_id"] != int64(12) {
		t.Errorf("mapped ui_map 1429 zone_id = %#v (%T), want int64(12)", got[0]["zone_id"], got[0]["zone_id"])
	}
	if got[1]["zone_id"] != int64(1497) {
		t.Errorf("mapped ui_map 1458 zone_id = %#v (%T), want int64(1497)", got[1]["zone_id"], got[1]["zone_id"])
	}
	// Unmapped ui_map keeps nil, never 0.
	if v, ok := got[2]["zone_id"]; !ok || v != nil {
		t.Errorf("unmapped ui_map 9999 zone_id = %#v (present=%v), want nil", v, ok)
	}
	// Missing ui_map keeps nil, never 0.
	if v, ok := got[3]["zone_id"]; !ok || v != nil {
		t.Errorf("missing ui_map zone_id = %#v (present=%v), want nil", v, ok)
	}
	if got[2]["ui_map"] == nil {
		t.Errorf("unmapped ui_map position lost ui_map: %#v", got[2]["ui_map"])
	} else if p, ok := got[2]["ui_map"].(*int64); !ok || p == nil || *p != 9999 {
		t.Errorf("unmapped ui_map = %#v (%T), want *int64(9999)", got[2]["ui_map"], got[2]["ui_map"])
	}
	if p, ok := got[3]["ui_map"].(*int64); !ok || p != nil {
		t.Errorf("missing ui_map = %#v (%T), want nil *int64", got[3]["ui_map"], got[3]["ui_map"])
	}

	// zone_name is untouched (nil) and all other fields equal formatPositions.
	if len(base) != len(got) {
		t.Fatalf("formatPositions returned %d positions, want %d", len(base), len(got))
	}
	for i := range base {
		for key, want := range base[i] {
			if key == "zone_id" {
				continue
			}
			if !reflect.DeepEqual(got[i][key], want) {
				t.Errorf("position %d field %q = %#v, want %#v (formatPositions unchanged)", i, key, got[i][key], want)
			}
		}
		if v, ok := got[i]["zone_name"]; !ok || v != nil {
			t.Errorf("position %d zone_name = %#v (present=%v), want nil", i, v, ok)
		}
	}

	// Serialized zone_id must be a JSON number (12), never 0.
	encoded, err := json.Marshal(got[0])
	if err != nil {
		t.Fatalf("marshal mapped position: %v", err)
	}
	if !strings.Contains(string(encoded), `"zone_id":12`) {
		t.Errorf("mapped position encodes as %s, want \"zone_id\":12", encoded)
	}

	// No mapping (nil or empty) keeps every zone nil.
	for _, empty := range []map[int64]int64{nil, {}} {
		for i, pos := range formatPositionsWithZonesMap(base, empty) {
			if pos["zone_id"] != nil {
				t.Errorf("empty mapping position %d zone_id = %#v, want nil", i, pos["zone_id"])
			}
		}
	}

	// formatPositions itself must stay unchanged: it still emits nil zones.
	plain := formatPositions(testTrainerPositionsJSON)
	for i, pos := range plain {
		if pos["zone_id"] != nil {
			t.Errorf("formatPositions position %d zone_id = %#v, want nil (formatPositions unchanged)", i, pos["zone_id"])
		}
	}

	// The SQL path with no handle (nil db) still yields the base maps, and
	// empty/invalid input yields an empty list, never a zone.
	if got := formatPositionsWithZones("", nil); len(got) != 0 {
		t.Errorf("empty raw = %d positions, want 0", len(got))
	}
	if got := formatPositionsWithZones("not json", nil); len(got) != 0 {
		t.Errorf("invalid raw = %d positions, want 0", len(got))
	}
}
