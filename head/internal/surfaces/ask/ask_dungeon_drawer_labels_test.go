package ask

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

// Owner ruling 2026-12-31: raw gap/match keys stay inside closed
// <details> provenance; clean human labels render outside.
func TestAskDungeonRawKeysOnlyInDetails(t *testing.T) {
	rawTokens := []string{"zone_not_recorded", "derived_name_match", "(client DungeonEncounter name)"}

	assertOutsideCleanInsideRaw := func(t *testing.T, vm AskViewModel, wantOutside, wantInside []string) {
		t.Helper()
		_, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
		visText := visDoc.Text()
		for _, want := range wantOutside {
			if !strings.Contains(visText, want) {
				t.Errorf("outside-details text missing clean label %q: %s", want, visText)
			}
		}
		for _, bad := range rawTokens {
			if strings.Contains(visText, bad) {
				t.Errorf("outside-details text leaked raw token %q: %s", bad, visText)
			}
		}
		insideText := fullDoc.Find("details").Text()
		for _, want := range wantInside {
			if !strings.Contains(insideText, want) {
				t.Errorf("details text missing raw provenance %q: %s", want, insideText)
			}
		}
	}

	t.Run("overview", func(t *testing.T) {
		total := 1
		view := &askengine.ViewPayload{
			Kind:       "dungeon_overview",
			Alt:        "Deadmines overview",
			TotalMatch: &total,
			Provenance: []string{"annot:cjber (1.60.1.71542)", "client (1.60.1.71619)"},
			Gaps:       []askengine.GapEntry{{Code: "zone_not_recorded"}},
			Rows: []map[string]any{
				{
					"name": "Deadmines", "instance_type": "dungeon", "encounter_count": int64(8),
					"derived_match_count": int64(7), "no_npc_match_count": int64(1),
					"min_level": int64(17), "max_level_suggestion": int64(26), "max_players": int64(5),
					"zone_name": nil, "zone_status": "zone_not_recorded",
					"entrance_ui_map": int64(1436), "entrance_x": 0.382, "entrance_y": 0.775,
				},
			},
		}
		vm := AskViewModel{
			HasResult: true,
			Query:     "dungeon Deadmines",
			Main:      "Deadmines (dungeon): level 17–26, 8 encounters",
			Resp: askengine.Response{
				Status:     "answered",
				Intent:     "dungeon.overview",
				Build:      "1.60.1.71619",
				Provenance: view.Provenance,
				View:       view,
			},
		}
		assertOutsideCleanInsideRaw(t, vm,
			[]string{"Zone: not recorded", "7 derived boss matches, 1 without NPC match", "Gaps: zone not recorded."},
			[]string{"zone_not_recorded"})
	})

	t.Run("bosses", func(t *testing.T) {
		total := 2
		view := &askengine.ViewPayload{
			Kind:       "dungeon_bosses",
			Alt:        "Deadmines bosses",
			TotalMatch: &total,
			Provenance: []string{"client (1.60.1.71619)"},
			Rows: []map[string]any{
				{"encounter_id": int64(2741), "name": "Rhahk'Zor", "derived": false, "npc_href": "", "note": "client DungeonEncounter name; no NPC match recorded"},
				{"encounter_id": int64(2742), "name": "Sneed", "derived": true, "npc_href": "/npcs/643", "boss_npc_id": int64(643), "note": "derived name match"},
			},
		}
		vm := AskViewModel{
			HasResult: true,
			Query:     "bosses in Deadmines",
			Main:      "Deadmines: 8 encounters (7 derived name matches, 1 with no NPC match)",
			Resp: askengine.Response{
				Status:     "answered",
				Intent:     "dungeon.bosses",
				Build:      "1.60.1.71619",
				Provenance: []string{"client (1.60.1.71619)"},
				View:       view,
			},
		}
		assertOutsideCleanInsideRaw(t, vm,
			[]string{"No NPC match recorded", "Derived name match"},
			[]string{"derived_name_match", "client DungeonEncounter"})
	})

	t.Run("entrance", func(t *testing.T) {
		t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
		total := 1
		view := &askengine.ViewPayload{
			Kind:       "dungeon_entrance",
			Alt:        "Deadmines entrance",
			TotalMatch: &total,
			Provenance: []string{"annot:cjber (1.60.1.71542)", "client (1.60.1.71619)"},
			Gaps:       []askengine.GapEntry{{Code: "zone_not_recorded"}},
			Rows: []map[string]any{
				{"ui_map": int64(1436), "x": 0.382, "y": 0.775, "x_percent": 38.2, "y_percent": 77.5, "zone_name": nil, "zone_status": "zone_not_recorded"},
			},
		}
		vm := AskViewModel{
			HasResult: true,
			Query:     "Where is the entrance to Deadmines?",
			Main:      "Deadmines entrance: 38.2, 77.5",
			Resp: askengine.Response{
				Status:     "answered",
				Intent:     "dungeon.entrance",
				Build:      "1.60.1.71619",
				Provenance: view.Provenance,
				View:       view,
			},
		}
		assertOutsideCleanInsideRaw(t, vm,
			[]string{"Zone not recorded in our data.", "Gaps: zone not recorded."},
			[]string{"zone_not_recorded"})
	})
}
