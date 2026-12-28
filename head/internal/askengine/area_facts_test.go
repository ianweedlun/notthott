package askengine

import (
	"context"
	"strings"
	"testing"
)

func TestAreaFactsParseSpecAndGuards(t *testing.T) {
	cases := []struct {
		in        string
		ok        bool
		mode      string
		zoneID    int64
		dungeonID int64
	}{
		{"what is zone 44", true, "zone_id", 44, 0},
		{"What's zone #44?", true, "zone_id", 44, 0},
		{"level range of zone 12", true, "zone_id", 12, 0},
		{"level range of Elwynn Forest", true, "zone_name", 0, 0},
		{"what is Elwynn Forest", true, "zone_name", 0, 0},
		{"what's in Deadmines", true, "in_name", 0, 0},
		{"what is in Deadmines", true, "in_name", 0, 0},
		{"what's in zone 44", true, "in_zone_id", 44, 0},
		{"what's in dungeon 36", true, "in_dungeon_id", 0, 36},
		// Neighbouring non-area phrasings must never enter area facts mode.
		{"level range for uldaman", false, "", 0, 0},
		{"what is the item level of Worn Shortsword?", false, "", 0, 0},
		{"what is the mana cost of Frostbolt?", false, "", 0, 0},
		{"what is the description of item 14047?", false, "", 0, 0},
		{"what is here at 20–30 in Redridge Mountains", false, "", 0, 0},
		{"what is on vendor 66's stock?", false, "", 0, 0},
		{"what's in Redridge?", true, "in_name", 0, 0},
		{"quests in Westfall", false, "", 0, 0},
	}
	for _, tc := range cases {
		got, ok := parseAreaFactsQuery(tc.in)
		if ok != tc.ok || (ok && (got.mode != tc.mode || got.zoneID != tc.zoneID || got.dungeonID != tc.dungeonID)) {
			t.Errorf("parseAreaFactsQuery(%q) = (%+v, %v), want mode=%q zone=%d dungeon=%d ok=%v",
				tc.in, got, ok, tc.mode, tc.zoneID, tc.dungeonID, tc.ok)
		}
	}
}

func TestAreaFactsNoCollisionWithNonAreaEvalQueries(t *testing.T) {
	rows := loadAllEvalRows(t)
	checked := 0
	for _, row := range rows {
		if row.Intent == "area" || row.Chain == "1" || row.Setup != "" {
			continue
		}
		if matchesAreaFactsPreDispatch(row.Query) {
			t.Errorf("non-area eval row %q (intent %s) matched area facts pre-dispatch pattern", row.Query, row.Intent)
		}
		checked++
	}
	t.Logf("area facts pre-dispatch non-area eval rows untouched: %d", checked)
}

func TestAreaFactsPreDispatchOfflineStoreFallback(t *testing.T) {
	st := &memStore{build: "1.60.1.71619", records: map[string]map[int64]*RecordData{}}
	got := Ask(context.Background(), st, "what is zone 44", nil)
	if got.Intent != "area" {
		t.Fatalf("offline stub-store anchored zone fact must stay area intent, got intent=%s status=%s", got.Intent, got.Status)
	}
	// Non-zone level-range-of falls through pre-dispatch rather than forcing area.
	if matchesAreaFactsPreDispatch("level range for uldaman") {
		t.Fatalf("level range for uldaman must not match area pre-dispatch")
	}
}

func TestAreaFactsLevelRangeMapAndHeadlineHonestMissing(t *testing.T) {
	lr := areaFactLevelRangeMap(`{"min": 15, "max": 25, "label": "warcraft_wiki_curated", "extra": 1}`, "oracle:zone_levels")
	if lr == nil || lr["layer"] != "oracle:zone_levels" || lr["status"] != "available" {
		t.Fatalf("unexpected level range map: %v", lr)
	}
	if _, ok := lr["inputs"]; !ok {
		t.Fatalf("inputs default missing: %v", lr)
	}
	if lr, ok := lr["source_build"]; !ok || lr != nil {
		t.Fatalf("source_build default expected nil, got %v", lr)
	}
	if areaFactLevelRangeMap("not json", "oracle:zone_levels") != nil {
		t.Fatalf("non-object value must return nil level_range, never fabricated range")
	}

	mn, mx := int64(15), int64(25)
	zf := &ViewAreaZoneFacts{
		ZoneID: 44, Name: "Redridge Mountains", LevelMin: &mn, LevelMax: &mx,
		LevelLabel: "warcraft_wiki_curated", LevelLayer: "oracle:zone_levels",
		QuestCount: 36, NPCCount: 118, ObjectCount: 58, QuestCountLayer: areaFactsCountLayer,
	}
	tot := 36
	v := &ViewPayload{
		Kind: "area", ZoneFacts: zf, TotalMatch: &tot, Zone: &ViewZone{ID: 44, Name: "Redridge Mountains"},
		Gaps: []GapEntry{{Code: "side_not_recorded", Count: &tot}},
	}
	main, body := areaFactsHeadline(Response{Status: "answered", Intent: "area", View: v})
	for _, want := range []string{"Redridge Mountains", "15–25", "warcraft_wiki_curated", "36 quests", "118 NPCs", "58 objects"} {
		if !strings.Contains(main, want) {
			t.Errorf("zone facts main missing %q: %q", want, main)
		}
	}
	if !strings.Contains(body, "side_not_recorded") || !strings.Contains(body, "world:questie") {
		t.Errorf("zone facts body missing gap/layer labels: %q", body)
	}

	// Missing level_range renders honest 'not recorded', never 0–0.
	zfMissing := *zf
	zfMissing.LevelMin, zfMissing.LevelMax, zfMissing.LevelRange = nil, nil, nil
	mainMiss, bodyMiss := areaFactsHeadline(Response{Status: "answered", Intent: "area",
		View: &ViewPayload{Kind: "area", ZoneFacts: &zfMissing, TotalMatch: &tot}})
	if strings.Contains(mainMiss, "0–0") || !strings.Contains(mainMiss, "not recorded") || !strings.Contains(bodyMiss, "not recorded") {
		t.Errorf("missing level range must be honestly not recorded: main=%q body=%q", mainMiss, bodyMiss)
	}

	// Dungeon stats headline labels loot_sources_total separately from distinct items.
	em := int64(17)
	ex := int64(26)
	p5 := int64(5)
	ds := &ViewAreaDungeonStats{
		DungeonID: 36, Name: "Deadmines", EncounterCount: 8,
		MinLevel: &em, MaxLevelSuggestion: &ex, MaxPlayers: &p5,
		Entrance:         &ViewAreaDungeonEntrance{UIMap: 1436, X: 0.382, Y: 0.775},
		LootSourcesTotal: 25, LootItemCount: 7,
	}
	dMain, dBody := areaFactsHeadline(Response{Status: "answered", Intent: "area",
		View: &ViewPayload{Kind: "area", DungeonStats: ds, TotalMatch: intPtr(5)}})
	for _, want := range []string{"8 encounters", "17–26", "5 players", "0.382", "0.775", "25 loot sources"} {
		if !strings.Contains(dMain, want) {
			t.Errorf("dungeon main missing %q: %q", want, dMain)
		}
	}
	for _, want := range []string{"loot_sources_total 25", "7 distinct items"} {
		if !strings.Contains(dBody, want) {
			t.Errorf("dungeon body missing %q: %q", want, dBody)
		}
	}
}
