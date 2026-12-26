package zones

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestZoneStateOptionLabel(t *testing.T) {
	cases := map[string]string{
		"ok":         "Zone with map assigned",
		"no_uimap":   "Zone without map assigned (no UiMap)",
		"quest_sort": "QuestSort category (not a map zone)",
		"foo_bar":    "Foo bar",
	}
	for in, want := range cases {
		if got := zoneStateOptionLabel(in); got != want {
			t.Errorf("zoneStateOptionLabel(%q) = %q, want %q", in, got, want)
		}
	}
	for _, raw := range []string{"no_uimap", "quest_sort"} {
		if strings.Contains(zoneStateOptionLabel(raw), "_") {
			t.Errorf("zoneStateOptionLabel(%q) still contains underscore", raw)
		}
	}
}

func TestZoneContinentOptionLabel(t *testing.T) {
	cases := map[int64]string{
		0:     "Eastern Kingdoms",
		1:     "Kalimdor",
		30:    "Alterac Valley (map 30)",
		33:    "Shadowfang Keep (map 33)",
		34:    "Stormwind Stockade (map 34)",
		13:    "Map 13", // Test Dungeon
		25:    "Map 25", // Scott Test
		29:    "Map 29", // CashTest
		35:    "Map 35", // <unused>StormwindPrison
		42:    "Map 42", // Collin's Test
		44:    "Map 44", // <unused> Monastery
		17:    "Map 17", // continent_id with no client Map row
		99999: "Map 99999",
	}
	for id, want := range cases {
		got := zoneContinentOptionLabel(id)
		if got != want {
			t.Errorf("zoneContinentOptionLabel(%d) = %q, want %q", id, got, want)
		}
		if strings.Contains(got, "<unused") || strings.Contains(got, "Scott Test") || strings.Contains(got, "Continent ") {
			t.Errorf("zoneContinentOptionLabel(%d) leaked raw/internal label: %q", id, got)
		}
	}
	if got := zoneContinentOptionLabel(0); strings.Contains(strings.ToLower(got), "none") {
		t.Errorf("continent 0 label must not say none: %q", got)
	}
}

func TestBuildControlsFilterLabels(t *testing.T) {
	opts := oracle2.ZoneBrowseOptions{
		States:     []string{"ok", "no_uimap", "quest_sort"},
		Continents: []int64{0, 1, 33},
	}
	f := oracle2.ZoneBrowseFilter{State: "no_uimap", Continent: "1"}
	controls, hasFilters := buildControls(opts, f)
	if !hasFilters {
		t.Fatal("hasFilters = false, want true when State and Continent are set")
	}
	byParam := map[string]FilterControl{}
	for _, c := range controls {
		byParam[c.Param] = c
	}

	stateCtrl, ok := byParam["state"]
	if !ok {
		t.Fatal("missing state control")
	}
	if stateCtrl.Label != "State" || stateCtrl.Type != "select" || stateCtrl.Value != "no_uimap" {
		t.Fatalf("state control metadata changed: %+v", stateCtrl)
	}
	wantStates := []oracle2.SelectOption{
		{Value: "ok", Label: "Zone with map assigned"},
		{Value: "no_uimap", Label: "Zone without map assigned (no UiMap)"},
		{Value: "quest_sort", Label: "QuestSort category (not a map zone)"},
	}
	if len(stateCtrl.Options) != len(wantStates) {
		t.Fatalf("state options len = %d, want %d", len(stateCtrl.Options), len(wantStates))
	}
	for i, want := range wantStates {
		got := stateCtrl.Options[i]
		if got.Value != want.Value || got.Label != want.Label {
			t.Errorf("state option[%d] = %+v, want %+v", i, got, want)
		}
	}

	contCtrl, ok := byParam["continent"]
	if !ok {
		t.Fatal("missing continent control")
	}
	if contCtrl.Label != "Continent" || contCtrl.Type != "select" || contCtrl.Value != "1" {
		t.Fatalf("continent control metadata changed: %+v", contCtrl)
	}
	wantConts := []oracle2.SelectOption{
		{Value: "0", Label: "Eastern Kingdoms"},
		{Value: "1", Label: "Kalimdor"},
		{Value: "33", Label: "Shadowfang Keep (map 33)"},
	}
	if len(contCtrl.Options) != len(wantConts) {
		t.Fatalf("continent options len = %d, want %d", len(contCtrl.Options), len(wantConts))
	}
	for i, want := range wantConts {
		got := contCtrl.Options[i]
		if got.Value != want.Value || got.Label != want.Label {
			t.Errorf("continent option[%d] = %+v, want %+v", i, got, want)
		}
	}
}
