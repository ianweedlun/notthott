package ask

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func TestRenderDungeonBossesViewBracketLinks(t *testing.T) {
	total := 8
	v := &askengine.ViewPayload{
		Kind:       "dungeon_bosses",
		Alt:        "Deadmines bosses",
		TotalMatch: &total,
		Rows: []map[string]any{
			{"encounter_id": int64(2741), "name": "Rhahk'Zor", "derived": false, "npc_href": "", "note": "client DungeonEncounter name; no NPC match recorded"},
			{"encounter_id": int64(2742), "name": "Sneed", "derived": true, "npc_href": "/npcs/643", "note": "derived name match"},
		},
	}
	html := renderAskView(v)
	if !strings.Contains(html, `<a href="/npcs/643">[Sneed]</a>`) {
		t.Fatalf("expected bracket link for derived boss, got %s", html)
	}
	if strings.Count(html, "Sneed") != 1 {
		t.Fatalf("linked name must never render twice: %s", html)
	}
	if strings.Contains(html, "Rhahk'Zor</a>") || strings.Contains(html, ">Rhahk'Zor</a>") {
		t.Fatalf("unmatched encounter must not have a fake NPC link: %s", html)
	}
	if !strings.Contains(html, "Rhahk&#39;Zor") && !strings.Contains(html, "Rhahk'Zor") {
		t.Fatalf("client encounter name missing: %s", html)
	}
	if !strings.Contains(html, "no NPC match recorded") || !strings.Contains(html, "derived name match") {
		t.Fatalf("match labels missing: %s", html)
	}
}

func TestRenderDungeonEntranceViewJSOffTableAndPin(t *testing.T) {
	total := 1
	v := &askengine.ViewPayload{
		Kind:       "dungeon_entrance",
		Alt:        "Deadmines entrance",
		TotalMatch: &total,
		Provenance: []string{"annot:cjber (1.60.1.71542)", "client (1.60.1.71619)"},
		Gaps:       []askengine.GapEntry{{Code: "zone_not_recorded"}},
		Rows: []map[string]any{
			{"ui_map": int64(1436), "x": 0.382, "y": 0.775, "x_percent": 38.2, "y_percent": 77.5, "zone_name": nil, "zone_status": "zone_not_recorded"},
		},
	}
	html := renderAskView(v)
	for _, want := range []string{"<svg", "<table", "1436", "38.2", "77.5", "zone_not_recorded"} {
		if !strings.Contains(html, want) {
			t.Fatalf("entrance HTML missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "Entrance source:") || strings.Contains(html, "tweaks-forever") {
		t.Fatalf("entrance default view must not render source caption: %s", html)
	}
	if strings.Contains(html, "Westfall") {
		t.Fatalf("entrance HTML must not assert Westfall: %s", html)
	}
}
