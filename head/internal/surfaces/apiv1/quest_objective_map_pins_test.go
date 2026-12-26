package apiv1

import (
	"context"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestQuestObjectiveMapPinsRolesAndSchema(t *testing.T) {
	s := buildSectionParityStore()
	// Add kill, item, object and overlapping kill targets with null counts to quest 5.
	s.rows["quest/5"] = append(s.rows["quest/5"],
		secField("quest", "5", "typed_objectives",
			`[{"n":1,"kind":"kill","count":null,"target":300},{"n":2,"kind":"item","count":6,"target":1213},{"n":3,"kind":"object","count":1,"target":1731},{"n":4,"kind":"kill","count":5,"target":200},{"n":5,"kind":"kill","count":1,"target":null},{"n":6,"kind":"kill","count":1,"target":0},{"n":7,"kind":"kill","count":1,"target":300}]`,
			"world:polestar"))
	// NPC 1213 is an item objective target and also has verified spawns in fixture — must NOT appear as objective.
	s.sec = append(s.sec,
		secStmt("npc_spawn", "300", "points", `[{"x":33.25,"y":44.5,"map":12},{"x":99,"y":99,"map":12}]`, "world:questie"),
		secStmt("npc_spawn", "300", "points", `[{"x":7777,"y":8888,"map":12}]`, "world:polestar"),
	)

	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/quests/5")
	requireStatus(t, code, 200, "/api/v1/quests/5")
	// Uses embedded openapi.json via loadSpecDoc -> schemaVal.
	validateSchema(t, body, "QuestRecord")
	fields := body["fields"].(map[string]any)
	pins := fields["map_pins"].([]any)
	if len(pins) != 3 {
		t.Fatalf("map_pins len = %d, want 3 (100 giver, 200 giver, 300 objective): %s", len(pins), string(raw))
	}
	p0 := pins[0].(map[string]any)
	p1 := pins[1].(map[string]any)
	p2 := pins[2].(map[string]any)
	if p0["npc_id"].(float64) != 100 || p0["role"] != "giver" {
		t.Errorf("pins[0] = %v", p0)
	}
	// Area IDs sort ascending: area 12 (100, 300) before area 14 (200).
	if p1["npc_id"].(float64) != 300 || p1["role"] != "objective" || p1["uimap_id"].(float64) != 1429 ||
		p1["x_pct"].(float64) != 33.25 || p1["y_pct"].(float64) != 44.5 || p1["layer"] != "world:questie" {
		t.Errorf("objective pin = %v", p1)
	}
	if p2["npc_id"].(float64) != 200 || p2["role"] != "giver" {
		t.Errorf("pins[2] = %v", p2)
	}
	for _, p := range pins {
		pm := p.(map[string]any)
		nid := pm["npc_id"].(float64)
		if nid == 1213 || nid == 1731 {
			t.Errorf("non-kill target NPC %v plotted: %v", nid, pm)
		}
		r := pm["role"].(string)
		if r != "giver" && r != "finisher" && r != "objective" {
			t.Errorf("unexpected role %q", r)
		}
	}
}

func TestQuestObjectiveMapPinsObjectiveOnlyAndNilQuerier(t *testing.T) {
	s := buildSectionParityStore()
	// Replace quest 5 G/F with NO givers/finishers rows — objective pins alone must populate map_pins.
	s.rows["quest/5"] = []oracle2.FieldRow{
		secField("quest", "5", "title", `"Objective Only"`, "client"),
		secField("quest", "5", "typed_objectives", `[{"n":1,"kind":"kill","count":null,"target":300}]`, "client"),
	}
	s.sec = append(s.sec,
		secStmt("npc_spawn", "300", "points", `[{"x":12.5,"y":20.75,"map":14}]`, "world:questie"),
	)
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/5")
	requireStatus(t, code, 200, "objective-only quest")
	validateSchema(t, body, "QuestRecord")
	pins := body["fields"].(map[string]any)["map_pins"].([]any)
	if len(pins) != 1 || pins[0].(map[string]any)["role"] != "objective" || pins[0].(map[string]any)["npc_id"].(float64) != 300 {
		t.Fatalf("objective-only map_pins = %v", pins)
	}

	// Empty givers/finishers/objectives still assigns map_pins as non-nil empty slice.
	fields := map[string]any{}
	attachSectionQuestMapPins(context.Background(), s, []oracle2.FieldRow{}, fields)
	if mp, ok := fields["map_pins"].([]map[string]any); !ok || mp == nil || len(mp) != 0 {
		t.Fatalf("empty early return map_pins = %#v", fields["map_pins"])
	}

	// sq == nil quirk preserved: non-empty candidates return WITHOUT setting map_pins.
	fields2 := map[string]any{}
	attachSectionQuestMapPins(context.Background(), nil, []oracle2.FieldRow{
		secField("quest", "5", "typed_objectives", `[{"kind":"kill","target":300}]`, "client"),
	}, fields2)
	if _, present := fields2["map_pins"]; present {
		t.Fatalf("sq == nil must omit map_pins for non-empty candidates")
	}
}
