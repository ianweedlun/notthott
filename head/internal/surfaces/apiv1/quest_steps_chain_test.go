package apiv1

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type questStepsChainStore struct {
	Store
	rows   map[string][]oracle2.FieldRow
	stmts  []oracle2.StatementRow
	relErr error
}

func (s *questStepsChainStore) BuildInfo(context.Context) (BuildInfo, error) {
	return BuildInfo{Version: "1.60.1.71619", Locale: "enUS", Source: "statement-model"}, nil
}
func (s *questStepsChainStore) EntityExists(_ context.Context, kind, id string) (bool, error) {
	_, ok := s.rows[kind+"/"+id]
	return ok, nil
}
func (s *questStepsChainStore) FieldProvenance(_ context.Context, kind, id string) ([]oracle2.FieldRow, error) {
	return s.rows[kind+"/"+id], nil
}
func (s *questStepsChainStore) EntityStatements(_ context.Context, kind, id string) ([]oracle2.StatementRow, error) {
	var out []oracle2.StatementRow
	for _, st := range s.stmts {
		if st.Kind == kind && st.EntityID == id {
			out = append(out, st)
		}
	}
	return out, nil
}
func (s *questStepsChainStore) SectionStatements(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	km := map[string]bool{}
	for _, k := range kinds {
		km[k] = true
		if k == "quest_relation" && s.relErr != nil {
			return nil, s.relErr
		}
	}
	im := map[string]bool{}
	for _, id := range entityIDs {
		im[id] = true
	}
	out := make([]oracle2.StatementRow, 0)
	for _, st := range s.stmts {
		if km[st.Kind] && im[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func questStepsF(kind, id, prop, val, layer string) oracle2.FieldRow {
	return oracle2.FieldRow{Kind: kind, EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: layer}
}
func questStepsS(kind, id, prop, val, layer string) oracle2.StatementRow {
	return oracle2.StatementRow{Kind: kind, EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: layer}
}

func buildQuestStepsChainStore() *questStepsChainStore {
	return &questStepsChainStore{
		rows: map[string][]oracle2.FieldRow{
			"quest/7001": {
				questStepsF("quest", "7001", "title", `"Chain API Quest"`, "world:questie"),
				questStepsF("quest", "7001", "level", `"10"`, "client"),
				questStepsF("quest", "7001", "givers", `[{"id":234,"kind":"npc"}]`, "world:questie"),
				questStepsF("quest", "7001", "finishers", `[{"id":266,"kind":"npc"}]`, "world:questie"),
				questStepsF("quest", "7001", "objective_text", `"Bring ore to Gryan."`, "world:eglink"),
				questStepsF("quest", "7001", "typed_objectives", `[{"n":1,"kind":"item","count":3,"target":5412},{"n":2,"kind":"kill","count":10,"target":6}]`, "world:polestar"),
				questStepsF("quest", "7001", "prereq", `[{"mode":"all","quest":163}]`, "world:polestar"),
			},
			"item/5412": {
				questStepsF("item", "5412", "name", `"Copper Ore"`, "client"),
			},
		},
		stmts: []oracle2.StatementRow{
			questStepsS("quest_relation", "7001", "relations", `[{"relation_type":"next_in_chain","related_quest_id":93},{"relation_type":"pre_quest_single","related_quest_id":164},{"relation_type":"breadcrumb","related_quest_id":163},{"relation_type":"in_group_with","related_quest_id":200},{"relation_type":"in_group_with","related_quest_id":999999}]`, "world:questie"),
			questStepsS("quest", "93", "title", `"Next Chain Quest"`, "world:questie"),
			questStepsS("quest", "164", "title", `"Pre Quest 164"`, "world:questie"),
			questStepsS("quest", "163", "title", `"Breadcrumb 163"`, "world:questie"),
			questStepsS("quest", "200", "title", `"Group 200"`, "world:questie"),
			questStepsS("item", "5412", "name", `"Copper Ore"`, "world:questie"),
			questStepsS("npc", "234", "name", `"Gryan Stoutmantle"`, "world:questie"),
			questStepsS("npc", "266", "name", `"Marshal Dughan"`, "world:questie"),
			questStepsS("npc", "6", "name", `"Kobold Vermin"`, "world:questie"),
		},
	}
}

func TestQuestStepsChainFieldsOnQuest(t *testing.T) {
	s := buildQuestStepsChainStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/7001")
	requireStatus(t, code, 200, "/api/v1/quests/7001")
	validateSchema(t, body, "QuestRecord")

	fields := body["fields"].(map[string]any)
	if fields["title"] != "Chain API Quest" {
		t.Fatalf("fields.title changed: %v", fields["title"])
	}
	givers := fields["givers"].([]any)
	if len(givers) != 1 || givers[0].(map[string]any)["id"].(float64) != 234 {
		t.Fatalf("fields.givers changed: %v", fields["givers"])
	}
	if fields["objective_text"] != "Bring ore to Gryan." {
		t.Fatalf("fields.objective_text changed: %v", fields["objective_text"])
	}

	steps, ok := fields["steps"].(map[string]any)
	if !ok {
		t.Fatalf("fields.steps missing: %v", fields["steps"])
	}
	sg := steps["givers"].([]any)
	if len(sg) != 1 || sg[0].(map[string]any)["id"].(float64) != 234 || sg[0].(map[string]any)["name"] != "Gryan Stoutmantle" {
		t.Errorf("steps.givers = %v", sg)
	}
	sf := steps["finishers"].([]any)
	if len(sf) != 1 || sf[0].(map[string]any)["id"].(float64) != 266 {
		t.Errorf("steps.finishers = %v", sf)
	}
	objs := steps["objectives"].([]any)
	if len(objs) != 2 {
		t.Fatalf("steps.objectives len = %d, want 2", len(objs))
	}
	o0 := objs[0].(map[string]any)
	if o0["kind"] != "item" || o0["count"].(float64) != 3 || o0["target"].(float64) != 5412 ||
		o0["target_name"] != "Copper Ore" || o0["label"] != "Collect 3 × [Copper Ore]" {
		t.Errorf("objectives[0] = %v, want label 'Collect 3 × [Copper Ore]'", o0)
	}
	o1 := objs[1].(map[string]any)
	if o1["label"] != "Kill 10 × [Kobold Vermin]" {
		t.Errorf("objectives[1].label = %v, want 'Kill 10 × [Kobold Vermin]'", o1["label"])
	}
	layers := steps["layers"].([]any)
	layerStr := strings.Join(func() []string {
		var r []string
		for _, l := range layers {
			r = append(r, l.(string))
		}
		return r
	}(), ",")
	if !strings.Contains(layerStr, "world:questie") || !strings.Contains(layerStr, "world:polestar") {
		t.Errorf("steps.layers = %v", layers)
	}

	chain, ok := fields["chain"].(map[string]any)
	if !ok {
		t.Fatalf("fields.chain missing: %v", fields["chain"])
	}
	idsOf := func(key string) []int {
		var out []int
		for _, e := range chain[key].([]any) {
			out = append(out, int(e.(map[string]any)["id"].(float64)))
		}
		return out
	}
	if got := idsOf("next"); len(got) != 1 || got[0] != 93 {
		t.Errorf("chain.next IDs = %v, want [93]", got)
	}
	// previous = sorted union of prereq 163 and pre_quest_single 164 -> [163, 164].
	if got := idsOf("previous"); len(got) != 2 || got[0] != 163 || got[1] != 164 {
		t.Errorf("chain.previous IDs = %v, want [163 164]", got)
	}
	if got := idsOf("breadcrumbs"); len(got) != 1 || got[0] != 163 {
		t.Errorf("chain.breadcrumbs IDs = %v, want [163]", got)
	}
	if got := idsOf("group"); len(got) != 1 || got[0] != 200 {
		t.Errorf("chain.group IDs = %v, want [200] (999999 must be excluded)", got)
	}
	if chain["group_total"].(float64) != 1 {
		t.Errorf("chain.group_total = %v, want 1", chain["group_total"])
	}
}

func TestQuestStepsChainNotOnItem(t *testing.T) {
	s := buildQuestStepsChainStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/items/5412")
	requireStatus(t, code, 200, "/api/v1/items/5412")
	fields := body["fields"].(map[string]any)
	if _, ok := fields["steps"]; ok {
		t.Errorf("item record must not contain fields.steps")
	}
	if _, ok := fields["chain"]; ok {
		t.Errorf("item record must not contain fields.chain")
	}
}

func TestQuestStepsChainRelationErrorStill200(t *testing.T) {
	s := buildQuestStepsChainStore()
	s.relErr = errors.New("simulated quest_relation query failure")
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/7001")
	requireStatus(t, code, 200, "/api/v1/quests/7001")
	fields := body["fields"].(map[string]any)
	if fields["title"] != "Chain API Quest" {
		t.Fatalf("base fields.title lost on optional relation failure: %v", fields["title"])
	}
	if fields["givers"] == nil {
		t.Fatalf("base fields.givers lost on optional relation failure")
	}
}

func TestQuestStepsChainOpenAPIProperties(t *testing.T) {
	spec := loadSpecDoc()
	if len(spec["paths"].(map[string]any)) != 30 {
		t.Fatalf("openapi paths count changed")
	}
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	rbFields := schemas["RecordBase"].(map[string]any)["properties"].(map[string]any)["fields"].(map[string]any)
	if rbFields["additionalProperties"] != true {
		t.Fatalf("RecordBase.fields.additionalProperties must stay true")
	}
	qProps := schemas["QuestRecord"].(map[string]any)["allOf"].([]any)[1].(map[string]any)["properties"].(map[string]any)
	qFields := qProps["fields"].(map[string]any)
	if qFields["additionalProperties"] != true {
		t.Fatalf("QuestRecord.fields.additionalProperties must stay true")
	}
	props := qFields["properties"].(map[string]any)
	for _, key := range []string{"steps", "chain"} {
		m, ok := props[key].(map[string]any)
		if !ok || m["type"] != "object" {
			t.Errorf("QuestRecord fields schema missing object property %q", key)
		}
	}
}
