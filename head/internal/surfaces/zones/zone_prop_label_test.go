package zones

import (
	"strings"
	"testing"
)

func TestZonePropLabelHumanLabels(t *testing.T) {
	cases := []struct {
		prop string
		want string
	}{
		// The 12 zone-placement properties exposed by the D3 geometry rebuild.
		{"zone_name", "Client zone name"},
		{"parent_uimap_id", "Parent UiMap ID"},
		{"continent_uimap_id", "Continent UiMap ID"},
		{"continent_uimap_name", "Continent UiMap name"},
		{"region_0", "Map region 0"},
		{"region_1", "Map region 1"},
		{"region_3", "Map region 3"},
		{"region_4", "Map region 4"},
		{"continent_region_0", "Continent map region 0"},
		{"continent_region_1", "Continent map region 1"},
		{"continent_region_3", "Continent map region 3"},
		{"continent_region_4", "Continent map region 4"},

		// Existing mapped properties stay unchanged.
		{"state", "State"},
		{"uimap_id", "UiMap ID"},
		{"uimap_name", "UiMap name"},
		{"continent_id", "Continent ID"},
		{"area_bit", "Area bit"},
		{"assignment_area_id", "Assignment area ID"},
		{"parent_area_id", "Parent area ID"},
		{"faction_group_mask", "Faction group mask"},
		{"flags_1", "Flags"},
		{"level_range", "Level range"},
		{"dungeons", "Dungeons"},
		{"name", "Name"},
	}

	for _, tc := range cases {
		got := zonePropLabel(tc.prop)
		if got != tc.want {
			t.Errorf("zonePropLabel(%q) = %q, want %q", tc.prop, got, tc.want)
		}
		if strings.Contains(got, "_") {
			t.Errorf("zonePropLabel(%q) = %q; mapped label must not contain an underscore", tc.prop, got)
		}
	}

	// Unmapped properties still fall through to the raw property key.
	if got := zonePropLabel("unmapped_prop"); got != "unmapped_prop" {
		t.Errorf("zonePropLabel(%q) = %q, want %q", "unmapped_prop", got, "unmapped_prop")
	}
}
