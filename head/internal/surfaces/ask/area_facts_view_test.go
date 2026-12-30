package ask

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestAreaFactsViewTemplateRendersFactsAndQuestList(t *testing.T) {
	mn, mx := int64(15), int64(25)
	em, ex, p5 := int64(17), int64(26), int64(5)
	view := &askengine.ViewPayload{
		Kind:       "area",
		TotalMatch: intPtrTest(2),
		Zone:       &askengine.ViewZone{ID: 44, Name: "Redridge <Mountains>"},
		ZoneFacts: &askengine.ViewAreaZoneFacts{
			ZoneID: 44, Name: "Redridge <Mountains>",
			LevelMin: &mn, LevelMax: &mx, LevelLabel: "warcraft_wiki_curated", LevelLayer: "oracle:zone_levels",
			QuestCount: 36, QuestCountLayer: "world:questie", NPCCount: 118, NPCCountLayer: "world:questie",
			ObjectCount: 58, ObjectCountLayer: "world:questie",
		},
		DungeonStats: &askengine.ViewAreaDungeonStats{
			DungeonID: 36, Name: "Deadmines", EncounterCount: 8,
			MinLevel: &em, MaxLevelSuggestion: &ex, MaxPlayers: &p5,
			Entrance:         &askengine.ViewAreaDungeonEntrance{UIMap: 1436, X: 0.382, Y: 0.775},
			LootSourcesTotal: 25, LootItemCount: 7, Gaps: []string{"zone_not_recorded"},
		},
		Rows: []map[string]any{
			{"id": 120, "title": "Tharil'zun", "level": 25, "giver": map[string]any{"id": 1, "name": "Guard"}},
			{"id": 121, "title": "Blackrock Bounty", "level": 20},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "what's in Deadmines",
		Main:      "Deadmines: 8 encounters",
		Resp: askengine.Response{
			Status: "answered", Intent: "area", Build: "1.60.1.71619",
			Provenance: []string{"client (1.60.1.71619)", "world:questie (1.60.1.69893)"},
			View:       view,
		},
	}
	finalizeAskPresentation(&vm)
	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "<Mountains>") || !strings.Contains(raw, "Redridge &lt;Mountains&gt;") {
		t.Errorf("zone name must be HTML-escaped in facts output")
	}
	if fullDoc.Find(`[data-area-zone-facts="1"]`).Length() != 1 {
		t.Fatalf("expected 1 [data-area-zone-facts]")
	}
	if fullDoc.Find(`[data-area-dungeon-stats="1"]`).Length() != 1 {
		t.Fatalf("expected 1 [data-area-dungeon-stats]")
	}
	ztext := fullDoc.Find(`[data-area-zone-facts="1"]`).Text()
	for _, want := range []string{"15–25", "36 quests", "118 NPCs", "58 objects"} {
		if !strings.Contains(ztext, want) {
			t.Errorf("zone facts text missing %q: %s", want, ztext)
		}
	}
	zvis := visDoc.Find(`[data-area-zone-facts="1"]`).Text()
	for _, bad := range []string{"oracle:zone_levels", "world:questie", "layer "} {
		if strings.Contains(zvis, bad) {
			t.Errorf("zone facts visible text leaked layer token %q: %s", bad, zvis)
		}
	}
	if !strings.Contains(fullDoc.Find("details").Text(), "oracle:zone_levels") || !strings.Contains(fullDoc.Find("details").Text(), "Zone counts layer: world:questie") {
		t.Errorf("zone facts layers missing from provenance drawer: %s", fullDoc.Find("details").Text())
	}
	dtext := fullDoc.Find(`[data-area-dungeon-stats="1"]`).Text()
	for _, want := range []string{"[Deadmines]", "Encounters: 8", "17–26", "Max players: 5", "0.382", "0.775", "Loot sources total: 25", "7 distinct items", "zone_not_recorded"} {
		if !strings.Contains(dtext, want) {
			t.Errorf("dungeon stats text missing %q: %s", want, dtext)
		}
	}
	if dv := visDoc.Find(`[data-area-dungeon-stats="1"]`).Text(); strings.Contains(dv, "ui_map") || strings.Contains(dv, "ui_map") {
		t.Errorf("dungeon stats visible text leaked ui_map: %s", dv)
	}
	if fullDoc.Find(`a[href="/dungeons/36"]`).Length() != 1 {
		t.Errorf("expected one /dungeons/36 bracket link")
	}
	if fullDoc.Find(`li[data-area-quest-row]`).Length() != 2 {
		t.Errorf("quest fallback list must remain intact with 2 rows")
	}
	if strings.Contains(visDoc.Text(), "client (1.60.1.71619)") {
		t.Errorf("raw provenance chips belong in the closed provenance details, not visible copy")
	}
}

func intPtrTest(v int) *int {
	return &v
}
