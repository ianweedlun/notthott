package apiv1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func ptrInt64_302(v int64) *int64 { return &v }

func TestFix302TypedObjectiveRawUnmarshalAndFilter(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantCount *int64
		wantTgt   *int64
		wantKeep  bool
	}{
		{"null count positive target", `{"count":null,"target":5769,"kind":"item"}`, nil, ptrInt64_302(5769), true},
		{"event null target", `{"count":1,"target":null,"kind":"event"}`, ptrInt64_302(1), nil, false},
		{"event null count null target", `{"kind":"event","count":null,"target":null}`, nil, nil, false},
		{"unidentified negative count", `{"kind":"unidentified","count":-6001,"target":21}`, ptrInt64_302(-6001), ptrInt64_302(21), false},
		{"positive valid item", `{"kind":"item","count":3,"target":5412}`, ptrInt64_302(3), ptrInt64_302(5412), true},
		{"negative target omitted", `{"kind":"item","count":2,"target":-5}`, ptrInt64_302(2), ptrInt64_302(-5), false},
		{"zero target omitted", `{"kind":"kill","count":2,"target":0}`, ptrInt64_302(2), ptrInt64_302(0), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var o questStepsTypedObjRaw
			if err := json.Unmarshal([]byte(tc.raw), &o); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if (o.Count == nil) != (tc.wantCount == nil) || (o.Count != nil && *o.Count != *tc.wantCount) {
				t.Errorf("Count = %v, want %v", o.Count, tc.wantCount)
			}
			if (o.Target == nil) != (tc.wantTgt == nil) || (o.Target != nil && *o.Target != *tc.wantTgt) {
				t.Errorf("Target = %v, want %v", o.Target, tc.wantTgt)
			}
			if got := questStepsKeepObjective(o); got != tc.wantKeep {
				t.Errorf("questStepsKeepObjective = %v, want %v", got, tc.wantKeep)
			}
		})
	}
}

func TestFix302ObjectiveLabels(t *testing.T) {
	if got := questStepsObjectiveParts("item", ptrInt64_302(3), 5412, true, "Copper Ore"); got != "Collect 3 × [Copper Ore]" {
		t.Errorf("valid item label = %q", got)
	}
	cases := []struct {
		kind   string
		count  *int64
		target int64
		ex     bool
		name   string
		want   string
	}{
		{"item", nil, 5769, true, "Goblin Race Ticket", "Collect [Goblin Race Ticket]"},
		{"item", nil, 999999, false, "", "Collect Item #999999"},
		{"kill", nil, 4962, true, `Tapoke "Slim" Jahn`, `Kill [Tapoke "Slim" Jahn]`},
		{"talk", nil, 100, false, "", "Talk to NPC #100"},
		{"object", ptrInt64_302(0), 19594, true, "Venture Co. Copter Pad", "Use [Venture Co. Copter Pad]"},
		{"npc", ptrInt64_302(-3), 7, false, "", "Target NPC #7"},
	}
	for _, tc := range cases {
		got := questStepsObjectiveParts(tc.kind, tc.count, tc.target, tc.ex, tc.name)
		if got != tc.want {
			t.Errorf("label(%s) = %q, want %q", tc.kind, got, tc.want)
		}
		if strings.Contains(got, "0 ×") || strings.Contains(got, "target #") || strings.Contains(got, "Objective -") {
			t.Errorf("fabricated label %q", got)
		}
	}
}

func buildFix302EndToEndStore() *questStepsChainStore {
	s := &questStepsChainStore{
		rows: map[string][]oracle2.FieldRow{
			"quest/1099": {
				questStepsF("quest", "1099", "title", `"Goblins Win!"`, "world:polestar"),
				questStepsF("quest", "1099", "typed_objectives", `[{"n": 1, "kind": "item", "count": null, "target": 5769}]`, "world:eglink"),
			},
			"quest/1249": {
				questStepsF("quest", "1249", "title", `"Slim's Chance"`, "world:polestar"),
				questStepsF("quest", "1249", "typed_objectives", `[{"n": 1, "kind": "kill", "count": null, "target": 4962}]`, "world:eglink"),
			},
			"quest/1144": {
				questStepsF("quest", "1144", "title", `"Willix the Importer"`, "world:questie"),
				questStepsF("quest", "1144", "objective_text", `"Escort Willix the Importer out of Razorfen Kraul."`, "world:eglink"),
				questStepsF("quest", "1144", "typed_objectives", `[{"n": 1, "kind": "event", "count": null, "target": null}]`, "world:eglink"),
			},
			"quest/1036": {
				questStepsF("quest", "1036", "title", `"Avast Ye, Scallywag"`, "world:questie"),
				questStepsF("quest", "1036", "objective_text", `"Speak with Fleet Master Firallon."`, "world:eglink"),
				questStepsF("quest", "1036", "typed_objectives", `[{"n": 1, "kind": "unidentified", "count": 3000, "target": 87}, {"n": 2, "kind": "unidentified", "count": -6001, "target": 21}]`, "world:eglink"),
			},
			"quest/1265": {
				questStepsF("quest", "1265", "title", `"Event Quest"`, "world:questie"),
				questStepsF("quest", "1265", "objective_text", `"Trigger the event."`, "world:eglink"),
				questStepsF("quest", "1265", "typed_objectives", `[{"n": 1, "kind": "event", "count": 1, "target": null}]`, "world:polestar"),
			},
			"quest/1086": {
				questStepsF("quest", "1086", "title", `"Eye Quest"`, "world:questie"),
				questStepsF("quest", "1086", "typed_objectives", `[{"n": 1, "kind": "event", "count": null, "target": null}, {"n": 2, "kind": "object", "count": null, "target": 19594}]`, "world:polestar"),
			},
		},
		stmts: []oracle2.StatementRow{
			questStepsS("item", "5769", "name", `"Goblin Race Ticket"`, "client"),
			questStepsS("npc", "4962", "name", `"Tapoke \"Slim\" Jahn"`, "world:eglink"),
			questStepsS("object", "19594", "name", `"Venture Co. Copter Pad"`, "client"),
		},
	}
	return s
}

func TestFix302EndToEndAPIObjectives(t *testing.T) {
	s := buildFix302EndToEndStore()
	wantLabels := map[string][]string{
		"1099": {"Collect [Goblin Race Ticket]"},
		"1249": {`Kill [Tapoke "Slim" Jahn]`},
		"1144": {},
		"1036": {},
		"1265": {},
		"1086": {"Use [Venture Co. Copter Pad]"},
	}
	for _, qid := range []string{"1099", "1249", "1144", "1036", "1265", "1086"} {
		code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/quests/"+qid)
		requireStatus(t, code, 200, "/api/v1/quests/"+qid)
		validateSchema(t, body, "QuestRecord")
		fields := body["fields"].(map[string]any)
		steps := fields["steps"].(map[string]any)
		objs := steps["objectives"].([]any)
		want := wantLabels[qid]
		if len(objs) != len(want) {
			t.Errorf("quest %s objectives len = %d, want %d (%v)", qid, len(objs), len(want), objs)
			continue
		}
		for i, oAny := range objs {
			o := oAny.(map[string]any)
			if o["label"] != want[i] {
				t.Errorf("quest %s objectives[%d].label = %q, want %q", qid, i, o["label"], want[i])
			}
			lbl := o["label"].(string)
			if strings.Contains(lbl, "0 ×") || strings.Contains(lbl, "target #0") || strings.Contains(lbl, "Objective -") {
				t.Errorf("quest %s fabricated label %q", qid, lbl)
			}
			switch o["kind"] {
			case "item", "kill", "talk", "object", "npc":
			default:
				t.Errorf("quest %s unlisted kind %v", qid, o["kind"])
			}
			if tgt, ok := o["target"].(float64); !ok || tgt <= 0 {
				t.Errorf("quest %s bad target %v", qid, o["target"])
			}
		}
		if qid == "1099" {
			if objs[0].(map[string]any)["count"] != nil {
				t.Errorf("1099 JSON count = %v, want nil (null)", objs[0].(map[string]any)["count"])
			}
			if !strings.Contains(string(raw), `"count":null`) {
				t.Errorf("1099 raw JSON missing \"count\":null: %s", string(raw))
			}
			rawTyped := fields["typed_objectives"].([]any)[0].(map[string]any)
			if rawTyped["count"] != nil {
				t.Errorf("fields.typed_objectives mutated count = %v", rawTyped["count"])
			}
		}
	}
}
