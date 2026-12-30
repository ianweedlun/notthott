package apiv1

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func questNPCFillVal(ids []int64, derivation, source string) string {
	raw, _ := json.Marshal(map[string]any{
		"npc_ids":       ids,
		"count":         len(ids),
		"derivation":    derivation,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"source":        source,
		"target_build":  oracle2.QuestNPCFillBuild,
		"slice_build":   oracle2.QuestNPCFillSliceBuild,
		"source_commit": oracle2.QuestNPCFillSourceCommit,
	})
	return string(raw)
}

func newQuestNPCFillParityStore() *sectionParityStore {
	base := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	giverFill500 := questNPCFillVal([]int64{100, 200, 55}, oracle2.QuestGiverFillDerivation, oracle2.QuestGiverFillSource)
	finFill500 := questNPCFillVal([]int64{400, 300}, oracle2.QuestFinisherFillDerivation, oracle2.QuestFinisherFillSource)
	base.rows["quest/500"] = []oracle2.FieldRow{
		secField("quest", "500", "title", `"Synthetic Fill Quest"`, "client"),
		secField("quest", "500", "givers", `[{"id":100,"kind":"item"},{"id":55,"kind":"npc"}]`, "world:questie"),
		secField("quest", "500", "finishers", `[{"id":300,"kind":"npc"}]`, "world:questie"),
		secField("quest", "500", oracle2.QuestGiverFillProperty, giverFill500, oracle2.QuestNPCFillLayer),
		secField("quest", "500", oracle2.QuestFinisherFillProperty, finFill500, oracle2.QuestNPCFillLayer),
	}
	base.own["quest/500"] = []oracle2.StatementRow{
		fillStmt("quest", "500", "title", `"Synthetic Fill Quest"`, "client", "client", "1.60.1.71619"),
		fillStmt("quest", "500", "givers", `[{"id":100,"kind":"item"},{"id":55,"kind":"npc"}]`, "world:questie", "world:questie quest", "1.60.1.69893"),
		fillStmt("quest", "500", "finishers", `[{"id":300,"kind":"npc"}]`, "world:questie", "world:questie quest", "1.60.1.69893"),
		fillStmt("quest", "500", oracle2.QuestGiverFillProperty, giverFill500, oracle2.QuestNPCFillLayer, oracle2.QuestGiverFillSource, oracle2.QuestNPCFillBuild),
		fillStmt("quest", "500", oracle2.QuestFinisherFillProperty, finFill500, oracle2.QuestNPCFillLayer, oracle2.QuestFinisherFillSource, oracle2.QuestNPCFillBuild),
	}

	// Fill-only quest: no base givers/finishers rows held.
	base.rows["quest/501"] = []oracle2.FieldRow{
		secField("quest", "501", "title", `"Synthetic Fill Only Quest"`, "client"),
		secField("quest", "501", oracle2.QuestGiverFillProperty,
			questNPCFillVal([]int64{77}, oracle2.QuestGiverFillDerivation, oracle2.QuestGiverFillSource), oracle2.QuestNPCFillLayer),
		secField("quest", "501", oracle2.QuestFinisherFillProperty,
			questNPCFillVal([]int64{88}, oracle2.QuestFinisherFillDerivation, oracle2.QuestFinisherFillSource), oracle2.QuestNPCFillLayer),
	}
	base.own["quest/501"] = []oracle2.StatementRow{
		fillStmt("quest", "501", "title", `"Synthetic Fill Only Quest"`, "client", "client", "1.60.1.71619"),
	}

	// Fixture without ffdb_* properties must stay byte-identical.
	base.rows["quest/502"] = []oracle2.FieldRow{
		secField("quest", "502", "title", `"Synthetic Plain Quest"`, "client"),
		secField("quest", "502", "givers", `[{"id":55,"kind":"npc"}]`, "world:questie"),
	}
	base.own["quest/502"] = []oracle2.StatementRow{
		fillStmt("quest", "502", "title", `"Synthetic Plain Quest"`, "client", "client", "1.60.1.71619"),
	}
	return base
}

func questAPIListNPCSets(t *testing.T, val any) (npcIDs, itemIDs []int64) {
	t.Helper()
	arr, ok := val.([]any)
	if !ok {
		t.Fatalf("field value is not an array: %#v", val)
	}
	seen := map[string]bool{}
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			t.Fatalf("ref element is not an object: %#v", el)
		}
		id, idOK := asInt64(m["id"])
		if !idOK {
			t.Fatalf("ref element missing numeric id: %#v", m)
		}
		kind, _ := m["kind"].(string)
		key := fmt.Sprintf("%s:%d", kind, id)
		if seen[key] {
			t.Fatalf("duplicate (kind,id) ref in API list: %s:%d", kind, id)
		}
		seen[key] = true
		switch kind {
		case "npc", "":
			npcIDs = append(npcIDs, id)
		case "item":
			itemIDs = append(itemIDs, id)
		}
	}
	sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	return npcIDs, itemIDs
}

func TestQuestAPINPCFillUnionParity(t *testing.T) {
	s := newQuestNPCFillParityStore()

	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/500")
	requireStatus(t, code, 200, "/api/v1/quests/500")
	fields := body["fields"].(map[string]any)

	gNPC, gItem := questAPIListNPCSets(t, fields["givers"])
	if want := []int64{55, 100, 200}; len(gNPC) != len(want) || gNPC[0] != 55 || gNPC[1] != 100 || gNPC[2] != 200 {
		t.Errorf("fields.givers NPC ids = %v, want %v (item 100 must not block npc 100)", gNPC, want)
	}
	if len(gItem) != 1 || gItem[0] != 100 {
		t.Errorf("fields.givers item ids = %v, want preserved [100]", gItem)
	}
	if len(fields["givers"].([]any)) != 4 {
		t.Errorf("fields.givers len = %d, want 4", len(fields["givers"].([]any)))
	}
	fNPC, _ := questAPIListNPCSets(t, fields["finishers"])
	if want := []int64{300, 400}; len(fNPC) != 2 || fNPC[0] != 300 || fNPC[1] != 400 {
		t.Errorf("fields.finishers NPC ids = %v, want %v", fNPC, want)
	}

	// Fill-only quest (no base givers/finishers rows) surfaces fill NPCs.
	code, body, _ = doSectionParityReq(t, s, "GET", "/api/v1/quests/501")
	requireStatus(t, code, 200, "/api/v1/quests/501")
	fields = body["fields"].(map[string]any)
	if got, _ := questAPIListNPCSets(t, fields["givers"]); len(got) != 1 || got[0] != 77 {
		t.Errorf("quest 501 fields.givers = %v, want [77]", got)
	}
	if got, _ := questAPIListNPCSets(t, fields["finishers"]); len(got) != 1 || got[0] != 88 {
		t.Errorf("quest 501 fields.finishers = %v, want [88]", got)
	}

	// Fixture without fill rows unchanged.
	code, body, _ = doSectionParityReq(t, s, "GET", "/api/v1/quests/502")
	requireStatus(t, code, 200, "/api/v1/quests/502")
	fields = body["fields"].(map[string]any)
	if got, _ := questAPIListNPCSets(t, fields["givers"]); len(got) != 1 || got[0] != 55 {
		t.Errorf("quest 502 fields.givers = %v, want unchanged [55]", got)
	}
}
