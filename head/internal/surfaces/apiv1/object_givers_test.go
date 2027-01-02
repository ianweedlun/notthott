package apiv1

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// objectGiversParityStore extends sectionParityStore with the optional object
// quest-starter union extension while keeping the existing Store methods.
type objectGiversParityStore struct {
	*sectionParityStore
	objectUnions map[int64]*oracle2.ObjectStarterQuestsForObject
}

func (s *objectGiversParityStore) ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	if res, ok := s.objectUnions[objectID]; ok {
		return res, nil
	}
	return oracle2.ObjectStartersForObjectFromStatements(objectID, nil, nil, nil), nil
}

func objectGiverVal(ids []int64) string {
	raw, _ := json.Marshal(map[string]any{
		"object_ids":    ids,
		"count":         len(ids),
		"derivation":    oracle2.ObjectGiversDerivation,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"source":        oracle2.ObjectGiversSource,
		"target_build":  oracle2.ObjectGiversBuild,
		"slice_build":   oracle2.ObjectGiversSliceBuild,
		"source_commit": oracle2.ObjectGiversSourceCommit,
	})
	return string(raw)
}

func newObjectGiversParityStore() *objectGiversParityStore {
	base := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{},
		own:  map[string][]oracle2.StatementRow{},
	}
	giversVal := `[{"id":100,"kind":"npc"}]`
	ogVal := objectGiverVal([]int64{31, 40})
	base.rows["quest/500"] = []oracle2.FieldRow{
		secField("quest", "500", "title", `"Synthetic Object Quest"`, "client"),
		secField("quest", "500", "givers", giversVal, "world:questie"),
		secField("quest", "500", "object_givers", ogVal, oracle2.ObjectGiversLayer),
	}
	base.own["quest/500"] = []oracle2.StatementRow{
		fillStmt("quest", "500", "title", `"Synthetic Object Quest"`, "client", "client", "1.60.1.71619"),
		fillStmt("quest", "500", "givers", giversVal, "world:questie", "world:questie quest", "1.60.1.69893"),
		fillStmt("quest", "500", "object_givers", ogVal, oracle2.ObjectGiversLayer, oracle2.ObjectGiversSource, oracle2.ObjectGiversBuild),
	}
	base.rows["quest/501"] = []oracle2.FieldRow{
		secField("quest", "501", "title", `"Synthetic No Object Quest"`, "client"),
		secField("quest", "501", "givers", giversVal, "world:questie"),
	}
	base.own["quest/501"] = []oracle2.StatementRow{
		fillStmt("quest", "501", "title", `"Synthetic No Object Quest"`, "client", "client", "1.60.1.71619"),
		fillStmt("quest", "501", "givers", giversVal, "world:questie", "world:questie quest", "1.60.1.69893"),
	}

	// Objects: 31 has existing quest_ids [10,20] + quest_links [10]; the
	// reverse object_givers index adds quests 20 (overlap) and 30 (net-new).
	base.rows["object/31"] = []oracle2.FieldRow{
		secField("object", "31", "name", `"Synthetic Object A"`, "client"),
		secField("object", "31", "quest_ids", `[10,20]`, "world:questie"),
		secField("object", "31", "quest_links", `[10]`, "world:questie"),
	}
	base.own["object/31"] = []oracle2.StatementRow{
		fillStmt("object", "31", "name", `"Synthetic Object A"`, "client", "client", "1.60.1.71619"),
		fillStmt("object", "31", "quest_ids", `[10,20]`, "world:questie", "world:questie quest", "1.60.1.69893"),
		fillStmt("object", "31", "quest_links", `[10]`, "world:questie", "world:questie quest", "1.60.1.69893"),
	}
	base.rows["object/32"] = []oracle2.FieldRow{
		secField("object", "32", "name", `"Synthetic Object B"`, "client"),
		secField("object", "32", "quest_ids", `[10]`, "world:questie"),
	}
	base.own["object/32"] = []oracle2.StatementRow{
		fillStmt("object", "32", "name", `"Synthetic Object B"`, "client", "client", "1.60.1.71619"),
		fillStmt("object", "32", "quest_ids", `[10]`, "world:questie", "world:questie quest", "1.60.1.69893"),
	}

	// Object side shared union results (built via the shared oracle2 helper).
	buildUnion := func(objectID int64, qids []int64, givers map[int64][]int64, names map[int64]string) *oracle2.ObjectStarterQuestsForObject {
		objJSON, _ := json.Marshal(qids)
		objStmts := []oracle2.StatementRow{{Kind: "object", EntityID: strconv.FormatInt(objectID, 10), Property: "quest_ids", ValueJSON: string(objJSON), Layer: "world:questie"}}
		var gStmts []oracle2.StatementRow
		for qid, oids := range givers {
			gStmts = append(gStmts, oracle2.StatementRow{
				GUID: "g" + strconv.FormatInt(qid, 10), Kind: "quest", EntityID: strconv.FormatInt(qid, 10),
				Property: "object_givers", ValueJSON: objectGiverVal(oids), Layer: oracle2.ObjectGiversLayer,
				Source: oracle2.ObjectGiversSource, TargetBuild: oracle2.ObjectGiversBuild,
			})
		}
		return oracle2.ObjectStartersForObjectFromStatements(objectID, objStmts, gStmts, names)
	}
	unions := map[int64]*oracle2.ObjectStarterQuestsForObject{
		31: buildUnion(31, []int64{10, 20}, map[int64][]int64{20: {31}, 30: {31}}, map[int64]string{10: "Synthetic Quest 10", 20: "Synthetic Quest 20", 30: "Synthetic Quest 30"}),
		32: buildUnion(32, []int64{10}, map[int64][]int64{10: {32}}, map[int64]string{10: "Synthetic Quest 10"}),
	}

	// SectionStatements store: object name statements for the quest API name
	// resolution + object names.
	base.sec = []oracle2.StatementRow{
		fillStmt("object", "31", "name", `"Synthetic Object A"`, "client", "client", "1.60.1.71619"),
		fillStmt("object", "40", "name", `"Synthetic Object B"`, "client", "client", "1.60.1.71619"),
	}
	return &objectGiversParityStore{sectionParityStore: base, objectUnions: unions}
}

func TestQuestAPIObjectGiversFieldsAndGiversUntouched(t *testing.T) {
	s := newObjectGiversParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/500?provenance=1")
	requireStatus(t, code, 200, "/api/v1/quests/500?provenance=1")
	fields := body["fields"].(map[string]any)

	rows, ok := fields["object_givers"].([]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("fields.object_givers = %v, want 2 rows", fields["object_givers"])
	}
	if fields["object_givers_total"].(float64) != 2 {
		t.Errorf("object_givers_total = %v, want 2", fields["object_givers_total"])
	}
	wantIDs := []int{31, 40}
	wantNames := []string{"Synthetic Object A", "Synthetic Object B"}
	for i, row := range rows {
		m := row.(map[string]any)
		if int(m["object_id"].(float64)) != wantIDs[i] || int(m["id"].(float64)) != wantIDs[i] ||
			m["name"] != wantNames[i] || m["href"] != "/objects/"+strconv.Itoa(wantIDs[i]) {
			t.Errorf("object_givers[%d] = %v, want object %d %q", i, m, wantIDs[i], wantNames[i])
		}
	}
	prov, ok := fields["object_givers_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("object_givers_provenance missing: %v", fields["object_givers_provenance"])
	}
	if prov["layer"] != "annot:foreverfraddons" || prov["attribution"] != oracle2.ForeverFraddonsAttribution ||
		prov["target_build"] != "1.60.1.71542" || prov["source"] != oracle2.ObjectGiversSource {
		t.Errorf("object_givers_provenance = %v", prov)
	}
	// Existing givers field untouched (still the NPC link, never the objects).
	givers, ok := fields["givers"].([]any)
	if !ok || len(givers) != 1 {
		t.Fatalf("fields.givers = %v, want 1 NPC link untouched", fields["givers"])
	}
	g0 := givers[0].(map[string]any)
	if int(g0["id"].(float64)) != 100 || g0["kind"] != "npc" {
		t.Errorf("fields.givers[0] = %v, want npc 100", g0)
	}

	code, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/quests/501?provenance=1")
	requireStatus(t, code, 200, "/api/v1/quests/501?provenance=1")
	fields2 := body2["fields"].(map[string]any)
	for _, k := range []string{"object_givers", "object_givers_total", "object_givers_provenance"} {
		if _, present := fields2[k]; present {
			t.Errorf("quest 501 unexpectedly exposes %s: %v", k, fields2[k])
		}
	}
}

func TestObjectAPIObjectStarterQuestsExtraNonDuplicating(t *testing.T) {
	s := newObjectGiversParityStore()
	code, body, _ := doSectionParityReq(t, s, "GET", "/api/v1/objects/31")
	requireStatus(t, code, 200, "/api/v1/objects/31")
	fields := body["fields"].(map[string]any)

	// Existing quest-list fields byte-identical ([10,20] quest_ids, [10] links).
	qids, ok := fields["quest_ids"].([]any)
	if !ok || len(qids) != 2 || qids[0].(float64) != 10 || qids[1].(float64) != 20 {
		t.Errorf("fields.quest_ids = %v, want [10 20] untouched", fields["quest_ids"])
	}
	ql, ok := fields["quest_links"].([]any)
	if !ok || len(ql) != 1 || ql[0].(float64) != 10 {
		t.Errorf("fields.quest_links = %v, want [10] untouched", fields["quest_links"])
	}

	extra, ok := fields["object_starter_quests_extra"].([]any)
	if !ok || len(extra) != 1 {
		t.Fatalf("fields.object_starter_quests_extra = %v, want 1 row (quest 30)", fields["object_starter_quests_extra"])
	}
	if fields["object_starter_quests_extra_total"].(float64) != 1 {
		t.Errorf("object_starter_quests_extra_total = %v, want 1", fields["object_starter_quests_extra_total"])
	}
	row := extra[0].(map[string]any)
	if int(row["quest_id"].(float64)) != 30 || int(row["id"].(float64)) != 30 ||
		row["name"] != "Synthetic Quest 30" || row["href"] != "/quests/30" {
		t.Errorf("extra[0] = %v, want quest 30 /quests/30", row)
	}
	// Zero overlap with the existing displayed quest-list links.
	existing := map[int]bool{}
	for _, v := range qids {
		existing[int(v.(float64))] = true
	}
	for _, v := range ql {
		existing[int(v.(float64))] = true
	}
	for _, e := range extra {
		if existing[int(e.(map[string]any)["quest_id"].(float64))] {
			t.Errorf("object_starter_quests_extra duplicates an existing quest link: %v", e)
		}
	}

	// Object 32 has no net-new delta: keys omitted, existing fields intact.
	code, body2, _ := doSectionParityReq(t, s, "GET", "/api/v1/objects/32")
	requireStatus(t, code, 200, "/api/v1/objects/32")
	fields2 := body2["fields"].(map[string]any)
	for _, k := range []string{"object_starter_quests_extra", "object_starter_quests_extra_total"} {
		if _, present := fields2[k]; present {
			t.Errorf("object 32 unexpectedly exposes %s: %v", k, fields2[k])
		}
	}
	if _, ok := fields2["quest_ids"]; !ok {
		t.Errorf("object 32 quest_ids missing")
	}
}
